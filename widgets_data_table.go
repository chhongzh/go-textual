package textual

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	richconsole "github.com/chhongzh/go-rich/console"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richpadding "github.com/chhongzh/go-rich/padding"
	richstyle "github.com/chhongzh/go-rich/style"
	txbinding "github.com/chhongzh/go-textual/binding"
	txgeom "github.com/chhongzh/go-textual/geometry"
	txpycompat "github.com/chhongzh/go-textual/internal/pycompat"
	txreactive "github.com/chhongzh/go-textual/reactive"
	txrender "github.com/chhongzh/go-textual/render"
)

// ---------------------------------------------------------------------------
// Basic types
// ---------------------------------------------------------------------------

// CellType is the type used for cells in the DataTable (Python's CellType
// TypeVar). In Go cells are simply stored as any.
type CellType = any

// CursorType is the type of the DataTable cursor (Python's CursorType literal).
type CursorType = string

// Valid cursor types for DataTable.CursorType.
const (
	CursorTypeCell   CursorType = "cell"
	CursorTypeRow    CursorType = "row"
	CursorTypeColumn CursorType = "column"
	CursorTypeNone   CursorType = "none"
)

// Cursor priority settings for the cursor_foreground_priority and
// cursor_background_priority attributes.
const (
	// CursorPriorityRenderable prefers the color of the cell renderable.
	CursorPriorityRenderable = "renderable"
	// CursorPriorityCSS prefers the component class CSS color.
	CursorPriorityCSS = "css"
)

// ---------------------------------------------------------------------------
// Exceptions
// ---------------------------------------------------------------------------

// CellDoesNotExist is raised when the cell key/index is invalid (Python's
// CellDoesNotExist): the coordinates or cell key provided does not exist in
// the DataTable (e.g. out of bounds index, invalid key).
type CellDoesNotExist struct{ Message string }

// NewCellDoesNotExist creates a CellDoesNotExist error.
func NewCellDoesNotExist(message string) *CellDoesNotExist {
	return &CellDoesNotExist{Message: message}
}

func (e *CellDoesNotExist) Error() string { return e.Message }

// RowDoesNotExist is raised when the row index or row key provided does not
// exist in the DataTable (Python's RowDoesNotExist).
type RowDoesNotExist struct{ Message string }

// NewRowDoesNotExist creates a RowDoesNotExist error.
func NewRowDoesNotExist(message string) *RowDoesNotExist {
	return &RowDoesNotExist{Message: message}
}

func (e *RowDoesNotExist) Error() string { return e.Message }

// ColumnDoesNotExist is raised when the column index or column key provided
// does not exist in the DataTable (Python's ColumnDoesNotExist).
type ColumnDoesNotExist struct{ Message string }

// NewColumnDoesNotExist creates a ColumnDoesNotExist error.
func NewColumnDoesNotExist(message string) *ColumnDoesNotExist {
	return &ColumnDoesNotExist{Message: message}
}

func (e *ColumnDoesNotExist) Error() string { return e.Message }

// DuplicateKey is raised when the supplied row or column key already exists
// (Python's DuplicateKey). Keys must be unique.
type DuplicateKey struct{ Message string }

// NewDuplicateKey creates a DuplicateKey error.
func NewDuplicateKey(message string) *DuplicateKey { return &DuplicateKey{Message: message} }

func (e *DuplicateKey) Error() string { return e.Message }

// ---------------------------------------------------------------------------
// Keys
// ---------------------------------------------------------------------------

// dataTableKeyCounter gives each auto-generated key a unique identity, like
// Python's object id() used by StringKey.__hash__ when value is None.
var dataTableKeyCounter atomic.Uint64

func nextDataTableKeyID() uint64 { return dataTableKeyCounter.Add(1) }

// StringKey is an object used as a key in a mapping (Python's StringKey).
//
// It can optionally wrap a string, and lookups using the key behave the same
// as lookups using the string itself. Two keys without a value are only equal
// when they are the same key (created once); two keys with values are equal
// when their values are equal.
//
// Unlike Python, Go map keys use structural equality of the StringKey fields,
// so a StringKey with a value can be used directly as a map key and will match
// another StringKey with the same value. Use NewStringKey (and NewRowKey /
// NewColumnKey) to build keys; the zero value is not a valid unique key.
type StringKey struct {
	value    string
	hasValue bool
	id       uint64
}

// NewStringKey creates a StringKey. With a value the key compares equal to
// that string; without a value it is a unique key (Python's StringKey()).
func NewStringKey(value ...string) StringKey {
	if len(value) > 0 {
		return StringKey{value: value[0], hasValue: true}
	}
	return StringKey{id: nextDataTableKeyID()}
}

// Value returns the string wrapped by the key, or nil when it has none.
func (k StringKey) Value() *string {
	if !k.hasValue {
		return nil
	}
	value := k.value
	return &value
}

// HasValue reports whether the key wraps a string.
func (k StringKey) HasValue() bool { return k.hasValue }

// Equal reports whether other equals this key (Python's StringKey.__eq__).
// other may be a string or any StringKey variant (StringKey, RowKey,
// ColumnKey).
func (k StringKey) Equal(other any) bool {
	switch value := other.(type) {
	case string:
		return k.hasValue && k.value == value
	case StringKey:
		return stringKeyEqual(k, value)
	case RowKey:
		return stringKeyEqual(k, value.StringKey)
	case ColumnKey:
		return stringKeyEqual(k, value.StringKey)
	}
	return false
}

// stringKeyEqual implements StringKey.__eq__ between two keys.
func stringKeyEqual(a, b StringKey) bool {
	if a.hasValue && b.hasValue {
		return a.value == b.value
	}
	if !a.hasValue && !b.hasValue {
		return a.id != 0 && a.id == b.id
	}
	return false
}

// Less reports whether this key orders before other (Python's
// StringKey.__lt__). Both keys must wrap strings.
func (k StringKey) Less(other any) bool {
	switch value := other.(type) {
	case string:
		return k.hasValue && k.value < value
	case StringKey:
		return k.hasValue && value.hasValue && k.value < value.value
	case RowKey:
		return k.hasValue && value.hasValue && k.value < value.value
	case ColumnKey:
		return k.hasValue && value.hasValue && k.value < value.value
	}
	return false
}

// Hash returns a hash consistent with Equal (Python's StringKey.__hash__).
func (k StringKey) Hash() int {
	if k.hasValue {
		// FNV-1a over the string value.
		const offset64 = 14695981039346656037
		const prime64 = 1099511628211
		hash := uint64(offset64)
		for index := 0; index < len(k.value); index++ {
			hash ^= uint64(k.value[index])
			hash *= prime64
		}
		if hash > math.MaxInt {
			hash = math.MaxInt
		}
		return int(hash) //nolint:gosec // value is clamped to math.MaxInt before conversion.
	}
	if k.id > math.MaxInt {
		return math.MaxInt
	}
	return int(k.id) //nolint:gosec // value is clamped to math.MaxInt before conversion.
}

func (k StringKey) reprWithName(name string) string {
	if k.hasValue {
		return fmt.Sprintf("%s(%s)", name, txpycompat.StrRepr(k.value))
	}
	return name + "()"
}

// String returns a readable representation of the key.
func (k StringKey) String() string { return k.reprWithName("StringKey") }

// Repr returns the representation used in diagnostics.
func (k StringKey) Repr() string { return k.String() }

// RowKey uniquely identifies a row in the DataTable (Python's RowKey). Even if
// the visual location of the row changes due to sorting or other
// modifications, a key will always refer to the same row.
type RowKey struct {
	StringKey
}

// NewRowKey creates a RowKey. With a value the key refers to that string key;
// without a value it is a new unique key (Python's RowKey()).
func NewRowKey(value ...string) RowKey { return RowKey{NewStringKey(value...)} }

// String returns a readable representation of the row key.
func (k RowKey) String() string { return k.reprWithName("RowKey") }

// Repr returns the representation used in diagnostics.
func (k RowKey) Repr() string { return k.String() }

// Equal reports whether other equals this key (string or any key type).
func (k RowKey) Equal(other any) bool { return k.StringKey.Equal(other) }

// ColumnKey uniquely identifies a column in the DataTable (Python's
// ColumnKey). Even if the visual location of the column changes, a key will
// always refer to the same column.
type ColumnKey struct {
	StringKey
}

// NewColumnKey creates a ColumnKey. With a value the key refers to that string
// key; without a value it is a new unique key (Python's ColumnKey()).
func NewColumnKey(value ...string) ColumnKey { return ColumnKey{NewStringKey(value...)} }

// String returns a readable representation of the column key.
func (k ColumnKey) String() string { return k.reprWithName("ColumnKey") }

// Repr returns the representation used in diagnostics.
func (k ColumnKey) Repr() string { return k.String() }

// Equal reports whether other equals this key (string or any key type).
func (k ColumnKey) Equal(other any) bool { return k.StringKey.Equal(other) }

// CellKey is a unique identifier for a cell in the DataTable (Python's
// CellKey NamedTuple). A cell key is a (row_key, column_key) pair.
type CellKey struct {
	// RowKey is the key of this cell's row.
	RowKey RowKey
	// ColumnKey is the key of this cell's column.
	ColumnKey ColumnKey
}

// NewCellKey creates a CellKey.
func NewCellKey(rowKey RowKey, columnKey ColumnKey) CellKey {
	return CellKey{RowKey: rowKey, ColumnKey: columnKey}
}

// String returns the Python NamedTuple-like representation of the cell key.
func (k CellKey) String() string {
	return fmt.Sprintf("CellKey(row_key=%s, column_key=%s)", k.RowKey.String(), k.ColumnKey.String())
}

// Repr is an alias for String.
func (k CellKey) Repr() string { return k.String() }

// dataTableRowKey normalizes a Python `RowKey | str` argument into a RowKey.
// Unsupported values become a fresh (never matching) key, mirroring a failed
// dict lookup in Python.
func dataTableRowKey(value any) RowKey {
	switch key := value.(type) {
	case RowKey:
		return key
	case *RowKey:
		if key != nil {
			return *key
		}
	case StringKey:
		return RowKey{key}
	case *StringKey:
		if key != nil {
			return RowKey{*key}
		}
	case string:
		return NewRowKey(key)
	}
	return NewRowKey()
}

// dataTableColumnKey normalizes a Python `ColumnKey | str` argument into a
// ColumnKey.
func dataTableColumnKey(value any) ColumnKey {
	switch key := value.(type) {
	case ColumnKey:
		return key
	case *ColumnKey:
		if key != nil {
			return *key
		}
	case StringKey:
		return ColumnKey{key}
	case *StringKey:
		if key != nil {
			return ColumnKey{*key}
		}
	case string:
		return NewColumnKey(key)
	}
	return NewColumnKey()
}

// Python string representations of common literal values.
const (
	dataTableNoneLiteral  = "None"
	dataTableTrueLiteral  = "True"
	dataTableFalseLiteral = "False"
)

// dataTableKeyRepr formats a key value for an error message (Python's `!r`).
func dataTableKeyRepr(value any) string {
	switch key := value.(type) {
	case RowKey:
		return key.String()
	case ColumnKey:
		return key.String()
	case StringKey:
		return key.String()
	case string:
		return txpycompat.StrRepr(key)
	case nil:
		return dataTableNoneLiteral
	}
	return fmt.Sprintf("%v", value)
}

// ---------------------------------------------------------------------------
// Cell formatting helpers
// ---------------------------------------------------------------------------

// dataTableEmptyText is the shared empty Text used for empty cells
// (Python's `_EMPTY_TEXT = Text(no_wrap=True, end="")`).
var dataTableEmptyText = richcore.NewText("", richcore.WithTextNoWrap(true), richcore.WithTextEnd(""))

func dataTableBoolPtr(value bool) *bool { return &value }

// dataTableTruthy mirrors Python's truthiness for the renderables produced by
// DefaultCellFormatter, which is what the DataTable uses when choosing
// between a falsy renderable and _EMPTY_TEXT.
func dataTableTruthy(value any) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case string:
		return typed != ""
	case *richcore.Text:
		return typed != nil && typed.Bool()
	case richcore.Text:
		return typed.Bool()
	}
	return true
}

// dataTablePyStr mimics Python's str() for the common cell value types.
func dataTablePyStr(value any) string {
	switch typed := value.(type) {
	case nil:
		return dataTableNoneLiteral
	case bool:
		if typed {
			return dataTableTrueLiteral
		}
		return dataTableFalseLiteral
	case string:
		return typed
	case fmt.Stringer:
		return typed.String()
	}
	return fmt.Sprintf("%v", value)
}

// dataTableFindNewline finds newline number n (the nth newline) in a string
// (Python's _find_newline). Returns the rune index of the nth newline
// character, or -1 if not found.
func dataTableFindNewline(content string, number int) int {
	if content == "" || number < 1 {
		return -1
	}
	runes := []rune(content)
	position := -1
	for n := 0; n < number; n++ {
		found := -1
		for index := position + 1; index < len(runes); index++ {
			if runes[index] == '\n' {
				found = index
				break
			}
		}
		if found == -1 {
			return -1
		}
		position = found
	}
	return position
}

// DefaultCellFormatter converts a cell into a Rich renderable for display
// (Python's default_cell_formatter).
//
//   - obj: Data for a cell.
//   - wrap: Enable or disable wrapping inside the cell.
//   - height: The height of the cell, or 0 to render the entire cell. This can
//     be used to short-circuit rendering, e.g. if we know the cell has a
//     height of 1 we can render the cell as a single line of text without any
//     wrapping.
//
// Strings are parsed as console markup, floats are formatted with two decimal
// places and other non-renderable values are converted with Python-like
// str(). Unlike Python, invalid markup panics with the markup error (as this
// function has no error return, matching its Python signature).
func DefaultCellFormatter(obj any, wrap bool, height int) any {
	possibleMarkup := false
	var content string
	switch typed := obj.(type) {
	case string:
		possibleMarkup = true
		content = typed
	case float64:
		content = fmt.Sprintf("%.2f", typed)
	case float32:
		content = fmt.Sprintf("%.2f", float64(typed))
	default:
		if !richcore.IsRenderable(typed) {
			content = dataTablePyStr(typed)
		} else {
			return typed
		}
	}

	if height != 0 {
		// Throw away lines which definitely won't appear in the cell after
		// wrapping using the height constraint. A cell can only grow
		// vertically after wrapping occurs, so this is a safe operation.
		trimPosition := dataTableFindNewline(content, height)
		runes := []rune(content)
		if trimPosition != -1 && trimPosition != len(runes)-1 {
			content = string(runes[:trimPosition])
		}
	}

	noWrap := !wrap
	if possibleMarkup {
		text, err := richcore.TextFromMarkup(content, richcore.WithTextEnd(""))
		if err != nil {
			panic(err)
		}
		text.SetNoWrap(dataTableBoolPtr(noWrap))
		return text
	}
	return richcore.NewText(content, richcore.WithTextNoWrap(noWrap), richcore.WithTextEnd(""))
}

// dataTableFindNewlineString is a convenience wrapper used by tests.
func dataTableFindNewlineString(content string, number int) int {
	return dataTableFindNewline(content, number)
}

// ---------------------------------------------------------------------------
// Column, Row and RowRenderables
// ---------------------------------------------------------------------------

// Column holds metadata for a column in the DataTable (Python's Column
// dataclass).
type Column struct {
	// Key is the key identifying the column.
	Key ColumnKey
	// Label is the label shown at the top of the column.
	Label *richcore.Text
	// Width is the explicit width, or the content width when AutoWidth.
	Width int
	// ContentWidth is the measured width of the widest content in the column.
	ContentWidth int
	// AutoWidth indicates the width follows the content width.
	AutoWidth bool
}

// GetRenderWidth returns the width, in cells, required to render the column
// with padding included (Python's Column.get_render_width).
func (c *Column) GetRenderWidth(dataTable *DataTable) int {
	width := c.Width
	if c.AutoWidth {
		width = c.ContentWidth
	}
	return 2*dataTable.CellPadding() + width
}

// Equal reports whether two columns have the same metadata (Python dataclass
// equality).
func (c Column) Equal(other Column) bool {
	if c.Key != other.Key || c.Width != other.Width || c.ContentWidth != other.ContentWidth || c.AutoWidth != other.AutoWidth {
		return false
	}
	return richTextEqual(c.Label, other.Label)
}

// richTextEqual compares two optional Text values.
func richTextEqual(a, b *richcore.Text) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(b)
}

// Row holds metadata for a row in the DataTable (Python's Row dataclass).
type Row struct {
	// Key is the key identifying the row.
	Key RowKey
	// Height is the height of the row in lines.
	Height int
	// Label is the optional row label.
	Label *richcore.Text
	// AutoHeight indicates the height should be computed from the content.
	AutoHeight bool
}

// Equal reports whether two rows have the same metadata (Python dataclass
// equality).
func (r Row) Equal(other Row) bool {
	if r.Key != other.Key || r.Height != other.Height || r.AutoHeight != other.AutoHeight {
		return false
	}
	return richTextEqual(r.Label, other.Label)
}

// RowRenderables is a container for a row, which contains an optional label
// and some data cells (Python's RowRenderables NamedTuple).
type RowRenderables struct {
	// Label is the optional row label renderable.
	Label any
	// Cells are the cell renderables.
	Cells []any
}

// ---------------------------------------------------------------------------
// Internal cache key types
// ---------------------------------------------------------------------------

// dataTableCellCacheKey is Python's CellCacheKey.
type dataTableCellCacheKey struct {
	rowKey          RowKey
	columnKey       ColumnKey
	rowIndex        int
	columnIndex     int
	baseStyle       uint64
	cursor          bool
	hover           bool
	showHoverCursor bool
	updateCount     int
	pseudo          PseudoClasses
}

// dataTableLineCacheKey is Python's LineCacheKey.
type dataTableLineCacheKey struct {
	y                int
	x1               int
	x2               int
	width            int
	cursorCoordinate txgeom.Coordinate
	hoverCoordinate  txgeom.Coordinate
	baseStyle        uint64
	cursorType       CursorType
	showHoverCursor  bool
	updateCount      int
	pseudo           PseudoClasses
}

// dataTableRowCacheKey is Python's RowCacheKey.
type dataTableRowCacheKey struct {
	rowKey          RowKey
	lineNo          int
	baseStyle       uint64
	cursorLocation  txgeom.Coordinate
	hoverLocation   txgeom.Coordinate
	cursorType      CursorType
	showCursor      bool
	showHoverCursor bool
	updateCount     int
	pseudo          PseudoClasses
}

// dataTableRowRenderableCacheKey caches row renderables - key is
// (update_count, row_index).
type dataTableRowRenderableCacheKey struct {
	updateCount int
	rowIndex    int
}

// dataTableOrderedRowCacheKey caches row ordering - key is
// (num_rows, update_count).
type dataTableOrderedRowCacheKey struct {
	numRows     int
	updateCount int
}

// dataTableRowOffset is one entry of the y offsets list: a row key and the
// y-offset within that row.
type dataTableRowOffset struct {
	Key RowKey
	Y   int
}

// dataTableCellLines is the cached rendering of a cell: one segment list per
// line. It is stored as a pointer so the auto-height padding "surgery" can
// update the cached value in place, as Python does with lists.
type dataTableCellLines struct {
	Lines [][]richcore.Segment
}

// dataTableRowPair is the rendered lines for fixed cells and scrollable cells
// of one row (Python's (fixed_row, scrollable_row) tuple).
type dataTableRowPair struct {
	Fixed      [][]richcore.Segment
	Scrollable [][]richcore.Segment
}

// dataTableStylesKey is the cache key of _get_styles_to_render_cell: the
// arguments are all booleans.
type dataTableStylesKey struct {
	isHeaderCell             bool
	isRowLabelCell           bool
	isFixedStyleCell         bool
	hover                    bool
	cursor                   bool
	showCursor               bool
	showHoverCursor          bool
	hasCSSForegroundPriority bool
	hasCSSBackgroundPriority bool
}

// ---------------------------------------------------------------------------
// Messages
// ---------------------------------------------------------------------------

// DataTableCellHighlighted is posted when the cursor moves to highlight a new
// cell (Python's DataTable.CellHighlighted). This is only relevant when the
// cursor_type is "cell". It's also posted when the cell cursor is re-enabled
// (by setting show_cursor=true), and when the cursor type is changed to
// "cell". Can be handled with OnDataTableCellHighlighted.
type DataTableCellHighlighted struct {
	Message
	// DataTable is the data table that posted the message.
	DataTable *DataTable
	// Value is the value in the highlighted cell.
	Value any
	// Coordinate is the coordinate of the highlighted cell.
	Coordinate txgeom.Coordinate
	// CellKey is the key for the highlighted cell.
	CellKey CellKey
}

func dataTableCoordinateRepr(c txgeom.Coordinate) string {
	return fmt.Sprintf("Coordinate(row=%d, column=%d)", c.Row, c.Column)
}

// NewDataTableCellHighlighted creates a DataTable.CellHighlighted message.
func NewDataTableCellHighlighted(dataTable *DataTable, value any, coordinate txgeom.Coordinate, cellKey CellKey) *DataTableCellHighlighted {
	message := &DataTableCellHighlighted{
		DataTable:  dataTable,
		Value:      value,
		Coordinate: coordinate,
		CellKey:    cellKey,
	}
	InitMessage(message)
	return message
}

// Control returns the data table (Python's control property).
func (m *DataTableCellHighlighted) Control() any { return m.DataTable }

// String returns a rich-repr style description of the message.
func (m *DataTableCellHighlighted) String() string {
	return fmt.Sprintf("CellHighlighted(value=%v, coordinate=%s, cell_key=%s)", m.Value, dataTableCoordinateRepr(m.Coordinate), m.CellKey)
}

// DataTableCellSelected is posted by the DataTable when a cell is selected
// (Python's DataTable.CellSelected). This is only relevant when the
// cursor_type is "cell".
type DataTableCellSelected struct {
	Message
	// DataTable is the data table that posted the message.
	DataTable *DataTable
	// Value is the value in the cell that was selected.
	Value any
	// Coordinate is the coordinate of the cell that was selected.
	Coordinate txgeom.Coordinate
	// CellKey is the key for the selected cell.
	CellKey CellKey
}

// NewDataTableCellSelected creates a DataTable.CellSelected message.
func NewDataTableCellSelected(dataTable *DataTable, value any, coordinate txgeom.Coordinate, cellKey CellKey) *DataTableCellSelected {
	message := &DataTableCellSelected{
		DataTable:  dataTable,
		Value:      value,
		Coordinate: coordinate,
		CellKey:    cellKey,
	}
	InitMessage(message)
	return message
}

// Control returns the data table.
func (m *DataTableCellSelected) Control() any { return m.DataTable }

// String returns a rich-repr style description of the message.
func (m *DataTableCellSelected) String() string {
	return fmt.Sprintf("CellSelected(value=%v, coordinate=%s, cell_key=%s)", m.Value, dataTableCoordinateRepr(m.Coordinate), m.CellKey)
}

// DataTableRowHighlighted is posted when a row is highlighted (Python's
// DataTable.RowHighlighted). Only posted when cursor_type is "row".
type DataTableRowHighlighted struct {
	Message
	// DataTable is the data table that posted the message.
	DataTable *DataTable
	// CursorRow is the y-coordinate of the cursor that highlighted the row.
	CursorRow int
	// RowKey is the key of the row that was highlighted.
	RowKey RowKey
}

// NewDataTableRowHighlighted creates a DataTable.RowHighlighted message.
func NewDataTableRowHighlighted(dataTable *DataTable, cursorRow int, rowKey RowKey) *DataTableRowHighlighted {
	message := &DataTableRowHighlighted{DataTable: dataTable, CursorRow: cursorRow, RowKey: rowKey}
	InitMessage(message)
	return message
}

// Control returns the data table.
func (m *DataTableRowHighlighted) Control() any { return m.DataTable }

// String returns a rich-repr style description of the message.
func (m *DataTableRowHighlighted) String() string {
	return fmt.Sprintf("RowHighlighted(cursor_row=%d, row_key=%s)", m.CursorRow, m.RowKey.String())
}

// DataTableRowSelected is posted when a row is selected (Python's
// DataTable.RowSelected). Only posted when cursor_type is "row".
type DataTableRowSelected struct {
	Message
	// DataTable is the data table that posted the message.
	DataTable *DataTable
	// CursorRow is the y-coordinate of the cursor that made the selection.
	CursorRow int
	// RowKey is the key of the row that was selected.
	RowKey RowKey
}

// NewDataTableRowSelected creates a DataTable.RowSelected message.
func NewDataTableRowSelected(dataTable *DataTable, cursorRow int, rowKey RowKey) *DataTableRowSelected {
	message := &DataTableRowSelected{DataTable: dataTable, CursorRow: cursorRow, RowKey: rowKey}
	InitMessage(message)
	return message
}

// Control returns the data table.
func (m *DataTableRowSelected) Control() any { return m.DataTable }

// String returns a rich-repr style description of the message.
func (m *DataTableRowSelected) String() string {
	return fmt.Sprintf("RowSelected(cursor_row=%d, row_key=%s)", m.CursorRow, m.RowKey.String())
}

// DataTableColumnHighlighted is posted when a column is highlighted (Python's
// DataTable.ColumnHighlighted). Only posted when cursor_type is "column".
type DataTableColumnHighlighted struct {
	Message
	// DataTable is the data table that posted the message.
	DataTable *DataTable
	// CursorColumn is the x-coordinate of the column that was highlighted.
	CursorColumn int
	// ColumnKey is the key of the column that was highlighted.
	ColumnKey ColumnKey
}

// NewDataTableColumnHighlighted creates a DataTable.ColumnHighlighted message.
func NewDataTableColumnHighlighted(dataTable *DataTable, cursorColumn int, columnKey ColumnKey) *DataTableColumnHighlighted {
	message := &DataTableColumnHighlighted{DataTable: dataTable, CursorColumn: cursorColumn, ColumnKey: columnKey}
	InitMessage(message)
	return message
}

// Control returns the data table.
func (m *DataTableColumnHighlighted) Control() any { return m.DataTable }

// String returns a rich-repr style description of the message.
func (m *DataTableColumnHighlighted) String() string {
	return fmt.Sprintf("ColumnHighlighted(cursor_column=%d, column_key=%s)", m.CursorColumn, m.ColumnKey.String())
}

// DataTableColumnSelected is posted when a column is selected (Python's
// DataTable.ColumnSelected). Only posted when cursor_type is "column".
type DataTableColumnSelected struct {
	Message
	// DataTable is the data table that posted the message.
	DataTable *DataTable
	// CursorColumn is the x-coordinate of the column that was selected.
	CursorColumn int
	// ColumnKey is the key of the column that was selected.
	ColumnKey ColumnKey
}

// NewDataTableColumnSelected creates a DataTable.ColumnSelected message.
func NewDataTableColumnSelected(dataTable *DataTable, cursorColumn int, columnKey ColumnKey) *DataTableColumnSelected {
	message := &DataTableColumnSelected{DataTable: dataTable, CursorColumn: cursorColumn, ColumnKey: columnKey}
	InitMessage(message)
	return message
}

// Control returns the data table.
func (m *DataTableColumnSelected) Control() any { return m.DataTable }

// String returns a rich-repr style description of the message.
func (m *DataTableColumnSelected) String() string {
	return fmt.Sprintf("ColumnSelected(cursor_column=%d, column_key=%s)", m.CursorColumn, m.ColumnKey.String())
}

// DataTableHeaderSelected is posted when a column header/label is clicked
// (Python's DataTable.HeaderSelected).
type DataTableHeaderSelected struct {
	Message
	// DataTable is the data table that posted the message.
	DataTable *DataTable
	// ColumnKey is the key for the column.
	ColumnKey ColumnKey
	// ColumnIndex is the index for the column.
	ColumnIndex int
	// Label is the text of the label.
	Label *richcore.Text
}

// NewDataTableHeaderSelected creates a DataTable.HeaderSelected message.
func NewDataTableHeaderSelected(dataTable *DataTable, columnKey ColumnKey, columnIndex int, label *richcore.Text) *DataTableHeaderSelected {
	message := &DataTableHeaderSelected{DataTable: dataTable, ColumnKey: columnKey, ColumnIndex: columnIndex, Label: label}
	InitMessage(message)
	return message
}

// Control returns the data table.
func (m *DataTableHeaderSelected) Control() any { return m.DataTable }

// String returns a rich-repr style description of the message.
func (m *DataTableHeaderSelected) String() string {
	label := ""
	if m.Label != nil {
		label = m.Label.Plain()
	}
	return fmt.Sprintf("HeaderSelected(column_key=%s, column_index=%d, label=%s)", m.ColumnKey.String(), m.ColumnIndex, txpycompat.StrRepr(label))
}

// DataTableRowLabelSelected is posted when a row label is clicked (Python's
// DataTable.RowLabelSelected).
type DataTableRowLabelSelected struct {
	Message
	// DataTable is the data table that posted the message.
	DataTable *DataTable
	// RowKey is the key for the row.
	RowKey RowKey
	// RowIndex is the index for the row.
	RowIndex int
	// Label is the text of the label.
	Label *richcore.Text
}

// NewDataTableRowLabelSelected creates a DataTable.RowLabelSelected message.
func NewDataTableRowLabelSelected(dataTable *DataTable, rowKey RowKey, rowIndex int, label *richcore.Text) *DataTableRowLabelSelected {
	message := &DataTableRowLabelSelected{DataTable: dataTable, RowKey: rowKey, RowIndex: rowIndex, Label: label}
	InitMessage(message)
	return message
}

// Control returns the data table.
func (m *DataTableRowLabelSelected) Control() any { return m.DataTable }

// String returns a rich-repr style description of the message.
func (m *DataTableRowLabelSelected) String() string {
	label := ""
	if m.Label != nil {
		label = m.Label.Plain()
	}
	return fmt.Sprintf("RowLabelSelected(row_key=%s, row_index=%d, label=%s)", m.RowKey.String(), m.RowIndex, txpycompat.StrRepr(label))
}

// ---------------------------------------------------------------------------
// Class metadata: CSS, component classes, bindings
// ---------------------------------------------------------------------------

// DataTableDefaultCSS is the DEFAULT_CSS of DataTable (Python's
// DataTable.DEFAULT_CSS).
const DataTableDefaultCSS = `
    DataTable {
        background: $surface;
        color: $foreground;
        height: auto;
        max-height: 100%;
        &.datatable--fixed-cursor {
            background: $block-cursor-blurred-background;
        }

        &:focus {
            background-tint: $foreground 5%;
            & > .datatable--cursor {
                background: $block-cursor-background;
                color: $block-cursor-foreground;
                text-style: $block-cursor-text-style;
            }

            & > .datatable--header {
                background-tint: $foreground 5%;
            }

            & > .datatable--fixed-cursor {
                color: $block-cursor-foreground;
                background: $block-cursor-background;
            }
        }

        &:dark {
            & > .datatable--even-row {
                background: $surface-darken-1 40%;
            }
        }

        & > .datatable--header {
            text-style: bold;
            background: $panel;
            color: $foreground;
        }
        &:ansi > .datatable--header {
            background: ansi_bright_blue;
            color: ansi_default;
        }

        & > .datatable--fixed {
            background: $secondary-muted;
            color: $foreground;
        }

        & > .datatable--odd-row {

        }

        & > .datatable--even-row {
            background: $surface-lighten-1 50%;
        }

        & > .datatable--cursor {
            background: $block-cursor-blurred-background;
            color: $block-cursor-blurred-foreground;
            text-style: $block-cursor-blurred-text-style;
        }

        & > .datatable--fixed-cursor {
            background: $block-cursor-blurred-background;
            color: $foreground;
        }

        & > .datatable--header-cursor {
            background: $accent-darken-1;
            color: $foreground;
        }

        & > .datatable--header-hover {
            background: $accent 30%;
        }

        & > .datatable--hover {
            background: $block-hover-background;
        }
    }
    `

// DataTableComponentClasses returns the COMPONENT_CLASSES of DataTable
// (Python's DataTable.COMPONENT_CLASSES).
func DataTableComponentClasses() []string {
	return []string{
		"datatable--cursor",
		"datatable--hover",
		"datatable--fixed",
		"datatable--fixed-cursor",
		"datatable--header",
		"datatable--header-cursor",
		"datatable--header-hover",
		"datatable--odd-row",
		"datatable--even-row",
	}
}

// DataTableBindings returns the BINDINGS of DataTable (Python's
// DataTable.BINDINGS).
func DataTableBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.NewBinding("enter", "select_cursor", txbinding.WithBindingDescription("Select"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("up", "cursor_up", txbinding.WithBindingDescription("Cursor up"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("down", "cursor_down", txbinding.WithBindingDescription("Cursor down"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("right", "cursor_right", txbinding.WithBindingDescription("Cursor right"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("left", "cursor_left", txbinding.WithBindingDescription("Cursor left"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("pageup", "page_up", txbinding.WithBindingDescription("Page up"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("pagedown", "page_down", txbinding.WithBindingDescription("Page down"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("ctrl+home", "scroll_top", txbinding.WithBindingDescription("Top"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("ctrl+end", "scroll_bottom", txbinding.WithBindingDescription("Bottom"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("home", "scroll_home", txbinding.WithBindingDescription("Home"), txbinding.WithBindingShow(false)),
		txbinding.NewBinding("end", "scroll_end", txbinding.WithBindingDescription("End"), txbinding.WithBindingShow(false)),
	}
}

// CursorPriority is the type of the cursor color priority settings (Python's
// Literal["renderable", "css"]).
type CursorPriority = string

// ---------------------------------------------------------------------------
// DataTable
// ---------------------------------------------------------------------------

// DataTable is a tabular widget that contains data (Python's
// DataTable(ScrollView, Generic[CellType], can_focus=True)).
type DataTable struct {
	ScrollView

	// CursorForegroundPriority determines whether the cursor component class
	// CSS foreground is prioritized over the renderable foreground when a cell
	// contains a renderable with a foreground color (Python's
	// cursor_foreground_priority, "css" or "renderable").
	CursorForegroundPriority string
	// CursorBackgroundPriority determines whether the cursor component class
	// CSS background is prioritized over the renderable background when a cell
	// contains a renderable with a background color (Python's
	// cursor_background_priority, "css" or "renderable").
	CursorBackgroundPriority string

	// data contains the cells of the table, indexed by row key and column key.
	// The final positioning of a cell on screen cannot be determined solely by
	// this structure; instead check rowLocations and columnLocations to find
	// where each cell currently resides in space.
	data map[RowKey]map[ColumnKey]any
	// dataOrder tracks the insertion order of rows in data, mirroring the
	// iteration order of Python's `_data` dict (used by Sort).
	dataOrder []RowKey

	// columns are the metadata about the columns of the table, indexed by key.
	columns map[ColumnKey]*Column
	// rows are the metadata about the rows of the table, indexed by key.
	rows map[RowKey]*Row

	// rowLocations maps row keys to row indices which represent row order.
	rowLocations *txpycompat.TwoWayDict[RowKey, int]
	// columnLocations maps column keys to column indices which represent column
	// order.
	columnLocations *txpycompat.TwoWayDict[ColumnKey, int]

	// For each row (a row can have a height of multiple lines) we maintain a
	// cache of the fixed and scrollable lines within that row to minimize how
	// often we need to re-render it.
	rowRenderCache *txpycompat.LRUCache[dataTableRowCacheKey, dataTableRowPair]
	// cellRenderCache is the cache for individual cells.
	cellRenderCache *txpycompat.LRUCache[dataTableCellCacheKey, *dataTableCellLines]
	// rowRenderableCache caches row renderables - key is (update_count,
	// row_index).
	rowRenderableCache *txpycompat.LRUCache[dataTableRowRenderableCacheKey, RowRenderables]
	// lineCache is the cache for lines within rows.
	lineCache *txpycompat.LRUCache[dataTableLineCacheKey, *txrender.Strip]
	// offsetCache caches y_offset - key is update_count - see yOffsets.
	offsetCache *txpycompat.LRUCache[int, []dataTableRowOffset]
	// orderedRowCache caches row ordering - key is (num_rows, update_count).
	orderedRowCache *txpycompat.LRUCache[dataTableOrderedRowCacheKey, []*Row]

	// stylesToRenderCellCache caches _get_styles_to_render_cell results.
	stylesToRenderCellCache map[dataTableStylesKey][2]richstyle.Style
	// stylesToRenderCellMu guards stylesToRenderCellCache, which may be read
	// and written from concurrent render passes.
	stylesToRenderCellMu sync.RWMutex

	// pseudoClassState is used as part of cache keys to ensure that, for
	// example, when we lose focus on the DataTable, rules which apply to
	// :focus are invalidated and we prevent lingering styles.
	pseudoClassState PseudoClasses

	// requireUpdateDimensions is set to re-calculate dimensions on idle.
	requireUpdateDimensions bool
	// newRows tracks newly added rows to be used in calculation of dimensions
	// on idle.
	newRows map[RowKey]struct{}
	// updatedCells tracks which cells were updated, so that we can refresh them
	// once on idle.
	updatedCells map[CellKey]struct{}

	// showHoverCursor is used to hide the mouse hover cursor when the user uses
	// the keyboard.
	showHoverCursor bool
	// updateCount is the number of update (INCLUDING SORT) operations so far.
	// Used for cache invalidation.
	updateCount int
	// headerRowKey is the header row key. The header is a special row - not
	// part of the data. Retrieve via this key.
	headerRowKey RowKey
	// labelColumnKey is the column containing row labels. It is not part of the
	// data. This key identifies it.
	labelColumnKey ColumnKey
	// labelledRowExists records whether the user has supplied any rows with
	// labels.
	labelledRowExists bool
	// labelColumn is the column for row labels, auto sized to the largest
	// content width out of all row labels in the table.
	labelColumn *Column

	// Reactives (Python's class-level Reactive descriptors).
	showHeaderReactive       *txreactive.Reactive[bool]
	showRowLabelsReactive    *txreactive.Reactive[bool]
	fixedRowsReactive        *txreactive.Reactive[int]
	fixedColumnsReactive     *txreactive.Reactive[int]
	zebraStripesReactive     *txreactive.Reactive[bool]
	headerHeightReactive     *txreactive.Reactive[int]
	showCursorReactive       *txreactive.Reactive[bool]
	cursorTypeReactive       *txreactive.Reactive[CursorType]
	cellPaddingReactive      *txreactive.Reactive[int]
	cursorCoordinateReactive *txreactive.Reactive[txgeom.Coordinate]
	hoverCoordinateReactive  *txreactive.Reactive[txgeom.Coordinate]
}

// Default values of the DataTable reactives (Python's class-level Reactive
// defaults).
const (
	dataTableDefaultShowHeader    = true
	dataTableDefaultShowRowLabels = true
	dataTableDefaultFixedRows     = 0
	dataTableDefaultFixedColumns  = 0
	dataTableDefaultZebraStripes  = false
	dataTableDefaultHeaderHeight  = 1
	dataTableDefaultShowCursor    = true
	dataTableDefaultCursorType    = CursorTypeCell
	dataTableDefaultCellPadding   = 1
)

// ---------------------------------------------------------------------------
// Options
// ---------------------------------------------------------------------------

// dataTableConfig collects the keyword arguments of DataTable.__init__.
type dataTableConfig struct {
	showHeader               bool
	showRowLabels            bool
	fixedRows                int
	fixedColumns             int
	zebraStripes             bool
	headerHeight             int
	showCursor               bool
	cursorForegroundPriority string
	cursorBackgroundPriority string
	cursorType               CursorType
	cellPadding              int
}

func defaultDataTableConfig() dataTableConfig {
	return dataTableConfig{
		showHeader:               dataTableDefaultShowHeader,
		showRowLabels:            dataTableDefaultShowRowLabels,
		fixedRows:                dataTableDefaultFixedRows,
		fixedColumns:             dataTableDefaultFixedColumns,
		zebraStripes:             dataTableDefaultZebraStripes,
		headerHeight:             dataTableDefaultHeaderHeight,
		showCursor:               dataTableDefaultShowCursor,
		cursorForegroundPriority: CursorPriorityCSS,
		cursorBackgroundPriority: CursorPriorityRenderable,
		cursorType:               dataTableDefaultCursorType,
		cellPadding:              dataTableDefaultCellPadding,
	}
}

// DataTableOption configures a DataTable created with NewDataTable (the Go
// equivalent of the keyword-only arguments of DataTable.__init__).
type DataTableOption func(*dataTableConfig)

// WithDataTableShowHeader sets whether the table header should be visible
// (Python's show_header=).
func WithDataTableShowHeader(show bool) DataTableOption {
	return func(config *dataTableConfig) { config.showHeader = show }
}

// WithDataTableShowRowLabels sets whether the row labels should be shown
// (Python's show_row_labels=).
func WithDataTableShowRowLabels(show bool) DataTableOption {
	return func(config *dataTableConfig) { config.showRowLabels = show }
}

// WithDataTableFixedRows sets the number of rows, counting from the top, that
// should be fixed and still visible when the user scrolls down (Python's
// fixed_rows=).
func WithDataTableFixedRows(rows int) DataTableOption {
	return func(config *dataTableConfig) { config.fixedRows = rows }
}

// WithDataTableFixedColumns sets the number of columns, counting from the
// left, that should be fixed and still visible when the user scrolls right
// (Python's fixed_columns=).
func WithDataTableFixedColumns(columns int) DataTableOption {
	return func(config *dataTableConfig) { config.fixedColumns = columns }
}

// WithDataTableZebraStripes enables or disables a zebra effect applied to the
// background color of the rows of the table (Python's zebra_stripes=).
func WithDataTableZebraStripes(zebra bool) DataTableOption {
	return func(config *dataTableConfig) { config.zebraStripes = zebra }
}

// WithDataTableHeaderHeight sets the height, in number of cells, of the data
// table header (Python's header_height=).
func WithDataTableHeaderHeight(height int) DataTableOption {
	return func(config *dataTableConfig) { config.headerHeight = height }
}

// WithDataTableShowCursor sets whether the cursor should be visible when
// navigating the data table or not (Python's show_cursor=).
func WithDataTableShowCursor(show bool) DataTableOption {
	return func(config *dataTableConfig) { config.showCursor = show }
}

// WithDataTableCursorForegroundPriority sets whether a renderable's foreground
// color is prioritized over the cursor component class (Python's
// cursor_foreground_priority=, "css" or "renderable").
func WithDataTableCursorForegroundPriority(priority CursorPriority) DataTableOption {
	return func(config *dataTableConfig) { config.cursorForegroundPriority = priority }
}

// WithDataTableCursorBackgroundPriority sets whether a renderable's background
// color is prioritized over the cursor component class (Python's
// cursor_background_priority=, "css" or "renderable").
func WithDataTableCursorBackgroundPriority(priority CursorPriority) DataTableOption {
	return func(config *dataTableConfig) { config.cursorBackgroundPriority = priority }
}

// WithDataTableCursorType sets the type of cursor to be used when navigating
// the data table with the keyboard (Python's cursor_type=, "cell", "row",
// "column" or "none").
func WithDataTableCursorType(cursorType CursorType) DataTableOption {
	return func(config *dataTableConfig) { config.cursorType = cursorType }
}

// WithDataTableCellPadding sets the number of cells added on each side of each
// column (Python's cell_padding=).
func WithDataTableCellPadding(padding int) DataTableOption {
	return func(config *dataTableConfig) { config.cellPadding = padding }
}

// NewDataTable creates a DataTable (Python's DataTable(...)).
//
// Options may be DataTableOption values (show_header, show_row_labels, ...) or
// WidgetOption values (WithID, WithClasses, WithName, WithDisabled).
func NewDataTable(options ...any) *DataTable {
	config := defaultDataTableConfig()
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case DataTableOption:
			if value != nil {
				value(&config)
			}
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		}
	}

	table := &DataTable{}
	table.initDataTable(table, config, widgetOptions)
	return table
}

// Init initializes the embedded DataTable for a type that embeds it (Python's
// DataTable.__init__ hook for subclasses). It uses the default configuration.
func (d *DataTable) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = d
	}
	d.initDataTable(owner, defaultDataTableConfig(), options)
}

func (d *DataTable) initDataTable(owner any, config dataTableConfig, widgetOptions []WidgetOption) {
	d.Widget.Init(owner, widgetOptions...)
	d.initState()
	d.initReactives()

	_ = d.showHeaderReactive.Set(config.showHeader)
	_ = d.showRowLabelsReactive.Set(config.showRowLabels)
	_ = d.headerHeightReactive.Set(config.headerHeight)
	_ = d.fixedRowsReactive.Set(config.fixedRows)
	_ = d.fixedColumnsReactive.Set(config.fixedColumns)
	_ = d.zebraStripesReactive.Set(config.zebraStripes)
	_ = d.showCursorReactive.Set(config.showCursor)
	d.CursorForegroundPriority = config.cursorForegroundPriority
	d.CursorBackgroundPriority = config.cursorBackgroundPriority
	_ = d.cursorTypeReactive.Set(config.cursorType)
	_ = d.cellPaddingReactive.Set(config.cellPadding)
}

// DOMCSSTypeName returns the CSS type name of DataTable.
func (d *DataTable) DOMCSSTypeName() string { return "DataTable" }

// DOMComponentClasses returns the COMPONENT_CLASSES class variable of
// DataTable.
func (d *DataTable) DOMComponentClasses() []string { return DataTableComponentClasses() }

// DOMBindings returns the BINDINGS class variable of DataTable.
func (d *DataTable) DOMBindings() []txbinding.BindingType { return DataTableBindings() }

// initState initializes the internal maps and caches of a new DataTable
// (the body of Python's DataTable.__init__ after super().__init__).
func (d *DataTable) initState() {
	d.CursorForegroundPriority = CursorPriorityCSS
	d.CursorBackgroundPriority = CursorPriorityRenderable

	d.data = map[RowKey]map[ColumnKey]any{}
	d.dataOrder = nil
	d.columns = map[ColumnKey]*Column{}
	d.rows = map[RowKey]*Row{}
	d.rowLocations = txpycompat.NewTwoWayDict[RowKey, int](nil)
	d.columnLocations = txpycompat.NewTwoWayDict[ColumnKey, int](nil)

	d.rowRenderCache = txpycompat.NewLRUCache[dataTableRowCacheKey, dataTableRowPair](1000)
	d.cellRenderCache = txpycompat.NewLRUCache[dataTableCellCacheKey, *dataTableCellLines](10000)
	d.rowRenderableCache = txpycompat.NewLRUCache[dataTableRowRenderableCacheKey, RowRenderables](1000)
	d.lineCache = txpycompat.NewLRUCache[dataTableLineCacheKey, *txrender.Strip](1000)
	d.offsetCache = txpycompat.NewLRUCache[int, []dataTableRowOffset](1)
	d.orderedRowCache = txpycompat.NewLRUCache[dataTableOrderedRowCacheKey, []*Row](1)
	d.stylesToRenderCellCache = map[dataTableStylesKey][2]richstyle.Style{}

	d.pseudoClassState = PseudoClasses{}
	d.requireUpdateDimensions = false
	d.newRows = map[RowKey]struct{}{}
	d.updatedCells = map[CellKey]struct{}{}
	d.showHoverCursor = false
	d.updateCount = 0
	d.headerRowKey = NewRowKey()
	d.labelColumnKey = NewColumnKey()
	d.labelledRowExists = false
	d.labelColumn = &Column{Key: d.labelColumnKey, Label: richcore.NewText(""), AutoWidth: true}
}

// dataTableWatchHook identifies a DataTable reactive watcher.
type dataTableWatchHook int

const (
	dataTableWatchShowHeader dataTableWatchHook = iota
	dataTableWatchShowRowLabels
	dataTableWatchFixedRows
	dataTableWatchFixedColumns
	dataTableWatchZebraStripes
	dataTableWatchHeaderHeight
	dataTableWatchShowCursor
	dataTableWatchCursorType
	dataTableWatchCellPadding
	dataTableWatchCursorCoordinate
	dataTableWatchHoverCoordinate
)

// initReactives creates and binds the reactive attributes of the DataTable
// (Python's class-level Reactive descriptors).
func (d *DataTable) initReactives() {
	d.showHeaderReactive = txreactive.NewReactiveDescriptor(true)
	_ = d.showHeaderReactive.Watch(func(oldValue, value bool) {
		dataTableDispatchWatchBool(d, dataTableWatchShowHeader, oldValue, value)
	})
	_ = d.showHeaderReactive.Bind(d, "show_header")

	d.showRowLabelsReactive = txreactive.NewReactiveDescriptor(true)
	_ = d.showRowLabelsReactive.Watch(func(oldValue, value bool) {
		dataTableDispatchWatchBool(d, dataTableWatchShowRowLabels, oldValue, value)
	})
	_ = d.showRowLabelsReactive.Bind(d, "show_row_labels")

	d.fixedRowsReactive = txreactive.NewReactiveDescriptor(0)
	_ = d.fixedRowsReactive.Watch(func(oldValue, value int) {
		dataTableDispatchWatchInt(d, dataTableWatchFixedRows, oldValue, value)
	})
	_ = d.fixedRowsReactive.Bind(d, "fixed_rows")

	d.fixedColumnsReactive = txreactive.NewReactiveDescriptor(0)
	_ = d.fixedColumnsReactive.Watch(func(oldValue, value int) {
		dataTableDispatchWatchInt(d, dataTableWatchFixedColumns, oldValue, value)
	})
	_ = d.fixedColumnsReactive.Bind(d, "fixed_columns")

	d.zebraStripesReactive = txreactive.NewReactiveDescriptor(false)
	_ = d.zebraStripesReactive.Watch(func(oldValue, value bool) {
		dataTableDispatchWatchBool(d, dataTableWatchZebraStripes, oldValue, value)
	})
	_ = d.zebraStripesReactive.Bind(d, "zebra_stripes")

	d.headerHeightReactive = txreactive.NewReactiveDescriptor(1)
	_ = d.headerHeightReactive.Watch(func(oldValue, value int) {
		dataTableDispatchWatchInt(d, dataTableWatchHeaderHeight, oldValue, value)
	})
	_ = d.headerHeightReactive.Bind(d, "header_height")

	d.showCursorReactive = txreactive.NewReactiveDescriptor(true)
	_ = d.showCursorReactive.Watch(func(oldValue, value bool) {
		dataTableDispatchWatchBool(d, dataTableWatchShowCursor, oldValue, value)
	})
	_ = d.showCursorReactive.Bind(d, "show_cursor")

	d.cursorTypeReactive = txreactive.NewReactiveDescriptor[CursorType](CursorTypeCell)
	_ = d.cursorTypeReactive.Watch(func(oldValue, value CursorType) {
		dataTableDispatchWatchCursorType(d, oldValue, value)
	})
	_ = d.cursorTypeReactive.Bind(d, "cursor_type")

	d.cellPaddingReactive = txreactive.NewReactiveDescriptor(1)
	d.cellPaddingReactive.Validate(func(value int) int {
		if override, ok := domOverride[interface{ ValidateCellPadding(int) int }](d.outerSelf()); ok {
			return override.ValidateCellPadding(value)
		}
		return d.ValidateCellPadding(value)
	})
	_ = d.cellPaddingReactive.Watch(func(oldValue, value int) {
		dataTableDispatchWatchInt(d, dataTableWatchCellPadding, oldValue, value)
	})
	_ = d.cellPaddingReactive.Bind(d, "cell_padding")

	d.cursorCoordinateReactive = txreactive.NewReactiveDescriptor(txgeom.Coordinate{}, txreactive.WithReactiveRepaint(false), txreactive.WithReactiveAlwaysUpdate(true))
	d.cursorCoordinateReactive.Validate(func(value txgeom.Coordinate) txgeom.Coordinate {
		if override, ok := domOverride[interface {
			ValidateCursorCoordinate(txgeom.Coordinate) txgeom.Coordinate
		}](d.outerSelf()); ok {
			return override.ValidateCursorCoordinate(value)
		}
		return d.ValidateCursorCoordinate(value)
	})
	_ = d.cursorCoordinateReactive.Watch(func(oldValue, value txgeom.Coordinate) {
		dataTableDispatchWatchCoordinate(d, dataTableWatchCursorCoordinate, oldValue, value)
	})
	_ = d.cursorCoordinateReactive.Bind(d, "cursor_coordinate")

	d.hoverCoordinateReactive = txreactive.NewReactiveDescriptor(txgeom.Coordinate{}, txreactive.WithReactiveRepaint(false), txreactive.WithReactiveAlwaysUpdate(true))
	_ = d.hoverCoordinateReactive.Watch(func(oldValue, value txgeom.Coordinate) {
		dataTableDispatchWatchCoordinate(d, dataTableWatchHoverCoordinate, oldValue, value)
	})
	_ = d.hoverCoordinateReactive.Bind(d, "hover_coordinate")
}

// dataTableDispatchWatchBool dispatches a boolean watcher to a subclass
// override when present, trying the two-argument (old, new), one-argument (new)
// and zero-argument forms, then falling back to the base watcher.
func dataTableDispatchWatchBool(d *DataTable, hook dataTableWatchHook, oldValue, newValue bool) {
	owner := d.outerSelf()
	switch hook {
	case dataTableWatchShowHeader:
		if o, ok := domOverride[interface{ WatchShowHeader(bool, bool) }](owner); ok {
			o.WatchShowHeader(oldValue, newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchShowHeader(bool) }](owner); ok {
			o.WatchShowHeader(newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchShowHeader() }](owner); ok {
			o.WatchShowHeader()
			return
		}
		d.WatchShowHeader(newValue)
	case dataTableWatchShowRowLabels:
		if o, ok := domOverride[interface{ WatchShowRowLabels(bool, bool) }](owner); ok {
			o.WatchShowRowLabels(oldValue, newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchShowRowLabels(bool) }](owner); ok {
			o.WatchShowRowLabels(newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchShowRowLabels() }](owner); ok {
			o.WatchShowRowLabels()
			return
		}
		d.WatchShowRowLabels(newValue)
	case dataTableWatchZebraStripes:
		if o, ok := domOverride[interface{ WatchZebraStripes(bool, bool) }](owner); ok {
			o.WatchZebraStripes(oldValue, newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchZebraStripes(bool) }](owner); ok {
			o.WatchZebraStripes(newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchZebraStripes() }](owner); ok {
			o.WatchZebraStripes()
			return
		}
		d.WatchZebraStripes()
	case dataTableWatchShowCursor:
		if o, ok := domOverride[interface{ WatchShowCursor(bool, bool) }](owner); ok {
			o.WatchShowCursor(oldValue, newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchShowCursor(bool) }](owner); ok {
			o.WatchShowCursor(newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchShowCursor() }](owner); ok {
			o.WatchShowCursor()
			return
		}
		d.WatchShowCursor(newValue)
	default:
		// Integer and coordinate hooks are dispatched by their own helpers.
	}
}

// dataTableDispatchWatchInt dispatches an integer watcher to a subclass
// override when present, trying two, one and zero arguments, then falling back
// to the base watcher.
func dataTableDispatchWatchInt(d *DataTable, hook dataTableWatchHook, oldValue, newValue int) {
	owner := d.outerSelf()
	switch hook {
	case dataTableWatchFixedRows:
		if o, ok := domOverride[interface{ WatchFixedRows(int, int) }](owner); ok {
			o.WatchFixedRows(oldValue, newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchFixedRows(int) }](owner); ok {
			o.WatchFixedRows(newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchFixedRows() }](owner); ok {
			o.WatchFixedRows()
			return
		}
		d.WatchFixedRows()
	case dataTableWatchFixedColumns:
		if o, ok := domOverride[interface{ WatchFixedColumns(int, int) }](owner); ok {
			o.WatchFixedColumns(oldValue, newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchFixedColumns(int) }](owner); ok {
			o.WatchFixedColumns(newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchFixedColumns() }](owner); ok {
			o.WatchFixedColumns()
			return
		}
		d.WatchFixedColumns()
	case dataTableWatchHeaderHeight:
		if o, ok := domOverride[interface{ WatchHeaderHeight(int, int) }](owner); ok {
			o.WatchHeaderHeight(oldValue, newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchHeaderHeight(int) }](owner); ok {
			o.WatchHeaderHeight(newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchHeaderHeight() }](owner); ok {
			o.WatchHeaderHeight()
			return
		}
		d.WatchHeaderHeight()
	case dataTableWatchCellPadding:
		if o, ok := domOverride[interface{ WatchCellPadding(int, int) }](owner); ok {
			o.WatchCellPadding(oldValue, newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchCellPadding(int) }](owner); ok {
			o.WatchCellPadding(newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchCellPadding() }](owner); ok {
			o.WatchCellPadding()
			return
		}
		d.WatchCellPadding(oldValue, newValue)
	default:
		// Boolean, cursor type and coordinate hooks are dispatched by their
		// own helpers.
	}
}

// dataTableDispatchWatchCursorType dispatches the cursor type watcher.
func dataTableDispatchWatchCursorType(d *DataTable, oldValue, newValue CursorType) {
	owner := d.outerSelf()
	if o, ok := domOverride[interface{ WatchCursorType(CursorType, CursorType) }](owner); ok {
		o.WatchCursorType(oldValue, newValue)
		return
	}
	if o, ok := domOverride[interface{ WatchCursorType(CursorType) }](owner); ok {
		o.WatchCursorType(newValue)
		return
	}
	if o, ok := domOverride[interface{ WatchCursorType() }](owner); ok {
		o.WatchCursorType()
		return
	}
	d.WatchCursorType(oldValue, newValue)
}

// dataTableDispatchWatchCoordinate dispatches a coordinate watcher.
func dataTableDispatchWatchCoordinate(d *DataTable, hook dataTableWatchHook, oldValue, newValue txgeom.Coordinate) {
	owner := d.outerSelf()
	if hook == dataTableWatchCursorCoordinate {
		if o, ok := domOverride[interface {
			WatchCursorCoordinate(txgeom.Coordinate, txgeom.Coordinate)
		}](owner); ok {
			o.WatchCursorCoordinate(oldValue, newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchCursorCoordinate(txgeom.Coordinate) }](owner); ok {
			o.WatchCursorCoordinate(newValue)
			return
		}
		if o, ok := domOverride[interface{ WatchCursorCoordinate() }](owner); ok {
			o.WatchCursorCoordinate()
			return
		}
		d.WatchCursorCoordinate(oldValue, newValue)
		return
	}
	if o, ok := domOverride[interface {
		WatchHoverCoordinate(txgeom.Coordinate, txgeom.Coordinate)
	}](owner); ok {
		o.WatchHoverCoordinate(oldValue, newValue)
		return
	}
	if o, ok := domOverride[interface{ WatchHoverCoordinate(txgeom.Coordinate) }](owner); ok {
		o.WatchHoverCoordinate(newValue)
		return
	}
	if o, ok := domOverride[interface{ WatchHoverCoordinate() }](owner); ok {
		o.WatchHoverCoordinate()
		return
	}
	d.WatchHoverCoordinate(oldValue, newValue)
}

// ---------------------------------------------------------------------------
// Reactive accessors
// ---------------------------------------------------------------------------

// ShowHeader returns whether the table header is visible.
func (d *DataTable) ShowHeader() bool { return d.showHeaderReactive.Get() }

// SetShowHeader sets whether the table header is visible.
func (d *DataTable) SetShowHeader(value bool) error { return d.showHeaderReactive.Set(value) }

// ShowHeaderReactive returns the bound show_header reactive.
func (d *DataTable) ShowHeaderReactive() *txreactive.Reactive[bool] { return d.showHeaderReactive }

// ShowRowLabels returns whether row labels are shown.
func (d *DataTable) ShowRowLabels() bool { return d.showRowLabelsReactive.Get() }

// SetShowRowLabels sets whether row labels are shown.
func (d *DataTable) SetShowRowLabels(value bool) error {
	return d.showRowLabelsReactive.Set(value)
}

// ShowRowLabelsReactive returns the bound show_row_labels reactive.
func (d *DataTable) ShowRowLabelsReactive() *txreactive.Reactive[bool] {
	return d.showRowLabelsReactive
}

// FixedRows returns the number of fixed rows.
func (d *DataTable) FixedRows() int { return d.fixedRowsReactive.Get() }

// SetFixedRows sets the number of fixed rows.
func (d *DataTable) SetFixedRows(value int) error { return d.fixedRowsReactive.Set(value) }

// FixedRowsReactive returns the bound fixed_rows reactive.
func (d *DataTable) FixedRowsReactive() *txreactive.Reactive[int] { return d.fixedRowsReactive }

// FixedColumns returns the number of fixed columns.
func (d *DataTable) FixedColumns() int { return d.fixedColumnsReactive.Get() }

// SetFixedColumns sets the number of fixed columns.
func (d *DataTable) SetFixedColumns(value int) error {
	return d.fixedColumnsReactive.Set(value)
}

// FixedColumnsReactive returns the bound fixed_columns reactive.
func (d *DataTable) FixedColumnsReactive() *txreactive.Reactive[int] { return d.fixedColumnsReactive }

// ZebraStripes returns whether zebra stripes are enabled.
func (d *DataTable) ZebraStripes() bool { return d.zebraStripesReactive.Get() }

// SetZebraStripes sets whether zebra stripes are enabled.
func (d *DataTable) SetZebraStripes(value bool) error { return d.zebraStripesReactive.Set(value) }

// ZebraStripesReactive returns the bound zebra_stripes reactive.
func (d *DataTable) ZebraStripesReactive() *txreactive.Reactive[bool] { return d.zebraStripesReactive }

// HeaderHeight returns the height of the header row in lines.
func (d *DataTable) HeaderHeight() int { return d.headerHeightReactive.Get() }

// SetHeaderHeight sets the height of the header row in lines.
func (d *DataTable) SetHeaderHeight(value int) error { return d.headerHeightReactive.Set(value) }

// HeaderHeightReactive returns the bound header_height reactive.
func (d *DataTable) HeaderHeightReactive() *txreactive.Reactive[int] { return d.headerHeightReactive }

// ShowCursor returns whether the cursor is shown.
func (d *DataTable) ShowCursor() bool { return d.showCursorReactive.Get() }

// SetShowCursor sets whether the cursor is shown.
func (d *DataTable) SetShowCursor(value bool) error { return d.showCursorReactive.Set(value) }

// ShowCursorReactive returns the bound show_cursor reactive.
func (d *DataTable) ShowCursorReactive() *txreactive.Reactive[bool] { return d.showCursorReactive }

// CursorType returns the type of cursor of the DataTable.
func (d *DataTable) CursorType() CursorType { return d.cursorTypeReactive.Get() }

// SetCursorType sets the type of cursor of the DataTable.
func (d *DataTable) SetCursorType(value CursorType) error { return d.cursorTypeReactive.Set(value) }

// CursorTypeReactive returns the bound cursor_type reactive.
func (d *DataTable) CursorTypeReactive() *txreactive.Reactive[CursorType] {
	return d.cursorTypeReactive
}

// CellPadding returns the horizontal padding between cells, applied on each
// side of each cell.
func (d *DataTable) CellPadding() int { return d.cellPaddingReactive.Get() }

// SetCellPadding sets the horizontal padding between cells.
func (d *DataTable) SetCellPadding(value int) error { return d.cellPaddingReactive.Set(value) }

// CellPaddingReactive returns the bound cell_padding reactive.
func (d *DataTable) CellPaddingReactive() *txreactive.Reactive[int] { return d.cellPaddingReactive }

// CursorCoordinate returns the current cursor coordinate.
func (d *DataTable) CursorCoordinate() txgeom.Coordinate { return d.cursorCoordinateReactive.Get() }

// SetCursorCoordinate sets the current cursor coordinate (validated/clamped).
func (d *DataTable) SetCursorCoordinate(value txgeom.Coordinate) error {
	return d.cursorCoordinateReactive.Set(value)
}

// CursorCoordinateReactive returns the bound cursor_coordinate reactive.
func (d *DataTable) CursorCoordinateReactive() *txreactive.Reactive[txgeom.Coordinate] {
	return d.cursorCoordinateReactive
}

// HoverCoordinate returns the coordinate of the DataTable that is being
// hovered.
func (d *DataTable) HoverCoordinate() txgeom.Coordinate { return d.hoverCoordinateReactive.Get() }

// SetHoverCoordinate sets the coordinate of the DataTable that is being
// hovered.
func (d *DataTable) SetHoverCoordinate(value txgeom.Coordinate) error {
	return d.hoverCoordinateReactive.Set(value)
}

// HoverCoordinateReactive returns the bound hover_coordinate reactive.
func (d *DataTable) HoverCoordinateReactive() *txreactive.Reactive[txgeom.Coordinate] {
	return d.hoverCoordinateReactive
}

// ---------------------------------------------------------------------------
// Properties
// ---------------------------------------------------------------------------

// HoverRow returns the index of the row that the mouse cursor is currently
// hovering above.
func (d *DataTable) HoverRow() int { return d.HoverCoordinate().Row }

// HoverColumn returns the index of the column that the mouse cursor is
// currently hovering above.
func (d *DataTable) HoverColumn() int { return d.HoverCoordinate().Column }

// CursorRow returns the index of the row that the DataTable cursor is
// currently on.
func (d *DataTable) CursorRow() int { return d.CursorCoordinate().Row }

// CursorColumn returns the index of the column that the DataTable cursor is
// currently on.
func (d *DataTable) CursorColumn() int { return d.CursorCoordinate().Column }

// RowCount returns the number of rows currently present in the DataTable.
func (d *DataTable) RowCount() int { return len(d.rows) }

// ColumnCount returns the number of columns currently present in the
// DataTable.
func (d *DataTable) ColumnCount() int { return len(d.columns) }

// GetRowCount is an alias for RowCount.
func (d *DataTable) GetRowCount() int { return d.RowCount() }

// GetColumnCount is an alias for ColumnCount.
func (d *DataTable) GetColumnCount() int { return d.ColumnCount() }

// Columns returns the column metadata indexed by column key (Python's
// `columns` attribute). The returned map is live and should not be modified.
func (d *DataTable) Columns() map[ColumnKey]*Column { return d.columns }

// Rows returns the row metadata indexed by row key (Python's `rows`
// attribute). The returned map is live and should not be modified.
func (d *DataTable) Rows() map[RowKey]*Row { return d.rows }

// Data returns the cell data indexed by row key then column key (Python's
// `_data` attribute). The returned maps are live and should not be modified.
func (d *DataTable) Data() map[RowKey]map[ColumnKey]any { return d.data }

// yOffsets contains a 2-tuple for each line (not row!) of the DataTable
// (Python's _y_offsets). Given a y-coordinate, we can index into this list to
// find which row that y-coordinate lands on, and the y-offset within that
// row. The length of the returned list is therefore the total height of all
// rows within the DataTable.
func (d *DataTable) yOffsets() []dataTableRowOffset {
	if offsets, ok := d.offsetCache.Get(d.updateCount); ok {
		return offsets
	}
	offsets := make([]dataTableRowOffset, 0)
	for _, row := range d.OrderedRows() {
		for y := 0; y < row.Height; y++ {
			offsets = append(offsets, dataTableRowOffset{Key: row.Key, Y: y})
		}
	}
	d.offsetCache.Set(d.updateCount, offsets)
	return offsets
}

// totalRowHeight returns the total height of all rows within the DataTable.
func (d *DataTable) totalRowHeight() int { return len(d.yOffsets()) }

// ---------------------------------------------------------------------------
// Cell data API
// ---------------------------------------------------------------------------

// dataTableCellConfig collects the keyword arguments of update_cell and
// update_cell_at.
type dataTableCellConfig struct {
	updateWidth bool
}

// DataTableCellOption configures UpdateCell / UpdateCellAt.
type DataTableCellOption func(*dataTableCellConfig)

// WithDataTableCellUpdateWidth sets whether to resize the column width to
// accommodate the new cell content (Python's update_width=).
func WithDataTableCellUpdateWidth(updateWidth bool) DataTableCellOption {
	return func(config *dataTableCellConfig) { config.updateWidth = updateWidth }
}

func applyDataTableCellOptions(options []DataTableCellOption) dataTableCellConfig {
	config := dataTableCellConfig{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	return config
}

// UpdateCell updates the cell identified by the specified row key and column
// key (Python's update_cell). It returns a *CellDoesNotExist error when the
// supplied row_key and column_key cannot be found in the table.
func (d *DataTable) UpdateCell(rowKey any, columnKey any, value any, options ...DataTableCellOption) error {
	row := dataTableRowKey(rowKey)
	column := dataTableColumnKey(columnKey)

	if !d.rowLocations.Contains(row) || !d.columnLocations.Contains(column) {
		return NewCellDoesNotExist(fmt.Sprintf(
			"No cell exists for row_key=%s, column_key=%s.", row.String(), column.String(),
		))
	}

	d.data[row][column] = value
	d.updateCount++

	config := applyDataTableCellOptions(options)
	if config.updateWidth {
		d.updatedCells[NewCellKey(row, column)] = struct{}{}
		d.requireUpdateDimensions = true
	}

	d.Refresh()
	return nil
}

// UpdateCellAt updates the content inside the cell currently occupying the
// given coordinate (Python's update_cell_at).
func (d *DataTable) UpdateCellAt(coordinate txgeom.Coordinate, value any, options ...DataTableCellOption) error {
	if !d.IsValidCoordinate(coordinate) {
		return NewCellDoesNotExist(fmt.Sprintf("Coordinate %s is invalid.", dataTableCoordinateRepr(coordinate)))
	}
	cellKey, err := d.CoordinateToCellKey(coordinate)
	if err != nil {
		return err
	}
	return d.UpdateCell(cellKey.RowKey, cellKey.ColumnKey, value, options...)
}

// GetCell returns the value of the cell identified by the row key and column
// key (Python's get_cell).
func (d *DataTable) GetCell(rowKey any, columnKey any) (any, error) {
	row := dataTableRowKey(rowKey)
	column := dataTableColumnKey(columnKey)
	if rowData, ok := d.data[row]; ok {
		if value, ok := rowData[column]; ok {
			return value, nil
		}
	}
	return nil, NewCellDoesNotExist(fmt.Sprintf(
		"No cell exists for row_key=%s, column_key=%s.", row.String(), column.String(),
	))
}

// GetCellAt returns the value from the cell occupying the given coordinate
// (Python's get_cell_at).
func (d *DataTable) GetCellAt(coordinate txgeom.Coordinate) (any, error) {
	cellKey, err := d.CoordinateToCellKey(coordinate)
	if err != nil {
		return nil, err
	}
	return d.GetCell(cellKey.RowKey, cellKey.ColumnKey)
}

// GetCellCoordinate returns the current coordinate of the cell identified by
// the row and column keys (Python's get_cell_coordinate).
func (d *DataTable) GetCellCoordinate(rowKey any, columnKey any) (txgeom.Coordinate, error) {
	row := dataTableRowKey(rowKey)
	column := dataTableColumnKey(columnKey)
	rowIndex, rowOK := d.rowLocations.Get(row)
	columnIndex, columnOK := d.columnLocations.Get(column)
	if !rowOK || !columnOK {
		return txgeom.Coordinate{}, NewCellDoesNotExist(fmt.Sprintf(
			"No cell exists for row_key=%s, column_key=%s.", row.String(), column.String(),
		))
	}
	return txgeom.Coordinate{Row: rowIndex, Column: columnIndex}, nil
}

// GetRow returns the values contained within the row with the given row key
// (Python's get_row).
func (d *DataTable) GetRow(rowKey any) ([]any, error) {
	row := dataTableRowKey(rowKey)
	if !d.rowLocations.Contains(row) {
		return nil, NewRowDoesNotExist(fmt.Sprintf("Row key %s is not valid.", row.String()))
	}
	cellMapping := d.data[row]
	columns := d.OrderedColumns()
	orderedRow := make([]any, len(columns))
	for index, column := range columns {
		orderedRow[index] = cellMapping[column.Key]
	}
	return orderedRow, nil
}

// GetRowAt returns the values from the cells in a row at a given index, based
// on the row's current position in the table (Python's get_row_at).
func (d *DataTable) GetRowAt(rowIndex int) ([]any, error) {
	if !d.IsValidRowIndex(rowIndex) {
		return nil, NewRowDoesNotExist(fmt.Sprintf("Row index %d is not valid.", rowIndex))
	}
	rowKey, ok := d.rowLocations.GetKey(rowIndex)
	if !ok {
		return nil, NewRowDoesNotExist(fmt.Sprintf("Row index %d is not valid.", rowIndex))
	}
	return d.GetRow(rowKey)
}

// GetRowIndex returns the current index for the row identified by rowKey
// (Python's get_row_index).
func (d *DataTable) GetRowIndex(rowKey any) (int, error) {
	row := dataTableRowKey(rowKey)
	index, ok := d.rowLocations.Get(row)
	if !ok {
		return 0, NewRowDoesNotExist(fmt.Sprintf("No row exists for row_key=%s", row.String()))
	}
	return index, nil
}

// GetColumn returns the values from the column identified by the given column
// key, in row order (Python's get_column generator).
func (d *DataTable) GetColumn(columnKey any) ([]any, error) {
	column := dataTableColumnKey(columnKey)
	if !d.columnLocations.Contains(column) {
		return nil, NewColumnDoesNotExist(fmt.Sprintf("Column key %s is not valid.", column.String()))
	}
	rows := d.OrderedRows()
	result := make([]any, 0, len(rows))
	for _, rowMetadata := range rows {
		result = append(result, d.data[rowMetadata.Key][column])
	}
	return result, nil
}

// GetColumnAt returns the values from the column at a given index, in row
// order (Python's get_column_at generator).
func (d *DataTable) GetColumnAt(columnIndex int) ([]any, error) {
	if !d.IsValidColumnIndex(columnIndex) {
		return nil, NewColumnDoesNotExist(fmt.Sprintf("Column index %d is not valid.", columnIndex))
	}
	columnKey, ok := d.columnLocations.GetKey(columnIndex)
	if !ok {
		return nil, NewColumnDoesNotExist("Column key None is not valid.")
	}
	return d.GetColumn(columnKey)
}

// GetColumnIndex returns the current index for the column identified by
// columnKey (Python's get_column_index).
func (d *DataTable) GetColumnIndex(columnKey any) (int, error) {
	column := dataTableColumnKey(columnKey)
	index, ok := d.columnLocations.Get(column)
	if !ok {
		return 0, NewColumnDoesNotExist(fmt.Sprintf("No column exists for column_key=%s", column.String()))
	}
	return index, nil
}

// ---------------------------------------------------------------------------
// Caches, style updates and watchers
// ---------------------------------------------------------------------------

// invalidateScreenLayout clears the screen's arrangement cache so that a
// change to the virtual size triggers a fresh box model calculation (auto
// height) on the next refresh. Screen keeps its own arrangement cache that
// Widget.ClearArrangementCache does not clear.
func (d *DataTable) invalidateScreenLayout() {
	if screen, ok := d.Screen().(*Screen); ok && screen != nil && screen.arrangeCache != nil {
		screen.arrangeCache.Clear()
	}
}

// clearCaches clears the rendering caches (Python's _clear_caches).
func (d *DataTable) clearCaches() {
	d.rowRenderCache.Clear()
	d.cellRenderCache.Clear()
	d.rowRenderableCache.Clear()
	d.lineCache.Clear()
	if d.stylesCache != nil {
		d.stylesCache.Clear()
	}
	d.offsetCache.Clear()
	d.orderedRowCache.Clear()
	d.stylesToRenderCellMu.Lock()
	clear(d.stylesToRenderCellCache)
	d.stylesToRenderCellMu.Unlock()
}

// GetRowHeight returns the height of the row with the given row key, in
// terminal cells (Python's get_row_height). It returns the header height for
// the special header row key, and 0 for unknown keys.
func (d *DataTable) GetRowHeight(rowKey RowKey) int {
	if rowKey == d.headerRowKey {
		return d.HeaderHeight()
	}
	row, ok := d.rows[rowKey]
	if !ok || row == nil {
		return 0
	}
	return row.Height
}

// NotifyStyleUpdate is called after styles are updated (Python's
// notify_style_update).
func (d *DataTable) NotifyStyleUpdate() {
	d.Widget.NotifyStyleUpdate()
	d.rowRenderCache.Clear()
	d.cellRenderCache.Clear()
	d.rowRenderableCache.Clear()
	d.lineCache.Clear()
	if d.stylesCache != nil {
		d.stylesCache.Clear()
	}
	d.stylesToRenderCellMu.Lock()
	clear(d.stylesToRenderCellCache)
	d.stylesToRenderCellMu.Unlock()
	d.Refresh()
}

// OnResize handles resize events, invalidating caches (Python's _on_resize).
func (d *DataTable) OnResize(_ *Resize) {
	d.updateCount++
}

// WatchShowCursor is called when show_cursor changes (Python's
// watch_show_cursor).
func (d *DataTable) WatchShowCursor(showCursor bool) {
	d.clearCaches()
	if showCursor && d.CursorType() != CursorTypeNone {
		// When we re-enable the cursor, apply highlighting and post the
		// appropriate [Row|Column|Cell]Highlighted event.
		d.scrollCursorIntoView(false)
		switch d.CursorType() {
		case CursorTypeCell:
			d.highlightCoordinate(d.CursorCoordinate())
		case CursorTypeRow:
			d.highlightRow(d.CursorRow())
		case CursorTypeColumn:
			d.highlightColumn(d.CursorColumn())
		}
	}
}

// WatchShowHeader is called when show_header changes (Python's
// watch_show_header).
func (d *DataTable) WatchShowHeader(show bool) {
	virtualSize := d.VirtualSize()
	heightChange := d.HeaderHeight()
	if !show {
		heightChange = -heightChange
	}
	_ = d.SetVirtualSize(txgeom.Size{Width: virtualSize.Width, Height: virtualSize.Height + heightChange})
	d.invalidateScreenLayout()
	d.scrollCursorIntoView(false)
	d.clearCaches()
}

// WatchShowRowLabels is called when show_row_labels changes (Python's
// watch_show_row_labels).
func (d *DataTable) WatchShowRowLabels(show bool) {
	virtualSize := d.VirtualSize()
	columnWidth := d.labelColumn.GetRenderWidth(d)
	widthChange := columnWidth
	if !show {
		widthChange = -widthChange
	}
	_ = d.SetVirtualSize(txgeom.Size{Width: virtualSize.Width + widthChange, Height: virtualSize.Height})
	d.invalidateScreenLayout()
	d.scrollCursorIntoView(false)
	d.clearCaches()
}

// WatchFixedRows is called when fixed_rows changes (Python's
// watch_fixed_rows).
func (d *DataTable) WatchFixedRows() { d.clearCaches() }

// WatchFixedColumns is called when fixed_columns changes (Python's
// watch_fixed_columns).
func (d *DataTable) WatchFixedColumns() { d.clearCaches() }

// WatchZebraStripes is called when zebra_stripes changes (Python's
// watch_zebra_stripes).
func (d *DataTable) WatchZebraStripes() { d.clearCaches() }

// WatchHeaderHeight is called when header_height changes (Python's
// watch_header_height).
func (d *DataTable) WatchHeaderHeight() { d.clearCaches() }

// ValidateCellPadding validates cell_padding (Python's validate_cell_padding).
func (d *DataTable) ValidateCellPadding(cellPadding int) int {
	if cellPadding < 0 {
		return 0
	}
	return cellPadding
}

// WatchCellPadding is called when cell_padding changes (Python's
// watch_cell_padding).
func (d *DataTable) WatchCellPadding(oldPadding, newPadding int) {
	// A single side of a single cell will have its width changed by
	// (new - old), so the total width change is double that per column, times
	// the number of columns for the whole data table.
	widthChange := 2 * (newPadding - oldPadding) * len(d.columns)
	virtualSize := d.VirtualSize()
	_ = d.SetVirtualSize(txgeom.Size{Width: virtualSize.Width + widthChange, Height: virtualSize.Height})
	d.invalidateScreenLayout()
	d.scrollCursorIntoView(false)
	d.clearCaches()
}

// WatchHoverCoordinate is called when hover_coordinate changes (Python's
// watch_hover_coordinate).
func (d *DataTable) WatchHoverCoordinate(oldValue, value txgeom.Coordinate) {
	d.RefreshCoordinate(oldValue)
	d.RefreshCoordinate(value)
}

// WatchCursorCoordinate is called when cursor_coordinate changes (Python's
// watch_cursor_coordinate).
func (d *DataTable) WatchCursorCoordinate(oldCoordinate, newCoordinate txgeom.Coordinate) {
	if oldCoordinate != newCoordinate {
		// Refresh the old and the new cell, and post the appropriate message to
		// tell users of the newly highlighted row/cell/column.
		switch d.CursorType() {
		case CursorTypeCell:
			d.RefreshCoordinate(oldCoordinate)
			d.highlightCoordinate(newCoordinate)
		case CursorTypeRow:
			d.RefreshRow(oldCoordinate.Row)
			d.highlightRow(newCoordinate.Row)
		case CursorTypeColumn:
			d.RefreshColumn(oldCoordinate.Column)
			d.highlightColumn(newCoordinate.Column)
		}

		if d.requireUpdateDimensions {
			d.CallAfterRefresh(func() { d.scrollCursorIntoView(false) })
		} else {
			d.scrollCursorIntoView(false)
		}
	}
}

// ValidateCursorCoordinate validates cursor_coordinate (Python's
// validate_cursor_coordinate).
func (d *DataTable) ValidateCursorCoordinate(value txgeom.Coordinate) txgeom.Coordinate {
	return d.clampCursorCoordinate(value)
}

// clampCursorCoordinate clamps a coordinate such that it falls within the
// boundaries of the table.
func (d *DataTable) clampCursorCoordinate(coordinate txgeom.Coordinate) txgeom.Coordinate {
	// Python's clamp(value, minimum, maximum) is
	// max(minimum, min(value, maximum)). Use that exact formulation so that
	// empty dimensions (maximum = -1, i.e. no rows or columns) clamp to 0.
	clamp := func(value, minimum, maximum int) int {
		if value > maximum {
			value = maximum
		}
		if value < minimum {
			value = minimum
		}
		return value
	}
	row := clamp(coordinate.Row, 0, d.RowCount()-1)
	column := clamp(coordinate.Column, 0, len(d.columns)-1)
	return txgeom.Coordinate{Row: row, Column: column}
}

// WatchCursorType is called when cursor_type changes (Python's
// watch_cursor_type).
func (d *DataTable) WatchCursorType(oldValue, _ CursorType) {
	d.setHoverCursor(false)
	if d.ShowCursor() {
		d.highlightCursor()
	}

	// Refresh cells that were previously impacted by the cursor but may no
	// longer be.
	switch oldValue {
	case CursorTypeCell:
		d.RefreshCoordinate(d.CursorCoordinate())
	case CursorTypeRow:
		d.RefreshRow(d.CursorCoordinate().Row)
	case CursorTypeColumn:
		columnIndex := d.CursorCoordinate().Column
		d.RefreshColumn(columnIndex)
	}

	d.scrollCursorIntoView(false)
}

// MovableCursor is a helper describing whether the cursor reacts to the given
// cursor category (Python checks show_cursor and cursor_type in (...)).
func (d *DataTable) cursorIn(types ...CursorType) bool {
	cursorType := d.CursorType()
	for _, candidate := range types {
		if cursorType == candidate {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Cursor movement and highlighting
// ---------------------------------------------------------------------------

// dataTableMoveCursorConfig collects the keyword arguments of move_cursor.
type dataTableMoveCursorConfig struct {
	row     *int
	column  *int
	animate bool
	scroll  bool
}

// DataTableMoveCursorOption configures MoveCursor.
type DataTableMoveCursorOption func(*dataTableMoveCursorConfig)

// WithDataTableCursorRow sets the new row to move the cursor to.
func WithDataTableCursorRow(row int) DataTableMoveCursorOption {
	return func(config *dataTableMoveCursorConfig) { value := row; config.row = &value }
}

// WithDataTableCursorColumn sets the new column to move the cursor to.
func WithDataTableCursorColumn(column int) DataTableMoveCursorOption {
	return func(config *dataTableMoveCursorConfig) { value := column; config.column = &value }
}

// WithDataTableCursorAnimate sets whether to animate the change of
// coordinates.
func WithDataTableCursorAnimate(animate bool) DataTableMoveCursorOption {
	return func(config *dataTableMoveCursorConfig) { config.animate = animate }
}

// WithDataTableCursorScroll sets whether to scroll the cursor into view after
// moving.
func WithDataTableCursorScroll(scroll bool) DataTableMoveCursorOption {
	return func(config *dataTableMoveCursorConfig) { config.scroll = scroll }
}

// MoveCursor moves the cursor to the given position (Python's move_cursor).
func (d *DataTable) MoveCursor(options ...DataTableMoveCursorOption) {
	config := dataTableMoveCursorConfig{scroll: true}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}

	cursorCoordinate := d.CursorCoordinate()
	cursorRow, cursorColumn := cursorCoordinate.Row, cursorCoordinate.Column
	if config.row != nil {
		cursorRow = *config.row
	}
	if config.column != nil {
		cursorColumn = *config.column
	}
	destination := txgeom.Coordinate{Row: cursorRow, Column: cursorColumn}

	// Scroll the cursor after refresh to ensure the virtual height
	// (calculated in on_idle) has settled. If we tried to scroll before the
	// virtual size has been set, then it might fail if we added a bunch of
	// rows then tried to immediately move the cursor. We do this before
	// setting cursor_coordinate because its watcher will also schedule a call
	// to _scroll_cursor_into_view without optionally animating.
	if config.scroll {
		if d.requireUpdateDimensions {
			animate := config.animate
			d.CallAfterRefresh(func() { d.scrollCursorIntoView(animate) })
		} else {
			d.scrollCursorIntoView(config.animate)
		}
	}

	_ = d.SetCursorCoordinate(destination)
}

// highlightCoordinate applies highlighting to the cell at the coordinate, and
// posts the CellHighlighted message (Python's _highlight_coordinate).
func (d *DataTable) highlightCoordinate(coordinate txgeom.Coordinate) {
	d.RefreshCoordinate(coordinate)
	cellValue, err := d.GetCellAt(coordinate)
	if err != nil {
		// The cell may not exist e.g. when the table is cleared. In that case,
		// there's nothing for us to do here.
		return
	}
	cellKey, err := d.CoordinateToCellKey(coordinate)
	if err != nil {
		return
	}
	d.PostMessage(NewDataTableCellHighlighted(d, cellValue, coordinate, cellKey))
}

// CoordinateToCellKey returns the key for the cell currently occupying this
// coordinate (Python's coordinate_to_cell_key).
func (d *DataTable) CoordinateToCellKey(coordinate txgeom.Coordinate) (CellKey, error) {
	if !d.IsValidCoordinate(coordinate) {
		return CellKey{}, NewCellDoesNotExist(fmt.Sprintf("No cell exists at %s.", dataTableCoordinateRepr(coordinate)))
	}
	rowKey, rowOK := d.rowLocations.GetKey(coordinate.Row)
	columnKey, columnOK := d.columnLocations.GetKey(coordinate.Column)
	if !rowOK || !columnOK {
		return CellKey{}, NewCellDoesNotExist(fmt.Sprintf("No cell exists at %s.", dataTableCoordinateRepr(coordinate)))
	}
	return CellKey{RowKey: rowKey, ColumnKey: columnKey}, nil
}

// highlightRow applies highlighting to the row at the given index, and posts
// RowHighlighted (Python's _highlight_row).
func (d *DataTable) highlightRow(rowIndex int) {
	d.RefreshRow(rowIndex)
	isValidRow := rowIndex >= 0 && rowIndex < len(d.data)
	if isValidRow {
		if rowKey, ok := d.rowLocations.GetKey(rowIndex); ok {
			d.PostMessage(NewDataTableRowHighlighted(d, rowIndex, rowKey))
		}
	}
}

// highlightColumn applies highlighting to the column at the given index, and
// posts ColumnHighlighted (Python's _highlight_column).
func (d *DataTable) highlightColumn(columnIndex int) {
	d.RefreshColumn(columnIndex)
	if columnIndex >= 0 && columnIndex < len(d.columns) {
		if columnKey, ok := d.columnLocations.GetKey(columnIndex); ok {
			d.PostMessage(NewDataTableColumnHighlighted(d, columnIndex, columnKey))
		}
	}
}

// highlightCursor applies the appropriate highlighting and posts the
// appropriate [Row|Column|Cell]Highlighted message for the given cursor
// coordinate and cursor type (Python's _highlight_cursor).
func (d *DataTable) highlightCursor() {
	coordinate := d.CursorCoordinate()
	rowIndex, columnIndex := coordinate.Row, coordinate.Column
	switch d.CursorType() {
	case CursorTypeCell:
		d.highlightCoordinate(coordinate)
	case CursorTypeRow:
		d.highlightRow(rowIndex)
	case CursorTypeColumn:
		d.highlightColumn(columnIndex)
	}
}

// rowLabelColumnWidth returns the render width of the column containing row
// labels (Python's _row_label_column_width).
func (d *DataTable) rowLabelColumnWidth() int {
	if d.shouldRenderRowLabels() {
		return d.labelColumn.GetRenderWidth(d)
	}
	return 0
}

// shouldRenderRowLabels reports whether row labels should be rendered or not
// (Python's _should_render_row_labels).
func (d *DataTable) shouldRenderRowLabels() bool {
	return d.labelledRowExists && d.ShowRowLabels()
}

// ---------------------------------------------------------------------------
// Dimension calculation
// ---------------------------------------------------------------------------

// updateColumnWidths updates the widths of the columns based on the newly
// updated cell widths (Python's _update_column_widths).
func (d *DataTable) updateColumnWidths(updatedCells map[CellKey]struct{}) {
	console := d.appConsole()
	for cellKey := range updatedCells {
		column, columnOK := d.columns[cellKey.ColumnKey]
		row, rowOK := d.rows[cellKey.RowKey]
		if !columnOK || !rowOK || column == nil || row == nil {
			continue
		}
		labelWidth := txrender.Measure(console, column.Label, 1, nil)
		contentWidth := column.ContentWidth
		cellValue := d.data[cellKey.RowKey][cellKey.ColumnKey]

		renderHeight := row.Height
		newContentWidth := txrender.Measure(console, DefaultCellFormatter(cellValue, row.Height != 1, renderHeight), 1, nil)

		if newContentWidth < contentWidth {
			cellsInColumn, err := d.GetColumn(cellKey.ColumnKey)
			var contentWidths []int
			if err == nil {
				contentWidths = make([]int, 0, len(cellsInColumn)+1)
				for _, cell := range cellsInColumn {
					contentWidths = append(contentWidths,
						txrender.Measure(console, DefaultCellFormatter(cell, row.Height != 1, renderHeight), 1, nil))
				}
			}
			contentWidths = append(contentWidths, labelWidth)
			column.ContentWidth = dataTableMaxInts(contentWidths)
		} else {
			column.ContentWidth = max(newContentWidth, labelWidth)
		}
	}

	d.requireUpdateDimensions = true
}

// dataTableMaxInts returns the maximum of values (0 for an empty slice).
func dataTableMaxInts(values []int) int {
	result := 0
	for _, value := range values {
		if value > result {
			result = value
		}
	}
	return result
}

// dataTableAutoHeightRow is a row pending auto-height calculation.
type dataTableAutoHeightRow struct {
	rowIndex int
	row      *Row
	cells    []any
}

// dataTableRenderedCell is a rendered cell together with its height and
// width, used for the auto-height padding surgery.
type dataTableRenderedCell struct {
	lines  *dataTableCellLines
	height int
	width  int
}

// updateDimensions recalculates the virtual (scrollable) size (Python's
// _update_dimensions). This recomputes column widths and then checks if any of
// the new rows need to have their height computed.
func (d *DataTable) updateDimensions(newRows map[RowKey]struct{}) {
	console := d.appConsole()
	autoHeightRows := d.measureNewRows(console, newRows)

	// If there are rows that need to have their height computed, render them
	// correctly so that we can cache this rendering for later.
	if len(autoHeightRows) > 0 {
		d.renderAutoHeightRows(autoHeightRows)
	}

	dataCellsWidth := 0
	for _, column := range d.columns {
		dataCellsWidth += column.GetRenderWidth(d)
	}
	totalWidth := dataCellsWidth + d.rowLabelColumnWidth()
	headerHeight := 0
	if d.ShowHeader() {
		headerHeight = d.HeaderHeight()
	}
	_ = d.SetVirtualSize(txgeom.Size{
		Width:  totalWidth,
		Height: d.totalRowHeight() + headerHeight,
	})
	d.invalidateScreenLayout()
}

// measureNewRows measures the row labels and cells of newly added rows,
// updating column content widths and returning the rows that need auto-height
// calculation.
func (d *DataTable) measureNewRows(console richcore.Console, newRows map[RowKey]struct{}) []dataTableAutoHeightRow {
	autoHeightRows := make([]dataTableAutoHeightRow, 0, len(newRows))

	for rowKey := range newRows {
		rowIndex, ok := d.rowLocations.Get(rowKey)
		// The row could have been removed before on_idle was called, so we
		// need to be quite defensive here and don't assume that the row
		// exists.
		if !ok {
			continue
		}
		row, ok := d.rows[rowKey]
		if !ok || row == nil {
			continue
		}

		if row.Label != nil {
			d.labelledRowExists = true
		}

		rowRenderables := d.getRowRenderables(rowIndex)
		rowLabel, cellsInRow := rowRenderables.Label, rowRenderables.Cells
		labelContentWidth := 0
		if dataTableTruthy(rowLabel) {
			labelContentWidth = txrender.Measure(console, rowLabel, 1, nil)
		}
		if labelContentWidth > d.labelColumn.ContentWidth {
			d.labelColumn.ContentWidth = labelContentWidth
		}

		orderedColumns := d.OrderedColumns()
		for index := 0; index < len(orderedColumns) && index < len(cellsInRow); index++ {
			contentWidth := txrender.Measure(console, cellsInRow[index], 1, nil)
			if contentWidth > orderedColumns[index].ContentWidth {
				orderedColumns[index].ContentWidth = contentWidth
			}
		}

		if row.AutoHeight {
			autoHeightRows = append(autoHeightRows, dataTableAutoHeightRow{
				rowIndex: rowIndex,
				row:      row,
				cells:    cellsInRow,
			})
		}
	}
	return autoHeightRows
}

// renderAutoHeightRows computes the heights of auto-height rows, caches their
// rendered cells and pads cells that were rendered with the wrong height.
func (d *DataTable) renderAutoHeightRows(autoHeightRows []dataTableAutoHeightRow) {
	d.offsetCache.Clear()
	cursorType := d.CursorType()
	cursorLocation := d.CursorCoordinate()
	hoverLocation := d.HoverCoordinate()
	baseStyle := d.RichStyle()
	fixedStyle := d.GetComponentRichStyle("datatable--fixed")
	fixedMeta := richstyle.StyleFromMeta(map[string]any{"fixed": true})
	fixedStyle = fixedStyle.Add(&fixedMeta)
	orderedColumns := d.OrderedColumns()
	fixedColumns := d.FixedColumns()

	for _, autoRow := range autoHeightRows {
		height := 0
		rowStyle := d.getRowStyle(autoRow.rowIndex, baseStyle)

		// As we go through the cells, save their rendering, height, and
		// column width. After we compute the height of the row, go over
		// the cells that were rendered with the wrong height and append
		// the missing padding.
		renderedCells := make([]dataTableRenderedCell, 0, len(orderedColumns))
		for columnIndex, column := range orderedColumns {
			style := rowStyle
			if columnIndex < fixedColumns {
				style = fixedStyle
			}
			cellLocation := txgeom.Coordinate{Row: autoRow.rowIndex, Column: columnIndex}
			columnWidth := column.GetRenderWidth(d)
			renderedCell := d.renderCell(
				autoRow.rowIndex,
				columnIndex,
				style,
				columnWidth,
				d.shouldHighlight(cursorLocation, cellLocation, cursorType),
				d.shouldHighlight(hoverLocation, cellLocation, cursorType),
			)
			cellHeight := len(renderedCell.Lines)
			renderedCells = append(renderedCells, dataTableRenderedCell{
				lines:  renderedCell,
				height: cellHeight,
				width:  columnWidth,
			})
			if cellHeight > height {
				height = cellHeight
			}
		}

		autoRow.row.Height = height
		dataTablePadRenderedCells(renderedCells, height)
	}

	d.lineCache.Clear()
	if d.stylesCache != nil {
		d.stylesCache.Clear()
	}
}

// dataTablePadRenderedCells appends blank lines to rendered cells so they all
// reach the given height.
func dataTablePadRenderedCells(renderedCells []dataTableRenderedCell, height int) {
	for _, cell := range renderedCells {
		if cell.height >= height {
			continue
		}
		var firstLineSpaceStyle *richstyle.Style
		if len(cell.lines.Lines) > 0 && len(cell.lines.Lines[0]) > 0 {
			firstLineSpaceStyle = cell.lines.Lines[0][0].Style
		}
		for extra := 0; extra < height-cell.height; extra++ {
			cell.lines.Lines = append(cell.lines.Lines, []richcore.Segment{{
				Text:  strings.Repeat(" ", cell.width),
				Style: firstLineSpaceStyle,
			}})
		}
	}
}

// ---------------------------------------------------------------------------
// Regions
// ---------------------------------------------------------------------------

// getCellRegion returns the region of the cell at the given coordinate
// (Python's _get_cell_region).
func (d *DataTable) getCellRegion(coordinate txgeom.Coordinate) txgeom.Region {
	if !d.IsValidCoordinate(coordinate) {
		return txgeom.Region{}
	}
	rowIndex, columnIndex := coordinate.Row, coordinate.Column
	rowKey, ok := d.rowLocations.GetKey(rowIndex)
	if !ok {
		return txgeom.Region{}
	}
	row := d.rows[rowKey]
	if row == nil {
		return txgeom.Region{}
	}

	// The x-coordinate of a cell is the sum of widths of the data cells to the
	// left plus the render width of the longest row label.
	orderedColumns := d.OrderedColumns()
	x := d.rowLabelColumnWidth()
	for index := 0; index < columnIndex && index < len(orderedColumns); index++ {
		x += orderedColumns[index].GetRenderWidth(d)
	}
	columnKey, ok := d.columnLocations.GetKey(columnIndex)
	if !ok {
		return txgeom.Region{}
	}
	width := d.columns[columnKey].GetRenderWidth(d)
	height := row.Height
	y := 0
	orderedRows := d.OrderedRows()
	for index := 0; index < rowIndex && index < len(orderedRows); index++ {
		y += orderedRows[index].Height
	}
	if d.ShowHeader() {
		y += d.HeaderHeight()
	}
	return txgeom.Region{X: x, Y: y, Width: width, Height: height}
}

// getRowRegion returns the region of the row at the given index (Python's
// _get_row_region).
func (d *DataTable) getRowRegion(rowIndex int) txgeom.Region {
	if !d.IsValidRowIndex(rowIndex) {
		return txgeom.Region{}
	}
	rowKey, ok := d.rowLocations.GetKey(rowIndex)
	if !ok {
		return txgeom.Region{}
	}
	row := d.rows[rowKey]
	if row == nil {
		return txgeom.Region{}
	}
	rowWidth := d.rowLabelColumnWidth()
	for _, column := range d.columns {
		rowWidth += column.GetRenderWidth(d)
	}
	y := 0
	orderedRows := d.OrderedRows()
	for index := 0; index < rowIndex && index < len(orderedRows); index++ {
		y += orderedRows[index].Height
	}
	if d.ShowHeader() {
		y += d.HeaderHeight()
	}
	width := d.Size().Width
	if rowWidth > width {
		width = rowWidth
	}
	return txgeom.Region{X: 0, Y: y, Width: width, Height: row.Height}
}

// getColumnRegion returns the region of the column at the given index
// (Python's _get_column_region).
func (d *DataTable) getColumnRegion(columnIndex int) txgeom.Region {
	if !d.IsValidColumnIndex(columnIndex) {
		return txgeom.Region{}
	}
	orderedColumns := d.OrderedColumns()
	x := d.rowLabelColumnWidth()
	for index := 0; index < columnIndex && index < len(orderedColumns); index++ {
		x += orderedColumns[index].GetRenderWidth(d)
	}
	columnKey, ok := d.columnLocations.GetKey(columnIndex)
	if !ok {
		return txgeom.Region{}
	}
	width := d.columns[columnKey].GetRenderWidth(d)
	headerHeight := 0
	if d.ShowHeader() {
		headerHeight = d.HeaderHeight()
	}
	height := d.totalRowHeight() + headerHeight
	return txgeom.Region{X: x, Y: 0, Width: width, Height: height}
}

// ---------------------------------------------------------------------------
// Table mutation
// ---------------------------------------------------------------------------

// Clear clears the table (Python's clear). When columns is true the columns
// are also cleared.
func (d *DataTable) Clear(columns ...bool) *DataTable {
	clearColumns := len(columns) > 0 && columns[0]
	d.clearCaches()
	d.offsetCache.Clear()
	d.orderedRowCache.Clear()
	clear(d.data)
	d.dataOrder = nil
	clear(d.rows)
	d.rowLocations = txpycompat.NewTwoWayDict[RowKey, int](nil)
	if clearColumns {
		clear(d.columns)
		d.columnLocations = txpycompat.NewTwoWayDict[ColumnKey, int](nil)
	}
	d.requireUpdateDimensions = true
	_ = d.SetCursorCoordinate(txgeom.Coordinate{})
	_ = d.SetHoverCoordinate(txgeom.Coordinate{})
	d.labelColumn = &Column{Key: d.labelColumnKey, Label: richcore.NewText(""), AutoWidth: true}
	d.labelledRowExists = false
	d.Refresh()
	_ = d.SetScrollX(0)
	_ = d.SetScrollY(0)
	_ = d.SetScrollTargetX(0)
	_ = d.SetScrollTargetY(0)
	return d
}

// dataTableColumnConfig collects the keyword arguments of add_column.
type dataTableColumnConfig struct {
	width        *int
	key          *string
	defaultValue any
}

// DataTableColumnOption configures AddColumn.
type DataTableColumnOption func(*dataTableColumnConfig)

// WithDataTableColumnWidth sets the width of the column in cells (Python's
// width=). Without it the column width fits the content.
func WithDataTableColumnWidth(width int) DataTableColumnOption {
	return func(config *dataTableColumnConfig) { value := width; config.width = &value }
}

// WithDataTableColumnKey sets a key which uniquely identifies the column
// (Python's key=). Without it a key is generated.
func WithDataTableColumnKey(key string) DataTableColumnOption {
	return func(config *dataTableColumnConfig) { value := key; config.key = &value }
}

// WithDataTableColumnDefault sets the value to insert into pre-existing rows
// (Python's default=).
func WithDataTableColumnDefault(value any) DataTableColumnOption {
	return func(config *dataTableColumnConfig) { config.defaultValue = value }
}

// AddColumn adds a column to the table (Python's add_column).
//
// label is a string (parsed as console markup) or a *richcore.Text. It returns the
// key uniquely identifying the column, or a *DuplicateKey error when the key
// already exists.
func (d *DataTable) AddColumn(label any, options ...DataTableColumnOption) (ColumnKey, error) {
	config := dataTableColumnConfig{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}

	var columnKey ColumnKey
	if config.key != nil {
		columnKey = NewColumnKey(*config.key)
	} else {
		columnKey = NewColumnKey()
	}
	if d.columnLocations.Contains(columnKey) {
		keyRepr := dataTableNoneLiteral
		if config.key != nil {
			keyRepr = txpycompat.StrRepr(*config.key)
		}
		return ColumnKey{}, NewDuplicateKey(fmt.Sprintf("The column key %s already exists.", keyRepr))
	}

	var labelText *richcore.Text
	switch value := label.(type) {
	case string:
		parsed, err := richcore.TextFromMarkup(value)
		if err != nil {
			return ColumnKey{}, err
		}
		labelText = parsed
	case *richcore.Text:
		labelText = value
	case richcore.Text:
		copied := value
		labelText = &copied
	default:
		return ColumnKey{}, fmt.Errorf("textual: column label must be a string or *richcore.Text, not %T", label)
	}

	columnIndex := len(d.columns)
	contentWidth := txrender.Measure(d.appConsole(), labelText, 1, nil)
	var column *Column
	if config.width == nil {
		column = &Column{
			Key:          columnKey,
			Label:        labelText,
			Width:        contentWidth,
			ContentWidth: contentWidth,
			AutoWidth:    true,
		}
	} else {
		column = &Column{
			Key:          columnKey,
			Label:        labelText,
			Width:        *config.width,
			ContentWidth: contentWidth,
		}
	}

	d.columns[columnKey] = column
	d.columnLocations.Set(columnKey, columnIndex)

	// Update pre-existing rows to account for the new column.
	for rowKey := range d.rows {
		d.data[rowKey][columnKey] = config.defaultValue
		d.updatedCells[NewCellKey(rowKey, columnKey)] = struct{}{}
	}

	d.requireUpdateDimensions = true
	d.updateCount++
	d.CheckIdle()

	return columnKey, nil
}

// dataTableRowConfig collects the keyword arguments of add_row.
type dataTableRowConfig struct {
	height     int
	autoHeight bool
	key        *string
	label      any
}

// DataTableRowOption configures AddRow.
type DataTableRowOption func(*dataTableRowConfig)

// WithDataTableRowHeight sets the height of a row in lines (Python's height=).
func WithDataTableRowHeight(height int) DataTableRowOption {
	return func(config *dataTableRowConfig) {
		config.height = height
		config.autoHeight = false
	}
}

// WithDataTableRowHeightPtr sets the height of a row from a pointer; nil means
// auto-detect the optimal height (Python's height=None).
func WithDataTableRowHeightPtr(height *int) DataTableRowOption {
	return func(config *dataTableRowConfig) {
		if height == nil {
			config.height = 0
			config.autoHeight = true
			return
		}
		config.height = *height
		config.autoHeight = false
	}
}

// WithDataTableRowAutoHeight requests auto-detection of the optimal row height
// (Python's height=None).
func WithDataTableRowAutoHeight() DataTableRowOption {
	return func(config *dataTableRowConfig) {
		config.height = 0
		config.autoHeight = true
	}
}

// WithDataTableRowKey sets a key which uniquely identifies the row (Python's
// key=). Without it a key is generated.
func WithDataTableRowKey(key string) DataTableRowOption {
	return func(config *dataTableRowConfig) { value := key; config.key = &value }
}

// WithDataTableRowLabel sets the label for the row, displayed to the left if
// supplied (Python's label=). label may be a string (parsed as markup) or a
// *richcore.Text.
func WithDataTableRowLabel(label any) DataTableRowOption {
	return func(config *dataTableRowConfig) { config.label = label }
}

// AddRow adds a row at the bottom of the DataTable (Python's add_row).
//
// It returns the unique identifier for this row, or a *DuplicateKey error when
// the key already exists, or a plain error when more cells than columns are
// supplied.
func (d *DataTable) AddRow(cells []any, options ...DataTableRowOption) (RowKey, error) {
	config := dataTableRowConfig{height: 1}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}

	var rowKey RowKey
	if config.key != nil {
		rowKey = NewRowKey(*config.key)
	} else {
		rowKey = NewRowKey()
	}
	if d.rowLocations.Contains(rowKey) {
		return RowKey{}, NewDuplicateKey(fmt.Sprintf("The row key %s already exists.", rowKey.String()))
	}

	orderedColumns := d.OrderedColumns()
	if len(cells) > len(orderedColumns) {
		return RowKey{}, fmt.Errorf("More values provided than there are columns.") //nolint:revive,staticcheck // Python-compatible error message from DataTable.add_row.
	}

	var labelText *richcore.Text
	switch value := config.label.(type) {
	case nil:
	case string:
		parsed, err := richcore.TextFromMarkup(value, richcore.WithTextEnd(""))
		if err != nil {
			return RowKey{}, err
		}
		labelText = parsed
	case *richcore.Text:
		labelText = value
	case richcore.Text:
		copied := value
		labelText = &copied
	default:
		return RowKey{}, fmt.Errorf("textual: row label must be a string or *richcore.Text, not %T", config.label)
	}

	rowIndex := d.RowCount()
	// Map the key of this row to its current index.
	d.rowLocations.Set(rowKey, rowIndex)
	d.dataOrder = append(d.dataOrder, rowKey)
	rowData := make(map[ColumnKey]any, len(orderedColumns))
	for index, column := range orderedColumns {
		if index < len(cells) {
			rowData[column.Key] = cells[index]
		} else {
			rowData[column.Key] = nil
		}
	}
	d.data[rowKey] = rowData

	// Rows with auto-height get a height of 0 because 1) we need an integer
	// height to do some intermediate computations and 2) because 0 doesn't
	// impact the data table while we don't figure out how tall this row is.
	height := config.height
	if config.autoHeight {
		height = 0
	}
	d.rows[rowKey] = &Row{
		Key:        rowKey,
		Height:     height,
		Label:      labelText,
		AutoHeight: config.autoHeight,
	}
	d.newRows[rowKey] = struct{}{}
	d.requireUpdateDimensions = true
	_ = d.SetCursorCoordinate(d.CursorCoordinate())

	// If a position has opened for the cursor to appear, where it previously
	// could not (e.g. when there's no data in the table), then a highlighted
	// event is posted, since there's now a highlighted cell when there wasn't
	// before.
	cellNowAvailable := d.RowCount() == 1 && len(d.columns) > 0
	visibleCursor := d.ShowCursor() && d.CursorType() != CursorTypeNone
	if cellNowAvailable && visibleCursor {
		d.highlightCursor()
	}

	d.updateCount++
	d.CheckIdle()
	return rowKey, nil
}

// DataTableColumnSpec describes a column for AddColumns: a label with an
// optional explicit key. It is the Go equivalent of the `(label, key)` tuple
// accepted by Python's add_columns.
type DataTableColumnSpec struct {
	// Label is the column label (string or *richcore.Text).
	Label any
	// Key is the optional column key; nil generates a key.
	Key *string
}

// AddColumns adds multiple columns to the DataTable (Python's add_columns).
//
// Each column specification may be:
//   - a string or *richcore.Text (label only, auto-generated key)
//   - a [2]string or [2]any of (label, key) for manual key control
//   - a DataTableColumnSpec
func (d *DataTable) AddColumns(columns ...any) ([]ColumnKey, error) {
	columnKeys := make([]ColumnKey, 0, len(columns))
	for _, column := range columns {
		var label any
		var options []DataTableColumnOption
		switch value := column.(type) {
		case [2]string:
			label = value[0]
			options = append(options, WithDataTableColumnKey(value[1]))
		case [2]any:
			label = value[0]
			switch key := value[1].(type) {
			case nil:
			case string:
				options = append(options, WithDataTableColumnKey(key))
			case *string:
				if key != nil {
					options = append(options, WithDataTableColumnKey(*key))
				}
			default:
				options = append(options, WithDataTableColumnKey(fmt.Sprint(key)))
			}
		case DataTableColumnSpec:
			label = value.Label
			if value.Key != nil {
				options = append(options, WithDataTableColumnKey(*value.Key))
			}
		default:
			label = column
		}
		columnKey, err := d.AddColumn(label, options...)
		if err != nil {
			return columnKeys, err
		}
		columnKeys = append(columnKeys, columnKey)
	}
	return columnKeys, nil
}

// AddRows adds a number of rows at the bottom of the DataTable (Python's
// add_rows).
func (d *DataTable) AddRows(rows [][]any) ([]RowKey, error) {
	rowKeys := make([]RowKey, 0, len(rows))
	for _, row := range rows {
		rowKey, err := d.AddRow(row)
		if err != nil {
			return rowKeys, err
		}
		rowKeys = append(rowKeys, rowKey)
	}
	return rowKeys, nil
}

// RemoveRow removes a row (identified by a key) from the DataTable (Python's
// remove_row).
func (d *DataTable) RemoveRow(rowKey any) error {
	key := dataTableRowKey(rowKey)
	if !d.rowLocations.Contains(key) {
		return NewRowDoesNotExist(fmt.Sprintf("Row key %s is not valid.", key.String()))
	}

	d.requireUpdateDimensions = true
	d.CheckIdle()

	indexToDelete, _ := d.rowLocations.Get(key)
	newRowLocations := txpycompat.NewTwoWayDict[RowKey, int](nil)
	for _, locationKey := range d.rowLocations.Keys() {
		rowIndex, _ := d.rowLocations.Get(locationKey)
		if rowIndex > indexToDelete {
			newRowLocations.Set(locationKey, rowIndex-1)
		} else if rowIndex < indexToDelete {
			newRowLocations.Set(locationKey, rowIndex)
		}
	}
	d.rowLocations = newRowLocations

	// Prevent the removed cells from triggering dimension updates.
	for columnKey := range d.data[key] {
		delete(d.updatedCells, NewCellKey(key, columnKey))
	}

	delete(d.rows, key)
	delete(d.data, key)
	for index, orderedKey := range d.dataOrder {
		if orderedKey == key {
			d.dataOrder = append(d.dataOrder[:index], d.dataOrder[index+1:]...)
			break
		}
	}

	_ = d.SetCursorCoordinate(d.CursorCoordinate())
	_ = d.SetHoverCoordinate(d.HoverCoordinate())

	d.updateCount++
	d.Refresh(WithDOMRefreshLayout(true))
	return nil
}

// RemoveColumn removes a column (identified by a key) from the DataTable
// (Python's remove_column).
func (d *DataTable) RemoveColumn(columnKey any) error {
	key := dataTableColumnKey(columnKey)
	if !d.columnLocations.Contains(key) {
		return NewColumnDoesNotExist(fmt.Sprintf("Column key %s is not valid.", key.String()))
	}

	d.requireUpdateDimensions = true
	d.CheckIdle()

	indexToDelete, _ := d.columnLocations.Get(key)
	newColumnLocations := txpycompat.NewTwoWayDict[ColumnKey, int](nil)
	for _, locationKey := range d.columnLocations.Keys() {
		columnIndex, _ := d.columnLocations.Get(locationKey)
		if columnIndex > indexToDelete {
			newColumnLocations.Set(locationKey, columnIndex-1)
		} else if columnIndex < indexToDelete {
			newColumnLocations.Set(locationKey, columnIndex)
		}
	}
	d.columnLocations = newColumnLocations

	delete(d.columns, key)

	for rowKey := range d.data {
		delete(d.updatedCells, NewCellKey(rowKey, key))
		delete(d.data[rowKey], key)
	}

	_ = d.SetCursorCoordinate(d.CursorCoordinate())
	_ = d.SetHoverCoordinate(d.HoverCoordinate())

	d.updateCount++
	d.Refresh(WithDOMRefreshLayout(true))
	return nil
}

// OnIdle runs when the message pump is empty (Python's _on_idle).
//
// Expensive calculations like re-computing dimensions of the whole DataTable
// and re-computing column widths after some cells have been updated happen
// here, ensuring that high frequency updates only do the expensive
// computation once.
func (d *DataTable) OnIdle(_ *Idle) {
	if len(d.updatedCells) > 0 {
		// Cell contents have already been updated at this point. Now we only
		// need to worry about measuring column widths.
		updated := make(map[CellKey]struct{}, len(d.updatedCells))
		for cellKey := range d.updatedCells {
			updated[cellKey] = struct{}{}
		}
		clear(d.updatedCells)
		d.updateColumnWidths(updated)
	}

	if d.requireUpdateDimensions {
		// Add the new rows *before* updating the column widths, since cells in
		// a new row may influence the final width of a column. Only then can
		// we compute optimal height of rows with "auto" height.
		d.requireUpdateDimensions = false
		newRows := make(map[RowKey]struct{}, len(d.newRows))
		for rowKey := range d.newRows {
			newRows[rowKey] = struct{}{}
		}
		clear(d.newRows)
		d.updateDimensions(newRows)
	}
}

// ---------------------------------------------------------------------------
// Refresh and validity
// ---------------------------------------------------------------------------

// RefreshCoordinate refreshes the cell at a coordinate (Python's
// refresh_coordinate).
func (d *DataTable) RefreshCoordinate(coordinate txgeom.Coordinate) *DataTable {
	if !d.IsValidCoordinate(coordinate) {
		return d
	}
	d.refreshRegion(d.getCellRegion(coordinate))
	return d
}

// RefreshRow refreshes the row at the given index (Python's refresh_row).
func (d *DataTable) RefreshRow(rowIndex int) *DataTable {
	if !d.IsValidRowIndex(rowIndex) {
		return d
	}
	d.refreshRegion(d.getRowRegion(rowIndex))
	return d
}

// RefreshColumn refreshes the column at the given index (Python's
// refresh_column).
func (d *DataTable) RefreshColumn(columnIndex int) *DataTable {
	if !d.IsValidColumnIndex(columnIndex) {
		return d
	}
	d.refreshRegion(d.getColumnRegion(columnIndex))
	return d
}

// refreshRegion refreshes a region of the DataTable, if it's visible within
// the window (Python's _refresh_region). This method translates the region to
// account for scrolling.
func (d *DataTable) refreshRegion(region txgeom.Region) {
	if !d.WindowRegion().Overlaps(region) {
		return
	}
	region = region.Translate(d.ScrollOffset().Negate())
	d.RefreshRegions([]txgeom.Region{region})
}

// IsValidRowIndex returns whether rowIndex is within table bounds (Python's
// is_valid_row_index).
func (d *DataTable) IsValidRowIndex(rowIndex int) bool {
	return rowIndex >= 0 && rowIndex < len(d.rows)
}

// IsValidColumnIndex returns whether columnIndex is within table bounds
// (Python's is_valid_column_index).
func (d *DataTable) IsValidColumnIndex(columnIndex int) bool {
	return columnIndex >= 0 && columnIndex < len(d.columns)
}

// IsValidCoordinate returns whether the given coordinate is within the bounds
// of the table (Python's is_valid_coordinate).
func (d *DataTable) IsValidCoordinate(coordinate txgeom.Coordinate) bool {
	return d.IsValidRowIndex(coordinate.Row) && d.IsValidColumnIndex(coordinate.Column)
}

// OrderedColumns returns the list of Columns in the DataTable, ordered as they
// appear on screen (Python's ordered_columns property).
func (d *DataTable) OrderedColumns() []*Column {
	count := len(d.columns)
	ordered := make([]*Column, 0, count)
	for index := 0; index < count; index++ {
		columnKey, ok := d.columnLocations.GetKey(index)
		if !ok {
			continue
		}
		column, ok := d.columns[columnKey]
		if !ok || column == nil {
			continue
		}
		ordered = append(ordered, column)
	}
	return ordered
}

// OrderedRows returns the list of Rows in the DataTable, ordered as they
// appear on screen (Python's ordered_rows property).
func (d *DataTable) OrderedRows() []*Row {
	numRows := d.RowCount()
	updateCount := d.updateCount
	cacheKey := dataTableOrderedRowCacheKey{numRows: numRows, updateCount: updateCount}
	if ordered, ok := d.orderedRowCache.Get(cacheKey); ok {
		return ordered
	}
	ordered := make([]*Row, 0, numRows)
	for rowIndex := 0; rowIndex < numRows; rowIndex++ {
		rowKey, ok := d.rowLocations.GetKey(rowIndex)
		if !ok {
			continue
		}
		row, ok := d.rows[rowKey]
		if !ok || row == nil {
			continue
		}
		ordered = append(ordered, row)
	}
	d.orderedRowCache.Set(cacheKey, ordered)
	return ordered
}

// ---------------------------------------------------------------------------
// Row renderables
// ---------------------------------------------------------------------------

// getRowRenderables gets renderables for the row currently at the given row
// index (Python's _get_row_renderables). The renderables returned here have
// already been passed through DefaultCellFormatter.
func (d *DataTable) getRowRenderables(rowIndex int) RowRenderables {
	cacheKey := dataTableRowRenderableCacheKey{updateCount: d.updateCount, rowIndex: rowIndex}
	if rowRenderables, ok := d.rowRenderableCache.Get(cacheKey); ok {
		return rowRenderables
	}
	rowRenderables := d.computeRowRenderables(rowIndex)
	d.rowRenderableCache.Set(cacheKey, rowRenderables)
	return rowRenderables
}

// computeRowRenderables does the actual computation for getRowRenderables
// (Python's _compute_row_renderables).
func (d *DataTable) computeRowRenderables(rowIndex int) RowRenderables {
	orderedColumns := d.OrderedColumns()
	if rowIndex == -1 {
		headerRow := make([]any, len(orderedColumns))
		for index, column := range orderedColumns {
			headerRow[index] = column.Label
		}
		// This is the cell where header and row labels intersect.
		return RowRenderables{Label: nil, Cells: headerRow}
	}

	orderedRow, err := d.GetRowAt(rowIndex)
	if err != nil {
		return RowRenderables{Label: nil, Cells: []any{}}
	}
	rowKey, ok := d.rowLocations.GetKey(rowIndex)
	if !ok {
		return RowRenderables{Label: nil, Cells: []any{}}
	}
	rowMetadata, ok := d.rows[rowKey]
	if !ok || rowMetadata == nil {
		return RowRenderables{Label: nil, Cells: []any{}}
	}

	formattedRowCells := make([]any, len(d.columns))
	for columnIndex := 0; columnIndex < len(d.columns); columnIndex++ {
		var datum any
		if columnIndex < len(orderedRow) {
			datum = orderedRow[columnIndex]
		}
		if datum == nil {
			formattedRowCells[columnIndex] = dataTableEmptyText
			continue
		}
		formatted := DefaultCellFormatter(datum, rowMetadata.Height != 1, rowMetadata.Height)
		if !dataTableTruthy(formatted) {
			formatted = dataTableEmptyText
		}
		formattedRowCells[columnIndex] = formatted
	}

	var label any
	if d.shouldRenderRowLabels() {
		if rowMetadata.Label != nil && rowMetadata.Label.Bool() {
			label = DefaultCellFormatter(rowMetadata.Label, rowMetadata.Height != 1, rowMetadata.Height)
		}
	}
	return RowRenderables{Label: label, Cells: formattedRowCells}
}

// ---------------------------------------------------------------------------
// Console access helpers
// ---------------------------------------------------------------------------

// appConsole returns the app console, falling back to a fresh console when the
// table is not attached to an app.
func (d *DataTable) appConsole() richcore.Console {
	if console := d.Console(); console != nil {
		return console
	}
	return richconsole.NewConsole()
}

// consoleOptions returns the app's console options (Python's
// app.console_options), falling back to the console's default options.
func (d *DataTable) consoleOptions() richgeometry.ConsoleOptions {
	if app := d.App(); app != nil {
		if provider, ok := app.(interface {
			ConsoleOptions() richgeometry.ConsoleOptions
		}); ok {
			return provider.ConsoleOptions()
		}
		if provider, ok := app.(interface {
			ConsoleOptions() *richgeometry.ConsoleOptions
		}); ok {
			if options := provider.ConsoleOptions(); options != nil {
				return *options
			}
		}
	}
	return d.appConsole().Options()
}

// dataTableMetaInt reads an integer from a style meta map.
func dataTableMetaInt(meta map[string]any, key string) (int, bool) {
	value, ok := meta[key]
	if !ok || value == nil {
		return 0, false
	}
	switch typed := value.(type) {
	case int:
		return typed, true
	case int8:
		return int(typed), true
	case int16:
		return int(typed), true
	case int32:
		return int(typed), true
	case int64:
		return int(typed), true
	case uint:
		return int(typed), true
	case uint8:
		return int(typed), true
	case uint16:
		return int(typed), true
	case uint32:
		return int(typed), true
	case uint64:
		if typed > math.MaxInt {
			return math.MaxInt, true
		}
		return int(typed), true //nolint:gosec // value is clamped to math.MaxInt before conversion.
	case float32:
		return int(typed), true
	case float64:
		return int(typed), true
	}
	return 0, false
}

// ---------------------------------------------------------------------------
// Cell rendering
// ---------------------------------------------------------------------------

// renderCell renders the given cell (Python's _render_cell).
//
//   - rowIndex: Index of the row (-1 for the header).
//   - columnIndex: Index of the column (-1 for row labels).
//   - baseStyle: Style to apply.
//   - width: Width of the cell.
//   - cursor: Is this cell affected by cursor highlighting?
//   - hover: Is this cell affected by hover cursor highlighting?
func (d *DataTable) renderCell(rowIndex, columnIndex int, baseStyle richstyle.Style, width int, cursor, hover bool) *dataTableCellLines {
	isHeaderCell := rowIndex == -1
	isRowLabelCell := columnIndex == -1

	isFixedStyleCell := !isHeaderCell && !isRowLabelCell &&
		(rowIndex < d.FixedRows() || columnIndex < d.FixedColumns())

	var rowKey RowKey
	if isHeaderCell {
		rowKey = d.headerRowKey
	} else {
		rowKey, _ = d.rowLocations.GetKey(rowIndex)
	}

	columnKey, _ := d.columnLocations.GetKey(columnIndex)
	cellCacheKey := dataTableCellCacheKey{
		rowKey:          rowKey,
		columnKey:       columnKey,
		rowIndex:        rowIndex,
		columnIndex:     columnIndex,
		baseStyle:       baseStyle.Hash(),
		cursor:          cursor,
		hover:           hover,
		showHoverCursor: d.showHoverCursor,
		updateCount:     d.updateCount,
		pseudo:          d.pseudoClassState,
	}

	if cached, ok := d.cellRenderCache.Get(cellCacheKey); ok {
		return cached
	}

	rowMeta := richstyle.StyleFromMeta(map[string]any{"row": rowIndex, "column": columnIndex})
	baseStyle = baseStyle.Add(&rowMeta)
	rowRenderables := d.getRowRenderables(rowIndex)
	rowLabel, rowCells := rowRenderables.Label, rowRenderables.Cells

	var cell any
	switch {
	case isRowLabelCell:
		if rowLabel != nil {
			cell = rowLabel
		} else {
			cell = ""
		}
	case columnIndex >= 0 && columnIndex < len(rowCells):
		cell = rowCells[columnIndex]
	default:
		cell = ""
	}

	componentStyle, postStyle := d.getStylesToRenderCell(
		isHeaderCell,
		isRowLabelCell,
		isFixedStyleCell,
		hover,
		cursor,
		d.ShowCursor(),
		d.showHoverCursor,
		d.CursorForegroundPriority == CursorPriorityCSS,
		d.CursorBackgroundPriority == CursorPriorityCSS,
	)

	baseOptions := d.consoleOptions()
	var rowHeight int
	var options richgeometry.ConsoleOptions
	if isHeaderCell {
		rowHeight = d.HeaderHeight()
		options = baseOptions.UpdateDimensions(width, rowHeight)
	} else {
		// If an auto-height row hasn't had its height calculated, we don't fix
		// the value for `height` so that we can measure the height of the
		// cell.
		row := d.rows[rowKey]
		if row != nil && row.AutoHeight && row.Height == 0 {
			rowHeight = 0
			options = baseOptions.UpdateWidth(width)
		} else {
			if row != nil {
				rowHeight = row.Height
			}
			options = baseOptions.UpdateDimensions(width, rowHeight)
		}
	}

	// If the row height is explicitly set to 1, then we don't wrap.
	if rowHeight == 1 {
		options = options.Update(richgeometry.WithOptionsNoWrap(dataTableBoolPtr(true)))
	}

	console := d.appConsole()
	preStyle := baseStyle.Add(&componentStyle)
	styled := NewStyled(
		richpadding.NewPadding(cell, [2]int{0, d.CellPadding()}),
		preStyle,
		postStyle,
	)
	lines := console.RenderLines(styled, &options)

	result := &dataTableCellLines{Lines: lines}
	d.cellRenderCache.Set(cellCacheKey, result)
	return result
}

// getStylesToRenderCell computes styles used to render a given cell (Python's
// _get_styles_to_render_cell, lru_cached).
func (d *DataTable) getStylesToRenderCell(
	isHeaderCell bool,
	isRowLabelCell bool,
	isFixedStyleCell bool,
	hover bool,
	cursor bool,
	showCursor bool,
	showHoverCursor bool,
	hasCSSForegroundPriority bool,
	hasCSSBackgroundPriority bool,
) (richstyle.Style, richstyle.Style) {
	key := dataTableStylesKey{
		isHeaderCell:             isHeaderCell,
		isRowLabelCell:           isRowLabelCell,
		isFixedStyleCell:         isFixedStyleCell,
		hover:                    hover,
		cursor:                   cursor,
		showCursor:               showCursor,
		showHoverCursor:          showHoverCursor,
		hasCSSForegroundPriority: hasCSSForegroundPriority,
		hasCSSBackgroundPriority: hasCSSBackgroundPriority,
	}
	d.stylesToRenderCellMu.RLock()
	cached, ok := d.stylesToRenderCellCache[key]
	d.stylesToRenderCellMu.RUnlock()
	if ok {
		return cached[0], cached[1]
	}

	componentStyle := richstyle.NullStyle()

	if hover && showCursor && showHoverCursor {
		hoverStyle := d.GetComponentRichStyle("datatable--hover")
		componentStyle = componentStyle.Add(&hoverStyle)
		if isHeaderCell || isRowLabelCell {
			// Apply subtle variation in style for the header/label (blue
			// background by default) rows and columns affected by the cursor,
			// to ensure we can still differentiate between the labels and the
			// data.
			headerHoverStyle := d.GetComponentRichStyle("datatable--header-hover")
			componentStyle = componentStyle.Add(&headerHoverStyle)
		}
	}

	if cursor && showCursor {
		cursorStyle := d.GetComponentRichStyle("datatable--cursor")
		componentStyle = componentStyle.Add(&cursorStyle)
		if isHeaderCell || isRowLabelCell {
			headerCursorStyle := d.GetComponentRichStyle("datatable--header-cursor")
			componentStyle = componentStyle.Add(&headerCursorStyle)
		} else if isFixedStyleCell {
			fixedCursorStyle := d.GetComponentRichStyle("datatable--fixed-cursor")
			componentStyle = componentStyle.Add(&fixedCursorStyle)
		}
	}

	postForeground := richstyle.NullStyle()
	if hasCSSForegroundPriority {
		postForeground = richstyle.StyleFromColor(componentStyle.Color)
	}
	postBackground := richstyle.NullStyle()
	if hasCSSBackgroundPriority {
		postBackground = richstyle.StyleFromColor(nil, componentStyle.Bgcolor)
	}
	postStyle := postForeground.Add(&postBackground)

	d.stylesToRenderCellMu.Lock()
	d.stylesToRenderCellCache[key] = [2]richstyle.Style{componentStyle, postStyle}
	d.stylesToRenderCellMu.Unlock()
	return componentStyle, postStyle
}

// dataTableLineAt returns line lineNo of a rendered cell, using Python list
// indexing semantics (negative indexes count from the end). Out of range
// indexes yield no segments.
func dataTableLineAt(cell *dataTableCellLines, lineNo int) []richcore.Segment {
	if cell == nil {
		return nil
	}
	index := lineNo
	if index < 0 {
		index += len(cell.Lines)
	}
	if index < 0 || index >= len(cell.Lines) {
		return nil
	}
	return cell.Lines[index]
}

// flattenSegmentLines concatenates a list of segment lines into one segment
// list (Python's list(chain.from_iterable(lines))).
func flattenSegmentLines(lines [][]richcore.Segment) []richcore.Segment {
	total := 0
	for _, line := range lines {
		total += len(line)
	}
	result := make([]richcore.Segment, 0, total)
	for _, line := range lines {
		result = append(result, line...)
	}
	return result
}

// renderLineInRow renders a single line from a row in the DataTable (Python's
// _render_line_in_row). It returns lines for fixed cells and lines for
// scrollable cells.
func (d *DataTable) renderLineInRow(rowKey RowKey, lineNo int, baseStyle richstyle.Style, cursorLocation txgeom.Coordinate, hoverLocation txgeom.Coordinate) dataTableRowPair {
	cursorType := d.CursorType()
	showCursor := d.ShowCursor()

	cacheKey := dataTableRowCacheKey{
		rowKey:          rowKey,
		lineNo:          lineNo,
		baseStyle:       baseStyle.Hash(),
		cursorLocation:  cursorLocation,
		hoverLocation:   hoverLocation,
		cursorType:      cursorType,
		showCursor:      showCursor,
		showHoverCursor: d.showHoverCursor,
		updateCount:     d.updateCount,
		pseudo:          d.pseudoClassState,
	}
	if cached, ok := d.rowRenderCache.Get(cacheKey); ok {
		return cached
	}

	headerStyle := d.GetComponentRichStyle("datatable--header")

	rowIndex := -1
	if index, ok := d.rowLocations.Get(rowKey); ok {
		rowIndex = index
	}

	// If the row has a label, add it to fixed_row here with correct style.
	fixedRow := make([][]richcore.Segment, 0)
	if d.labelledRowExists && d.ShowRowLabels() {
		// The width of the row label is updated again on idle.
		cellLocation := txgeom.Coordinate{Row: rowIndex, Column: -1}
		labelLines := d.renderCell(
			rowIndex,
			-1,
			headerStyle,
			d.rowLabelColumnWidth(),
			d.shouldHighlight(cursorLocation, cellLocation, cursorType),
			d.shouldHighlight(hoverLocation, cellLocation, cursorType),
		)
		fixedRow = append(fixedRow, dataTableLineAt(labelLines, lineNo))
	}

	orderedColumns := d.OrderedColumns()
	fixedColumns := d.FixedColumns()
	if fixedColumns > 0 {
		var fixedStyle richstyle.Style
		if rowKey == d.headerRowKey {
			fixedStyle = headerStyle // We use the header style either way.
		} else {
			fixedStyle = d.GetComponentRichStyle("datatable--fixed")
			fixedMeta := richstyle.StyleFromMeta(map[string]any{"fixed": true})
			fixedStyle = fixedStyle.Add(&fixedMeta)
		}
		limit := fixedColumns
		if limit > len(orderedColumns) {
			limit = len(orderedColumns)
		}
		for columnIndex := 0; columnIndex < limit; columnIndex++ {
			column := orderedColumns[columnIndex]
			cellLocation := txgeom.Coordinate{Row: rowIndex, Column: columnIndex}
			lines := d.renderCell(
				rowIndex,
				columnIndex,
				fixedStyle,
				column.GetRenderWidth(d),
				d.shouldHighlight(cursorLocation, cellLocation, cursorType),
				d.shouldHighlight(hoverLocation, cellLocation, cursorType),
			)
			fixedRow = append(fixedRow, dataTableLineAt(lines, lineNo))
		}
	}

	rowStyle := d.getRowStyle(rowIndex, baseStyle)

	scrollableRow := make([][]richcore.Segment, 0, len(orderedColumns)+1)
	for columnIndex, column := range orderedColumns {
		cellLocation := txgeom.Coordinate{Row: rowIndex, Column: columnIndex}
		lines := d.renderCell(
			rowIndex,
			columnIndex,
			rowStyle,
			column.GetRenderWidth(d),
			d.shouldHighlight(cursorLocation, cellLocation, cursorType),
			d.shouldHighlight(hoverLocation, cellLocation, cursorType),
		)
		scrollableRow = append(scrollableRow, dataTableLineAt(lines, lineNo))
	}

	// Extending the styling out horizontally to fill the container.
	widgetWidth := d.Size().Width
	tableWidth := d.rowLabelColumnWidth()
	scrollStart := fixedColumns
	if scrollStart < 0 {
		scrollStart = 0
	}
	if scrollStart > len(orderedColumns) {
		scrollStart = len(orderedColumns)
	}
	for index := scrollStart; index < len(orderedColumns); index++ {
		tableWidth += orderedColumns[index].GetRenderWidth(d)
	}
	remainingSpace := widgetWidth - tableWidth
	if remainingSpace < 0 {
		remainingSpace = 0
	}
	_, backgroundColor := d.BackgroundColors()
	var extendStyle richstyle.Style
	if cursorType == CursorTypeRow {
		extendStyle, _ = d.getStylesToRenderCell(
			rowIndex == -1,
			false,
			false,
			d.shouldHighlight(hoverLocation, txgeom.Coordinate{Row: rowIndex, Column: 0}, cursorType),
			rowIndex == cursorLocation.Row,
			d.ShowCursor(),
			d.showHoverCursor,
			false,
			false,
		)
		extendStyle = rowStyle.Add(&extendStyle)
	} else {
		if rowStyle.Bgcolor != nil {
			// TODO: This should really be in a component class
			fadedColor := filterColorFromRich(rowStyle.Bgcolor).Blend(backgroundColor, 0.25)
			extendStyle = richstyle.StyleFromColor(rowStyle.Color, renderablesRichColor(fadedColor))
		} else {
			extendStyle = richstyle.StyleFromColor(rowStyle.Color, rowStyle.Bgcolor)
		}
	}
	extendMeta := richstyle.StyleFromMeta(map[string]any{"row": rowIndex, "column": 0, "out_of_bounds": true})
	extendStyle = extendStyle.Add(&extendMeta)
	scrollableRow = append(scrollableRow, []richcore.Segment{{
		Text:  strings.Repeat(" ", remainingSpace),
		Style: &extendStyle,
	}})

	rowPair := dataTableRowPair{Fixed: fixedRow, Scrollable: scrollableRow}
	d.rowRenderCache.Set(cacheKey, rowPair)
	return rowPair
}

// getOffsets gets the row key and line offset for a given line (Python's
// _get_offsets). y is the Y coordinate relative to DataTable top. ok is false
// when the line is out of range (Python raises LookupError/IndexError).
func (d *DataTable) getOffsets(y int) (RowKey, int, bool) {
	headerHeight := d.HeaderHeight()
	yOffsets := d.yOffsets()
	if d.ShowHeader() {
		if y < headerHeight {
			return d.headerRowKey, y, true
		}
		y -= headerHeight
	}
	if y > len(yOffsets) {
		return RowKey{}, 0, false
	}
	if y < 0 {
		y += len(yOffsets)
	}
	if y < 0 || y >= len(yOffsets) {
		return RowKey{}, 0, false
	}
	offset := yOffsets[y]
	return offset.Key, offset.Y, true
}

// renderLineAt renders a (possibly cropped) line into a Strip (Python's
// _render_line).
func (d *DataTable) renderLineAt(y, x1, x2 int, baseStyle richstyle.Style) *txrender.Strip {
	width := d.Size().Width

	rowKey, yOffsetInRow, ok := d.getOffsets(y)
	if !ok {
		return txrender.StripBlank(width, baseStyle)
	}

	cacheKey := dataTableLineCacheKey{
		y:                y,
		x1:               x1,
		x2:               x2,
		width:            width,
		cursorCoordinate: d.CursorCoordinate(),
		hoverCoordinate:  d.HoverCoordinate(),
		baseStyle:        baseStyle.Hash(),
		cursorType:       d.CursorType(),
		showHoverCursor:  d.showHoverCursor,
		updateCount:      d.updateCount,
		pseudo:           d.pseudoClassState,
	}
	if cached, ok := d.lineCache.Get(cacheKey); ok {
		return cached
	}

	rowPair := d.renderLineInRow(
		rowKey,
		yOffsetInRow,
		baseStyle,
		d.CursorCoordinate(),
		d.HoverCoordinate(),
	)
	fixed, scrollable := rowPair.Fixed, rowPair.Scrollable

	orderedColumns := d.OrderedColumns()
	fixedColumns := d.FixedColumns()
	if fixedColumns < 0 {
		fixedColumns = 0
	}
	if fixedColumns > len(orderedColumns) {
		fixedColumns = len(orderedColumns)
	}
	fixedWidth := 0
	for index := 0; index < fixedColumns; index++ {
		fixedWidth += orderedColumns[index].GetRenderWidth(d)
	}

	fixedLine := flattenSegmentLines(fixed)
	scrollableLine := flattenSegmentLines(scrollable)

	segments := make([]richcore.Segment, 0, len(fixedLine))
	segments = append(segments, fixedLine...)
	segments = append(segments, txrender.LineCrop(scrollableLine, x1+fixedWidth, x2, width)...)
	strip := txrender.NewStrip(segments).AdjustCellLength(width, baseStyle).Simplify()

	d.lineCache.Set(cacheKey, strip)
	return strip
}

// RenderLines renders the widget into lines (Python's render_lines).
func (d *DataTable) RenderLines(crop txgeom.Region) []*txrender.Strip {
	d.pseudoClassState = d.GetPseudoClassState()
	return d.Widget.RenderLines(crop)
}

// RenderLine renders a line of content (Python's render_line).
func (d *DataTable) RenderLine(y int) *txrender.Strip {
	width := d.Size().Width
	scrollX, scrollY := d.ScrollOffset().X, d.ScrollOffset().Y

	fixedRowsHeight := 0
	for rowIndex := 0; rowIndex < d.FixedRows(); rowIndex++ {
		if rowKey, ok := d.rowLocations.GetKey(rowIndex); ok {
			fixedRowsHeight += d.GetRowHeight(rowKey)
		}
	}
	if d.ShowHeader() {
		fixedRowsHeight += d.GetRowHeight(d.headerRowKey)
	}

	if y >= fixedRowsHeight {
		y += scrollY
	}

	return d.renderLineAt(y, scrollX, scrollX+width, d.RichStyle())
}

// shouldHighlight determines if the given cell should be highlighted because
// of the cursor (Python's _should_highlight).
func (d *DataTable) shouldHighlight(cursor, targetCell txgeom.Coordinate, cursorType CursorType) bool {
	switch cursorType {
	case CursorTypeCell:
		return cursor == targetCell
	case CursorTypeRow:
		return cursor.Row == targetCell.Row
	case CursorTypeColumn:
		return cursor.Column == targetCell.Column
	}
	return false
}

// getRowStyle gets the Style that should be applied to the row at the given
// index (Python's _get_row_style).
func (d *DataTable) getRowStyle(rowIndex int, baseStyle richstyle.Style) richstyle.Style {
	if rowIndex == -1 {
		return d.GetComponentRichStyle("datatable--header")
	}
	if rowIndex < d.FixedRows() {
		return d.GetComponentRichStyle("datatable--fixed")
	}
	if d.ZebraStripes() {
		componentRowStyle := "datatable--even-row"
		if rowIndex%2 != 0 {
			componentRowStyle = "datatable--odd-row"
		}
		return d.GetComponentRichStyle(componentRowStyle)
	}
	return baseStyle
}

// ---------------------------------------------------------------------------
// Mouse handling
// ---------------------------------------------------------------------------

// OnMouseMove shows the hover cursor by extracting the row and column metadata
// from the segments present in the cells (Python's _on_mouse_move).
func (d *DataTable) OnMouseMove(event *MouseMove) {
	// If the hover cursor is visible, display it by extracting the row and
	// column metadata from the segments present in the cells.
	d.setHoverCursor(true)
	if event == nil {
		d.setHoverCursor(false)
		return
	}
	meta := event.Style.Meta
	if len(meta) == 0 {
		d.setHoverCursor(false)
		return
	}

	if d.CursorType() != CursorTypeRow {
		if outOfBounds, _ := meta["out_of_bounds"].(bool); outOfBounds {
			d.setHoverCursor(false)
			return
		}
	}

	if d.ShowCursor() && d.CursorType() != CursorTypeNone {
		row, rowOK := dataTableMetaInt(meta, "row")
		column, columnOK := dataTableMetaInt(meta, "column")
		if rowOK && columnOK {
			_ = d.SetHoverCoordinate(txgeom.Coordinate{Row: row, Column: column})
		}
	}
}

// OnLeave hides the hover cursor when the mouse leaves the widget (Python's
// _on_leave).
func (d *DataTable) OnLeave(_ *Leave) {
	d.setHoverCursor(false)
}

// OnClick handles click events (Python's _on_click).
func (d *DataTable) OnClick(event *Click) {
	d.setHoverCursor(true)
	if event == nil {
		return
	}
	meta := event.Style.Meta
	rowIndex, rowOK := dataTableMetaInt(meta, "row")
	columnIndex, columnOK := dataTableMetaInt(meta, "column")
	if !rowOK || !columnOK {
		return
	}
	if d.CursorType() != CursorTypeRow {
		if outOfBounds, _ := meta["out_of_bounds"].(bool); outOfBounds {
			return
		}
	}

	isHeaderClick := d.ShowHeader() && rowIndex == -1
	isRowLabelClick := d.ShowRowLabels() && columnIndex == -1
	switch {
	case isHeaderClick:
		// Header clicks work even if cursor is off, and don't move the cursor.
		columns := d.OrderedColumns()
		if columnIndex >= 0 && columnIndex < len(columns) {
			column := columns[columnIndex]
			d.PostMessage(NewDataTableHeaderSelected(d, column.Key, columnIndex, column.Label))
		}
	case isRowLabelClick:
		rows := d.OrderedRows()
		if rowIndex >= 0 && rowIndex < len(rows) {
			row := rows[rowIndex]
			d.PostMessage(NewDataTableRowLabelSelected(d, row.Key, rowIndex, row.Label))
		}
	case d.ShowCursor() && d.CursorType() != CursorTypeNone:
		// Only post selection events if there is a visible row/col/cell cursor.
		newCoordinate := txgeom.Coordinate{Row: rowIndex, Column: columnIndex}
		highlightClick := newCoordinate == d.CursorCoordinate()
		_ = d.SetCursorCoordinate(newCoordinate)
		if highlightClick {
			d.postSelectedMessage()
		}
		d.scrollCursorIntoView(true)
		event.Stop()
	}
}

// ---------------------------------------------------------------------------
// Scrolling and hover cursor
// ---------------------------------------------------------------------------

// getFixedOffset calculates the "fixed offset", that is the space to the top
// and left that is occupied by fixed rows and columns respectively (Python's
// _get_fixed_offset). Fixed rows and columns are rows and columns that do not
// participate in scrolling.
func (d *DataTable) getFixedOffset() txgeom.Spacing {
	top := 0
	if d.ShowHeader() {
		top = d.HeaderHeight()
	}
	orderedRows := d.OrderedRows()
	fixedRows := d.FixedRows()
	if fixedRows > len(orderedRows) {
		fixedRows = len(orderedRows)
	}
	for index := 0; index < fixedRows; index++ {
		top += orderedRows[index].Height
	}

	left := d.rowLabelColumnWidth()
	orderedColumns := d.OrderedColumns()
	fixedColumns := d.FixedColumns()
	if fixedColumns > len(orderedColumns) {
		fixedColumns = len(orderedColumns)
	}
	for index := 0; index < fixedColumns; index++ {
		left += orderedColumns[index].GetRenderWidth(d)
	}
	return txgeom.Spacing{Top: top, Left: left}
}

// scrollCursorIntoView ensures that when the cursor is at a boundary of the
// DataTable and moves out of view, the table scrolls so the cursor remains
// visible (Python's _scroll_cursor_into_view).
func (d *DataTable) scrollCursorIntoView(animate bool) {
	fixedOffset := d.getFixedOffset()
	top, left := fixedOffset.Top, fixedOffset.Left

	var region txgeom.Region
	switch d.CursorType() {
	case CursorTypeRow:
		rowRegion := d.getRowRegion(d.CursorRow())
		region = txgeom.Region{
			X:      int(d.ScrollX()) + left,
			Y:      rowRegion.Y,
			Width:  rowRegion.Width - left,
			Height: rowRegion.Height,
		}
	case CursorTypeColumn:
		columnRegion := d.getColumnRegion(d.CursorColumn())
		region = txgeom.Region{
			X:      columnRegion.X,
			Y:      int(d.ScrollY()) + top,
			Width:  columnRegion.Width,
			Height: columnRegion.Height - top,
		}
	default:
		region = d.getCellRegion(d.CursorCoordinate())
	}

	d.ScrollToRegion(
		region,
		WithScrollAnimate(animate),
		WithScrollSpacing(fixedOffset),
		WithScrollForce(true),
	)
}

// setHoverCursor sets whether the hover cursor (the faint cursor you see when
// you hover the mouse cursor over a cell) is visible or not (Python's
// _set_hover_cursor). Typically, when you interact with the keyboard, you want
// to switch the hover cursor off.
func (d *DataTable) setHoverCursor(active bool) {
	d.showHoverCursor = active
	switch d.CursorType() {
	case CursorTypeColumn:
		d.RefreshColumn(d.HoverColumn())
	case CursorTypeRow:
		d.RefreshRow(d.HoverRow())
	case CursorTypeCell:
		d.RefreshCoordinate(d.HoverCoordinate())
	}
}

// ---------------------------------------------------------------------------
// Sorting
// ---------------------------------------------------------------------------

// dataTableSortConfig collects the keyword arguments of sort.
type dataTableSortConfig struct {
	key     func(any) any
	reverse bool
}

// DataTableSortOption configures Sort.
type DataTableSortOption func(*dataTableSortConfig)

// WithDataTableSortKey sets a function that returns a key to use for sorting
// purposes (Python's key=). When both columns and a key function are
// specified, only data from those columns will be sent to the key function.
func WithDataTableSortKey(key func(any) any) DataTableSortOption {
	return func(config *dataTableSortConfig) { config.key = key }
}

// WithDataTableSortReverse sets whether the sort order will be reversed
// (Python's reverse=).
func WithDataTableSortReverse(reverse bool) DataTableSortOption {
	return func(config *dataTableSortConfig) { config.reverse = reverse }
}

// Sort sorts the rows in the DataTable by one or more column keys or a key
// function (Python's sort).
//
// columns may be nil (sort by all columns), a []ColumnKey, a []string, a
// []any of column keys or strings, or a single column key or string. If both
// columns and a key function are specified, only data from those columns is
// sent to the key function. The key function receives the single cell value
// when one column is given and a []any of values otherwise (or for all
// columns when none are given).
func (d *DataTable) Sort(columns any, options ...DataTableSortOption) *DataTable {
	config := dataTableSortConfig{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}

	columnList := make([]any, 0)
	switch typed := columns.(type) {
	case nil:
	case []any:
		columnList = typed
	case []ColumnKey:
		for _, key := range typed {
			columnList = append(columnList, key)
		}
	case []string:
		for _, key := range typed {
			columnList = append(columnList, key)
		}
	default:
		columnList = append(columnList, typed)
	}

	type sortEntry struct {
		rowKey    RowKey
		sortValue any
	}

	orderedColumns := d.OrderedColumns()
	entries := make([]sortEntry, 0, len(d.dataOrder))
	for _, rowKey := range d.dataOrder {
		rowData, ok := d.data[rowKey]
		if !ok {
			continue
		}
		var result any
		if len(columnList) > 0 {
			values := make([]any, len(columnList))
			for index, column := range columnList {
				columnKey := dataTableColumnKey(column)
				values[index] = rowData[columnKey]
			}
			if len(columnList) == 1 {
				result = values[0]
			} else {
				result = values
			}
		} else {
			values := make([]any, len(orderedColumns))
			for index, column := range orderedColumns {
				values[index] = rowData[column.Key]
			}
			result = values
		}
		if config.key != nil {
			result = config.key(result)
		}
		entries = append(entries, sortEntry{rowKey: rowKey, sortValue: result})
	}

	sort.SliceStable(entries, func(i, j int) bool {
		comparison := dataTableCompareValues(entries[i].sortValue, entries[j].sortValue)
		if config.reverse {
			return comparison > 0
		}
		return comparison < 0
	})

	newLocations := txpycompat.NewTwoWayDict[RowKey, int](nil)
	for newIndex, entry := range entries {
		newLocations.Set(entry.rowKey, newIndex)
	}
	d.rowLocations = newLocations
	d.updateCount++
	d.Refresh()
	return d
}

// dataTableCompareValues compares two values for sorting, approximating
// Python's comparison operators.
func dataTableCompareValues(a, b any) int {
	aNum, aIsNum := dataTableNumber(a)
	bNum, bIsNum := dataTableNumber(b)
	if aIsNum && bIsNum {
		switch {
		case aNum < bNum:
			return -1
		case aNum > bNum:
			return 1
		}
		return 0
	}
	if a == nil || b == nil {
		switch {
		case a == nil && b == nil:
			return 0
		case a == nil:
			return -1
		default:
			return 1
		}
	}
	if aList, ok := a.([]any); ok {
		if bList, ok := b.([]any); ok {
			limit := len(aList)
			if len(bList) < limit {
				limit = len(bList)
			}
			for index := 0; index < limit; index++ {
				if comparison := dataTableCompareValues(aList[index], bList[index]); comparison != 0 {
					return comparison
				}
			}
			switch {
			case len(aList) < len(bList):
				return -1
			case len(aList) > len(bList):
				return 1
			}
			return 0
		}
	}
	aString, aIsString := a.(string)
	bString, bIsString := b.(string)
	if aIsString && bIsString {
		return strings.Compare(aString, bString)
	}
	if aText, ok := a.(*richcore.Text); ok {
		if bText, ok := b.(*richcore.Text); ok {
			left, right := "", ""
			if aText != nil {
				left = aText.Plain()
			}
			if bText != nil {
				right = bText.Plain()
			}
			return strings.Compare(left, right)
		}
	}
	return strings.Compare(fmt.Sprint(a), fmt.Sprint(b))
}

// dataTableNumber converts numeric values to float64 for comparison.
func dataTableNumber(value any) (float64, bool) {
	switch typed := value.(type) {
	case int:
		return float64(typed), true
	case int8:
		return float64(typed), true
	case int16:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case uint:
		return float64(typed), true
	case uint8:
		return float64(typed), true
	case uint16:
		return float64(typed), true
	case uint32:
		return float64(typed), true
	case uint64:
		return float64(typed), true
	case float32:
		return float64(typed), true
	case float64:
		return typed, true
	case bool:
		if typed {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

// ---------------------------------------------------------------------------
// Actions
// ---------------------------------------------------------------------------

func dataTableFloat64Ptr(value float64) *float64 { return &value }

// dataTableSliceStart converts a Python slice start index (which may be
// negative) for a sequence of the given length.
func dataTableSliceStart(index, length int) int {
	if index < 0 {
		index += length
		if index < 0 {
			index = 0
		}
	}
	if index > length {
		index = length
	}
	return index
}

// dataTableSliceStop converts a Python slice stop index for a sequence of the
// given length.
func dataTableSliceStop(index, length int) int {
	if index < 0 {
		index += length
		if index < 0 {
			index = 0
		}
	}
	if index > length {
		index = length
	}
	return index
}

// ActionPageDown moves the cursor one page down (Python's action_page_down).
func (d *DataTable) ActionPageDown() error {
	d.setHoverCursor(false)
	if d.ShowCursor() && d.cursorIn(CursorTypeCell, CursorTypeRow) {
		height := d.ScrollableContentRegion().Height
		if d.ShowHeader() {
			height -= d.HeaderHeight()
		}

		// Determine how many rows constitutes a "page".
		offset := 0
		rowsToScroll := 0
		rowIndex := d.CursorCoordinate().Row
		orderedRows := d.OrderedRows()
		start := dataTableSliceStart(rowIndex, len(orderedRows))
		for _, orderedRow := range orderedRows[start:] {
			offset += orderedRow.Height
			rowsToScroll++
			if offset > height {
				break
			}
		}

		targetRow := rowIndex + rowsToScroll - 1
		d.ScrollRelative(nil, dataTableFloat64Ptr(float64(height)), WithScrollAnimate(false), WithScrollForce(true))
		d.MoveCursor(WithDataTableCursorRow(targetRow), WithDataTableCursorScroll(false))
		return nil
	}
	return d.Widget.ActionPageDown()
}

// ActionPageUp moves the cursor one page up (Python's action_page_up).
func (d *DataTable) ActionPageUp() error {
	d.setHoverCursor(false)
	if d.ShowCursor() && d.cursorIn(CursorTypeCell, CursorTypeRow) {
		height := d.ScrollableContentRegion().Height
		if d.ShowHeader() {
			height -= d.HeaderHeight()
		}

		// Determine how many rows constitutes a "page".
		offset := 0
		rowsToScroll := 0
		rowIndex := d.CursorCoordinate().Row
		orderedRows := d.OrderedRows()
		stop := dataTableSliceStop(rowIndex+1, len(orderedRows))
		for _, orderedRow := range orderedRows[:stop] {
			offset += orderedRow.Height
			rowsToScroll++
			if offset > height {
				break
			}
		}

		targetRow := rowIndex - rowsToScroll + 1
		d.ScrollRelative(nil, dataTableFloat64Ptr(float64(-height)), WithScrollAnimate(false))
		d.MoveCursor(WithDataTableCursorRow(targetRow), WithDataTableCursorScroll(false))
		return nil
	}
	return d.Widget.ActionPageUp()
}

// ActionPageLeft moves the cursor one page left (Python's action_page_left).
func (d *DataTable) ActionPageLeft() error {
	d.setHoverCursor(false)
	d.ScrollPageLeft()
	return nil
}

// ActionPageRight moves the cursor one page right (Python's action_page_right).
func (d *DataTable) ActionPageRight() error {
	d.setHoverCursor(false)
	d.ScrollPageRight()
	return nil
}

// ActionScrollTop moves the cursor and scrolls to the top (Python's
// action_scroll_top).
func (d *DataTable) ActionScrollTop() error {
	d.setHoverCursor(false)
	if d.ShowCursor() && d.cursorIn(CursorTypeCell, CursorTypeRow) {
		columnIndex := d.CursorCoordinate().Column
		_ = d.SetCursorCoordinate(txgeom.Coordinate{Row: 0, Column: columnIndex})
		return nil
	}
	return d.Widget.ActionScrollHome()
}

// ActionScrollBottom moves the cursor and scrolls to the bottom (Python's
// action_scroll_bottom).
func (d *DataTable) ActionScrollBottom() error {
	d.setHoverCursor(false)
	if d.ShowCursor() && d.cursorIn(CursorTypeCell, CursorTypeRow) {
		columnIndex := d.CursorCoordinate().Column
		_ = d.SetCursorCoordinate(txgeom.Coordinate{Row: d.RowCount() - 1, Column: columnIndex})
		return nil
	}
	return d.Widget.ActionScrollEnd()
}

// ActionScrollHome moves the cursor and scrolls to the leftmost column
// (Python's action_scroll_home).
func (d *DataTable) ActionScrollHome() error {
	d.setHoverCursor(false)
	if d.ShowCursor() && d.cursorIn(CursorTypeCell, CursorTypeColumn) {
		d.MoveCursor(WithDataTableCursorColumn(0))
		return nil
	}
	_ = d.SetScrollX(0)
	return nil
}

// ActionScrollEnd moves the cursor and scrolls to the rightmost column
// (Python's action_scroll_end).
func (d *DataTable) ActionScrollEnd() error {
	d.setHoverCursor(false)
	if d.ShowCursor() && d.cursorIn(CursorTypeCell, CursorTypeColumn) {
		d.MoveCursor(WithDataTableCursorColumn(len(d.columns) - 1))
		return nil
	}
	_ = d.SetScrollX(float64(d.MaxScrollX()))
	return nil
}

// ActionCursorUp moves the cursor up (Python's action_cursor_up).
func (d *DataTable) ActionCursorUp() error {
	d.setHoverCursor(false)
	if d.ShowCursor() && d.cursorIn(CursorTypeCell, CursorTypeRow) {
		_ = d.SetCursorCoordinate(d.CursorCoordinate().Up())
		return nil
	}
	// If the cursor doesn't move up (e.g. column cursor can't go up), then
	// ensure that we instead scroll the DataTable.
	return d.ActionScrollUp()
}

// ActionCursorDown moves the cursor down (Python's action_cursor_down).
func (d *DataTable) ActionCursorDown() error {
	d.setHoverCursor(false)
	if d.ShowCursor() && d.cursorIn(CursorTypeCell, CursorTypeRow) {
		_ = d.SetCursorCoordinate(d.CursorCoordinate().Down())
		return nil
	}
	return d.ActionScrollDown()
}

// ActionCursorRight moves the cursor right (Python's action_cursor_right).
func (d *DataTable) ActionCursorRight() error {
	d.setHoverCursor(false)
	if d.ShowCursor() && d.cursorIn(CursorTypeCell, CursorTypeColumn) {
		_ = d.SetCursorCoordinate(d.CursorCoordinate().Right())
		d.scrollCursorIntoView(true)
		return nil
	}
	return d.ActionScrollRight()
}

// ActionCursorLeft moves the cursor left (Python's action_cursor_left).
func (d *DataTable) ActionCursorLeft() error {
	d.setHoverCursor(false)
	if d.ShowCursor() && d.cursorIn(CursorTypeCell, CursorTypeColumn) {
		_ = d.SetCursorCoordinate(d.CursorCoordinate().Left())
		d.scrollCursorIntoView(true)
		return nil
	}
	return d.ActionScrollLeft()
}

// ActionSelectCursor selects the cell under the cursor (Python's
// action_select_cursor).
func (d *DataTable) ActionSelectCursor() error {
	d.setHoverCursor(false)
	if d.ShowCursor() && d.CursorType() != CursorTypeNone {
		d.postSelectedMessage()
	}
	return nil
}

// postSelectedMessage posts the appropriate message for a selection based on
// the cursor_type (Python's _post_selected_message).
func (d *DataTable) postSelectedMessage() {
	cursorCoordinate := d.CursorCoordinate()
	cursorType := d.CursorType()
	if len(d.data) == 0 {
		return
	}
	cellKey, err := d.CoordinateToCellKey(cursorCoordinate)
	if err != nil {
		return
	}
	switch cursorType {
	case CursorTypeCell:
		value, err := d.GetCellAt(cursorCoordinate)
		if err != nil {
			return
		}
		d.PostMessage(NewDataTableCellSelected(d, value, cursorCoordinate, cellKey))
	case CursorTypeRow:
		d.PostMessage(NewDataTableRowSelected(d, cursorCoordinate.Row, cellKey.RowKey))
	case CursorTypeColumn:
		d.PostMessage(NewDataTableColumnSelected(d, cursorCoordinate.Column, cellKey.ColumnKey))
	}
}

func builtinWidgetConfigDataTable() *WidgetClassConfig {
	canFocus := true
	allowSelect := false
	css := DataTableDefaultCSS
	return &WidgetClassConfig{
		DefaultCSS:       &css,
		Bindings:         DataTableBindings(),
		ComponentClasses: DataTableComponentClasses(),
		CanFocus:         &canFocus,
		AllowSelect:      &allowSelect,
	}
}

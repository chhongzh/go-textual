package textual

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	richcolor "github.com/chhongzh/go-rich/color"
	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txrender "github.com/chhongzh/go-textualize/render"
)

// ---------------------------------------------------------------------------
// Test helpers (prefixed "dtTest" / "dt" to avoid collisions with other tests)
// ---------------------------------------------------------------------------

// dtTestEvent is a recorded DataTable message used by dtTestApp.
type dtTestEvent struct {
	Kind         string
	Value        any
	Coordinate   txgeom.Coordinate
	CellKey      CellKey
	CursorRow    int
	RowKey       RowKey
	CursorColumn int
	ColumnKey    ColumnKey
	ColumnIndex  int
	RowIndex     int
	Label        *richcore.Text
}

// dtTestApp is an App that hosts a single DataTable and records all DataTable
// messages that bubble up to it.
type dtTestApp struct {
	App
	table *DataTable

	mu     sync.Mutex
	events []dtTestEvent
}

func dtNewTestApp(table *DataTable) *dtTestApp {
	if table == nil {
		table = NewDataTable(WithID("table"))
	}
	return &dtTestApp{table: table}
}

func (a *dtTestApp) Compose() []any { return []any{a.table} }

func (a *dtTestApp) record(event dtTestEvent) {
	a.mu.Lock()
	a.events = append(a.events, event)
	a.mu.Unlock()
}

func (a *dtTestApp) snapshotEvents() []dtTestEvent {
	a.mu.Lock()
	defer a.mu.Unlock()
	events := make([]dtTestEvent, len(a.events))
	copy(events, a.events)
	return events
}

func (a *dtTestApp) eventKinds() []string {
	events := a.snapshotEvents()
	kinds := make([]string, len(events))
	for index, event := range events {
		kinds[index] = event.Kind
	}
	return kinds
}

func (a *dtTestApp) eventCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.events)
}

func (a *dtTestApp) resetEvents() {
	a.mu.Lock()
	a.events = nil
	a.mu.Unlock()
}

func (a *dtTestApp) OnDataTableCellHighlighted(message *DataTableCellHighlighted) {
	a.record(dtTestEvent{
		Kind:       "CellHighlighted",
		Value:      message.Value,
		Coordinate: message.Coordinate,
		CellKey:    message.CellKey,
	})
}

func (a *dtTestApp) OnDataTableCellSelected(message *DataTableCellSelected) {
	a.record(dtTestEvent{
		Kind:       "CellSelected",
		Value:      message.Value,
		Coordinate: message.Coordinate,
		CellKey:    message.CellKey,
	})
}

func (a *dtTestApp) OnDataTableRowHighlighted(message *DataTableRowHighlighted) {
	a.record(dtTestEvent{
		Kind:      "RowHighlighted",
		CursorRow: message.CursorRow,
		RowKey:    message.RowKey,
	})
}

func (a *dtTestApp) OnDataTableRowSelected(message *DataTableRowSelected) {
	a.record(dtTestEvent{
		Kind:      "RowSelected",
		CursorRow: message.CursorRow,
		RowKey:    message.RowKey,
	})
}

func (a *dtTestApp) OnDataTableColumnHighlighted(message *DataTableColumnHighlighted) {
	a.record(dtTestEvent{
		Kind:         "ColumnHighlighted",
		CursorColumn: message.CursorColumn,
		ColumnKey:    message.ColumnKey,
	})
}

func (a *dtTestApp) OnDataTableColumnSelected(message *DataTableColumnSelected) {
	a.record(dtTestEvent{
		Kind:         "ColumnSelected",
		CursorColumn: message.CursorColumn,
		ColumnKey:    message.ColumnKey,
	})
}

func (a *dtTestApp) OnDataTableHeaderSelected(message *DataTableHeaderSelected) {
	a.record(dtTestEvent{
		Kind:        "HeaderSelected",
		ColumnKey:   message.ColumnKey,
		ColumnIndex: message.ColumnIndex,
		Label:       message.Label,
	})
}

func (a *dtTestApp) OnDataTableRowLabelSelected(message *DataTableRowLabelSelected) {
	a.record(dtTestEvent{
		Kind:     "RowLabelSelected",
		RowKey:   message.RowKey,
		RowIndex: message.RowIndex,
		Label:    message.Label,
	})
}

// dtRun starts app with a data table test harness of the given size (and
// optional CSS) and runs fn inside a run_test session.
func dtRun(t *testing.T, app *dtTestApp, size txgeom.Size, css string, fn func(*Pilot)) {
	t.Helper()
	options := []AppOption{WithAppAutoFocus("")}
	if css != "" {
		options = append(options, WithAppCSS(css))
	}
	app.Init(app, options...)
	err := app.RunTest(func(pilot *Pilot) error {
		// The Go port's screen update timer runs on its own goroutine while
		// tests also call DataTable methods directly; stop it so Pilot.Pause
		// drives layout/repaint deterministically (and avoids races on the
		// core's unsynchronised render caches).
		if screen, ok := app.Screen().(*Screen); ok && screen != nil {
			timer := screen.updateTimerRef()
			timer.Stop()
			timer.Wait()
		}
		fn(pilot)
		return nil
	}, WithRunTestSize(size.Width, size.Height))
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

// dtSettle gives widget message pumps and the screen layout timer a chance to
// process pending messages and idle callbacks.
func dtSettle(pilot *Pilot) {
	for i := 0; i < 3; i++ {
		_ = pilot.Pause()
	}
	time.Sleep(2 * time.Millisecond)
	for i := 0; i < 3; i++ {
		_ = pilot.Pause()
	}
}

// dtWaitFor polls cond until it returns true or a timeout expires.
func dtWaitFor(t *testing.T, pilot *Pilot, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Errorf("timed out waiting for %s", what)
			return
		}
		_ = pilot.Pause()
		time.Sleep(time.Millisecond)
	}
}

func dtEqualStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for index := range got {
		if got[index] != want[index] {
			return false
		}
	}
	return true
}

func dtWaitEvents(t *testing.T, app *dtTestApp, pilot *Pilot, want []string) []dtTestEvent {
	t.Helper()
	dtWaitFor(t, pilot, "event kinds "+strings.Join(want, ","), func() bool {
		return app.eventCount() >= len(want)
	})
	dtSettle(pilot)
	got := app.snapshotEvents()
	kinds := make([]string, len(got))
	for index, event := range got {
		kinds[index] = event.Kind
	}
	if !dtEqualStrings(kinds, want) {
		t.Errorf("event kinds = %v, want %v", kinds, want)
	}
	return got
}

func dtColorHex(color *richcolor.Color) string {
	if color == nil {
		return "nil"
	}
	triplet := color.GetTruecolor(nil, true)
	return fmt.Sprintf("#%02x%02x%02x", triplet.Red, triplet.Green, triplet.Blue)
}

// ---------------------------------------------------------------------------
// Keys
// ---------------------------------------------------------------------------

func TestDataTableStringKeyBasics(t *testing.T) {
	value := NewStringKey("hello")
	if !value.HasValue() {
		t.Fatal("expected HasValue to be true")
	}
	if got := value.Value(); got == nil || *got != "hello" {
		t.Fatalf("Value() = %v, want hello", got)
	}
	if got, want := value.String(), `StringKey('hello')`; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
	if got, want := value.Repr(), `StringKey('hello')`; got != want {
		t.Errorf("Repr() = %q, want %q", got, want)
	}

	anonymous := NewStringKey()
	if anonymous.HasValue() || anonymous.Value() != nil {
		t.Errorf("anonymous key should have no value: %+v", anonymous)
	}
	if got, want := anonymous.String(), "StringKey()"; got != want {
		t.Errorf("anonymous String() = %q, want %q", got, want)
	}
	sameKey := anonymous
	if !anonymous.Equal(sameKey) {
		t.Error("anonymous key should equal itself")
	}
	if anonymous.Equal(NewStringKey()) {
		t.Error("two anonymous keys should not be equal")
	}
	if anonymous.Equal("") {
		t.Error("anonymous key should not equal empty string")
	}

	rowKey := NewRowKey("row1")
	columnKey := NewColumnKey("col1")
	if got, want := rowKey.String(), `RowKey('row1')`; got != want {
		t.Errorf("RowKey.String() = %q, want %q", got, want)
	}
	if got, want := columnKey.String(), `ColumnKey('col1')`; got != want {
		t.Errorf("ColumnKey.String() = %q, want %q", got, want)
	}
	if got, want := rowKey.Repr(), `RowKey('row1')`; got != want {
		t.Errorf("RowKey.Repr() = %q, want %q", got, want)
	}
	if got, want := columnKey.Repr(), `ColumnKey('col1')`; got != want {
		t.Errorf("ColumnKey.Repr() = %q, want %q", got, want)
	}
}

func TestDataTableKeyEqualityAndHashing(t *testing.T) {
	rowKey := NewRowKey("hello")
	columnKey := NewColumnKey("hello")
	sameValueDifferentType := NewStringKey("hello")
	anonymousRow := NewRowKey()
	anonymousColumn := NewColumnKey()

	cases := []struct {
		name  string
		key   any
		other any
		want  bool
	}{
		{"row equals string", rowKey, "hello", true},
		{"row does not equal other string", rowKey, "world", false},
		{"row equals same value row", rowKey, NewRowKey("hello"), true},
		{"row equals column key with same value", rowKey, columnKey, true},
		{"row equals string key with same value", rowKey, sameValueDifferentType, true},
		{"column equals string", columnKey, "hello", true},
		{"anonymous row equals itself", anonymousRow, anonymousRow, true},
		{"anonymous row differs from anonymous column", anonymousRow, anonymousColumn, false},
		{"anonymous row differs from other anonymous row", anonymousRow, NewRowKey(), false},
		{"value row differs from anonymous row", rowKey, anonymousRow, false},
		{"anonymous row differs from string", anonymousRow, "hello", false},
		{"key differs from number", rowKey, 42, false},
		{"string key equals row key", sameValueDifferentType, rowKey, true},
		{"string key equals column key", sameValueDifferentType, columnKey, true},
		{"string key equals string", sameValueDifferentType, "hello", true},
		{"row key equals nil", rowKey, nil, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var got bool
			switch key := testCase.key.(type) {
			case RowKey:
				got = key.Equal(testCase.other)
			case ColumnKey:
				got = key.Equal(testCase.other)
			case StringKey:
				got = key.Equal(testCase.other)
			}
			if got != testCase.want {
				t.Errorf("Equal(%#v) = %v, want %v", testCase.other, got, testCase.want)
			}
		})
	}

	if rowKey.Hash() != NewRowKey("hello").Hash() {
		t.Error("equal row keys should hash equally")
	}
	if rowKey.Hash() != columnKey.Hash() {
		t.Error("keys with the same string value should hash equally")
	}
	if rowKey.Hash() == NewRowKey("world").Hash() {
		t.Error("different string values should not normally hash equally")
	}
	anonymousRowHash := anonymousRow.Hash()
	if anonymousRowHash != anonymousRow.Hash() {
		t.Error("anonymous key hash should be stable")
	}
	if anonymousRow.Hash() == anonymousColumn.Hash() {
		t.Error("different anonymous keys should have different hashes")
	}
	emptySignature := NewStringKey("")
	if emptySignature.Hash() != NewStringKey("").Hash() {
		t.Error("equal empty string keys should hash equally")
	}
}

func TestDataTableKeyOrdering(t *testing.T) {
	if !NewStringKey("a").Less("b") {
		t.Error("a should be less than b")
	}
	if NewStringKey("b").Less("a") {
		t.Error("b should not be less than a")
	}
	if !NewStringKey("a").Less(NewStringKey("b")) {
		t.Error("a key should be less than b key")
	}
	if !NewRowKey("a").Less(NewColumnKey("b")) {
		t.Error("a row key should be less than b column key")
	}
	if NewStringKey().Less("a") {
		t.Error("anonymous key has no ordering")
	}
	if NewStringKey("a").Less(NewStringKey()) {
		t.Error("key should not be less than anonymous key")
	}
	if NewStringKey("a").Less(42) {
		t.Error("key should not be less than non-key")
	}
}

func TestDataTableCellKey(t *testing.T) {
	rowKey := NewRowKey("r")
	columnKey := NewColumnKey("c")
	cellKey := NewCellKey(rowKey, columnKey)
	if cellKey.RowKey != rowKey || cellKey.ColumnKey != columnKey {
		t.Errorf("unexpected CellKey fields: %+v", cellKey)
	}
	want := "CellKey(row_key=RowKey('r'), column_key=ColumnKey('c'))"
	if got := cellKey.String(); got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
	if got := cellKey.Repr(); got != want {
		t.Errorf("Repr() = %q, want %q", got, want)
	}
}

func TestDataTableKeyNormalizationHelpers(t *testing.T) {
	rowKey := NewRowKey("r")
	rowKeyPtr := &rowKey
	columnKey := NewColumnKey("c")
	columnKeyPtr := &columnKey
	stringKey := NewStringKey("s")
	stringKeyPtr := &stringKey

	if got := dataTableRowKey(rowKey); got != rowKey {
		t.Errorf("dataTableRowKey(RowKey) = %+v", got)
	}
	if got := dataTableRowKey(rowKeyPtr); got != rowKey {
		t.Errorf("dataTableRowKey(*RowKey) = %+v", got)
	}
	if got := dataTableRowKey(stringKey); !got.Equal("s") {
		t.Errorf("dataTableRowKey(StringKey) = %+v", got)
	}
	if got := dataTableRowKey(stringKeyPtr); !got.Equal("s") {
		t.Errorf("dataTableRowKey(*StringKey) = %+v", got)
	}
	if got := dataTableRowKey("text"); !got.Equal("text") {
		t.Errorf("dataTableRowKey(string) = %+v", got)
	}
	if got := dataTableRowKey((*RowKey)(nil)); got.HasValue() {
		t.Errorf("nil *RowKey should yield anonymous key, got %+v", got)
	}
	if got := dataTableRowKey((*StringKey)(nil)); got.HasValue() {
		t.Errorf("nil *StringKey should yield anonymous key, got %+v", got)
	}
	if got := dataTableRowKey(123); got.HasValue() {
		t.Errorf("unsupported row key should yield anonymous key, got %+v", got)
	}

	if got := dataTableColumnKey(columnKey); got != columnKey {
		t.Errorf("dataTableColumnKey(ColumnKey) = %+v", got)
	}
	if got := dataTableColumnKey(columnKeyPtr); got != columnKey {
		t.Errorf("dataTableColumnKey(*ColumnKey) = %+v", got)
	}
	if got := dataTableColumnKey(stringKey); !got.Equal("s") {
		t.Errorf("dataTableColumnKey(StringKey) = %+v", got)
	}
	if got := dataTableColumnKey(stringKeyPtr); !got.Equal("s") {
		t.Errorf("dataTableColumnKey(*StringKey) = %+v", got)
	}
	if got := dataTableColumnKey("text"); !got.Equal("text") {
		t.Errorf("dataTableColumnKey(string) = %+v", got)
	}
	if got := dataTableColumnKey((*ColumnKey)(nil)); got.HasValue() {
		t.Errorf("nil *ColumnKey should yield anonymous key, got %+v", got)
	}
	if got := dataTableColumnKey((*StringKey)(nil)); got.HasValue() {
		t.Errorf("nil *StringKey should yield anonymous key, got %+v", got)
	}
	if got := dataTableColumnKey(123); got.HasValue() {
		t.Errorf("unsupported column key should yield anonymous key, got %+v", got)
	}

	reprCases := []struct {
		value any
		want  string
	}{
		{rowKey, "RowKey('r')"},
		{columnKey, "ColumnKey('c')"},
		{stringKey, "StringKey('s')"},
		{"plain", "'plain'"},
		{nil, "None"},
		{42, "42"},
	}
	for _, testCase := range reprCases {
		if got := dataTableKeyRepr(testCase.value); got != testCase.want {
			t.Errorf("dataTableKeyRepr(%#v) = %q, want %q", testCase.value, got, testCase.want)
		}
	}
}

func TestDataTableKeyMapLookup(t *testing.T) {
	// Value keys are comparable structs and match equivalent keys.
	lookup := map[RowKey]string{
		NewRowKey("a"): "first",
		NewRowKey("b"): "second",
	}
	if got := lookup[NewRowKey("a")]; got != "first" {
		t.Errorf("lookup by equal key = %q, want first", got)
	}
	if _, ok := lookup[NewRowKey("c")]; ok {
		t.Error("missing key should not be present")
	}
	anonymous := NewRowKey()
	lookup[anonymous] = "anon"
	if got := lookup[anonymous]; got != "anon" {
		t.Errorf("anonymous key lookup = %q", got)
	}
	if _, ok := lookup[NewRowKey()]; ok {
		t.Error("different anonymous key should not match")
	}
}

// ---------------------------------------------------------------------------
// Formatting helpers
// ---------------------------------------------------------------------------

func TestDataTableFindNewline(t *testing.T) {
	content := "a\nb\nc\nd"
	cases := []struct {
		name   string
		text   string
		number int
		want   int
	}{
		{"empty", "", 1, -1},
		{"zero", content, 0, -1},
		{"negative", content, -1, -1},
		{"first", content, 1, 1},
		{"second", content, 2, 3},
		{"third", content, 3, 5},
		{"missing", content, 4, -1},
		{"no newline", "abc", 1, -1},
		{"trailing newline", "a\n", 1, 1},
		{"unicode prefix", "é\nb", 1, 1},
		{"unicode prefix second", "é\né\nc", 2, 3},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := dataTableFindNewline(testCase.text, testCase.number); got != testCase.want {
				t.Errorf("dataTableFindNewline(%q, %d) = %d, want %d", testCase.text, testCase.number, got, testCase.want)
			}
			if got := dataTableFindNewlineString(testCase.text, testCase.number); got != testCase.want {
				t.Errorf("dataTableFindNewlineString(%q, %d) = %d, want %d", testCase.text, testCase.number, got, testCase.want)
			}
		})
	}
}

func TestDataTableDefaultCellFormatter(t *testing.T) {
	t.Run("plain string markup and wrap", func(t *testing.T) {
		result := DefaultCellFormatter("[bold]hello[/bold]", true, 0)
		text, ok := result.(*richcore.Text)
		if !ok {
			t.Fatalf("expected *rich.Text, got %T", result)
		}
		if text.Plain() != "hello" {
			t.Errorf("plain = %q, want hello", text.Plain())
		}
		if text.End() != "" {
			t.Errorf("end = %q, want empty", text.End())
		}
		if text.NoWrap() == nil || *text.NoWrap() {
			t.Errorf("no_wrap = %v, want false", text.NoWrap())
		}
	})

	t.Run("string wrap false", func(t *testing.T) {
		result := DefaultCellFormatter("hello", false, 0).(*richcore.Text)
		if result.NoWrap() == nil || !*result.NoWrap() {
			t.Errorf("no_wrap = %v, want true", result.NoWrap())
		}
	})

	t.Run("float formats with two decimal places", func(t *testing.T) {
		for _, value := range []any{float64(3.14159), float32(2.5), float64(1)} {
			text := DefaultCellFormatter(value, true, 0).(*richcore.Text)
			want := fmt.Sprintf("%.2f", value)
			if valueFloat, ok := value.(float32); ok {
				want = fmt.Sprintf("%.2f", float64(valueFloat))
			}
			if text.Plain() != want {
				t.Errorf("DefaultCellFormatter(%#v) = %q, want %q", value, text.Plain(), want)
			}
		}
	})

	t.Run("non-renderable conversion", func(t *testing.T) {
		cases := []struct {
			value any
			want  string
		}{
			{42, "42"},
			{int64(-7), "-7"},
			{true, "True"},
			{false, "False"},
			{nil, "None"},
			{[]int{1, 2}, "[1 2]"},
		}
		for _, testCase := range cases {
			text := DefaultCellFormatter(testCase.value, true, 0).(*richcore.Text)
			if text.Plain() != testCase.want {
				t.Errorf("DefaultCellFormatter(%#v) = %q, want %q", testCase.value, text.Plain(), testCase.want)
			}
		}
	})

	t.Run("renderable passed through", func(t *testing.T) {
		text := richcore.NewText("renderable")
		if got := DefaultCellFormatter(text, true, 0); got != text {
			t.Errorf("renderable should be returned unchanged, got %#v", got)
		}
	})

	t.Run("height trimming", func(t *testing.T) {
		cases := []struct {
			name   string
			value  string
			height int
			want   string
		}{
			{"no trim", "a\nb\nc", 0, "a\nb\nc"},
			{"height one", "a\nb\nc", 1, "a"},
			{"height two", "a\nb\nc", 2, "a\nb"},
			{"height equals newlines", "a\nb\nc", 3, "a\nb\nc"},
			{"trailing newline not trimmed", "a\n", 1, "a\n"},
			{"unicode", "é\nb\nc", 1, "é"},
			{"no newline", "abc", 1, "abc"},
		}
		for _, testCase := range cases {
			t.Run(testCase.name, func(t *testing.T) {
				text := DefaultCellFormatter(testCase.value, true, testCase.height).(*richcore.Text)
				if text.Plain() != testCase.want {
					t.Errorf("DefaultCellFormatter(%q, height %d) = %q, want %q", testCase.value, testCase.height, text.Plain(), testCase.want)
				}
			})
		}
	})

	t.Run("invalid markup panics", func(t *testing.T) {
		defer func() {
			if recovered := recover(); recovered == nil {
				t.Error("expected panic for invalid markup")
			}
		}()
		_ = DefaultCellFormatter("[/]", true, 0)
	})
}

func TestDataTableSmallHelpers(t *testing.T) {
	if dataTableTruthy(nil) {
		t.Error("nil should be falsy")
	}
	if dataTableTruthy("") {
		t.Error("empty string should be falsy")
	}
	if !dataTableTruthy("x") {
		t.Error("non-empty string should be truthy")
	}
	if dataTableTruthy((*richcore.Text)(nil)) {
		t.Error("nil Text should be falsy")
	}
	if dataTableTruthy(richcore.NewText("")) {
		t.Error("empty Text should be falsy")
	}
	if !dataTableTruthy(richcore.NewText("x")) {
		t.Error("non-empty Text should be truthy")
	}
	if !dataTableTruthy(richcore.NewText("").Append("x")) {
		t.Error("Text with content should be truthy")
	}
	if !dataTableTruthy(42) {
		t.Error("non-Text value should be truthy")
	}

	strCases := []struct {
		value any
		want  string
	}{
		{nil, "None"},
		{true, "True"},
		{false, "False"},
		{"text", "text"},
		{42, "42"},
		{richcore.NewText("rendered"), "rendered"},
	}
	for _, testCase := range strCases {
		if got := dataTablePyStr(testCase.value); got != testCase.want {
			t.Errorf("dataTablePyStr(%#v) = %q, want %q", testCase.value, got, testCase.want)
		}
	}

	if got := dataTableMaxInts(nil); got != 0 {
		t.Errorf("dataTableMaxInts(nil) = %d", got)
	}
	if got := dataTableMaxInts([]int{-1, 3, 2}); got != 3 {
		t.Errorf("dataTableMaxInts = %d, want 3", got)
	}
	if got := dataTableFindNewlineString("a\nb", 1); got != 1 {
		t.Errorf("dataTableFindNewlineString = %d, want 1", got)
	}
	if got := dataTableFindNewlineString("", 1); got != -1 {
		t.Errorf("dataTableFindNewlineString empty = %d, want -1", got)
	}
	if ptr := dataTableBoolPtr(true); ptr == nil || !*ptr {
		t.Error("dataTableBoolPtr(true) failed")
	}
	if ptr := dataTableFloat64Ptr(1.5); ptr == nil || *ptr != 1.5 {
		t.Error("dataTableFloat64Ptr failed")
	}
	if !richTextEqual(nil, nil) {
		t.Error("nil texts should be equal")
	}
	if richTextEqual(nil, richcore.NewText("x")) || richTextEqual(richcore.NewText("x"), nil) {
		t.Error("nil and non-nil texts should not be equal")
	}
	if !richTextEqual(richcore.NewText("x"), richcore.NewText("x")) {
		t.Error("equal texts should compare equal")
	}
	if richTextEqual(richcore.NewText("x"), richcore.NewText("y")) {
		t.Error("different texts should not compare equal")
	}
	if got, want := dataTableCoordinateRepr(txgeom.Coordinate{Row: 1, Column: 2}), "Coordinate(row=1, column=2)"; got != want {
		t.Errorf("dataTableCoordinateRepr = %q, want %q", got, want)
	}

	sliceCases := []struct {
		index  int
		length int
		start  int
		stop   int
	}{
		{0, 5, 0, 0},
		{3, 5, 3, 3},
		{10, 5, 5, 5},
		{-1, 5, 4, 4},
		{-10, 5, 0, 0},
	}
	for _, testCase := range sliceCases {
		if got := dataTableSliceStart(testCase.index, testCase.length); got != testCase.start {
			t.Errorf("dataTableSliceStart(%d, %d) = %d, want %d", testCase.index, testCase.length, got, testCase.start)
		}
		if got := dataTableSliceStop(testCase.index, testCase.length); got != testCase.stop {
			t.Errorf("dataTableSliceStop(%d, %d) = %d, want %d", testCase.index, testCase.length, got, testCase.stop)
		}
	}
}

func TestDataTableNumberAndCompareHelpers(t *testing.T) {
	numberCases := []struct {
		value any
		want  float64
		ok    bool
	}{
		{int(1), 1, true},
		{int8(2), 2, true},
		{int16(3), 3, true},
		{int32(4), 4, true},
		{int64(5), 5, true},
		{uint(6), 6, true},
		{uint8(7), 7, true},
		{uint16(8), 8, true},
		{uint32(9), 9, true},
		{uint64(10), 10, true},
		{float32(1.5), 1.5, true},
		{float64(2.5), 2.5, true},
		{true, 1, true},
		{false, 0, true},
		{"1", 0, false},
	}
	for _, testCase := range numberCases {
		got, ok := dataTableNumber(testCase.value)
		if ok != testCase.ok || got != testCase.want {
			t.Errorf("dataTableNumber(%#v) = (%v, %v), want (%v, %v)", testCase.value, got, ok, testCase.want, testCase.ok)
		}
	}

	compareCases := []struct {
		a, b any
		want int
	}{
		{1, 2, -1},
		{2, 1, 1},
		{1, 1, 0},
		{1, 1.5, -1},
		{"a", "b", -1},
		{"b", "a", 1},
		{"a", "a", 0},
		{nil, nil, 0},
		{nil, 1, -1},
		{1, nil, 1},
		{[]any{1, 2}, []any{1, 1}, 1},
		{[]any{1, 2}, []any{1, 2, 3}, -1},
		{[]any{1, 2, 3}, []any{1, 2}, 1},
		{[]any{1, 2}, []any{1, 2}, 0},
		{[]any{1, "a"}, []any{1, 1}, 1},
		{richcore.NewText("a"), richcore.NewText("b"), -1},
		{richcore.NewText("b"), richcore.NewText("a"), 1},
		{richcore.NewText("a"), richcore.NewText("a"), 0},
		{(*richcore.Text)(nil), richcore.NewText("a"), -1},
		{richcore.NewText("a"), (*richcore.Text)(nil), 1},
		{true, false, 1},
		{"x", 1, 1}, // fallback string comparison
	}
	for _, testCase := range compareCases {
		if got := dataTableCompareValues(testCase.a, testCase.b); got != testCase.want {
			t.Errorf("dataTableCompareValues(%#v, %#v) = %d, want %d", testCase.a, testCase.b, got, testCase.want)
		}
	}
}

func TestDataTableMetaInt(t *testing.T) {
	cases := []struct {
		name string
		meta map[string]any
		want int
		ok   bool
	}{
		{"missing", map[string]any{}, 0, false},
		{"nil", map[string]any{"row": nil}, 0, false},
		{"int", map[string]any{"row": 3}, 3, true},
		{"int8", map[string]any{"row": int8(3)}, 3, true},
		{"int16", map[string]any{"row": int16(3)}, 3, true},
		{"int32", map[string]any{"row": int32(3)}, 3, true},
		{"int64", map[string]any{"row": int64(3)}, 3, true},
		{"uint", map[string]any{"row": uint(3)}, 3, true},
		{"uint8", map[string]any{"row": uint8(3)}, 3, true},
		{"uint16", map[string]any{"row": uint16(3)}, 3, true},
		{"uint32", map[string]any{"row": uint32(3)}, 3, true},
		{"uint64", map[string]any{"row": uint64(3)}, 3, true},
		{"float32", map[string]any{"row": float32(3)}, 3, true},
		{"float64", map[string]any{"row": float64(3)}, 3, true},
		{"string", map[string]any{"row": "3"}, 0, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, ok := dataTableMetaInt(testCase.meta, "row")
			if got != testCase.want || ok != testCase.ok {
				t.Errorf("dataTableMetaInt = (%d, %v), want (%d, %v)", got, ok, testCase.want, testCase.ok)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Class metadata, bindings, CSS, registration
// ---------------------------------------------------------------------------

func TestDataTableMetadataAndRegistration(t *testing.T) {
	table := NewDataTable()
	if got := table.DOMCSSTypeName(); got != "DataTable" {
		t.Errorf("DOMCSSTypeName() = %q", got)
	}
	if !strings.Contains(DataTableDefaultCSS, "DataTable {") {
		t.Error("DEFAULT_CSS should target DataTable")
	}
	if !strings.Contains(DataTableDefaultCSS, "&.datatable--fixed-cursor") {
		t.Error("DEFAULT_CSS should include fixed cursor rule")
	}

	components := table.DOMComponentClasses()
	if len(components) != 9 {
		t.Fatalf("component classes = %d, want 9", len(components))
	}
	componentSet := map[string]bool{}
	for _, name := range components {
		componentSet[name] = true
	}
	for _, name := range []string{
		"datatable--cursor",
		"datatable--hover",
		"datatable--fixed",
		"datatable--fixed-cursor",
		"datatable--header",
		"datatable--header-cursor",
		"datatable--header-hover",
		"datatable--odd-row",
		"datatable--even-row",
	} {
		if !componentSet[name] {
			t.Errorf("missing component class %q", name)
		}
	}

	bindings := table.DOMBindings()
	if len(bindings) != 11 {
		t.Fatalf("bindings = %d, want 11", len(bindings))
	}
	wantBindings := []struct {
		key    string
		action string
		desc   string
	}{
		{"enter", "select_cursor", "Select"},
		{"up", "cursor_up", "Cursor up"},
		{"down", "cursor_down", "Cursor down"},
		{"right", "cursor_right", "Cursor right"},
		{"left", "cursor_left", "Cursor left"},
		{"pageup", "page_up", "Page up"},
		{"pagedown", "page_down", "Page down"},
		{"ctrl+home", "scroll_top", "Top"},
		{"ctrl+end", "scroll_bottom", "Bottom"},
		{"home", "scroll_home", "Home"},
		{"end", "scroll_end", "End"},
	}
	for index, want := range wantBindings {
		binding, ok := bindings[index].(txbinding.Binding)
		if !ok {
			t.Fatalf("binding %d is %T, want Binding", index, bindings[index])
		}
		if binding.Key != want.key || binding.Action != want.action || binding.Description != want.desc {
			t.Errorf("binding %d = %+v, want key=%s action=%s description=%s", index, binding, want.key, want.action, want.desc)
		}
		if binding.Show {
			t.Errorf("binding %d should have Show=false", index)
		}
	}

	if !table.AllowFocus() {
		t.Error("DataTable should be focusable")
	}
	if table.AllowSelect() {
		t.Error("DataTable ALLOW_SELECT should be false")
	}
}

func TestDataTableExceptionTypes(t *testing.T) {
	cellErr := NewCellDoesNotExist("cell missing")
	if cellErr.Error() != "cell missing" {
		t.Errorf("CellDoesNotExist.Error() = %q", cellErr.Error())
	}
	rowErr := NewRowDoesNotExist("row missing")
	if rowErr.Error() != "row missing" {
		t.Errorf("RowDoesNotExist.Error() = %q", rowErr.Error())
	}
	columnErr := NewColumnDoesNotExist("column missing")
	if columnErr.Error() != "column missing" {
		t.Errorf("ColumnDoesNotExist.Error() = %q", columnErr.Error())
	}
	duplicateErr := NewDuplicateKey("duplicate")
	if duplicateErr.Error() != "duplicate" {
		t.Errorf("DuplicateKey.Error() = %q", duplicateErr.Error())
	}

	var err error = cellErr
	var cellTarget *CellDoesNotExist
	if !errors.As(err, &cellTarget) || cellTarget != cellErr {
		t.Error("errors.As should match *CellDoesNotExist")
	}
}

// ---------------------------------------------------------------------------
// Data model, metadata and mutation (pure, unmounted)
// ---------------------------------------------------------------------------

func TestDataTableDefaultsAndOptions(t *testing.T) {
	table := NewDataTable()
	if !table.ShowHeader() || !table.ShowRowLabels() || !table.ShowCursor() {
		t.Error("show defaults should be true")
	}
	if table.FixedRows() != 0 || table.FixedColumns() != 0 {
		t.Error("fixed defaults should be 0")
	}
	if table.ZebraStripes() {
		t.Error("zebra_stripes default should be false")
	}
	if table.HeaderHeight() != 1 {
		t.Errorf("header_height default = %d, want 1", table.HeaderHeight())
	}
	if table.CellPadding() != 1 {
		t.Errorf("cell_padding default = %d, want 1", table.CellPadding())
	}
	if table.CursorType() != CursorTypeCell {
		t.Errorf("cursor_type default = %q", table.CursorType())
	}
	if table.CursorCoordinate() != (txgeom.Coordinate{}) || table.HoverCoordinate() != (txgeom.Coordinate{}) {
		t.Error("coordinates should default to (0, 0)")
	}
	if table.CursorForegroundPriority != CursorPriorityCSS {
		t.Errorf("cursor_foreground_priority = %q, want css", table.CursorForegroundPriority)
	}
	if table.CursorBackgroundPriority != CursorPriorityRenderable {
		t.Errorf("cursor_background_priority = %q, want renderable", table.CursorBackgroundPriority)
	}
	if table.HoverRow() != 0 || table.HoverColumn() != 0 || table.CursorRow() != 0 || table.CursorColumn() != 0 {
		t.Error("hover/cursor rows and columns should default to 0")
	}
	if table.RowCount() != 0 || table.ColumnCount() != 0 || table.GetRowCount() != 0 || table.GetColumnCount() != 0 {
		t.Error("counts should default to 0")
	}
	if len(table.Columns()) != 0 || len(table.Rows()) != 0 || len(table.Data()) != 0 {
		t.Error("maps should start empty")
	}

	// Reactive accessor smoke tests (no-op setting the default value).
	if err := table.SetShowHeader(true); err != nil {
		t.Errorf("SetShowHeader: %v", err)
	}
	if !table.ShowHeaderReactive().Get() {
		t.Error("ShowHeaderReactive should expose the value")
	}
	if !table.ShowRowLabelsReactive().Get() || table.FixedRowsReactive().Get() != 0 ||
		table.FixedColumnsReactive().Get() != 0 || table.ZebraStripesReactive().Get() != false ||
		table.HeaderHeightReactive().Get() != 1 || !table.ShowCursorReactive().Get() ||
		table.CursorTypeReactive().Get() != CursorTypeCell || table.CellPaddingReactive().Get() != 1 ||
		table.CursorCoordinateReactive().Get() != (txgeom.Coordinate{}) || table.HoverCoordinateReactive().Get() != (txgeom.Coordinate{}) {
		t.Error("reactive accessors should expose initial values")
	}

	configured := NewDataTable(
		WithDataTableShowHeader(false),
		WithDataTableShowRowLabels(false),
		WithDataTableFixedRows(2),
		WithDataTableFixedColumns(3),
		WithDataTableZebraStripes(true),
		WithDataTableHeaderHeight(4),
		WithDataTableShowCursor(false),
		WithDataTableCursorForegroundPriority(CursorPriorityRenderable),
		WithDataTableCursorBackgroundPriority(CursorPriorityCSS),
		WithDataTableCursorType(CursorTypeRow),
		WithDataTableCellPadding(5),
		WithID("tbl"),
		WithClasses("red bold"),
		WithName("table-name"),
		WithDisabled(true),
	)
	if configured.ShowHeader() || configured.ShowRowLabels() || configured.ShowCursor() {
		t.Error("configured show flags should be false")
	}
	if configured.FixedRows() != 2 || configured.FixedColumns() != 3 || !configured.ZebraStripes() {
		t.Error("configured fixed/zebra values mismatch")
	}
	if configured.HeaderHeight() != 4 || configured.CellPadding() != 5 || configured.CursorType() != CursorTypeRow {
		t.Error("configured header/cursor values mismatch")
	}
	if configured.CursorForegroundPriority != CursorPriorityRenderable || configured.CursorBackgroundPriority != CursorPriorityCSS {
		t.Error("configured cursor priorities mismatch")
	}
	if configured.ID() != "tbl" || configured.Name() != "table-name" || !configured.Disabled() {
		t.Errorf("widget options not applied: id=%q name=%q disabled=%v", configured.ID(), configured.Name(), configured.Disabled())
	}
	if _, ok := configured.Classes()["red"]; !ok {
		t.Error("class red missing")
	}
	if _, ok := configured.Classes()["bold"]; !ok {
		t.Error("class bold missing")
	}
}

func TestDataTableColumnAndRowMetadata(t *testing.T) {
	table := NewDataTable()
	column := &Column{Key: NewColumnKey("c"), Label: richcore.NewText("Label"), Width: 4, ContentWidth: 6, AutoWidth: true}
	if got, want := column.GetRenderWidth(table), 2*table.CellPadding()+6; got != want {
		t.Errorf("auto column render width = %d, want %d", got, want)
	}
	column.AutoWidth = false
	if got, want := column.GetRenderWidth(table), 2*table.CellPadding()+4; got != want {
		t.Errorf("fixed column render width = %d, want %d", got, want)
	}
	if !column.Equal(*column) {
		t.Error("column should equal itself")
	}
	if column.Equal(Column{Key: NewColumnKey("c"), Label: richcore.NewText("Label"), Width: 5, ContentWidth: 6}) {
		t.Error("columns differing by width should not be equal")
	}
	if column.Equal(Column{Key: NewColumnKey("c"), Label: richcore.NewText("Other"), Width: 4, ContentWidth: 6}) {
		t.Error("columns differing by label should not be equal")
	}
	if column.Equal(Column{Key: NewColumnKey("other"), Label: richcore.NewText("Label"), Width: 4, ContentWidth: 6}) {
		t.Error("columns differing by key should not be equal")
	}
	if column.Equal(Column{Key: NewColumnKey("c"), Label: richcore.NewText("Label"), Width: 4, ContentWidth: 7}) {
		t.Error("columns differing by content width should not be equal")
	}
	if column.Equal(Column{Key: NewColumnKey("c"), Label: richcore.NewText("Label"), Width: 4, ContentWidth: 6, AutoWidth: true}) {
		t.Error("columns differing by auto width should not be equal")
	}

	row := Row{Key: NewRowKey("r"), Height: 2, Label: richcore.NewText("L"), AutoHeight: true}
	sameRow := row
	if !row.Equal(sameRow) {
		t.Error("row should equal itself")
	}
	if row.Equal(Row{Key: NewRowKey("r"), Height: 3, Label: richcore.NewText("L"), AutoHeight: true}) {
		t.Error("rows differing by height should not be equal")
	}
	if row.Equal(Row{Key: NewRowKey("r"), Height: 2, Label: richcore.NewText("X"), AutoHeight: true}) {
		t.Error("rows differing by label should not be equal")
	}
	if row.Equal(Row{Key: NewRowKey("x"), Height: 2, Label: richcore.NewText("L"), AutoHeight: true}) {
		t.Error("rows differing by key should not be equal")
	}
	if row.Equal(Row{Key: NewRowKey("r"), Height: 2, Label: richcore.NewText("L"), AutoHeight: false}) {
		t.Error("rows differing by auto height should not be equal")
	}
	if row.Equal(Row{Key: NewRowKey("r"), Height: 2, Label: nil, AutoHeight: true}) {
		t.Error("row with label should not equal row without")
	}
}

func TestDataTableAddColumn(t *testing.T) {
	table := NewDataTable()

	nameKey, err := table.AddColumn("Name")
	if err != nil {
		t.Fatalf("AddColumn: %v", err)
	}
	if nameKey.HasValue() {
		t.Error("auto-generated column key should be anonymous")
	}
	column := table.Columns()[nameKey]
	if column == nil {
		t.Fatal("column not stored")
	}
	if column.Label.Plain() != "Name" {
		t.Errorf("label = %q", column.Label.Plain())
	}
	if column.Width != 4 || column.ContentWidth != 4 || !column.AutoWidth {
		t.Errorf("auto column = %+v, want width/content 4 and auto", column)
	}

	textLabel := richcore.NewText("Ages")
	ageKey, err := table.AddColumn(textLabel, WithDataTableColumnKey("age"), WithDataTableColumnWidth(10))
	if err != nil {
		t.Fatalf("AddColumn explicit: %v", err)
	}
	if !ageKey.Equal("age") {
		t.Errorf("explicit key = %s, want age", ageKey)
	}
	if table.Columns()[ageKey].Label != textLabel {
		t.Error("column label should keep the supplied *Text")
	}
	if table.Columns()[ageKey].Width != 10 || table.Columns()[ageKey].ContentWidth != 4 || table.Columns()[ageKey].AutoWidth {
		t.Errorf("explicit column = %+v", table.Columns()[ageKey])
	}

	if _, err := table.AddColumn("[/]", WithDataTableColumnWidth(3)); err == nil {
		t.Error("expected error for invalid column markup")
	}
	if _, err := table.AddColumn(123); err == nil {
		t.Error("expected error for invalid column label")
	}
	if _, err := table.AddColumn("Duplicate", WithDataTableColumnKey("age")); err == nil {
		t.Error("expected DuplicateKey error")
	} else {
		var duplicate *DuplicateKey
		if !errors.As(err, &duplicate) {
			t.Errorf("error type = %T, want *DuplicateKey", err)
		}
		if !strings.Contains(err.Error(), "age") {
			t.Errorf("duplicate key error should mention key: %q", err.Error())
		}
	}

	if len(table.Columns()) != 2 || table.ColumnCount() != 2 || table.GetColumnCount() != 2 {
		t.Errorf("column count = %d, want 2", len(table.Columns()))
	}
	ordered := table.OrderedColumns()
	if len(ordered) != 2 || ordered[0].Key != nameKey || ordered[1].Key != ageKey {
		t.Errorf("ordered columns mismatch: %+v", ordered)
	}
}

func TestDataTableAddColumnDefaultAndExistingRows(t *testing.T) {
	table := NewDataTable()
	keyA, err := table.AddColumn("A", WithDataTableColumnKey("A"))
	if err != nil {
		t.Fatalf("AddColumn A: %v", err)
	}
	rowKey, err := table.AddRow([]any{"x"}, WithDataTableRowKey("r1"))
	if err != nil {
		t.Fatalf("AddRow: %v", err)
	}
	updatedBefore := table.updateCount
	if !table.requireUpdateDimensions {
		t.Error("AddRow should set requireUpdateDimensions")
	}

	keyB, err := table.AddColumn("B", WithDataTableColumnKey("B"), WithDataTableColumnDefault("default"))
	if err != nil {
		t.Fatalf("AddColumn B: %v", err)
	}
	value, err := table.GetCell(rowKey, keyB)
	if err != nil {
		t.Fatalf("GetCell: %v", err)
	}
	if value != "default" {
		t.Errorf("default cell value = %#v, want default", value)
	}
	if table.updateCount != updatedBefore+1 {
		t.Errorf("updateCount = %d, want %d", table.updateCount, updatedBefore+1)
	}
	if _, ok := table.updatedCells[NewCellKey(rowKey, keyB)]; !ok {
		t.Error("new column should mark existing cells as updated")
	}
	if !table.requireUpdateDimensions {
		t.Error("AddColumn should require dimension update")
	}
	if colA := table.Columns()[keyA]; colA == nil {
		t.Error("column A missing")
	}
}

func TestDataTableAddColumnsVariants(t *testing.T) {
	table := NewDataTable()
	str := "dynamic"
	keys, err := table.AddColumns(
		"Plain",
		richcore.NewText("Rich"),
		[2]string{"Tuple", "tuple_key"},
		[2]any{"TupleStr", "tuple_str_key"},
		[2]any{"TupleNil", nil},
		[2]any{"TuplePtr", &str},
		[2]any{"TupleOther", 42},
		DataTableColumnSpec{Label: "Spec", Key: func() *string { k := "spec_key"; return &k }()},
		DataTableColumnSpec{Label: "SpecNoKey"},
	)
	if err != nil {
		t.Fatalf("AddColumns: %v", err)
	}
	if len(keys) != 9 {
		t.Fatalf("len(keys) = %d, want 9", len(keys))
	}
	if !keys[2].Equal("tuple_key") || !keys[3].Equal("tuple_str_key") || !keys[5].Equal("dynamic") || !keys[6].Equal("42") || !keys[7].Equal("spec_key") {
		t.Errorf("unexpected keys: %v", keys)
	}
	if keys[0].HasValue() || keys[1].HasValue() || keys[4].HasValue() || keys[8].HasValue() {
		t.Errorf("auto-generated keys should be anonymous: %v", keys)
	}
	labels := make([]string, 0, len(table.OrderedColumns()))
	for _, column := range table.OrderedColumns() {
		labels = append(labels, column.Label.Plain())
	}
	wantLabels := []string{"Plain", "Rich", "Tuple", "TupleStr", "TupleNil", "TuplePtr", "TupleOther", "Spec", "SpecNoKey"}
	if !dtEqualStrings(labels, wantLabels) {
		t.Errorf("labels = %v, want %v", labels, wantLabels)
	}

	partialKeys, err := table.AddColumns("Another", [2]string{"Dup", "tuple_key"})
	if err == nil {
		t.Fatal("expected duplicate key error")
	}
	if len(partialKeys) != 1 {
		t.Errorf("partial keys = %d, want 1 before failure", len(partialKeys))
	}
	var duplicate *DuplicateKey
	if !errors.As(err, &duplicate) {
		t.Errorf("error type = %T, want *DuplicateKey", err)
	}
}

func TestDataTableAddRowAndRows(t *testing.T) {
	table := NewDataTable()
	colA, err := table.AddColumn("A", WithDataTableColumnKey("A"))
	if err != nil {
		t.Fatalf("AddColumn A: %v", err)
	}
	colB, err := table.AddColumn("B", WithDataTableColumnKey("B"))
	if err != nil {
		t.Fatalf("AddColumn B: %v", err)
	}

	rowKey, err := table.AddRow([]any{"x", "y"}, WithDataTableRowKey("r1"))
	if err != nil {
		t.Fatalf("AddRow: %v", err)
	}
	if !rowKey.Equal("r1") {
		t.Errorf("row key = %s", rowKey)
	}
	if table.RowCount() != 1 || table.GetRowCount() != 1 {
		t.Errorf("row count = %d", table.RowCount())
	}
	row := table.Rows()[rowKey]
	if row == nil || row.Height != 1 || row.AutoHeight || row.Label != nil {
		t.Errorf("row metadata = %+v", row)
	}
	if _, ok := table.newRows[rowKey]; !ok {
		t.Error("new row should be tracked in newRows")
	}
	if !table.requireUpdateDimensions {
		t.Error("AddRow should require dimension update")
	}
	if len(table.Data()[rowKey]) != 2 {
		t.Error("row data should contain both columns")
	}
	if value, _ := table.GetCell(rowKey, colA); value != "x" {
		t.Errorf("cell A = %#v", value)
	}
	if value, _ := table.GetCell(rowKey, colB); value != "y" {
		t.Errorf("cell B = %#v", value)
	}

	// Missing cells become nil, too many values is an error.
	shortKey, err := table.AddRow([]any{"only"})
	if err != nil {
		t.Fatalf("AddRow short: %v", err)
	}
	if value, callErr := table.GetCell(shortKey, colB); callErr != nil || value != nil {
		t.Errorf("missing cell = (%#v, %v), want (nil, nil)", value, callErr)
	}
	if _, callErr := table.AddRow([]any{"a", "b", "c"}); callErr == nil {
		t.Error("expected error for too many values")
	} else if !strings.Contains(callErr.Error(), "More values provided than there are columns.") {
		t.Errorf("unexpected error: %v", callErr)
	}

	// Duplicate keys.
	if _, callErr := table.AddRow([]any{"z"}, WithDataTableRowKey("r1")); callErr == nil {
		t.Error("expected duplicate row key error")
	} else {
		var duplicate *DuplicateKey
		if !errors.As(callErr, &duplicate) {
			t.Errorf("error type = %T, want *DuplicateKey", callErr)
		}
	}

	// Row options.
	height := 3
	textLabel := richcore.NewText("Label")
	rowWithOptions, err := table.AddRow([]any{"a", "b"},
		WithDataTableRowKey("r2"),
		WithDataTableRowHeightPtr(&height),
		WithDataTableRowLabel(textLabel),
	)
	if err != nil {
		t.Fatalf("AddRow options: %v", err)
	}
	meta := table.Rows()[rowWithOptions]
	if meta.Height != 3 || meta.AutoHeight || meta.Label != textLabel {
		t.Errorf("row options metadata = %+v", meta)
	}

	autoRow, err := table.AddRow([]any{"auto"},
		WithDataTableRowKey("auto"),
		WithDataTableRowHeightPtr(nil),
		WithDataTableRowLabel("[bold]Markup[/]"),
	)
	if err != nil {
		t.Fatalf("AddRow auto: %v", err)
	}
	if meta := table.Rows()[autoRow]; meta.Height != 0 || !meta.AutoHeight || meta.Label.Plain() != "Markup" {
		t.Errorf("auto row metadata = %+v", meta)
	}

	autoRow2, err := table.AddRow([]any{"auto2"}, WithDataTableRowHeight(5), WithDataTableRowAutoHeight())
	if err != nil {
		t.Fatalf("AddRow auto height option: %v", err)
	}
	if meta := table.Rows()[autoRow2]; meta.Height != 0 || !meta.AutoHeight {
		t.Errorf("WithDataTableRowAutoHeight metadata = %+v", meta)
	}

	explicitZero, err := table.AddRow([]any{"zero"}, WithDataTableRowHeight(0))
	if err != nil {
		t.Fatalf("AddRow zero height: %v", err)
	}
	if meta := table.Rows()[explicitZero]; meta.Height != 0 || meta.AutoHeight {
		t.Errorf("explicit zero height metadata = %+v", meta)
	}

	if _, callErr := table.AddRow([]any{"x"}, WithDataTableRowLabel(123)); callErr == nil {
		t.Error("expected error for invalid row label type")
	}
	if _, callErr := table.AddRow([]any{"x"}, WithDataTableRowLabel("[/]")); callErr == nil {
		t.Error("expected error for invalid row label markup")
	}

	// AddRows.
	keys, err := table.AddRows([][]any{{"1", "2"}, {"3", "4"}})
	if err != nil {
		t.Fatalf("AddRows: %v", err)
	}
	if len(keys) != 2 {
		t.Fatalf("AddRows keys = %d, want 2", len(keys))
	}
	if value, _ := table.GetCell(keys[1], colA); value != "3" {
		t.Errorf("second added row A = %#v, want 3", value)
	}
	partial, err := table.AddRows([][]any{{"5", "6"}, {"7", "8", "9"}})
	if err == nil {
		t.Fatal("expected AddRows error for too many values")
	}
	if len(partial) != 1 {
		t.Errorf("partial AddRows keys = %d, want 1", len(partial))
	}

	if got := table.OrderedRows(); len(got) != table.RowCount() {
		t.Errorf("OrderedRows len = %d, want %d", len(got), table.RowCount())
	}
}

func TestDataTableGettersAndCoordinates(t *testing.T) {
	table := NewDataTable()
	keyA, err := table.AddColumn("A", WithDataTableColumnKey("A"))
	if err != nil {
		t.Fatalf("AddColumn: %v", err)
	}
	keyB, err := table.AddColumn("B", WithDataTableColumnKey("B"))
	if err != nil {
		t.Fatalf("AddColumn: %v", err)
	}
	row1, err := table.AddRow([]any{"a1", "b1"}, WithDataTableRowKey("r1"))
	if err != nil {
		t.Fatalf("AddRow: %v", err)
	}
	row2, err := table.AddRow([]any{"a2", "b2"}, WithDataTableRowKey("r2"))
	if err != nil {
		t.Fatalf("AddRow: %v", err)
	}

	value, err := table.GetCellAt(txgeom.Coordinate{Row: 1, Column: 0})
	if err != nil || value != "a2" {
		t.Errorf("GetCellAt = (%#v, %v)", value, err)
	}
	if _, callErr := table.GetCellAt(txgeom.Coordinate{Row: 10, Column: 0}); callErr == nil {
		t.Error("expected CellDoesNotExist for invalid coordinate")
	} else {
		var cellErr *CellDoesNotExist
		if !errors.As(callErr, &cellErr) {
			t.Errorf("error type = %T, want *CellDoesNotExist", callErr)
		}
	}
	if _, callErr := table.GetCell("missing", "A"); callErr == nil {
		t.Error("expected CellDoesNotExist for missing row")
	}
	if _, callErr := table.GetCell("r1", "missing"); callErr == nil {
		t.Error("expected CellDoesNotExist for missing column")
	}

	coord, err := table.GetCellCoordinate("r2", "B")
	if err != nil || coord != (txgeom.Coordinate{Row: 1, Column: 1}) {
		t.Errorf("GetCellCoordinate = (%+v, %v)", coord, err)
	}
	if _, callErr := table.GetCellCoordinate("missing", "A"); callErr == nil {
		t.Error("expected error for missing row coordinate")
	}
	if _, callErr := table.GetCellCoordinate("r1", "missing"); callErr == nil {
		t.Error("expected error for missing column coordinate")
	}

	rowValues, err := table.GetRow("r1")
	if err != nil || !dtEqualAny(rowValues, []any{"a1", "b1"}) {
		t.Errorf("GetRow = (%v, %v)", rowValues, err)
	}
	rowAt, err := table.GetRowAt(1)
	if err != nil || !dtEqualAny(rowAt, []any{"a2", "b2"}) {
		t.Errorf("GetRowAt = (%v, %v)", rowAt, err)
	}
	if _, callErr := table.GetRowAt(-1); callErr == nil {
		t.Error("expected error for negative row index")
	} else {
		var rowErr *RowDoesNotExist
		if !errors.As(callErr, &rowErr) {
			t.Errorf("error type = %T, want *RowDoesNotExist", callErr)
		}
	}
	if _, callErr := table.GetRowAt(2); callErr == nil {
		t.Error("expected error for out-of-range row index")
	}
	if _, callErr := table.GetRow("missing"); callErr == nil {
		t.Error("expected error for missing row")
	}

	columnValues, err := table.GetColumn("B")
	if err != nil || !dtEqualAny(columnValues, []any{"b1", "b2"}) {
		t.Errorf("GetColumn = (%v, %v)", columnValues, err)
	}
	columnAt, err := table.GetColumnAt(0)
	if err != nil || !dtEqualAny(columnAt, []any{"a1", "a2"}) {
		t.Errorf("GetColumnAt = (%v, %v)", columnAt, err)
	}
	if _, callErr := table.GetColumnAt(-1); callErr == nil {
		t.Error("expected error for negative column index")
	} else {
		var columnErr *ColumnDoesNotExist
		if !errors.As(callErr, &columnErr) {
			t.Errorf("error type = %T, want *ColumnDoesNotExist", callErr)
		}
	}
	if _, callErr := table.GetColumnAt(2); callErr == nil {
		t.Error("expected error for out-of-range column index")
	}
	if _, callErr := table.GetColumn("missing"); callErr == nil {
		t.Error("expected error for missing column")
	}

	rowIndex, err := table.GetRowIndex("r2")
	if err != nil || rowIndex != 1 {
		t.Errorf("GetRowIndex = (%d, %v)", rowIndex, err)
	}
	if _, callErr := table.GetRowIndex("missing"); callErr == nil {
		t.Error("expected RowDoesNotExist for missing row index")
	} else {
		var rowErr *RowDoesNotExist
		if !errors.As(callErr, &rowErr) {
			t.Errorf("error type = %T, want *RowDoesNotExist", callErr)
		}
	}
	columnIndex, err := table.GetColumnIndex("B")
	if err != nil || columnIndex != 1 {
		t.Errorf("GetColumnIndex = (%d, %v)", columnIndex, err)
	}
	if _, callErr := table.GetColumnIndex("missing"); callErr == nil {
		t.Error("expected ColumnDoesNotExist for missing column index")
	} else {
		var columnErr *ColumnDoesNotExist
		if !errors.As(callErr, &columnErr) {
			t.Errorf("error type = %T, want *ColumnDoesNotExist", callErr)
		}
	}

	cellKey, err := table.CoordinateToCellKey(txgeom.Coordinate{Row: 1, Column: 0})
	if err != nil || cellKey.RowKey != row2 || cellKey.ColumnKey != keyA {
		t.Errorf("CoordinateToCellKey = (%+v, %v)", cellKey, err)
	}
	if _, err := table.CoordinateToCellKey(txgeom.Coordinate{Row: 5, Column: 0}); err == nil {
		t.Error("expected CellDoesNotExist for invalid coordinate key")
	}
	if got, ok := table.rowLocations.GetKey(0); !ok || got != row1 {
		t.Errorf("row location 0 = (%v, %v)", got, ok)
	}
	if got, ok := table.columnLocations.GetKey(1); !ok || got != keyB {
		t.Errorf("column location 1 = (%v, %v)", got, ok)
	}

	validCases := []struct {
		row, column int
		validRow    bool
		validColumn bool
		validCoord  bool
	}{
		{0, 0, true, true, true},
		{1, 1, true, true, true},
		{-1, 0, false, true, false},
		{2, 0, false, true, false},
		{0, -1, true, false, false},
		{0, 2, true, false, false},
	}
	for _, testCase := range validCases {
		coord := txgeom.Coordinate{Row: testCase.row, Column: testCase.column}
		if got := table.IsValidRowIndex(testCase.row); got != testCase.validRow {
			t.Errorf("IsValidRowIndex(%d) = %v, want %v", testCase.row, got, testCase.validRow)
		}
		if got := table.IsValidColumnIndex(testCase.column); got != testCase.validColumn {
			t.Errorf("IsValidColumnIndex(%d) = %v, want %v", testCase.column, got, testCase.validColumn)
		}
		if got := table.IsValidCoordinate(coord); got != testCase.validCoord {
			t.Errorf("IsValidCoordinate(%+v) = %v, want %v", coord, got, testCase.validCoord)
		}
	}

	if got := table.GetRowHeight(row1); got != 1 {
		t.Errorf("GetRowHeight = %d, want 1", got)
	}
	if got := table.GetRowHeight(table.headerRowKey); got != table.HeaderHeight() {
		t.Errorf("GetRowHeight(header) = %d, want %d", got, table.HeaderHeight())
	}
	if got := table.GetRowHeight(NewRowKey("missing")); got != 0 {
		t.Errorf("GetRowHeight(missing) = %d, want 0", got)
	}

	// Refresh helpers return the table and ignore invalid coordinates.
	if got := table.RefreshCoordinate(txgeom.Coordinate{Row: 0, Column: 0}); got != table {
		t.Error("RefreshCoordinate should return the table")
	}
	if got := table.RefreshCoordinate(txgeom.Coordinate{Row: 99, Column: 0}); got != table {
		t.Error("RefreshCoordinate invalid should return the table")
	}
	if got := table.RefreshRow(0); got != table {
		t.Error("RefreshRow(0) should return table")
	}
	if got := table.RefreshRow(99); got != table {
		t.Error("RefreshRow invalid should return table")
	}
	if got := table.RefreshColumn(0); got != table {
		t.Error("RefreshColumn(0) should return table")
	}
	if got := table.RefreshColumn(99); got != table {
		t.Error("RefreshColumn invalid should return table")
	}
}

func dtEqualAny(a, b []any) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

func TestDataTableUpdateCell(t *testing.T) {
	table := NewDataTable()
	keyA, err := table.AddColumn("A", WithDataTableColumnKey("A"))
	if err != nil {
		t.Fatalf("AddColumn: %v", err)
	}
	rowKey, err := table.AddRow([]any{"old"}, WithDataTableRowKey("r1"))
	if err != nil {
		t.Fatalf("AddRow: %v", err)
	}
	beforeUpdateCount := table.updateCount
	beforeRequire := table.requireUpdateDimensions

	if err := table.UpdateCell("r1", "A", "new"); err != nil {
		t.Fatalf("UpdateCell: %v", err)
	}
	if value, _ := table.GetCell(rowKey, keyA); value != "new" {
		t.Errorf("cell value = %#v, want new", value)
	}
	if table.updateCount != beforeUpdateCount+1 {
		t.Errorf("updateCount = %d, want %d", table.updateCount, beforeUpdateCount+1)
	}
	if table.requireUpdateDimensions != beforeRequire {
		t.Error("UpdateCell without update_width should not require dimensions")
	}

	table.requireUpdateDimensions = false
	if err := table.UpdateCell("r1", "A", "wider", WithDataTableCellUpdateWidth(true)); err != nil {
		t.Fatalf("UpdateCell update width: %v", err)
	}
	if !table.requireUpdateDimensions {
		t.Error("UpdateCell update_width should require dimensions")
	}
	if _, ok := table.updatedCells[NewCellKey(rowKey, keyA)]; !ok {
		t.Error("UpdateCell update_width should add updated cell")
	}

	if err := table.UpdateCell("missing", "A", "x"); err == nil {
		t.Error("expected error for missing row")
	} else {
		var cellErr *CellDoesNotExist
		if !errors.As(err, &cellErr) {
			t.Errorf("error type = %T, want *CellDoesNotExist", err)
		}
	}
	if err := table.UpdateCell("r1", "missing", "x"); err == nil {
		t.Error("expected error for missing column")
	}

	if err := table.UpdateCellAt(txgeom.Coordinate{Row: 0, Column: 0}, "at"); err != nil {
		t.Fatalf("UpdateCellAt: %v", err)
	}
	if value, _ := table.GetCellAt(txgeom.Coordinate{Row: 0, Column: 0}); value != "at" {
		t.Errorf("cell at (0,0) = %#v, want at", value)
	}
	if err := table.UpdateCellAt(txgeom.Coordinate{Row: 5, Column: 5}, "x"); err == nil {
		t.Error("expected error for invalid UpdateCellAt coordinate")
	}
}

func TestDataTableRemoveRowAndColumn(t *testing.T) {
	table := NewDataTable()
	keyA, err := table.AddColumn("A", WithDataTableColumnKey("A"))
	if err != nil {
		t.Fatalf("AddColumn A: %v", err)
	}
	keyB, err := table.AddColumn("B", WithDataTableColumnKey("B"))
	if err != nil {
		t.Fatalf("AddColumn B: %v", err)
	}
	keyC, err := table.AddColumn("C", WithDataTableColumnKey("C"))
	if err != nil {
		t.Fatalf("AddColumn C: %v", err)
	}
	row0, err := table.AddRow([]any{"a0", "b0", "c0"}, WithDataTableRowKey("r0"))
	if err != nil {
		t.Fatalf("AddRow: %v", err)
	}
	row1, err := table.AddRow([]any{"a1", "b1", "c1"}, WithDataTableRowKey("r1"))
	if err != nil {
		t.Fatalf("AddRow: %v", err)
	}
	row2, err := table.AddRow([]any{"a2", "b2", "c2"}, WithDataTableRowKey("r2"))
	if err != nil {
		t.Fatalf("AddRow: %v", err)
	}

	beforeUpdateCount := table.updateCount
	if err := table.RemoveRow("r1"); err != nil {
		t.Fatalf("RemoveRow: %v", err)
	}
	if table.RowCount() != 2 {
		t.Errorf("row count after remove = %d, want 2", table.RowCount())
	}
	if table.updateCount != beforeUpdateCount+1 {
		t.Errorf("updateCount after RemoveRow = %d", table.updateCount)
	}
	if _, ok := table.Rows()[row1]; ok {
		t.Error("removed row metadata still present")
	}
	if _, ok := table.Data()[row1]; ok {
		t.Error("removed row data still present")
	}
	if idx, _ := table.GetRowIndex(row0); idx != 0 {
		t.Errorf("row0 index = %d, want 0", idx)
	}
	if idx, _ := table.GetRowIndex(row2); idx != 1 {
		t.Errorf("row2 index = %d, want 1", idx)
	}
	if _, ok := table.rowLocations.GetKey(2); ok {
		t.Error("stale row index 2 should have been removed")
	}

	if err := table.RemoveRow("missing"); err == nil {
		t.Error("expected RowDoesNotExist")
	} else {
		var rowErr *RowDoesNotExist
		if !errors.As(err, &rowErr) {
			t.Errorf("error type = %T, want *RowDoesNotExist", err)
		}
	}

	// Removing a column shifts subsequent columns.
	beforeUpdateCount = table.updateCount
	if err := table.RemoveColumn("B"); err != nil {
		t.Fatalf("RemoveColumn: %v", err)
	}
	if table.ColumnCount() != 2 {
		t.Errorf("column count after remove = %d, want 2", table.ColumnCount())
	}
	if table.updateCount != beforeUpdateCount+1 {
		t.Errorf("updateCount after RemoveColumn = %d", table.updateCount)
	}
	if _, ok := table.Columns()[keyB]; ok {
		t.Error("removed column metadata still present")
	}
	if idx, _ := table.GetColumnIndex(keyA); idx != 0 {
		t.Errorf("column A index = %d, want 0", idx)
	}
	if idx, _ := table.GetColumnIndex(keyC); idx != 1 {
		t.Errorf("column C index = %d, want 1", idx)
	}
	if _, ok := table.Data()[row2][keyB]; ok {
		t.Error("removed column cell still present")
	}
	if err := table.RemoveColumn("missing"); err == nil {
		t.Error("expected ColumnDoesNotExist")
	} else {
		var columnErr *ColumnDoesNotExist
		if !errors.As(err, &columnErr) {
			t.Errorf("error type = %T, want *ColumnDoesNotExist", err)
		}
	}
}

func TestDataTableClear(t *testing.T) {
	table := NewDataTable()
	colA, err := table.AddColumn("A", WithDataTableColumnKey("A"))
	if err != nil {
		t.Fatalf("AddColumn A: %v", err)
	}
	if _, err = table.AddColumn("B", WithDataTableColumnKey("B")); err != nil {
		t.Fatalf("AddColumn B: %v", err)
	}
	rowKey, err := table.AddRow([]any{"x", "y"}, WithDataTableRowKey("R1"))
	if err != nil {
		t.Fatalf("AddRow: %v", err)
	}
	if err := table.UpdateCell("R1", "A", "z", WithDataTableCellUpdateWidth(true)); err != nil {
		t.Fatalf("UpdateCell: %v", err)
	}
	if err := table.SetCursorCoordinate(txgeom.Coordinate{Row: 0, Column: 1}); err != nil {
		t.Errorf("SetCursorCoordinate: %v", err)
	}
	table.showHoverCursor = true
	_ = table.SetHoverCoordinate(txgeom.Coordinate{Row: 0, Column: 1})

	result := table.Clear()
	if result != table {
		t.Error("Clear should return the table")
	}
	if table.RowCount() != 0 || len(table.Data()) != 0 {
		t.Error("Clear should remove rows and data")
	}
	if table.ColumnCount() != 2 {
		t.Errorf("Clear() should keep columns, got %d", table.ColumnCount())
	}
	if table.CursorCoordinate() != (txgeom.Coordinate{}) || table.HoverCoordinate() != (txgeom.Coordinate{}) {
		t.Error("Clear should reset cursor and hover coordinates")
	}
	if table.ScrollX() != 0 || table.ScrollY() != 0 || table.ScrollTargetX() != 0 || table.ScrollTargetY() != 0 {
		t.Error("Clear should reset scroll offsets/targets")
	}
	if !table.requireUpdateDimensions {
		t.Error("Clear should require dimension update")
	}
	if table.labelledRowExists {
		t.Error("Clear should reset labelledRowExists")
	}
	if table.labelColumn == nil || table.labelColumn.ContentWidth != 0 {
		t.Errorf("Clear should reset label column: %+v", table.labelColumn)
	}
	if len(table.offsetCache.Keys()) != 0 || len(table.orderedRowCache.Keys()) != 0 {
		t.Error("Clear should clear offset/ordered row caches")
	}
	_ = colA
	_ = rowKey

	// Keys can be reused after clear.
	if _, err := table.AddRow([]any{"new", "row"}, WithDataTableRowKey("R1")); err != nil {
		t.Errorf("reuse row key after clear: %v", err)
	}
	if value, _ := table.GetRow("R1"); !dtEqualAny(value, []any{"new", "row"}) {
		t.Errorf("new row = %v", value)
	}

	table.Clear(true)
	if table.ColumnCount() != 0 || len(table.Data()) != 0 {
		t.Error("Clear(true) should clear columns")
	}
	if _, err := table.AddColumn("C", WithDataTableColumnKey("A")); err != nil {
		t.Errorf("reuse column key after clear(columns=True): %v", err)
	}
}

func TestDataTableMessageTypes(t *testing.T) {
	table := NewDataTable()
	rowKey := NewRowKey("r")
	columnKey := NewColumnKey("c")
	cellKey := NewCellKey(rowKey, columnKey)
	coord := txgeom.Coordinate{Row: 1, Column: 2}
	label := richcore.NewText("Label")

	cellHighlighted := NewDataTableCellHighlighted(table, "value", coord, cellKey)
	if cellHighlighted.Control() != table || cellHighlighted.Value != "value" ||
		cellHighlighted.Coordinate != coord || cellHighlighted.CellKey != cellKey {
		t.Errorf("CellHighlighted fields mismatch: %+v", cellHighlighted)
	}
	if got := cellHighlighted.String(); !strings.Contains(got, "CellHighlighted") || !strings.Contains(got, "value") {
		t.Errorf("CellHighlighted.String() = %q", got)
	}

	cellSelected := NewDataTableCellSelected(table, "value", coord, cellKey)
	if cellSelected.Control() != table || cellSelected.Value != "value" ||
		cellSelected.Coordinate != coord || cellSelected.CellKey != cellKey {
		t.Errorf("CellSelected fields mismatch: %+v", cellSelected)
	}
	if got := cellSelected.String(); !strings.Contains(got, "CellSelected") {
		t.Errorf("CellSelected.String() = %q", got)
	}

	rowHighlighted := NewDataTableRowHighlighted(table, 3, rowKey)
	if rowHighlighted.Control() != table || rowHighlighted.CursorRow != 3 || rowHighlighted.RowKey != rowKey {
		t.Errorf("RowHighlighted fields mismatch: %+v", rowHighlighted)
	}
	if got := rowHighlighted.String(); !strings.Contains(got, "RowHighlighted") {
		t.Errorf("RowHighlighted.String() = %q", got)
	}

	rowSelected := NewDataTableRowSelected(table, 4, rowKey)
	if rowSelected.Control() != table || rowSelected.CursorRow != 4 || rowSelected.RowKey != rowKey {
		t.Errorf("RowSelected fields mismatch: %+v", rowSelected)
	}
	if got := rowSelected.String(); !strings.Contains(got, "RowSelected") {
		t.Errorf("RowSelected.String() = %q", got)
	}

	columnHighlighted := NewDataTableColumnHighlighted(table, 5, columnKey)
	if columnHighlighted.Control() != table || columnHighlighted.CursorColumn != 5 || columnHighlighted.ColumnKey != columnKey {
		t.Errorf("ColumnHighlighted fields mismatch: %+v", columnHighlighted)
	}
	if got := columnHighlighted.String(); !strings.Contains(got, "ColumnHighlighted") {
		t.Errorf("ColumnHighlighted.String() = %q", got)
	}

	columnSelected := NewDataTableColumnSelected(table, 6, columnKey)
	if columnSelected.Control() != table || columnSelected.CursorColumn != 6 || columnSelected.ColumnKey != columnKey {
		t.Errorf("ColumnSelected fields mismatch: %+v", columnSelected)
	}
	if got := columnSelected.String(); !strings.Contains(got, "ColumnSelected") {
		t.Errorf("ColumnSelected.String() = %q", got)
	}

	headerSelected := NewDataTableHeaderSelected(table, columnKey, 2, label)
	if headerSelected.Control() != table || headerSelected.ColumnKey != columnKey ||
		headerSelected.ColumnIndex != 2 || headerSelected.Label != label {
		t.Errorf("HeaderSelected fields mismatch: %+v", headerSelected)
	}
	if got := headerSelected.String(); !strings.Contains(got, "HeaderSelected") || !strings.Contains(got, "Label") {
		t.Errorf("HeaderSelected.String() = %q", got)
	}
	nilHeader := NewDataTableHeaderSelected(table, columnKey, -1, nil)
	if got := nilHeader.String(); !strings.Contains(got, "label=''") {
		t.Errorf("nil HeaderSelected label String() = %q", got)
	}

	rowLabelSelected := NewDataTableRowLabelSelected(table, rowKey, 1, label)
	if rowLabelSelected.Control() != table || rowLabelSelected.RowKey != rowKey ||
		rowLabelSelected.RowIndex != 1 || rowLabelSelected.Label != label {
		t.Errorf("RowLabelSelected fields mismatch: %+v", rowLabelSelected)
	}
	if got := rowLabelSelected.String(); !strings.Contains(got, "RowLabelSelected") || !strings.Contains(got, "Label") {
		t.Errorf("RowLabelSelected.String() = %q", got)
	}
	nilRowLabel := NewDataTableRowLabelSelected(table, rowKey, -1, nil)
	if got := nilRowLabel.String(); !strings.Contains(got, "label=''") {
		t.Errorf("nil RowLabelSelected label String() = %q", got)
	}
}

// ---------------------------------------------------------------------------
// Sorting
// ---------------------------------------------------------------------------

func TestDataTableSort(t *testing.T) {
	newTable := func() (*DataTable, ColumnKey, ColumnKey, ColumnKey, RowKey, RowKey, RowKey) {
		table := NewDataTable()
		a, err := table.AddColumn("A", WithDataTableColumnKey("A"))
		if err != nil {
			t.Fatalf("AddColumn A: %v", err)
		}
		b, err := table.AddColumn("B", WithDataTableColumnKey("B"))
		if err != nil {
			t.Fatalf("AddColumn B: %v", err)
		}
		c, err := table.AddColumn("C", WithDataTableColumnKey("C"))
		if err != nil {
			t.Fatalf("AddColumn C: %v", err)
		}
		r1, _ := table.AddRow([]any{1, 3, 8}, WithDataTableRowKey("r1"))
		r2, _ := table.AddRow([]any{2, 9, 5}, WithDataTableRowKey("r2"))
		r3, _ := table.AddRow([]any{1, 1, 9}, WithDataTableRowKey("r3"))
		return table, a, b, c, r1, r2, r3
	}

	t.Run("single column and key access", func(t *testing.T) {
		table, a, _, _, r1, r2, r3 := newTable()
		beforeUpdate := table.updateCount
		result := table.Sort([]any{a})
		if result != table {
			t.Error("Sort should return the table")
		}
		if table.updateCount != beforeUpdate+1 {
			t.Errorf("updateCount = %d, want %d", table.updateCount, beforeUpdate+1)
		}
		rows := make([]RowKey, 0, len(table.OrderedRows()))
		for _, row := range table.OrderedRows() {
			rows = append(rows, row.Key)
		}
		// A values: r1=1, r2=2, r3=1; stable sort keeps r1 before r3.
		if rows[0] != r1 || rows[1] != r3 || rows[2] != r2 {
			t.Errorf("ordered rows = %v", rows)
		}
		// Keys still refer to the same cells.
		if value, _ := table.GetCell(r1, a); value != 1 {
			t.Errorf("GetCell(r1, A) = %v, want 1", value)
		}
		if value, _ := table.GetCell(r2, a); value != 2 {
			t.Errorf("GetCell(r2, A) = %v, want 2", value)
		}
		if value, _ := table.GetCell(r3, a); value != 1 {
			t.Errorf("GetCell(r3, A) = %v, want 1", value)
		}
		if value, _ := table.GetCellAt(txgeom.Coordinate{Row: 0, Column: 0}); value != 1 {
			t.Errorf("cell at (0,0) = %v, want 1", value)
		}
		if value, _ := table.GetCellAt(txgeom.Coordinate{Row: 2, Column: 0}); value != 2 {
			t.Errorf("cell at (2,0) = %v, want 2", value)
		}
		if idx, _ := table.GetRowIndex(r2); idx != 2 {
			t.Errorf("GetRowIndex(r2) = %d, want 2", idx)
		}
	})

	t.Run("single column reverse", func(t *testing.T) {
		table, a, _, _, r1, r2, r3 := newTable()
		table.Sort([]any{a}, WithDataTableSortReverse(true))
		rows := table.OrderedRows()
		// Equal keys keep their original relative order when reversed.
		if rows[0].Key != r2 || rows[1].Key != r1 || rows[2].Key != r3 {
			t.Errorf("reverse ordered rows = %v", []RowKey{rows[0].Key, rows[1].Key, rows[2].Key})
		}
		if value, _ := table.GetCellAt(txgeom.Coordinate{Row: 0, Column: 0}); value != 2 {
			t.Errorf("cell at (0,0) = %v, want 2", value)
		}
	})

	t.Run("all columns no key", func(t *testing.T) {
		table, _, _, _, _, _, _ := newTable()
		table.Sort(nil)
		assertRows := func(want [][]any) {
			t.Helper()
			for index, wantRow := range want {
				got, err := table.GetRowAt(index)
				if err != nil {
					t.Fatalf("GetRowAt(%d): %v", index, err)
				}
				if !dtEqualAny(got, wantRow) {
					t.Errorf("row %d = %v, want %v", index, got, wantRow)
				}
			}
		}
		assertRows([][]any{{1, 1, 9}, {1, 3, 8}, {2, 9, 5}})
		table.Sort(nil, WithDataTableSortReverse(true))
		assertRows([][]any{{2, 9, 5}, {1, 3, 8}, {1, 1, 9}})
	})

	t.Run("multiple columns no key", func(t *testing.T) {
		table, a, b, c, _, _, _ := newTable()
		assertRows := func(want [][]any) {
			t.Helper()
			for index, wantRow := range want {
				got, _ := table.GetRowAt(index)
				if !dtEqualAny(got, wantRow) {
					t.Errorf("row %d = %v, want %v", index, got, wantRow)
				}
			}
		}
		table.Sort([]any{a, b, c})
		assertRows([][]any{{1, 1, 9}, {1, 3, 8}, {2, 9, 5}})

		table.Sort([]any{a, c, b})
		assertRows([][]any{{1, 3, 8}, {1, 1, 9}, {2, 9, 5}})

		table.Sort([]any{c, a, b}, WithDataTableSortReverse(true))
		assertRows([][]any{{1, 1, 9}, {1, 3, 8}, {2, 9, 5}})

		table.Sort([]any{a, c})
		assertRows([][]any{{1, 3, 8}, {1, 1, 9}, {2, 9, 5}})
	})

	t.Run("columns as strings", func(t *testing.T) {
		table, _, _, _, _, _, _ := newTable()
		table.Sort([]any{"A"})
		got, _ := table.GetRowAt(0)
		if !dtEqualAny(got, []any{1, 3, 8}) {
			t.Errorf("first row = %v", got)
		}
	})

	t.Run("custom key function with columns", func(t *testing.T) {
		table, a, b, c, _, _, _ := newTable()
		sum := func(value any) any {
			values, ok := value.([]any)
			if !ok {
				if number, ok := value.(int); ok {
					return number
				}
				return 0
			}
			total := 0
			for _, item := range values {
				total += item.(int)
			}
			return total
		}
		table.Sort([]any{a, b, c}, WithDataTableSortKey(sum))
		want := [][]any{{1, 1, 9}, {1, 3, 8}, {2, 9, 5}}
		for index, wantRow := range want {
			got, _ := table.GetRowAt(index)
			if !dtEqualAny(got, wantRow) {
				t.Errorf("row %d = %v, want %v", index, got, wantRow)
			}
		}

		// Key function receives a scalar when sorting by a single column.
		negate := func(value any) any {
			if number, ok := value.(int); ok {
				return -number
			}
			return value
		}
		table.Sort([]any{b}, WithDataTableSortKey(negate))
		got, _ := table.GetRowAt(0)
		if !dtEqualAny(got, []any{2, 9, 5}) {
			t.Errorf("single column key function first row = %v", got)
		}

		// Key function with no columns receives all column values.
		table.Sort(nil, WithDataTableSortKey(sum))
		for index, wantRow := range want {
			gotRow, _ := table.GetRowAt(index)
			if !dtEqualAny(gotRow, wantRow) {
				t.Errorf("all columns key row %d = %v, want %v", index, gotRow, wantRow)
			}
		}
		table.Sort(nil, WithDataTableSortKey(sum), WithDataTableSortReverse(true))
		got, _ = table.GetRowAt(0)
		if !dtEqualAny(got, []any{2, 9, 5}) {
			t.Errorf("reverse key function first row = %v", got)
		}
	})

	t.Run("stability", func(t *testing.T) {
		table := NewDataTable()
		col, _ := table.AddColumn("A", WithDataTableColumnKey("A"))
		r1, _ := table.AddRow([]any{1}, WithDataTableRowKey("r1"))
		r2, _ := table.AddRow([]any{1}, WithDataTableRowKey("r2"))
		r3, _ := table.AddRow([]any{0}, WithDataTableRowKey("r3"))
		r4, _ := table.AddRow([]any{1}, WithDataTableRowKey("r4"))
		table.Sort([]any{col})
		rows := make([]RowKey, 0, len(table.OrderedRows()))
		for _, row := range table.OrderedRows() {
			rows = append(rows, row.Key)
		}
		want := []RowKey{r3, r1, r2, r4}
		for index := range want {
			if rows[index] != want[index] {
				t.Errorf("stable sort rows = %v, want %v", rows, want)
				break
			}
		}
	})

	t.Run("text float nil and bool values", func(t *testing.T) {
		table := NewDataTable()
		col, _ := table.AddColumn("V", WithDataTableColumnKey("V"))
		table.AddRow([]any{richcore.NewText("b")}, WithDataTableRowKey("text_b"))
		table.AddRow([]any{nil}, WithDataTableRowKey("nil"))
		table.AddRow([]any{richcore.NewText("a")}, WithDataTableRowKey("text_a"))
		table.AddRow([]any{2.5}, WithDataTableRowKey("float"))
		table.AddRow([]any{1}, WithDataTableRowKey("int"))
		table.AddRow([]any{true}, WithDataTableRowKey("bool"))
		table.Sort([]any{col})
		gotKeys := make([]RowKey, 0, len(table.OrderedRows()))
		for _, row := range table.OrderedRows() {
			gotKeys = append(gotKeys, row.Key)
		}
		// nil first; then 1/bool(false); numeric/strings ordered by fallback.
		if len(gotKeys) != 6 {
			t.Fatalf("row count = %d, want 6", len(gotKeys))
		}
		if !gotKeys[0].Equal("nil") {
			t.Errorf("nil row should sort first, got %s", gotKeys[0])
		}
	})

	t.Run("empty table and empty columns slice", func(t *testing.T) {
		table := NewDataTable()
		if got := table.Sort(nil); got != table {
			t.Error("Sort on empty table should return table")
		}
		if table.RowCount() != 0 {
			t.Error("empty table should remain empty")
		}
	})

	t.Run("sort after remove row and update cell", func(t *testing.T) {
		table, a, _, _, r1, r2, r3 := newTable()
		if err := table.RemoveRow(r1); err != nil {
			t.Fatalf("RemoveRow: %v", err)
		}
		if err := table.UpdateCell(r3, a, 10); err != nil {
			t.Fatalf("UpdateCell: %v", err)
		}
		table.Sort([]any{a})
		rows := table.OrderedRows()
		if len(rows) != 2 {
			t.Fatalf("row count = %d, want 2", len(rows))
		}
		if rows[0].Key != r2 || rows[1].Key != r3 {
			t.Errorf("sort after mutation rows = %s, %s", rows[0].Key, rows[1].Key)
		}
	})
}

// ---------------------------------------------------------------------------
// Reactives, validators and caches (unmounted)
// ---------------------------------------------------------------------------

func dtFillCaches(table *DataTable) {
	table.rowRenderCache.Set(dataTableRowCacheKey{}, dataTableRowPair{})
	table.cellRenderCache.Set(dataTableCellCacheKey{}, &dataTableCellLines{})
	table.rowRenderableCache.Set(dataTableRowRenderableCacheKey{}, RowRenderables{})
	table.lineCache.Set(dataTableLineCacheKey{}, txrender.NewStrip(nil))
	table.offsetCache.Set(0, []dataTableRowOffset{})
	table.orderedRowCache.Set(dataTableOrderedRowCacheKey{}, []*Row{})
	table.stylesToRenderCellCache[dataTableStylesKey{}] = [2]richstyle.Style{{}, {}}
}

func dtAllCachesFilled(table *DataTable) bool {
	return table.rowRenderCache.Len() > 0 &&
		table.cellRenderCache.Len() > 0 &&
		table.rowRenderableCache.Len() > 0 &&
		table.lineCache.Len() > 0 &&
		table.offsetCache.Len() > 0 &&
		table.orderedRowCache.Len() > 0 &&
		len(table.stylesToRenderCellCache) > 0
}

func TestDataTableReactiveValidators(t *testing.T) {
	table := NewDataTable()
	if err := table.SetCellPadding(-5); err != nil {
		t.Errorf("SetCellPadding(-5): %v", err)
	}
	if table.CellPadding() != 0 {
		t.Errorf("negative cell_padding should clamp to 0, got %d", table.CellPadding())
	}
	if err := table.SetCellPadding(0); err != nil {
		t.Errorf("SetCellPadding(0): %v", err)
	}
	if err := table.SetCellPadding(4); err != nil {
		t.Errorf("SetCellPadding(4): %v", err)
	}
	if table.CellPadding() != 4 {
		t.Errorf("cell_padding = %d, want 4", table.CellPadding())
	}
	if got := table.ValidateCellPadding(-10); got != 0 {
		t.Errorf("ValidateCellPadding(-10) = %d, want 0", got)
	}
	if got := table.ValidateCellPadding(3); got != 3 {
		t.Errorf("ValidateCellPadding(3) = %d, want 3", got)
	}

	// Cursor coordinates are clamped to the table boundaries.
	empty := NewDataTable()
	for _, input := range []txgeom.Coordinate{{Row: -5, Column: -5}, {Row: 5, Column: 5}} {
		if err := empty.SetCursorCoordinate(input); err != nil {
			t.Errorf("SetCursorCoordinate(%+v): %v", input, err)
		}
		if got := empty.CursorCoordinate(); got != (txgeom.Coordinate{}) {
			t.Errorf("empty table cursor for %+v = %+v, want (0,0)", input, got)
		}
	}

	populated := NewDataTable()
	_, _ = populated.AddColumn("A")
	_, _ = populated.AddColumn("B")
	_, _ = populated.AddRow([]any{"a0", "b0"})
	_, _ = populated.AddRow([]any{"a1", "b1"})
	_, _ = populated.AddRow([]any{"a2", "b2"})
	clampCases := []struct {
		input txgeom.Coordinate
		want  txgeom.Coordinate
	}{
		{txgeom.Coordinate{Row: -1, Column: -1}, txgeom.Coordinate{Row: 0, Column: 0}},
		{txgeom.Coordinate{Row: 0, Column: 0}, txgeom.Coordinate{Row: 0, Column: 0}},
		{txgeom.Coordinate{Row: 1, Column: 1}, txgeom.Coordinate{Row: 1, Column: 1}},
		{txgeom.Coordinate{Row: 2, Column: 1}, txgeom.Coordinate{Row: 2, Column: 1}},
		{txgeom.Coordinate{Row: 99, Column: 99}, txgeom.Coordinate{Row: 2, Column: 1}},
		{txgeom.Coordinate{Row: -99, Column: 1}, txgeom.Coordinate{Row: 0, Column: 1}},
	}
	for _, testCase := range clampCases {
		if err := populated.SetCursorCoordinate(testCase.input); err != nil {
			t.Errorf("SetCursorCoordinate(%+v): %v", testCase.input, err)
		}
		if got := populated.CursorCoordinate(); got != testCase.want {
			t.Errorf("cursor for %+v = %+v, want %+v", testCase.input, got, testCase.want)
		}
		if got := populated.ValidateCursorCoordinate(testCase.input); got != testCase.want {
			t.Errorf("ValidateCursorCoordinate(%+v) = %+v, want %+v", testCase.input, got, testCase.want)
		}
	}
	if got := populated.clampCursorCoordinate(txgeom.Coordinate{Row: 1, Column: 5}); got != (txgeom.Coordinate{Row: 1, Column: 1}) {
		t.Errorf("clampCursorCoordinate = %+v", got)
	}

	// Hover coordinates are not clamped.
	if err := populated.SetHoverCoordinate(txgeom.Coordinate{Row: 9, Column: 9}); err != nil {
		t.Errorf("SetHoverCoordinate: %v", err)
	}
	if got := populated.HoverCoordinate(); got != (txgeom.Coordinate{Row: 9, Column: 9}) {
		t.Errorf("hover coordinate = %+v, want (9,9)", got)
	}
}

func TestDataTableVirtualSizeWatchers(t *testing.T) {
	table := NewDataTable()
	if err := table.SetVirtualSize(txgeom.Size{Width: 20, Height: 5}); err != nil {
		t.Fatalf("SetVirtualSize: %v", err)
	}

	// cell_padding adjusts virtual width by 2 * delta * columns.
	_, _ = table.AddColumn("A")
	_, _ = table.AddColumn("B")
	_, _ = table.AddColumn("C")
	table.SetVirtualSize(txgeom.Size{Width: 20, Height: 5})
	if err := table.SetCellPadding(6); err != nil {
		t.Fatalf("SetCellPadding: %v", err)
	}
	if got, want := table.VirtualSize().Width, 20+2*5*3; got != want {
		t.Errorf("virtual width after padding increase = %d, want %d", got, want)
	}
	if err := table.SetCellPadding(4); err != nil {
		t.Fatalf("SetCellPadding: %v", err)
	}
	if got, want := table.VirtualSize().Width, 50-2*2*3; got != want {
		t.Errorf("virtual width after padding decrease = %d, want %d", got, want)
	}

	// show_header adjusts virtual height by +/- header_height.
	table.SetVirtualSize(txgeom.Size{Width: 12, Height: 5})
	if err := table.SetHeaderHeight(2); err != nil {
		t.Fatalf("SetHeaderHeight: %v", err)
	}
	if table.VirtualSize().Height != 5 {
		t.Errorf("header_height change should not immediately change virtual height, got %d", table.VirtualSize().Height)
	}
	if err := table.SetShowHeader(false); err != nil {
		t.Fatalf("SetShowHeader: %v", err)
	}
	if got, want := table.VirtualSize().Height, 5-table.HeaderHeight(); got != want {
		t.Errorf("virtual height with hidden header = %d, want %d", got, want)
	}
	if err := table.SetShowHeader(true); err != nil {
		t.Fatalf("SetShowHeader: %v", err)
	}
	if got, want := table.VirtualSize().Height, 5; got != want {
		t.Errorf("virtual height with shown header = %d, want %d", got, want)
	}
	if err := table.SetHeaderHeight(1); err != nil {
		t.Fatalf("SetHeaderHeight: %v", err)
	}
	if got, want := table.VirtualSize().Height, 5; got != want {
		t.Errorf("virtual height after restoring header height = %d, want %d", got, want)
	}

	// show_row_labels adjusts virtual width by +/- label column width.
	table.labelColumn.ContentWidth = 4
	table.SetVirtualSize(txgeom.Size{Width: 20, Height: 5})
	labelWidth := table.labelColumn.GetRenderWidth(table)
	if err := table.SetShowRowLabels(false); err != nil {
		t.Fatalf("SetShowRowLabels: %v", err)
	}
	if got, want := table.VirtualSize().Width, 20-labelWidth; got != want {
		t.Errorf("virtual width with hidden labels = %d, want %d", got, want)
	}
	if err := table.SetShowRowLabels(true); err != nil {
		t.Fatalf("SetShowRowLabels: %v", err)
	}
	if got, want := table.VirtualSize().Width, 20; got != want {
		t.Errorf("virtual width with shown labels = %d, want %d", got, want)
	}
}

func TestDataTableCacheInvalidation(t *testing.T) {
	table := NewDataTable()
	// Add data so change watchers have something to do.
	col, _ := table.AddColumn("A", WithDataTableColumnKey("A"))
	_, _ = table.AddRow([]any{"x"}, WithDataTableRowKey("r1"))

	type mutateCase struct {
		name   string
		mutate func()
	}
	cases := []mutateCase{
		{"fixed rows", func() { _ = table.SetFixedRows(1) }},
		{"fixed columns", func() { _ = table.SetFixedColumns(1) }},
		{"zebra stripes", func() { _ = table.SetZebraStripes(true) }},
		{"header height", func() { _ = table.SetHeaderHeight(3) }},
		{"show cursor", func() { _ = table.SetShowCursor(false) }},
		{"show header", func() { _ = table.SetShowHeader(false) }},
		{"show row labels", func() { _ = table.SetShowRowLabels(false) }},
		{"cell padding", func() { _ = table.SetCellPadding(2) }},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			dtFillCaches(table)
			if !dtAllCachesFilled(table) {
				t.Fatal("failed to fill caches")
			}
			testCase.mutate()
			if table.rowRenderCache.Len() != 0 || table.cellRenderCache.Len() != 0 ||
				table.rowRenderableCache.Len() != 0 || table.lineCache.Len() != 0 ||
				table.offsetCache.Len() != 0 || table.orderedRowCache.Len() != 0 ||
				len(table.stylesToRenderCellCache) != 0 {
				t.Errorf("caches not cleared: row=%d cell=%d rr=%d line=%d offset=%d ordered=%d styles=%d",
					table.rowRenderCache.Len(), table.cellRenderCache.Len(), table.rowRenderableCache.Len(),
					table.lineCache.Len(), table.offsetCache.Len(), table.orderedRowCache.Len(),
					len(table.stylesToRenderCellCache))
			}
		})
	}

	t.Run("notify style update", func(t *testing.T) {
		dtFillCaches(table)
		table.NotifyStyleUpdate()
		if table.rowRenderCache.Len() != 0 || table.cellRenderCache.Len() != 0 ||
			table.rowRenderableCache.Len() != 0 || table.lineCache.Len() != 0 ||
			len(table.stylesToRenderCellCache) != 0 {
			t.Error("NotifyStyleUpdate should clear render caches")
		}
	})

	t.Run("on resize increments update count", func(t *testing.T) {
		before := table.updateCount
		table.OnResize(NewResize(txgeom.Size{Width: 10, Height: 5}, txgeom.Size{Width: 10, Height: 5}, nil, nil))
		if table.updateCount != before+1 {
			t.Errorf("updateCount after OnResize = %d, want %d", table.updateCount, before+1)
		}
	})

	// Cursor type changes clear the hover cursor and refresh by cursor kind.
	table2 := NewDataTable()
	_, _ = table2.AddColumn("A")
	_, _ = table2.AddRow([]any{"x"})
	table2.showHoverCursor = true
	if err := table2.SetCursorType(CursorTypeRow); err != nil {
		t.Errorf("SetCursorType: %v", err)
	}
	if table2.showHoverCursor {
		t.Error("changing cursor type should hide hover cursor")
	}
	if table2.cursorIn(CursorTypeRow, CursorTypeCell) == false {
		t.Error("cursorIn should match current cursor type")
	}
	if table2.cursorIn(CursorTypeColumn) {
		t.Error("cursorIn should not match a different cursor type")
	}
	_ = col
}

func TestDataTableMoveCursorUnmounted(t *testing.T) {
	table := NewDataTable()
	_, _ = table.AddColumn("A")
	_, _ = table.AddColumn("B")
	_, _ = table.AddColumn("C")
	for index := 0; index < 5; index++ {
		_, _ = table.AddRow([]any{index, index + 1, index + 2})
	}
	table.requireUpdateDimensions = false
	table.MoveCursor(WithDataTableCursorRow(2), WithDataTableCursorColumn(1))
	if got, want := table.CursorCoordinate(), (txgeom.Coordinate{Row: 2, Column: 1}); got != want {
		t.Errorf("cursor = %+v, want %+v", got, want)
	}
	table.MoveCursor(WithDataTableCursorRow(4), WithDataTableCursorScroll(false))
	if got, want := table.CursorCoordinate(), (txgeom.Coordinate{Row: 4, Column: 1}); got != want {
		t.Errorf("cursor after row=%d: %+v, want %+v", 4, got, want)
	}
	table.MoveCursor(WithDataTableCursorColumn(2), WithDataTableCursorAnimate(true), WithDataTableCursorScroll(false))
	if got, want := table.CursorCoordinate(), (txgeom.Coordinate{Row: 4, Column: 2}); got != want {
		t.Errorf("cursor after column: %+v, want %+v", got, want)
	}
	// No options leaves the cursor unchanged.
	table.MoveCursor()
	if got, want := table.CursorCoordinate(), (txgeom.Coordinate{Row: 4, Column: 2}); got != want {
		t.Errorf("cursor with no options: %+v, want %+v", got, want)
	}
	// Out-of-range coordinates clamp.
	table.MoveCursor(WithDataTableCursorRow(99), WithDataTableCursorColumn(-5), WithDataTableCursorScroll(false))
	if got, want := table.CursorCoordinate(), (txgeom.Coordinate{Row: 4, Column: 0}); got != want {
		t.Errorf("clamped cursor = %+v, want %+v", got, want)
	}
	// Simulate pending dimension update; scroll is deferred via CallAfterRefresh.
	table.requireUpdateDimensions = true
	table.MoveCursor(WithDataTableCursorRow(1), WithDataTableCursorAnimate(true))
	if got, want := table.CursorCoordinate(), (txgeom.Coordinate{Row: 1, Column: 0}); got != want {
		t.Errorf("deferred cursor = %+v, want %+v", got, want)
	}
}

// ---------------------------------------------------------------------------
// Rendering snapshots verified against the Python (textual 8.2.8) oracle
// ---------------------------------------------------------------------------

type dtWantColumn struct {
	label        string
	width        int
	contentWidth int
	autoWidth    bool
	renderWidth  int
}

type dtWantRow struct {
	height     int
	autoHeight bool
	label      string
	hasLabel   bool
}

type dtWantSegment struct {
	text string
	fg   string
	bg   string
}

type dtSnapshotCase struct {
	name        string
	css         string
	size        txgeom.Size
	makeTable   func() *DataTable
	setup       func(*DataTable)
	after       func(*DataTable)
	wantSize    txgeom.Size
	wantVirtual txgeom.Size
	wantColumns []dtWantColumn
	wantRows    []dtWantRow
	wantLines   []string
	wantSegs    map[int][]dtWantSegment
	checkScroll bool
	wantScrollX float64
	wantScrollY float64
}

func dtStripSegments(strip *txrender.Strip) []dtWantSegment {
	segments := make([]dtWantSegment, 0, len(strip.Segments))
	for _, segment := range strip.Segments {
		fg, bg := "nil", "nil"
		if segment.Style != nil {
			fg = dtColorHex(segment.Style.Color)
			bg = dtColorHex(segment.Style.Bgcolor)
		}
		segments = append(segments, dtWantSegment{text: segment.Text, fg: fg, bg: bg})
	}
	return segments
}

func dtRunSnapshot(t *testing.T, testCase dtSnapshotCase) {
	t.Helper()
	t.Run(testCase.name, func(t *testing.T) {
		table := NewDataTable(WithID("table"))
		if testCase.makeTable != nil {
			table = testCase.makeTable()
		}
		app := dtNewTestApp(table)
		dtRun(t, app, testCase.size, testCase.css, func(pilot *Pilot) {
			table := app.table
			app.SetFocus(table)
			testCase.setup(table)
			dtSettle(pilot)
			if testCase.after != nil {
				testCase.after(table)
				dtSettle(pilot)
			}
			dtWaitFor(t, pilot, "layout for "+testCase.name, func() bool {
				return table.Size() == testCase.wantSize && table.VirtualSize() == testCase.wantVirtual
			})
			_ = pilot.Pause()

			if got := table.Size(); got != testCase.wantSize {
				t.Errorf("size = %+v, want %+v", got, testCase.wantSize)
			}
			if got := table.VirtualSize(); got != testCase.wantVirtual {
				t.Errorf("virtual size = %+v, want %+v", got, testCase.wantVirtual)
			}
			if testCase.wantColumns != nil {
				columns := table.OrderedColumns()
				if len(columns) != len(testCase.wantColumns) {
					t.Errorf("column count = %d, want %d", len(columns), len(testCase.wantColumns))
				} else {
					for index, want := range testCase.wantColumns {
						column := columns[index]
						if column.Label.Plain() != want.label ||
							column.Width != want.width ||
							column.ContentWidth != want.contentWidth ||
							column.AutoWidth != want.autoWidth ||
							column.GetRenderWidth(table) != want.renderWidth {
							t.Errorf("column %d = (label=%q width=%d content=%d auto=%v render=%d), want %+v",
								index, column.Label.Plain(), column.Width, column.ContentWidth,
								column.AutoWidth, column.GetRenderWidth(table), want)
						}
					}
				}
			}
			if testCase.wantRows != nil {
				rows := table.OrderedRows()
				if len(rows) != len(testCase.wantRows) {
					t.Errorf("row count = %d, want %d", len(rows), len(testCase.wantRows))
				} else {
					for index, want := range testCase.wantRows {
						row := rows[index]
						hasLabel := row.Label != nil
						label := ""
						if hasLabel {
							label = row.Label.Plain()
						}
						if row.Height != want.height || row.AutoHeight != want.autoHeight ||
							hasLabel != want.hasLabel || label != want.label {
							t.Errorf("row %d = (height=%d auto=%v label=%q hasLabel=%v), want %+v",
								index, row.Height, row.AutoHeight, label, hasLabel, want)
						}
					}
				}
			}
			if testCase.checkScroll {
				if table.ScrollX() != testCase.wantScrollX || table.ScrollY() != testCase.wantScrollY {
					t.Errorf("scroll = (%.1f, %.1f), want (%.1f, %.1f)",
						table.ScrollX(), table.ScrollY(), testCase.wantScrollX, testCase.wantScrollY)
				}
			}
			for y, want := range testCase.wantLines {
				if y >= table.Size().Height {
					t.Errorf("wantLines has %d entries but table height is %d", len(testCase.wantLines), table.Size().Height)
					break
				}
				if got := table.RenderLine(y).Text(); got != want {
					t.Errorf("line %d = %q, want %q", y, got, want)
				}
			}
			for y, wantSegments := range testCase.wantSegs {
				if y >= table.Size().Height {
					t.Errorf("wantSegs line %d out of table height %d", y, table.Size().Height)
					continue
				}
				gotSegments := dtStripSegments(table.RenderLine(y))
				if len(gotSegments) != len(wantSegments) {
					t.Errorf("line %d segments = %+v, want %+v", y, gotSegments, wantSegments)
					continue
				}
				for index := range wantSegments {
					if gotSegments[index] != wantSegments[index] {
						t.Errorf("line %d segment %d = %+v, want %+v", y, index, gotSegments[index], wantSegments[index])
					}
				}
			}
		})
	})
}

func dtBaseSetup(d *DataTable) {
	_, _ = d.AddColumns("Name", "Age")
	_, _ = d.AddRow([]any{"Alice", 30})
	_, _ = d.AddRow([]any{"Bob", 25})
}

var dtBaseColumns = []dtWantColumn{
	{label: "Name", width: 4, contentWidth: 5, autoWidth: true, renderWidth: 7},
	{label: "Age", width: 3, contentWidth: 3, autoWidth: true, renderWidth: 5},
}

var dtBaseRows = []dtWantRow{{height: 1}, {height: 1}}

func TestDataTableRenderingSnapshots(t *testing.T) {
	cases := []dtSnapshotCase{
		{
			name:        "base",
			size:        txgeom.Size{Width: 30, Height: 8},
			setup:       dtBaseSetup,
			wantSize:    txgeom.Size{Width: 30, Height: 3},
			wantVirtual: txgeom.Size{Width: 12, Height: 3},
			wantColumns: dtBaseColumns,
			wantRows:    dtBaseRows,
			wantLines: []string{
				" Name   Age                   ",
				" Alice  30                    ",
				" Bob    25                    ",
			},
		},
		{
			name:        "focused_cursor_styles",
			size:        txgeom.Size{Width: 30, Height: 8},
			setup:       dtBaseSetup,
			wantSize:    txgeom.Size{Width: 30, Height: 3},
			wantVirtual: txgeom.Size{Width: 12, Height: 3},
			wantLines: []string{
				" Name   Age                   ",
				" Alice  30                    ",
				" Bob    25                    ",
			},
			wantSegs: map[int][]dtWantSegment{
				0: {
					{" Name  ", "#e0e0e0", "#2d3740"},
					{" Age ", "#e0e0e0", "#2d3740"},
					{"                  ", "#e0e0e0", "#2b3339"},
				},
				1: {
					{" Alice ", "#ddedf9", "#0178d4"},
					{" 30  ", "#e0e0e0", "#272727"},
					{"                  ", "#e0e0e0", "#272727"},
				},
				2: {
					{" Bob   ", "#e0e0e0", "#272727"},
					{" 25  ", "#e0e0e0", "#272727"},
					{"                  ", "#e0e0e0", "#272727"},
				},
			},
		},
		{
			name: "cursor_row",
			size: txgeom.Size{Width: 30, Height: 8},
			setup: func(d *DataTable) {
				_ = d.SetCursorType(CursorTypeRow)
				dtBaseSetup(d)
			},
			wantSize:    txgeom.Size{Width: 30, Height: 3},
			wantVirtual: txgeom.Size{Width: 12, Height: 3},
			wantLines: []string{
				" Name   Age                   ",
				" Alice  30                    ",
				" Bob    25                    ",
			},
			wantSegs: map[int][]dtWantSegment{
				0: {
					{" Name  ", "#e0e0e0", "#2d3740"},
					{" Age ", "#e0e0e0", "#2d3740"},
					{"                  ", "#e0e0e0", "#2d3740"},
				},
				1: {
					{" Alice ", "#ddedf9", "#0178d4"},
					{" 30  ", "#ddedf9", "#0178d4"},
					{"                  ", "#ddedf9", "#0178d4"},
				},
				2: {
					{" Bob   ", "#e0e0e0", "#272727"},
					{" 25  ", "#e0e0e0", "#272727"},
					{"                  ", "#e0e0e0", "#272727"},
				},
			},
		},
		{
			name: "cursor_cell_positioned",
			size: txgeom.Size{Width: 24, Height: 8},
			setup: func(d *DataTable) {
				_, _ = d.AddColumns("AA", "BB", "CC")
				_, _ = d.AddRow([]any{"1", "2", "3"})
				_, _ = d.AddRow([]any{"4", "5", "6"})
			},
			after: func(d *DataTable) {
				_ = d.SetCursorCoordinate(txgeom.Coordinate{Row: 1, Column: 2})
			},
			wantSize:    txgeom.Size{Width: 24, Height: 3},
			wantVirtual: txgeom.Size{Width: 12, Height: 3},
			wantColumns: []dtWantColumn{
				{label: "AA", width: 2, contentWidth: 2, autoWidth: true, renderWidth: 4},
				{label: "BB", width: 2, contentWidth: 2, autoWidth: true, renderWidth: 4},
				{label: "CC", width: 2, contentWidth: 2, autoWidth: true, renderWidth: 4},
			},
			wantRows: []dtWantRow{{height: 1}, {height: 1}},
			wantLines: []string{
				" AA  BB  CC             ",
				" 1   2   3              ",
				" 4   5   6              ",
			},
			wantSegs: map[int][]dtWantSegment{
				0: {
					{" AA ", "#e0e0e0", "#2d3740"},
					{" BB ", "#e0e0e0", "#2d3740"},
					{" CC ", "#e0e0e0", "#2d3740"},
					{"            ", "#e0e0e0", "#2b3339"},
				},
				1: {
					{" 1  ", "#e0e0e0", "#272727"},
					{" 2  ", "#e0e0e0", "#272727"},
					{" 3  ", "#e0e0e0", "#272727"},
					{"            ", "#e0e0e0", "#272727"},
				},
				2: {
					{" 4  ", "#e0e0e0", "#272727"},
					{" 5  ", "#e0e0e0", "#272727"},
					{" 6  ", "#ddedf9", "#0178d4"},
					{"            ", "#e0e0e0", "#272727"},
				},
			},
		},
		{
			name: "cursor_column",
			size: txgeom.Size{Width: 24, Height: 8},
			setup: func(d *DataTable) {
				_ = d.SetCursorType(CursorTypeColumn)
				_, _ = d.AddColumns("AA", "BB", "CC")
				_, _ = d.AddRow([]any{"1", "2", "3"})
				_, _ = d.AddRow([]any{"4", "5", "6"})
			},
			after: func(d *DataTable) {
				_ = d.SetCursorCoordinate(txgeom.Coordinate{Row: 0, Column: 1})
			},
			wantSize:    txgeom.Size{Width: 24, Height: 3},
			wantVirtual: txgeom.Size{Width: 12, Height: 3},
			wantLines: []string{
				" AA  BB  CC             ",
				" 1   2   3              ",
				" 4   5   6              ",
			},
			wantSegs: map[int][]dtWantSegment{
				0: {
					{" AA ", "#e0e0e0", "#2d3740"},
					{" BB ", "#e0e0e0", "#e7920d"},
					{" CC ", "#e0e0e0", "#2d3740"},
					{"            ", "#e0e0e0", "#2b3339"},
				},
				1: {
					{" 1  ", "#e0e0e0", "#272727"},
					{" 2  ", "#ddedf9", "#0178d4"},
					{" 3  ", "#e0e0e0", "#272727"},
					{"            ", "#e0e0e0", "#272727"},
				},
			},
		},
		{
			name: "cursor_column_hidden",
			size: txgeom.Size{Width: 24, Height: 8},
			setup: func(d *DataTable) {
				_ = d.SetCursorType(CursorTypeColumn)
				_, _ = d.AddColumns("AA", "BB", "CC")
				_, _ = d.AddRow([]any{"1", "2", "3"})
				_, _ = d.AddRow([]any{"4", "5", "6"})
			},
			after: func(d *DataTable) {
				_ = d.SetShowCursor(false)
			},
			wantSize:    txgeom.Size{Width: 24, Height: 3},
			wantVirtual: txgeom.Size{Width: 12, Height: 3},
			wantLines: []string{
				" AA  BB  CC             ",
				" 1   2   3              ",
				" 4   5   6              ",
			},
			wantSegs: map[int][]dtWantSegment{
				0: {
					{" AA ", "#e0e0e0", "#2d3740"},
					{" BB ", "#e0e0e0", "#2d3740"},
					{" CC ", "#e0e0e0", "#2d3740"},
					{"            ", "#e0e0e0", "#2b3339"},
				},
			},
		},
		{
			name: "cursor_none",
			size: txgeom.Size{Width: 30, Height: 8},
			setup: func(d *DataTable) {
				_ = d.SetShowCursor(false)
				_, _ = d.AddColumns("A", "B")
				_, _ = d.AddRow([]any{"x", "y"})
			},
			wantSize:    txgeom.Size{Width: 30, Height: 2},
			wantVirtual: txgeom.Size{Width: 6, Height: 2},
			wantColumns: []dtWantColumn{
				{label: "A", width: 1, contentWidth: 1, autoWidth: true, renderWidth: 3},
				{label: "B", width: 1, contentWidth: 1, autoWidth: true, renderWidth: 3},
			},
			wantLines: []string{
				" A  B                         ",
				" x  y                         ",
			},
		},
		{
			name: "fixed_rows_and_columns",
			size: txgeom.Size{Width: 30, Height: 8},
			setup: func(d *DataTable) {
				_ = d.SetFixedRows(1)
				_ = d.SetFixedColumns(1)
				_, _ = d.AddColumns("A", "B", "C")
				_, _ = d.AddRow([]any{"1", "2", "3"})
				_, _ = d.AddRow([]any{"4", "5", "6"})
				_, _ = d.AddRow([]any{"7", "8", "9"})
			},
			wantSize:    txgeom.Size{Width: 30, Height: 4},
			wantVirtual: txgeom.Size{Width: 9, Height: 4},
			wantLines: []string{
				" A  B  C                      ",
				" 1  2  3                      ",
				" 4  5  6                      ",
				" 7  8  9                      ",
			},
			wantSegs: map[int][]dtWantSegment{
				0: {
					{" A ", "#e0e0e0", "#2d3740"},
					{" B ", "#e0e0e0", "#2d3740"},
					{" C ", "#e0e0e0", "#2d3740"},
					{"                     ", "#e0e0e0", "#2b3339"},
				},
				1: {
					{" 1 ", "#ddedf9", "#0178d4"},
					{" 2 ", "#e0e0e0", "#0c2130"},
					{" 3 ", "#e0e0e0", "#0c2130"},
					{"                     ", "#e0e0e0", "#12222d"},
				},
				2: {
					{" 4 ", "#e0e0e0", "#0c2130"},
					{" 5 ", "#e0e0e0", "#272727"},
					{" 6 ", "#e0e0e0", "#272727"},
					{"                     ", "#e0e0e0", "#272727"},
				},
			},
		},
		{
			name: "fixed_scroll",
			css:  "DataTable { height: 100%; }",
			size: txgeom.Size{Width: 20, Height: 6},
			setup: func(d *DataTable) {
				_ = d.SetFixedRows(1)
				_ = d.SetFixedColumns(1)
				_, _ = d.AddColumns("A", "B", "C", "D")
				for index := 0; index < 10; index++ {
					_, _ = d.AddRow([]any{
						fmt.Sprintf("a%d", index),
						fmt.Sprintf("b%d", index),
						fmt.Sprintf("c%d", index),
						fmt.Sprintf("d%d", index),
					})
				}
			},
			after: func(d *DataTable) {
				_ = d.SetCursorCoordinate(txgeom.Coordinate{Row: 8, Column: 2})
			},
			wantSize:    txgeom.Size{Width: 20, Height: 6},
			wantVirtual: txgeom.Size{Width: 16, Height: 11},
			wantColumns: []dtWantColumn{
				{label: "A", width: 1, contentWidth: 2, autoWidth: true, renderWidth: 4},
				{label: "B", width: 1, contentWidth: 2, autoWidth: true, renderWidth: 4},
				{label: "C", width: 1, contentWidth: 2, autoWidth: true, renderWidth: 4},
				{label: "D", width: 1, contentWidth: 2, autoWidth: true, renderWidth: 4},
			},
			wantRows: []dtWantRow{
				{height: 1}, {height: 1}, {height: 1}, {height: 1}, {height: 1},
				{height: 1}, {height: 1}, {height: 1}, {height: 1}, {height: 1},
			},
			wantLines: []string{
				" A   B   C   D      ",
				" a0  b0  c0  d0     ",
				" a5  b5  c5  d5     ",
				" a6  b6  c6  d6     ",
				" a7  b7  c7  d7     ",
				" a8  b8  c8  d8     ",
			},
			checkScroll: true,
			wantScrollX: 0,
			wantScrollY: 4,
		},
		{
			name: "fixed_rows_cursor",
			size: txgeom.Size{Width: 24, Height: 8},
			setup: func(d *DataTable) {
				_ = d.SetFixedRows(1)
				_ = d.SetFixedColumns(1)
				_, _ = d.AddColumns("A", "B", "C")
				_, _ = d.AddRow([]any{"1", "2", "3"})
				_, _ = d.AddRow([]any{"4", "5", "6"})
			},
			after: func(d *DataTable) {
				_ = d.SetCursorCoordinate(txgeom.Coordinate{Row: 1, Column: 2})
			},
			wantSize:    txgeom.Size{Width: 24, Height: 3},
			wantVirtual: txgeom.Size{Width: 9, Height: 3},
			wantLines: []string{
				" A  B  C                ",
				" 1  2  3                ",
				" 4  5  6                ",
			},
			wantSegs: map[int][]dtWantSegment{
				1: {
					{" 1 ", "#e0e0e0", "#0c2130"},
					{" 2 ", "#e0e0e0", "#0c2130"},
					{" 3 ", "#e0e0e0", "#0c2130"},
					{"               ", "#e0e0e0", "#12222d"},
				},
				2: {
					{" 4 ", "#e0e0e0", "#0c2130"},
					{" 5 ", "#e0e0e0", "#272727"},
					{" 6 ", "#ddedf9", "#0178d4"},
					{"               ", "#e0e0e0", "#272727"},
				},
			},
		},
		{
			name: "zebra_stripes",
			size: txgeom.Size{Width: 30, Height: 8},
			setup: func(d *DataTable) {
				_ = d.SetZebraStripes(true)
				_, _ = d.AddColumns("A", "B")
				_, _ = d.AddRow([]any{"1", "2"})
				_, _ = d.AddRow([]any{"3", "4"})
				_, _ = d.AddRow([]any{"5", "6"})
			},
			wantSize:    txgeom.Size{Width: 30, Height: 4},
			wantVirtual: txgeom.Size{Width: 6, Height: 4},
			wantLines: []string{
				" A  B                         ",
				" 1  2                         ",
				" 3  4                         ",
				" 5  6                         ",
			},
			wantSegs: map[int][]dtWantSegment{
				0: {
					{" A ", "#e0e0e0", "#2d3740"},
					{" B ", "#e0e0e0", "#2d3740"},
					{"                        ", "#e0e0e0", "#2b3339"},
				},
				1: {
					{" 1 ", "#ddedf9", "#0178d4"},
					{" 2 ", "#e0e0e0", "#1c1c1c"},
					{"                        ", "#e0e0e0", "#1e1e1e"},
				},
				2: {
					{" 3 ", "#e0e0e0", "#272727"},
					{" 4 ", "#e0e0e0", "#272727"},
					{"                        ", "#e0e0e0", "#272727"},
				},
				3: {
					{" 5 ", "#e0e0e0", "#1c1c1c"},
					{" 6 ", "#e0e0e0", "#1c1c1c"},
					{"                        ", "#e0e0e0", "#1e1e1e"},
				},
			},
		},
	}
	for _, testCase := range cases {
		dtRunSnapshot(t, testCase)
	}
}

func TestDataTableRenderingSnapshotsLabelsAndLayout(t *testing.T) {
	cases := []dtSnapshotCase{
		{
			name: "row_labels",
			size: txgeom.Size{Width: 24, Height: 8},
			setup: func(d *DataTable) {
				_, _ = d.AddColumn("A")
				_, _ = d.AddRow([]any{"x"}, WithDataTableRowLabel("L1"))
				_, _ = d.AddRow([]any{"y"}, WithDataTableRowLabel("L2"))
			},
			wantSize:    txgeom.Size{Width: 24, Height: 3},
			wantVirtual: txgeom.Size{Width: 7, Height: 3},
			wantColumns: []dtWantColumn{
				{label: "A", width: 1, contentWidth: 1, autoWidth: true, renderWidth: 3},
			},
			wantRows: []dtWantRow{
				{height: 1, label: "L1", hasLabel: true},
				{height: 1, label: "L2", hasLabel: true},
			},
			wantLines: []string{
				"     A                  ",
				" L1  x                  ",
				" L2  y                  ",
			},
			wantSegs: map[int][]dtWantSegment{
				0: {
					{"    ", "#e0e0e0", "#2d3740"},
					{" A ", "#e0e0e0", "#2d3740"},
					{"                 ", "#e0e0e0", "#2b3339"},
				},
				1: {
					{" L1 ", "#e0e0e0", "#2d3740"},
					{" x ", "#ddedf9", "#0178d4"},
					{"                 ", "#e0e0e0", "#272727"},
				},
				2: {
					{" L2 ", "#e0e0e0", "#2d3740"},
					{" y ", "#e0e0e0", "#272727"},
					{"                 ", "#e0e0e0", "#272727"},
				},
			},
		},
		{
			name: "labels_and_fixed_columns",
			css:  "DataTable { height: 100%; }",
			size: txgeom.Size{Width: 20, Height: 6},
			setup: func(d *DataTable) {
				_ = d.SetFixedColumns(1)
				_, _ = d.AddColumns("A", "B", "C")
				for index := 0; index < 5; index++ {
					_, _ = d.AddRow(
						[]any{
							fmt.Sprintf("a%d", index),
							fmt.Sprintf("b%d", index),
							fmt.Sprintf("c%d", index),
						},
						WithDataTableRowLabel(fmt.Sprintf("L%d", index)),
					)
				}
			},
			after: func(d *DataTable) {
				_ = d.SetCursorCoordinate(txgeom.Coordinate{Row: 4, Column: 2})
			},
			wantSize:    txgeom.Size{Width: 20, Height: 6},
			wantVirtual: txgeom.Size{Width: 16, Height: 6},
			wantColumns: []dtWantColumn{
				{label: "A", width: 1, contentWidth: 2, autoWidth: true, renderWidth: 4},
				{label: "B", width: 1, contentWidth: 2, autoWidth: true, renderWidth: 4},
				{label: "C", width: 1, contentWidth: 2, autoWidth: true, renderWidth: 4},
			},
			wantRows: []dtWantRow{
				{height: 1, label: "L0", hasLabel: true},
				{height: 1, label: "L1", hasLabel: true},
				{height: 1, label: "L2", hasLabel: true},
				{height: 1, label: "L3", hasLabel: true},
				{height: 1, label: "L4", hasLabel: true},
			},
			wantLines: []string{
				"     A   B   C      ",
				" L0  a0  b0  c0     ",
				" L1  a1  b1  c1     ",
				" L2  a2  b2  c2     ",
				" L3  a3  b3  c3     ",
				" L4  a4  b4  c4     ",
			},
		},
		{
			name: "no_header",
			size: txgeom.Size{Width: 30, Height: 8},
			setup: func(d *DataTable) {
				_ = d.SetShowHeader(false)
				_, _ = d.AddColumn("A")
				_, _ = d.AddRow([]any{"x"})
			},
			wantSize:    txgeom.Size{Width: 30, Height: 1},
			wantVirtual: txgeom.Size{Width: 3, Height: 1},
			wantLines: []string{
				" x                            ",
			},
		},
		{
			name: "no_header_constructor_option",
			size: txgeom.Size{Width: 30, Height: 8},
			makeTable: func() *DataTable {
				return NewDataTable(WithID("table"), WithDataTableShowHeader(false))
			},
			setup: func(d *DataTable) {
				_, _ = d.AddColumn("A")
				_, _ = d.AddRow([]any{"x"})
			},
			wantSize:    txgeom.Size{Width: 30, Height: 1},
			wantVirtual: txgeom.Size{Width: 3, Height: 1},
			wantLines: []string{
				" x                            ",
			},
		},
		{
			name: "padding_zero",
			size: txgeom.Size{Width: 30, Height: 8},
			setup: func(d *DataTable) {
				_ = d.SetCellPadding(0)
				_, _ = d.AddColumns("A", "B")
				_, _ = d.AddRow([]any{"x", "y"})
			},
			wantSize:    txgeom.Size{Width: 30, Height: 2},
			wantVirtual: txgeom.Size{Width: 2, Height: 2},
			wantColumns: []dtWantColumn{
				{label: "A", width: 1, contentWidth: 1, autoWidth: true, renderWidth: 1},
				{label: "B", width: 1, contentWidth: 1, autoWidth: true, renderWidth: 1},
			},
			wantLines: []string{
				"AB                            ",
				"xy                            ",
			},
		},
		{
			name: "padding_two",
			size: txgeom.Size{Width: 30, Height: 8},
			setup: func(d *DataTable) {
				_ = d.SetCellPadding(2)
				_, _ = d.AddColumns("A", "B")
				_, _ = d.AddRow([]any{"x", "y"})
			},
			wantSize:    txgeom.Size{Width: 30, Height: 2},
			wantVirtual: txgeom.Size{Width: 10, Height: 2},
			wantColumns: []dtWantColumn{
				{label: "A", width: 1, contentWidth: 1, autoWidth: true, renderWidth: 5},
				{label: "B", width: 1, contentWidth: 1, autoWidth: true, renderWidth: 5},
			},
			wantLines: []string{
				"  A    B                      ",
				"  x    y                      ",
			},
		},
		{
			name: "header_height_two",
			size: txgeom.Size{Width: 30, Height: 8},
			setup: func(d *DataTable) {
				_ = d.SetHeaderHeight(2)
				_, _ = d.AddColumns("A", "B")
				_, _ = d.AddRow([]any{"x", "y"})
			},
			wantSize:    txgeom.Size{Width: 30, Height: 3},
			wantVirtual: txgeom.Size{Width: 6, Height: 3},
			wantLines: []string{
				" A  B                         ",
				"                              ",
				" x  y                         ",
			},
		},
		{
			name: "auto_height_rows",
			size: txgeom.Size{Width: 30, Height: 10},
			setup: func(d *DataTable) {
				_, _ = d.AddColumn("C", WithDataTableColumnWidth(10))
				_, _ = d.AddRow([]any{"hey there"}, WithDataTableRowAutoHeight())
				_, _ = d.AddRow([]any{"1\n2\n3"}, WithDataTableRowAutoHeight())
				text := richcore.NewText("long string lol", richcore.WithTextOverflow("fold"))
				_, _ = d.AddRow([]any{text}, WithDataTableRowAutoHeight())
			},
			wantSize:    txgeom.Size{Width: 30, Height: 7},
			wantVirtual: txgeom.Size{Width: 12, Height: 7},
			wantColumns: []dtWantColumn{
				{label: "C", width: 10, contentWidth: 15, autoWidth: false, renderWidth: 12},
			},
			wantRows: []dtWantRow{
				{height: 1, autoHeight: true},
				{height: 3, autoHeight: true},
				{height: 2, autoHeight: true},
			},
			wantLines: []string{
				" C                            ",
				" hey there                    ",
				" 1                            ",
				" 2                            ",
				" 3                            ",
				" long                         ",
				" string lol                   ",
			},
		},
		{
			name: "row_height_two",
			size: txgeom.Size{Width: 24, Height: 8},
			setup: func(d *DataTable) {
				_, _ = d.AddColumn("A", WithDataTableColumnWidth(4))
				_, _ = d.AddRow([]any{"abcdef"}, WithDataTableRowHeight(2))
				_, _ = d.AddRow([]any{"xy"}, WithDataTableRowHeight(2))
			},
			wantSize:    txgeom.Size{Width: 24, Height: 5},
			wantVirtual: txgeom.Size{Width: 6, Height: 5},
			wantColumns: []dtWantColumn{
				{label: "A", width: 4, contentWidth: 6, autoWidth: false, renderWidth: 6},
			},
			wantRows: []dtWantRow{{height: 2}, {height: 2}},
			wantLines: []string{
				" A                      ",
				" abcd                   ",
				" ef                     ",
				" xy                     ",
				"                        ",
			},
		},
		{
			name: "hover_row",
			size: txgeom.Size{Width: 24, Height: 8},
			setup: func(d *DataTable) {
				_ = d.SetCursorType(CursorTypeRow)
				_, _ = d.AddColumns("AA", "BB", "CC")
				_, _ = d.AddRow([]any{"1", "2", "3"})
				_, _ = d.AddRow([]any{"4", "5", "6"})
			},
			after: func(d *DataTable) {
				_ = d.SetCursorCoordinate(txgeom.Coordinate{Row: 0, Column: 0})
				d.showHoverCursor = true
				_ = d.SetHoverCoordinate(txgeom.Coordinate{Row: 1, Column: 1})
			},
			wantSize:    txgeom.Size{Width: 24, Height: 3},
			wantVirtual: txgeom.Size{Width: 12, Height: 3},
			wantLines: []string{
				" AA  BB  CC             ",
				" 1   2   3              ",
				" 4   5   6              ",
			},
			wantSegs: map[int][]dtWantSegment{
				0: {
					{" AA ", "#e0e0e0", "#2d3740"},
					{" BB ", "#e0e0e0", "#2d3740"},
					{" CC ", "#e0e0e0", "#2d3740"},
					{"            ", "#e0e0e0", "#2d3740"},
				},
				1: {
					{" 1  ", "#ddedf9", "#0178d4"},
					{" 2  ", "#ddedf9", "#0178d4"},
					{" 3  ", "#ddedf9", "#0178d4"},
					{"            ", "#ddedf9", "#0178d4"},
				},
				2: {
					{" 4  ", "#e0e0e0", "#3c3c3c"},
					{" 5  ", "#e0e0e0", "#3c3c3c"},
					{" 6  ", "#e0e0e0", "#3c3c3c"},
					{"            ", "#e0e0e0", "#3c3c3c"},
				},
			},
		},
	}
	for _, testCase := range cases {
		dtRunSnapshot(t, testCase)
	}
}

func TestDataTableRenderingSnapshotsMutations(t *testing.T) {
	const fullHeightCSS = "DataTable { height: 100%; }"
	cases := []dtSnapshotCase{
		{
			name: "sort_rows",
			css:  fullHeightCSS,
			size: txgeom.Size{Width: 20, Height: 6},
			setup: func(d *DataTable) {
				keys, err := d.AddColumns("A", "B", "C")
				if err != nil {
					return
				}
				_, _ = d.AddRows([][]any{{1, 3, 8}, {2, 9, 5}, {1, 1, 9}})
				d.Sort(keys)
			},
			wantSize:    txgeom.Size{Width: 20, Height: 6},
			wantVirtual: txgeom.Size{Width: 9, Height: 4},
			wantColumns: []dtWantColumn{
				{label: "A", width: 1, contentWidth: 1, autoWidth: true, renderWidth: 3},
				{label: "B", width: 1, contentWidth: 1, autoWidth: true, renderWidth: 3},
				{label: "C", width: 1, contentWidth: 1, autoWidth: true, renderWidth: 3},
			},
			wantRows: []dtWantRow{{height: 1}, {height: 1}, {height: 1}},
			wantLines: []string{
				" A  B  C            ",
				" 1  1  9            ",
				" 1  3  8            ",
				" 2  9  5            ",
				"                    ",
				"                    ",
			},
		},
		{
			name: "toggle_header_off",
			css:  fullHeightCSS,
			size: txgeom.Size{Width: 20, Height: 6},
			setup: func(d *DataTable) {
				_, _ = d.AddColumns("A", "B")
				_, _ = d.AddRows([][]any{{"1", "2"}, {"3", "4"}})
			},
			after: func(d *DataTable) {
				_ = d.SetShowHeader(false)
			},
			wantSize:    txgeom.Size{Width: 20, Height: 6},
			wantVirtual: txgeom.Size{Width: 6, Height: 2},
			wantLines: []string{
				" 1  2               ",
				" 3  4               ",
				"                    ",
				"                    ",
				"                    ",
				"                    ",
			},
		},
		{
			name: "toggle_header_on",
			css:  fullHeightCSS,
			size: txgeom.Size{Width: 20, Height: 6},
			setup: func(d *DataTable) {
				_ = d.SetShowHeader(false)
				_, _ = d.AddColumns("A", "B")
				_, _ = d.AddRows([][]any{{"1", "2"}, {"3", "4"}})
			},
			after: func(d *DataTable) {
				_ = d.SetShowHeader(true)
			},
			wantSize:    txgeom.Size{Width: 20, Height: 6},
			wantVirtual: txgeom.Size{Width: 6, Height: 3},
			wantLines: []string{
				" A  B               ",
				" 1  2               ",
				" 3  4               ",
				"                    ",
				"                    ",
				"                    ",
			},
		},
		{
			name: "toggle_row_labels_off",
			css:  fullHeightCSS,
			size: txgeom.Size{Width: 20, Height: 6},
			setup: func(d *DataTable) {
				_, _ = d.AddColumn("A")
				_, _ = d.AddRows([][]any{{"x"}, {"y"}})
				_, _ = d.AddRow([]any{"z"}, WithDataTableRowLabel("L3"))
			},
			after: func(d *DataTable) {
				_ = d.SetShowRowLabels(false)
			},
			wantSize:    txgeom.Size{Width: 20, Height: 6},
			wantVirtual: txgeom.Size{Width: 3, Height: 4},
			wantRows: []dtWantRow{
				{height: 1},
				{height: 1},
				{height: 1, label: "L3", hasLabel: true},
			},
			wantLines: []string{
				" A                  ",
				" x                  ",
				" y                  ",
				" z                  ",
				"                    ",
				"                    ",
			},
		},
		{
			name: "toggle_row_labels_on_before_idle",
			css:  fullHeightCSS,
			size: txgeom.Size{Width: 20, Height: 6},
			setup: func(d *DataTable) {
				_ = d.SetShowRowLabels(false)
				_, _ = d.AddColumn("A")
				_, _ = d.AddRow([]any{"x"}, WithDataTableRowLabel("L1"))
				_, _ = d.AddRow([]any{"y"}, WithDataTableRowLabel("L2"))
				_ = d.SetShowRowLabels(true)
			},
			wantSize:    txgeom.Size{Width: 20, Height: 6},
			wantVirtual: txgeom.Size{Width: 7, Height: 3},
			wantLines: []string{
				"     A              ",
				" L1  x              ",
				" L2  y              ",
				"                    ",
				"                    ",
				"                    ",
			},
		},
		{
			name: "toggle_row_labels_on_after_idle",
			css:  fullHeightCSS,
			size: txgeom.Size{Width: 20, Height: 6},
			setup: func(d *DataTable) {
				_ = d.SetShowRowLabels(false)
				_, _ = d.AddColumn("A")
				_, _ = d.AddRow([]any{"x"}, WithDataTableRowLabel("L1"))
				_, _ = d.AddRow([]any{"y"}, WithDataTableRowLabel("L2"))
			},
			after: func(d *DataTable) {
				_ = d.SetShowRowLabels(true)
			},
			wantSize:    txgeom.Size{Width: 20, Height: 6},
			wantVirtual: txgeom.Size{Width: 5, Height: 3},
			wantLines: []string{
				"   A                ",
				"   x                ",
				"   y                ",
				"                    ",
				"                    ",
				"                    ",
			},
		},
		{
			name: "header_height_after_rows",
			css:  fullHeightCSS,
			size: txgeom.Size{Width: 20, Height: 6},
			setup: func(d *DataTable) {
				_, _ = d.AddColumns("A", "B")
				_, _ = d.AddRow([]any{"1", "2"})
			},
			after: func(d *DataTable) {
				_ = d.SetHeaderHeight(2)
			},
			wantSize:    txgeom.Size{Width: 20, Height: 6},
			wantVirtual: txgeom.Size{Width: 6, Height: 2},
			wantLines: []string{
				" A  B               ",
				"                    ",
				" 1  2               ",
				"                    ",
				"                    ",
				"                    ",
			},
		},
		{
			name: "remove_row_and_column",
			css:  fullHeightCSS,
			size: txgeom.Size{Width: 20, Height: 6},
			setup: func(d *DataTable) {
				_, _ = d.AddColumn("A", WithDataTableColumnKey("A"))
				_, _ = d.AddColumn("B", WithDataTableColumnKey("B"))
				_, _ = d.AddRow([]any{"1", "2"}, WithDataTableRowKey("R0"))
				_, _ = d.AddRow([]any{"3", "4"}, WithDataTableRowKey("R1"))
				_, _ = d.AddRow([]any{"5", "6"}, WithDataTableRowKey("R2"))
			},
			after: func(d *DataTable) {
				_ = d.RemoveRow("R0")
				_ = d.RemoveColumn("A")
			},
			wantSize:    txgeom.Size{Width: 20, Height: 6},
			wantVirtual: txgeom.Size{Width: 3, Height: 3},
			wantColumns: []dtWantColumn{
				{label: "B", width: 1, contentWidth: 1, autoWidth: true, renderWidth: 3},
			},
			wantRows: []dtWantRow{{height: 1}, {height: 1}},
			wantLines: []string{
				" B                  ",
				" 4                  ",
				" 6                  ",
				"                    ",
				"                    ",
				"                    ",
			},
		},
		{
			name: "clear_and_reuse_keys",
			css:  fullHeightCSS,
			size: txgeom.Size{Width: 20, Height: 6},
			setup: func(d *DataTable) {
				_, _ = d.AddColumn("A", WithDataTableColumnKey("A"))
				_, _ = d.AddColumn("B", WithDataTableColumnKey("B"))
				_, _ = d.AddRow([]any{"0", "1"}, WithDataTableRowKey("R1"))
				_, _ = d.AddRow([]any{"2", "3"}, WithDataTableRowKey("R2"))
				d.Clear()
				_, _ = d.AddColumn("C")
				_, _ = d.AddColumn("D")
				_, _ = d.AddRow([]any{"4", "5"}, WithDataTableRowKey("R1"))
			},
			wantSize:    txgeom.Size{Width: 20, Height: 6},
			wantVirtual: txgeom.Size{Width: 12, Height: 2},
			wantColumns: []dtWantColumn{
				{label: "A", width: 1, contentWidth: 1, autoWidth: true, renderWidth: 3},
				{label: "B", width: 1, contentWidth: 1, autoWidth: true, renderWidth: 3},
				{label: "C", width: 1, contentWidth: 1, autoWidth: true, renderWidth: 3},
				{label: "D", width: 1, contentWidth: 1, autoWidth: true, renderWidth: 3},
			},
			wantRows: []dtWantRow{{height: 1}},
			wantLines: []string{
				" A  B  C  D         ",
				" 4  5               ",
				"                    ",
				"                    ",
				"                    ",
				"                    ",
			},
		},
		{
			name: "update_cell_width",
			css:  fullHeightCSS,
			size: txgeom.Size{Width: 20, Height: 6},
			setup: func(d *DataTable) {
				_, _ = d.AddColumns("12345", "Column2")
				_, _ = d.AddRows([][]any{{"0/0", "0/1"}, {"1/0", "1/1"}, {"2/0", "2/1"}})
			},
			after: func(d *DataTable) {
				_ = d.UpdateCellAt(txgeom.Coordinate{Row: 0, Column: 0}, "123456789", WithDataTableCellUpdateWidth(true))
			},
			wantSize:    txgeom.Size{Width: 20, Height: 6},
			wantVirtual: txgeom.Size{Width: 20, Height: 4},
			wantColumns: []dtWantColumn{
				{label: "12345", width: 5, contentWidth: 9, autoWidth: true, renderWidth: 11},
				{label: "Column2", width: 7, contentWidth: 7, autoWidth: true, renderWidth: 9},
			},
			wantRows: []dtWantRow{{height: 1}, {height: 1}, {height: 1}},
			wantLines: []string{
				" 12345      Column2 ",
				" 123456789  0/1     ",
				" 1/0        1/1     ",
				" 2/0        2/1     ",
				"                    ",
				"                    ",
			},
		},
		{
			name: "update_cell_shrink_width",
			css:  fullHeightCSS,
			size: txgeom.Size{Width: 20, Height: 6},
			setup: func(d *DataTable) {
				_, _ = d.AddColumns("A", "B")
				_, _ = d.AddRow([]any{"123456789", "x"})
			},
			after: func(d *DataTable) {
				_ = d.UpdateCellAt(txgeom.Coordinate{Row: 0, Column: 0}, "y", WithDataTableCellUpdateWidth(true))
			},
			wantSize:    txgeom.Size{Width: 20, Height: 6},
			wantVirtual: txgeom.Size{Width: 6, Height: 2},
			wantColumns: []dtWantColumn{
				{label: "A", width: 1, contentWidth: 1, autoWidth: true, renderWidth: 3},
				{label: "B", width: 1, contentWidth: 1, autoWidth: true, renderWidth: 3},
			},
			wantRows: []dtWantRow{{height: 1}},
			wantLines: []string{
				" A  B               ",
				" y  x               ",
				"                    ",
				"                    ",
				"                    ",
				"                    ",
			},
		},
		{
			name: "padding_change",
			css:  fullHeightCSS,
			size: txgeom.Size{Width: 20, Height: 6},
			setup: func(d *DataTable) {
				_, _ = d.AddColumn("First")
				_, _ = d.AddColumn("Second", WithDataTableColumnWidth(10))
				_, _ = d.AddColumn("Third")
			},
			after: func(d *DataTable) {
				_ = d.SetCellPadding(d.CellPadding() + 5)
			},
			wantSize:    txgeom.Size{Width: 20, Height: 6},
			wantVirtual: txgeom.Size{Width: 56, Height: 1},
			wantColumns: []dtWantColumn{
				{label: "First", width: 5, contentWidth: 5, autoWidth: true, renderWidth: 17},
				{label: "Second", width: 10, contentWidth: 6, autoWidth: false, renderWidth: 22},
				{label: "Third", width: 5, contentWidth: 5, autoWidth: true, renderWidth: 17},
			},
			wantRows: []dtWantRow{},
			wantLines: []string{
				"      First         ",
				"                    ",
				"                    ",
				"                    ",
				"                    ",
				"                    ",
			},
		},
	}
	for _, testCase := range cases {
		dtRunSnapshot(t, testCase)
	}
}

// ---------------------------------------------------------------------------
// Messages, keyboard actions and scrolling
// ---------------------------------------------------------------------------

func dtCountKind(app *dtTestApp, kind string) int {
	count := 0
	for _, event := range app.snapshotEvents() {
		if event.Kind == kind {
			count++
		}
	}
	return count
}

func dtLastOfKind(app *dtTestApp, kind string) (dtTestEvent, bool) {
	events := app.snapshotEvents()
	for index := len(events) - 1; index >= 0; index-- {
		if events[index].Kind == kind {
			return events[index], true
		}
	}
	return dtTestEvent{}, false
}

func dtActionAllowed(t *testing.T, name string, err error) {
	t.Helper()
	if err == nil {
		return
	}
	if _, ok := errors.AsType[*txbinding.SkipAction](err); ok {
		return
	}
	t.Errorf("%s returned unexpected error: %v", name, err)
}

func dtCallAction(t *testing.T, pilot *Pilot, name string, action func() error) {
	t.Helper()
	dtActionAllowed(t, name, action())
	dtSettle(pilot)
}

func TestDataTableMessageEmission(t *testing.T) {
	table := NewDataTable(WithID("table"))
	app := dtNewTestApp(table)
	dtRun(t, app, txgeom.Size{Width: 80, Height: 24}, "", func(pilot *Pilot) {
		app.SetFocus(table)
		dtSettle(pilot)
		if got := app.eventKinds(); len(got) != 0 {
			t.Fatalf("initial events = %v, want none", got)
		}

		columnKeys, err := table.AddColumns("Column0", "Column1")
		if err != nil {
			t.Fatalf("AddColumns: %v", err)
		}
		rowKeys, err := table.AddRows([][]any{
			{"0/0", "0/1"},
			{"1/0", "1/1"},
			{"2/0", "2/1"},
		})
		if err != nil {
			t.Fatalf("AddRows: %v", err)
		}
		expected := make([]string, 1, 9)
		expected[0] = "CellHighlighted"
		dtWaitEvents(t, app, pilot, expected)

		// Pressing Enter when the cursor is on a cell emits CellSelected.
		if err := pilot.Press("enter"); err != nil {
			t.Fatalf("Press enter: %v", err)
		}
		expected = append(expected, "CellSelected")
		dtWaitEvents(t, app, pilot, expected)

		// Moving the cursor left and up at the origin emits nothing.
		if err := pilot.Press("left", "up"); err != nil {
			t.Fatalf("Press left/up: %v", err)
		}
		dtSettle(pilot)
		if got := app.eventKinds(); !dtEqualStrings(got, expected) {
			t.Errorf("events after left/up = %v, want %v", got, expected)
		}

		// Row cursor.
		if err := table.SetCursorType(CursorTypeRow); err != nil {
			t.Fatalf("SetCursorType row: %v", err)
		}
		expected = append(expected, "RowHighlighted")
		dtWaitEvents(t, app, pilot, expected)

		if err := pilot.Press("enter"); err != nil {
			t.Fatalf("Press enter row: %v", err)
		}
		expected = append(expected, "RowSelected")
		dtWaitEvents(t, app, pilot, expected)

		// Column cursor.
		if err := table.SetCursorType(CursorTypeColumn); err != nil {
			t.Fatalf("SetCursorType column: %v", err)
		}
		expected = append(expected, "ColumnHighlighted")
		dtWaitEvents(t, app, pilot, expected)

		if err := pilot.Press("enter"); err != nil {
			t.Fatalf("Press enter column: %v", err)
		}
		expected = append(expected, "ColumnSelected")
		dtWaitEvents(t, app, pilot, expected)

		// No cursor: no messages at all.
		if err := table.SetCursorType(CursorTypeNone); err != nil {
			t.Fatalf("SetCursorType none: %v", err)
		}
		if err := pilot.Press("up", "down", "left", "right", "enter"); err != nil {
			t.Fatalf("Press none keys: %v", err)
		}
		dtSettle(pilot)
		if got := app.eventKinds(); !dtEqualStrings(got, expected) {
			t.Errorf("events with none cursor = %v, want %v", got, expected)
		}

		// With show_cursor false, switching back to a visible cursor type still
		// emits no messages.
		if err := table.SetShowCursor(false); err != nil {
			t.Fatalf("SetShowCursor false: %v", err)
		}
		if err := table.SetCursorType(CursorTypeCell); err != nil {
			t.Fatalf("SetCursorType cell: %v", err)
		}
		if err := pilot.Press("up", "down", "left", "right", "enter"); err != nil {
			t.Fatalf("Press hidden cursor keys: %v", err)
		}
		dtSettle(pilot)
		if got := app.eventKinds(); !dtEqualStrings(got, expected) {
			t.Errorf("events with show_cursor=false = %v, want %v", got, expected)
		}

		// Showing the cursor again emits the appropriate highlight message.
		if err := table.SetShowCursor(true); err != nil {
			t.Fatalf("SetShowCursor true: %v", err)
		}
		expected = append(expected, "CellHighlighted")
		dtWaitEvents(t, app, pilot, expected)

		if err := table.SetShowCursor(false); err != nil {
			t.Fatalf("SetShowCursor false 2: %v", err)
		}
		if err := table.SetCursorType(CursorTypeRow); err != nil {
			t.Fatalf("SetCursorType row 2: %v", err)
		}
		if err := table.SetShowCursor(true); err != nil {
			t.Fatalf("SetShowCursor true 2: %v", err)
		}
		expected = append(expected, "RowHighlighted")
		dtWaitEvents(t, app, pilot, expected)

		if err := table.SetShowCursor(false); err != nil {
			t.Fatalf("SetShowCursor false 3: %v", err)
		}
		if err := table.SetCursorType(CursorTypeColumn); err != nil {
			t.Fatalf("SetCursorType column 2: %v", err)
		}
		if err := table.SetShowCursor(true); err != nil {
			t.Fatalf("SetShowCursor true 3: %v", err)
		}
		expected = append(expected, "ColumnHighlighted")
		events := dtWaitEvents(t, app, pilot, expected)

		if err := table.SetCursorType(CursorTypeNone); err != nil {
			t.Fatalf("SetCursorType none 2: %v", err)
		}
		if err := pilot.Press("up", "down", "left", "right", "enter"); err != nil {
			t.Fatalf("Press none keys 2: %v", err)
		}
		dtSettle(pilot)
		if got := app.eventKinds(); !dtEqualStrings(got, expected) {
			t.Errorf("final events = %v, want %v", got, expected)
		}

		if len(events) != 9 {
			t.Fatalf("got %d events, want 9: %+v", len(events), events)
		}
		wantCellKey := CellKey{RowKey: rowKeys[0], ColumnKey: columnKeys[0]}
		if events[0].Kind != "CellHighlighted" || events[0].Value != "0/0" ||
			events[0].Coordinate != (txgeom.Coordinate{Row: 0, Column: 0}) || events[0].CellKey != wantCellKey {
			t.Errorf("initial CellHighlighted = %+v", events[0])
		}
		if events[1].Kind != "CellSelected" || events[1].Value != "0/0" ||
			events[1].Coordinate != (txgeom.Coordinate{Row: 0, Column: 0}) || events[1].CellKey != wantCellKey {
			t.Errorf("CellSelected = %+v", events[1])
		}
		if events[2].Kind != "RowHighlighted" || events[2].CursorRow != 0 || events[2].RowKey != rowKeys[0] {
			t.Errorf("RowHighlighted = %+v", events[2])
		}
		if events[3].Kind != "RowSelected" || events[3].CursorRow != 0 || events[3].RowKey != rowKeys[0] {
			t.Errorf("RowSelected = %+v", events[3])
		}
		if events[4].Kind != "ColumnHighlighted" || events[4].CursorColumn != 0 || events[4].ColumnKey != columnKeys[0] {
			t.Errorf("ColumnHighlighted = %+v", events[4])
		}
		if events[5].Kind != "ColumnSelected" || events[5].CursorColumn != 0 || events[5].ColumnKey != columnKeys[0] {
			t.Errorf("ColumnSelected = %+v", events[5])
		}
		if events[6].Kind != "CellHighlighted" || events[6].Coordinate != (txgeom.Coordinate{Row: 0, Column: 0}) {
			t.Errorf("re-shown CellHighlighted = %+v", events[6])
		}
		if events[7].Kind != "RowHighlighted" || events[7].CursorRow != 0 || events[7].RowKey != rowKeys[0] {
			t.Errorf("re-shown RowHighlighted = %+v", events[7])
		}
		if events[8].Kind != "ColumnHighlighted" || events[8].CursorColumn != 0 || events[8].ColumnKey != columnKeys[0] {
			t.Errorf("re-shown ColumnHighlighted = %+v", events[8])
		}
	})
}

func TestDataTableEmptyTableInteractions(t *testing.T) {
	table := NewDataTable(WithID("table"))
	app := dtNewTestApp(table)
	dtRun(t, app, txgeom.Size{Width: 20, Height: 6}, "", func(pilot *Pilot) {
		app.SetFocus(table)
		dtSettle(pilot)
		if err := pilot.Press("enter", "up", "down", "left", "right", "home", "end", "pagedown", "pageup"); err != nil {
			t.Fatalf("Press empty table keys: %v", err)
		}
		dtSettle(pilot)
		if got := app.eventKinds(); len(got) != 0 {
			t.Errorf("empty table events = %v, want none", got)
		}
		if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
			t.Errorf("empty table cursor = %+v, want (0, 0)", got)
		}
	})
}

func TestDataTableScrollingAndCursorActions(t *testing.T) {
	headerLine := " A    B             "
	cases := []struct {
		name        string
		cursorType  CursorType
		presses     []string
		wantCursor  txgeom.Coordinate
		wantScrollY float64
		wantLines   []string
	}{
		{
			name:        "initial",
			cursorType:  CursorTypeCell,
			wantCursor:  txgeom.Coordinate{Row: 0, Column: 0},
			wantScrollY: 0,
			wantLines: []string{
				headerLine,
				" r0   v0            ",
				" r1   v1            ",
				" r2   v2            ",
				" r3   v3            ",
				" r4   v4            ",
			},
		},
		{
			name:        "pagedown",
			cursorType:  CursorTypeCell,
			presses:     []string{"pagedown"},
			wantCursor:  txgeom.Coordinate{Row: 5, Column: 0},
			wantScrollY: 5,
			wantLines: []string{
				headerLine,
				" r5   v5            ",
				" r6   v6            ",
				" r7   v7            ",
				" r8   v8            ",
				" r9   v9            ",
			},
		},
		{
			name:        "pagedown2",
			cursorType:  CursorTypeCell,
			presses:     []string{"pagedown", "pagedown"},
			wantCursor:  txgeom.Coordinate{Row: 10, Column: 0},
			wantScrollY: 10,
			wantLines: []string{
				headerLine,
				" r10  v10           ",
				" r11  v11           ",
				" r12  v12           ",
				" r13  v13           ",
				" r14  v14           ",
			},
		},
		{
			name:        "down_end",
			cursorType:  CursorTypeCell,
			presses:     []string{"down", "down", "end"},
			wantCursor:  txgeom.Coordinate{Row: 2, Column: 1},
			wantScrollY: 0,
			wantLines: []string{
				headerLine,
				" r0   v0            ",
				" r1   v1            ",
				" r2   v2            ",
				" r3   v3            ",
				" r4   v4            ",
			},
		},
		{
			name:        "ctrl_end",
			cursorType:  CursorTypeCell,
			presses:     []string{"ctrl+end"},
			wantCursor:  txgeom.Coordinate{Row: 19, Column: 0},
			wantScrollY: 15,
			wantLines: []string{
				headerLine,
				" r15  v15           ",
				" r16  v16           ",
				" r17  v17           ",
				" r18  v18           ",
				" r19  v19           ",
			},
		},
		{
			name:        "ctrl_home",
			cursorType:  CursorTypeCell,
			presses:     []string{"down", "down", "down", "ctrl+home"},
			wantCursor:  txgeom.Coordinate{Row: 0, Column: 0},
			wantScrollY: 0,
			wantLines: []string{
				headerLine,
				" r0   v0            ",
				" r1   v1            ",
				" r2   v2            ",
				" r3   v3            ",
				" r4   v4            ",
			},
		},
		{
			name:        "row_down",
			cursorType:  CursorTypeRow,
			presses:     []string{"down"},
			wantCursor:  txgeom.Coordinate{Row: 1, Column: 0},
			wantScrollY: 0,
			wantLines: []string{
				headerLine,
				" r0   v0            ",
				" r1   v1            ",
				" r2   v2            ",
				" r3   v3            ",
				" r4   v4            ",
			},
		},
		{
			name:        "col_right",
			cursorType:  CursorTypeColumn,
			presses:     []string{"right"},
			wantCursor:  txgeom.Coordinate{Row: 0, Column: 1},
			wantScrollY: 0,
			wantLines: []string{
				headerLine,
				" r0   v0            ",
				" r1   v1            ",
				" r2   v2            ",
				" r3   v3            ",
				" r4   v4            ",
			},
		},
		{
			name:        "pagedown_row",
			cursorType:  CursorTypeRow,
			presses:     []string{"pagedown"},
			wantCursor:  txgeom.Coordinate{Row: 5, Column: 0},
			wantScrollY: 5,
			wantLines: []string{
				headerLine,
				" r5   v5            ",
				" r6   v6            ",
				" r7   v7            ",
				" r8   v8            ",
				" r9   v9            ",
			},
		},
		{
			name:        "pageup_after",
			cursorType:  CursorTypeCell,
			presses:     []string{"pagedown", "pagedown", "pageup"},
			wantCursor:  txgeom.Coordinate{Row: 5, Column: 0},
			wantScrollY: 5,
			wantLines: []string{
				headerLine,
				" r5   v5            ",
				" r6   v6            ",
				" r7   v7            ",
				" r8   v8            ",
				" r9   v9            ",
			},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			table := NewDataTable(WithID("table"))
			app := dtNewTestApp(table)
			dtRun(t, app, txgeom.Size{Width: 20, Height: 6}, "DataTable { height: 100%; }", func(pilot *Pilot) {
				app.SetFocus(table)
				if err := table.SetCursorType(testCase.cursorType); err != nil {
					t.Fatalf("SetCursorType: %v", err)
				}
				if _, err := table.AddColumns("A", "B"); err != nil {
					t.Fatalf("AddColumns: %v", err)
				}
				for index := 0; index < 20; index++ {
					if _, err := table.AddRow([]any{fmt.Sprintf("r%d", index), fmt.Sprintf("v%d", index)}); err != nil {
						t.Fatalf("AddRow %d: %v", index, err)
					}
				}
				dtSettle(pilot)
				dtWaitFor(t, pilot, "initial layout for "+testCase.name, func() bool {
					return table.Size() == (txgeom.Size{Width: 20, Height: 6}) &&
						table.VirtualSize() == (txgeom.Size{Width: 10, Height: 21})
				})
				if len(testCase.presses) > 0 {
					if err := pilot.Press(testCase.presses...); err != nil {
						t.Fatalf("Press %v: %v", testCase.presses, err)
					}
				}
				dtWaitFor(t, pilot, "cursor and scroll for "+testCase.name, func() bool {
					return table.CursorCoordinate() == testCase.wantCursor &&
						table.ScrollY() == testCase.wantScrollY
				})
				dtSettle(pilot)

				if got := table.CursorCoordinate(); got != testCase.wantCursor {
					t.Errorf("cursor = %+v, want %+v", got, testCase.wantCursor)
				}
				if got := table.ScrollY(); got != testCase.wantScrollY {
					t.Errorf("scroll_y = %v, want %v", got, testCase.wantScrollY)
				}
				if got := table.ScrollX(); got != 0 {
					t.Errorf("scroll_x = %v, want 0", got)
				}
				if got := table.HoverCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
					t.Errorf("hover = %+v, want (0, 0)", got)
				}
				for y, want := range testCase.wantLines {
					if got := table.RenderLine(y).Text(); got != want {
						t.Errorf("line %d = %q, want %q", y, got, want)
					}
				}
			})
		})
	}
}

func TestDataTableCursorHighlightEvents(t *testing.T) {
	t.Run("cell", func(t *testing.T) {
		table := NewDataTable(WithID("table"))
		app := dtNewTestApp(table)
		dtRun(t, app, txgeom.Size{Width: 40, Height: 10}, "", func(pilot *Pilot) {
			app.SetFocus(table)
			columnKeys, err := table.AddColumns("A", "B")
			if err != nil {
				t.Fatalf("AddColumns: %v", err)
			}
			_, _ = table.AddRow([]any{0, 1})
			rowTwoKey, _ := table.AddRow([]any{2, 3})
			events := dtWaitEvents(t, app, pilot, []string{"CellHighlighted"})
			if events[0].Value != 0 || events[0].Coordinate != (txgeom.Coordinate{Row: 0, Column: 0}) {
				t.Errorf("initial CellHighlighted = %+v", events[0])
			}

			// At the origin, up/left do nothing and emit nothing.
			dtCallAction(t, pilot, "cursor_up", table.ActionCursorUp)
			dtCallAction(t, pilot, "cursor_left", table.ActionCursorLeft)
			events = dtWaitEvents(t, app, pilot, []string{"CellHighlighted"})
			if events[0].Value != 0 {
				t.Errorf("after no-op cursor moves: %+v", events)
			}

			dtCallAction(t, pilot, "cursor_down", table.ActionCursorDown)
			events = dtWaitEvents(t, app, pilot, []string{"CellHighlighted", "CellHighlighted"})
			latest := events[len(events)-1]
			if latest.Value != 2 || latest.Coordinate != (txgeom.Coordinate{Row: 1, Column: 0}) ||
				latest.CellKey != (CellKey{RowKey: rowTwoKey, ColumnKey: columnKeys[0]}) {
				t.Errorf("down CellHighlighted = %+v", latest)
			}

			dtCallAction(t, pilot, "cursor_right", table.ActionCursorRight)
			events = dtWaitEvents(t, app, pilot, []string{"CellHighlighted", "CellHighlighted", "CellHighlighted"})
			latest = events[len(events)-1]
			if latest.Value != 3 || latest.Coordinate != (txgeom.Coordinate{Row: 1, Column: 1}) ||
				latest.CellKey != (CellKey{RowKey: rowTwoKey, ColumnKey: columnKeys[1]}) {
				t.Errorf("right CellHighlighted = %+v", latest)
			}
		})
	})

	t.Run("row", func(t *testing.T) {
		table := NewDataTable(WithID("table"))
		app := dtNewTestApp(table)
		dtRun(t, app, txgeom.Size{Width: 40, Height: 10}, "", func(pilot *Pilot) {
			app.SetFocus(table)
			_ = table.SetCursorType(CursorTypeRow)
			if _, err := table.AddColumns("A", "B"); err != nil {
				t.Fatalf("AddColumns: %v", err)
			}
			rowOneKey, _ := table.AddRow([]any{0, 1})
			rowTwoKey, _ := table.AddRow([]any{2, 3})
			events := dtWaitEvents(t, app, pilot, []string{"RowHighlighted"})
			if events[0].CursorRow != 0 || events[0].RowKey != rowOneKey {
				t.Errorf("initial RowHighlighted = %+v", events[0])
			}

			dtCallAction(t, pilot, "cursor_up", table.ActionCursorUp)
			dtCallAction(t, pilot, "cursor_left", table.ActionCursorLeft)
			dtCallAction(t, pilot, "cursor_right", table.ActionCursorRight)
			events = dtWaitEvents(t, app, pilot, []string{"RowHighlighted"})
			if events[0].RowKey != rowOneKey {
				t.Errorf("after no-op row moves: %+v", events)
			}

			dtCallAction(t, pilot, "cursor_down", table.ActionCursorDown)
			events = dtWaitEvents(t, app, pilot, []string{"RowHighlighted", "RowHighlighted"})
			latest := events[len(events)-1]
			if latest.CursorRow != 1 || latest.RowKey != rowTwoKey {
				t.Errorf("down RowHighlighted = %+v", latest)
			}

			dtCallAction(t, pilot, "cursor_up", table.ActionCursorUp)
			events = dtWaitEvents(t, app, pilot, []string{"RowHighlighted", "RowHighlighted", "RowHighlighted"})
			latest = events[len(events)-1]
			if latest.CursorRow != 0 || latest.RowKey != rowOneKey {
				t.Errorf("up RowHighlighted = %+v", latest)
			}
		})
	})

	t.Run("column", func(t *testing.T) {
		table := NewDataTable(WithID("table"))
		app := dtNewTestApp(table)
		dtRun(t, app, txgeom.Size{Width: 40, Height: 10}, "", func(pilot *Pilot) {
			app.SetFocus(table)
			_ = table.SetCursorType(CursorTypeColumn)
			columnKeys, err := table.AddColumns("A", "B")
			if err != nil {
				t.Fatalf("AddColumns: %v", err)
			}
			_, _ = table.AddRow([]any{0, 1})
			_, _ = table.AddRow([]any{2, 3})
			events := dtWaitEvents(t, app, pilot, []string{"ColumnHighlighted"})
			if events[0].CursorColumn != 0 || events[0].ColumnKey != columnKeys[0] {
				t.Errorf("initial ColumnHighlighted = %+v", events[0])
			}

			dtCallAction(t, pilot, "cursor_left", table.ActionCursorLeft)
			dtCallAction(t, pilot, "cursor_up", table.ActionCursorUp)
			dtCallAction(t, pilot, "cursor_down", table.ActionCursorDown)
			events = dtWaitEvents(t, app, pilot, []string{"ColumnHighlighted"})
			if events[0].ColumnKey != columnKeys[0] {
				t.Errorf("after no-op column moves: %+v", events)
			}

			dtCallAction(t, pilot, "cursor_right", table.ActionCursorRight)
			events = dtWaitEvents(t, app, pilot, []string{"ColumnHighlighted", "ColumnHighlighted"})
			latest := events[len(events)-1]
			if latest.CursorColumn != 1 || latest.ColumnKey != columnKeys[1] {
				t.Errorf("right ColumnHighlighted = %+v", latest)
			}

			dtCallAction(t, pilot, "cursor_left", table.ActionCursorLeft)
			events = dtWaitEvents(t, app, pilot, []string{"ColumnHighlighted", "ColumnHighlighted", "ColumnHighlighted"})
			latest = events[len(events)-1]
			if latest.CursorColumn != 0 || latest.ColumnKey != columnKeys[0] {
				t.Errorf("left ColumnHighlighted = %+v", latest)
			}
		})
	})
}

func TestDataTableActionFallbacks(t *testing.T) {
	dtSetupBigTable := func(t *testing.T, table *DataTable) ([]ColumnKey, []RowKey) {
		t.Helper()
		columns, err := table.AddColumns("A", "B")
		if err != nil {
			t.Fatalf("AddColumns: %v", err)
		}
		rows := make([]RowKey, 0, 20)
		for index := 0; index < 20; index++ {
			key, err := table.AddRow([]any{fmt.Sprintf("r%d", index), fmt.Sprintf("v%d", index)})
			if err != nil {
				t.Fatalf("AddRow %d: %v", index, err)
			}
			rows = append(rows, key)
		}
		return columns, rows
	}

	callAllActions := func(t *testing.T, pilot *Pilot, table *DataTable) {
		t.Helper()
		actions := []struct {
			name string
			fn   func() error
		}{
			{"page_down", table.ActionPageDown},
			{"page_up", table.ActionPageUp},
			{"page_left", table.ActionPageLeft},
			{"page_right", table.ActionPageRight},
			{"scroll_top", table.ActionScrollTop},
			{"scroll_bottom", table.ActionScrollBottom},
			{"scroll_home", table.ActionScrollHome},
			{"scroll_end", table.ActionScrollEnd},
			{"cursor_up", table.ActionCursorUp},
			{"cursor_down", table.ActionCursorDown},
			{"cursor_right", table.ActionCursorRight},
			{"cursor_left", table.ActionCursorLeft},
			{"select_cursor", table.ActionSelectCursor},
		}
		for _, action := range actions {
			dtCallAction(t, pilot, action.name, action.fn)
		}
	}

	t.Run("none_cursor", func(t *testing.T) {
		table := NewDataTable(WithID("table"))
		app := dtNewTestApp(table)
		dtRun(t, app, txgeom.Size{Width: 20, Height: 6}, "DataTable { height: 100%; }", func(pilot *Pilot) {
			app.SetFocus(table)
			_ = table.SetCursorType(CursorTypeNone)
			dtSetupBigTable(t, table)
			dtSettle(pilot)
			dtWaitFor(t, pilot, "layout", func() bool { return table.Size() == (txgeom.Size{Width: 20, Height: 6}) })
			app.resetEvents()
			callAllActions(t, pilot, table)
			if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
				t.Errorf("cursor = %+v, want (0, 0)", got)
			}
			if got := app.eventKinds(); len(got) != 0 {
				t.Errorf("events = %v, want none", got)
			}
		})
	})

	t.Run("row_cursor", func(t *testing.T) {
		table := NewDataTable(WithID("table"))
		app := dtNewTestApp(table)
		dtRun(t, app, txgeom.Size{Width: 20, Height: 6}, "DataTable { height: 100%; }", func(pilot *Pilot) {
			app.SetFocus(table)
			_ = table.SetCursorType(CursorTypeRow)
			columns, rows := dtSetupBigTable(t, table)
			dtSettle(pilot)
			dtWaitFor(t, pilot, "layout", func() bool { return table.Size() == (txgeom.Size{Width: 20, Height: 6}) })
			dtWaitFor(t, pilot, "initial RowHighlighted", func() bool { return dtCountKind(app, "RowHighlighted") >= 1 })
			app.resetEvents()

			// Horizontal actions and cursor_up at the top fall back to scrolling.
			dtCallAction(t, pilot, "cursor_left", table.ActionCursorLeft)
			dtCallAction(t, pilot, "cursor_right", table.ActionCursorRight)
			dtCallAction(t, pilot, "scroll_home", table.ActionScrollHome)
			dtCallAction(t, pilot, "scroll_end", table.ActionScrollEnd)
			dtCallAction(t, pilot, "page_left", table.ActionPageLeft)
			dtCallAction(t, pilot, "page_right", table.ActionPageRight)
			dtCallAction(t, pilot, "cursor_up", table.ActionCursorUp)
			if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
				t.Errorf("cursor after fallback actions = %+v, want (0, 0)", got)
			}

			dtCallAction(t, pilot, "cursor_down", table.ActionCursorDown)
			if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 1, Column: 0}) {
				t.Errorf("cursor after cursor_down = %+v, want (1, 0)", got)
			}
			dtCallAction(t, pilot, "cursor_down", table.ActionCursorDown)
			if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 2, Column: 0}) {
				t.Errorf("cursor after cursor_down 2 = %+v, want (2, 0)", got)
			}
			dtCallAction(t, pilot, "cursor_up", table.ActionCursorUp)
			if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 1, Column: 0}) {
				t.Errorf("cursor after cursor_up = %+v, want (1, 0)", got)
			}
			dtCallAction(t, pilot, "scroll_top", table.ActionScrollTop)
			if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
				t.Errorf("cursor after scroll_top = %+v, want (0, 0)", got)
			}
			dtCallAction(t, pilot, "scroll_bottom", table.ActionScrollBottom)
			if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 19, Column: 0}) {
				t.Errorf("cursor after scroll_bottom = %+v, want (19, 0)", got)
			}
			dtCallAction(t, pilot, "page_up", table.ActionPageUp)
			afterPageUp := table.CursorCoordinate()
			if afterPageUp.Row >= 19 || afterPageUp.Row < 0 {
				t.Errorf("cursor after page_up = %+v, want row in [0, 18]", afterPageUp)
			}
			dtCallAction(t, pilot, "page_down", table.ActionPageDown)
			if afterPageDown := table.CursorCoordinate(); afterPageDown.Row <= afterPageUp.Row || afterPageDown.Row > 19 {
				t.Errorf("cursor after page_down = %+v, want row > %d", afterPageDown, afterPageUp.Row)
			}

			app.resetEvents()
			dtCallAction(t, pilot, "select_cursor", table.ActionSelectCursor)
			dtWaitFor(t, pilot, "RowSelected", func() bool { return dtCountKind(app, "RowSelected") == 1 })
			event, ok := dtLastOfKind(app, "RowSelected")
			if !ok || event.CursorRow != table.CursorRow() || event.RowKey != rows[table.CursorRow()] {
				t.Errorf("RowSelected = %+v, want cursor row %d key %v (columns %v)", event, table.CursorRow(), rows[table.CursorRow()], columns)
			}
		})
	})

	t.Run("column_cursor", func(t *testing.T) {
		table := NewDataTable(WithID("table"))
		app := dtNewTestApp(table)
		dtRun(t, app, txgeom.Size{Width: 20, Height: 6}, "DataTable { height: 100%; }", func(pilot *Pilot) {
			app.SetFocus(table)
			_ = table.SetCursorType(CursorTypeColumn)
			columns, _ := dtSetupBigTable(t, table)
			dtSettle(pilot)
			dtWaitFor(t, pilot, "layout", func() bool { return table.Size() == (txgeom.Size{Width: 20, Height: 6}) })
			dtWaitFor(t, pilot, "initial ColumnHighlighted", func() bool { return dtCountKind(app, "ColumnHighlighted") >= 1 })
			app.resetEvents()

			// Vertical actions fall back to scrolling for a column cursor.
			dtCallAction(t, pilot, "cursor_up", table.ActionCursorUp)
			dtCallAction(t, pilot, "cursor_down", table.ActionCursorDown)
			dtCallAction(t, pilot, "page_down", table.ActionPageDown)
			dtCallAction(t, pilot, "page_up", table.ActionPageUp)
			dtCallAction(t, pilot, "scroll_top", table.ActionScrollTop)
			dtCallAction(t, pilot, "scroll_bottom", table.ActionScrollBottom)
			dtCallAction(t, pilot, "page_left", table.ActionPageLeft)
			dtCallAction(t, pilot, "page_right", table.ActionPageRight)
			if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
				t.Errorf("cursor after fallback actions = %+v, want (0, 0)", got)
			}

			dtCallAction(t, pilot, "cursor_right", table.ActionCursorRight)
			if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 1}) {
				t.Errorf("cursor after cursor_right = %+v, want (0, 1)", got)
			}
			dtCallAction(t, pilot, "cursor_left", table.ActionCursorLeft)
			if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
				t.Errorf("cursor after cursor_left = %+v, want (0, 0)", got)
			}
			dtCallAction(t, pilot, "scroll_end", table.ActionScrollEnd)
			if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 1}) {
				t.Errorf("cursor after scroll_end = %+v, want (0, 1)", got)
			}
			dtCallAction(t, pilot, "scroll_home", table.ActionScrollHome)
			if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
				t.Errorf("cursor after scroll_home = %+v, want (0, 0)", got)
			}

			app.resetEvents()
			dtCallAction(t, pilot, "select_cursor", table.ActionSelectCursor)
			dtWaitFor(t, pilot, "ColumnSelected", func() bool { return dtCountKind(app, "ColumnSelected") == 1 })
			event, ok := dtLastOfKind(app, "ColumnSelected")
			if !ok || event.CursorColumn != 0 || event.ColumnKey != columns[0] {
				t.Errorf("ColumnSelected = %+v, want column 0 key %v", event, columns[0])
			}
		})
	})

	t.Run("hidden_cell_cursor", func(t *testing.T) {
		table := NewDataTable(WithID("table"))
		app := dtNewTestApp(table)
		dtRun(t, app, txgeom.Size{Width: 20, Height: 6}, "DataTable { height: 100%; }", func(pilot *Pilot) {
			app.SetFocus(table)
			_ = table.SetShowCursor(false)
			_ = table.SetCursorType(CursorTypeCell)
			dtSetupBigTable(t, table)
			dtSettle(pilot)
			dtWaitFor(t, pilot, "layout", func() bool { return table.Size() == (txgeom.Size{Width: 20, Height: 6}) })
			app.resetEvents()
			callAllActions(t, pilot, table)
			if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
				t.Errorf("cursor = %+v, want (0, 0)", got)
			}
			if got := app.eventKinds(); len(got) != 0 {
				t.Errorf("events = %v, want none", got)
			}
		})
	})
}

// ---------------------------------------------------------------------------
// Mouse interactions
// ---------------------------------------------------------------------------

func TestDataTableMouseInteractions(t *testing.T) {
	t.Run("click_cell", func(t *testing.T) {
		table := NewDataTable(WithID("table"))
		app := dtNewTestApp(table)
		dtRun(t, app, txgeom.Size{Width: 20, Height: 8}, "", func(pilot *Pilot) {
			app.SetFocus(table)
			columnKey, err := table.AddColumn("ABC")
			if err != nil {
				t.Fatalf("AddColumn: %v", err)
			}
			_, _ = table.AddRow([]any{"123"})
			rowKey, _ := table.AddRow([]any{"456"})
			events := dtWaitEvents(t, app, pilot, []string{"CellHighlighted"})
			if events[0].Value != "123" || events[0].Coordinate != (txgeom.Coordinate{Row: 0, Column: 0}) {
				t.Errorf("initial CellHighlighted = %+v", events[0])
			}

			if _, err := pilot.Click(table, WithMouseOffsetXY(1, 2)); err != nil {
				t.Fatalf("Click 1: %v", err)
			}
			events = dtWaitEvents(t, app, pilot, []string{"CellHighlighted", "CellHighlighted"})
			wantKey := CellKey{RowKey: rowKey, ColumnKey: columnKey}
			if events[1].Value != "456" || events[1].Coordinate != (txgeom.Coordinate{Row: 1, Column: 0}) || events[1].CellKey != wantKey {
				t.Errorf("click CellHighlighted = %+v", events[1])
			}

			if _, err := pilot.Click(table, WithMouseOffsetXY(1, 2)); err != nil {
				t.Fatalf("Click 2: %v", err)
			}
			events = dtWaitEvents(t, app, pilot, []string{"CellHighlighted", "CellHighlighted", "CellSelected"})
			if events[2].Value != "456" || events[2].Coordinate != (txgeom.Coordinate{Row: 1, Column: 0}) || events[2].CellKey != wantKey {
				t.Errorf("click CellSelected = %+v", events[2])
			}
		})
	})

	t.Run("click_row_cursor", func(t *testing.T) {
		table := NewDataTable(WithID("table"))
		app := dtNewTestApp(table)
		dtRun(t, app, txgeom.Size{Width: 20, Height: 8}, "", func(pilot *Pilot) {
			app.SetFocus(table)
			_ = table.SetCursorType(CursorTypeRow)
			_, _ = table.AddColumn("ABC")
			_, _ = table.AddRow([]any{"123"})
			rowKey, _ := table.AddRow([]any{"456"})
			events := dtWaitEvents(t, app, pilot, []string{"RowHighlighted"})
			if events[0].CursorRow != 0 {
				t.Errorf("initial RowHighlighted = %+v", events[0])
			}

			if _, err := pilot.Click(table, WithMouseOffsetXY(1, 2)); err != nil {
				t.Fatalf("Click 1: %v", err)
			}
			events = dtWaitEvents(t, app, pilot, []string{"RowHighlighted", "RowHighlighted"})
			if events[1].CursorRow != 1 || events[1].RowKey != rowKey {
				t.Errorf("click RowHighlighted = %+v", events[1])
			}

			app.resetEvents()
			if _, err := pilot.Click(table, WithMouseOffsetXY(1, 2)); err != nil {
				t.Fatalf("Click 2: %v", err)
			}
			events = dtWaitEvents(t, app, pilot, []string{"RowSelected"})
			if events[0].CursorRow != 1 || events[0].RowKey != rowKey {
				t.Errorf("click RowSelected = %+v", events[0])
			}
		})
	})

	t.Run("click_column_cursor", func(t *testing.T) {
		table := NewDataTable(WithID("table"))
		app := dtNewTestApp(table)
		dtRun(t, app, txgeom.Size{Width: 20, Height: 8}, "", func(pilot *Pilot) {
			app.SetFocus(table)
			_ = table.SetCursorType(CursorTypeColumn)
			columnKey, err := table.AddColumn("ABC")
			if err != nil {
				t.Fatalf("AddColumn: %v", err)
			}
			_, _ = table.AddRow([]any{"123"})
			_, _ = table.AddRow([]any{"456"})
			events := dtWaitEvents(t, app, pilot, []string{"ColumnHighlighted"})
			if events[0].CursorColumn != 0 || events[0].ColumnKey != columnKey {
				t.Errorf("initial ColumnHighlighted = %+v", events[0])
			}

			if _, err := pilot.Click(table, WithMouseOffsetXY(1, 2)); err != nil {
				t.Fatalf("Click 1: %v", err)
			}
			events = dtWaitEvents(t, app, pilot, []string{"ColumnHighlighted", "ColumnHighlighted"})
			if events[1].CursorColumn != 0 || events[1].ColumnKey != columnKey {
				t.Errorf("click ColumnHighlighted = %+v", events[1])
			}

			if _, err := pilot.Click(table, WithMouseOffsetXY(1, 2)); err != nil {
				t.Fatalf("Click 2: %v", err)
			}
			events = dtWaitEvents(t, app, pilot, []string{"ColumnHighlighted", "ColumnHighlighted", "ColumnSelected"})
			if events[2].CursorColumn != 0 || events[2].ColumnKey != columnKey {
				t.Errorf("click ColumnSelected = %+v", events[2])
			}
		})
	})

	t.Run("hover_and_leave", func(t *testing.T) {
		table := NewDataTable(WithID("table"))
		app := dtNewTestApp(table)
		dtRun(t, app, txgeom.Size{Width: 20, Height: 8}, "", func(pilot *Pilot) {
			app.SetFocus(table)
			_, _ = table.AddColumn("ABC")
			_, _ = table.AddRow([]any{"123"})
			_, _ = table.AddRow([]any{"456"})
			dtSettle(pilot)
			dtWaitFor(t, pilot, "table layout", func() bool {
				return table.Size() == (txgeom.Size{Width: 20, Height: 3})
			})
			if got := table.HoverCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
				t.Errorf("initial hover = %+v, want (0, 0)", got)
			}

			if _, err := pilot.HoverWidget(table, WithMouseOffsetXY(2, 2)); err != nil {
				t.Fatalf("Hover cell: %v", err)
			}
			dtWaitFor(t, pilot, "hover coordinate (1, 0)", func() bool {
				return table.HoverCoordinate() == (txgeom.Coordinate{Row: 1, Column: 0})
			})
			if !table.showHoverCursor {
				t.Errorf("expected hover cursor to be visible")
			}

			// Move the mouse outside any table cell but still within the widget.
			if _, err := pilot.HoverWidget(table, WithMouseOffsetXY(10, 2)); err != nil {
				t.Fatalf("Hover out of bounds: %v", err)
			}
			dtWaitFor(t, pilot, "hover cursor hidden out of bounds", func() bool {
				return !table.showHoverCursor
			})
			if got := table.HoverCoordinate(); got != (txgeom.Coordinate{Row: 1, Column: 0}) {
				t.Errorf("hover coordinate after out-of-bounds hover = %+v, want (1, 0)", got)
			}

			// Hover a cell again, then move the mouse completely outside the widget.
			if _, err := pilot.HoverWidget(table, WithMouseOffsetXY(2, 2)); err != nil {
				t.Fatalf("Hover cell again: %v", err)
			}
			dtWaitFor(t, pilot, "hover cursor visible again", func() bool {
				return table.showHoverCursor
			})
			if _, err := pilot.HoverWidget(table, WithMouseOffsetXY(5, 5)); err != nil {
				t.Fatalf("Hover outside widget: %v", err)
			}
			dtWaitFor(t, pilot, "hover cursor hidden after leaving", func() bool {
				return !table.showHoverCursor
			})
		})
	})

	t.Run("header_selected", func(t *testing.T) {
		table := NewDataTable(WithID("table"))
		app := dtNewTestApp(table)
		dtRun(t, app, txgeom.Size{Width: 20, Height: 8}, "", func(pilot *Pilot) {
			app.SetFocus(table)
			columnKey, err := table.AddColumn("number")
			if err != nil {
				t.Fatalf("AddColumn: %v", err)
			}
			_, _ = table.AddRow([]any{3})
			dtSettle(pilot)
			dtWaitFor(t, pilot, "initial CellHighlighted", func() bool { return dtCountKind(app, "CellHighlighted") >= 1 })
			app.resetEvents()

			if _, err := pilot.Click(table, WithMouseOffsetXY(3, 0)); err != nil {
				t.Fatalf("Click header: %v", err)
			}
			dtWaitFor(t, pilot, "HeaderSelected", func() bool { return dtCountKind(app, "HeaderSelected") == 1 })
			dtSettle(pilot)
			message, ok := dtLastOfKind(app, "HeaderSelected")
			if !ok {
				t.Fatal("expected HeaderSelected message")
			}
			if message.Label == nil || message.Label.Plain() != "number" || message.ColumnIndex != 0 || message.ColumnKey != columnKey {
				t.Errorf("HeaderSelected = %+v", message)
			}
			if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
				t.Errorf("cursor after header click = %+v, want (0, 0)", got)
			}

			if err := table.SetShowHeader(false); err != nil {
				t.Fatalf("SetShowHeader false: %v", err)
			}
			dtSettle(pilot)
			if _, err := pilot.Click(table, WithMouseOffsetXY(3, 0)); err != nil {
				t.Fatalf("Click hidden header: %v", err)
			}
			dtSettle(pilot)
			if got := dtCountKind(app, "HeaderSelected"); got != 1 {
				t.Errorf("HeaderSelected count after hiding header = %d, want 1", got)
			}
		})
	})

	t.Run("row_label_selected", func(t *testing.T) {
		table := NewDataTable(WithID("table"))
		app := dtNewTestApp(table)
		dtRun(t, app, txgeom.Size{Width: 20, Height: 8}, "", func(pilot *Pilot) {
			app.SetFocus(table)
			if _, err := table.AddColumn("number"); err != nil {
				t.Fatalf("AddColumn: %v", err)
			}
			rowKey, err := table.AddRow([]any{3}, WithDataTableRowLabel("A"))
			if err != nil {
				t.Fatalf("AddRow: %v", err)
			}
			dtSettle(pilot)
			dtWaitFor(t, pilot, "table layout", func() bool {
				return table.Size() == (txgeom.Size{Width: 20, Height: 2})
			})
			app.resetEvents()

			if _, err := pilot.Click(table, WithMouseOffsetXY(1, 1)); err != nil {
				t.Fatalf("Click row label: %v", err)
			}
			dtWaitFor(t, pilot, "RowLabelSelected", func() bool { return dtCountKind(app, "RowLabelSelected") == 1 })
			dtSettle(pilot)
			message, ok := dtLastOfKind(app, "RowLabelSelected")
			if !ok {
				t.Fatal("expected RowLabelSelected message")
			}
			if message.Label == nil || message.Label.Plain() != "A" || message.RowIndex != 0 || message.RowKey != rowKey {
				t.Errorf("RowLabelSelected = %+v", message)
			}

			if err := table.SetShowRowLabels(false); err != nil {
				t.Fatalf("SetShowRowLabels false: %v", err)
			}
			dtSettle(pilot)
			if _, err := pilot.Click(table, WithMouseOffsetXY(1, 1)); err != nil {
				t.Fatalf("Click hidden row label: %v", err)
			}
			dtSettle(pilot)
			if got := dtCountKind(app, "RowLabelSelected"); got != 1 {
				t.Errorf("RowLabelSelected count after hiding labels = %d, want 1", got)
			}
		})
	})
}

func TestDataTableDirectMouseHandlers(t *testing.T) {
	table := NewDataTable(WithID("table"))
	app := dtNewTestApp(table)
	dtRun(t, app, txgeom.Size{Width: 40, Height: 10}, "", func(pilot *Pilot) {
		app.SetFocus(table)
		columnKeys, err := table.AddColumns("ABC", "DEF")
		if err != nil {
			t.Fatalf("AddColumns: %v", err)
		}
		rowOneKey, _ := table.AddRow([]any{"123", "456"}, WithDataTableRowLabel("A"))
		rowTwoKey, _ := table.AddRow([]any{"789", "012"}, WithDataTableRowLabel("B"))
		dtSettle(pilot)
		dtWaitFor(t, pilot, "table layout", func() bool {
			return table.Size().Height == 3
		})
		dtWaitFor(t, pilot, "initial highlight", func() bool {
			return dtCountKind(app, "CellHighlighted") >= 1
		})
		app.resetEvents()

		newStyle := func(meta map[string]any) *richstyle.Style {
			style := richstyle.NewStyle(richstyle.WithMeta(meta))
			return &style
		}
		newMove := func(style *richstyle.Style) *MouseMove {
			return NewMouseMove(table, 0, 0, 0, 0, 0, false, false, false, nil, nil, style)
		}
		newClick := func(style *richstyle.Style) *Click {
			return NewClick(table, 0, 0, 0, 0, 1, false, false, false, nil, nil, style)
		}

		// Mouse move with nil event, empty meta, and missing row/column.
		table.showHoverCursor = true
		table.OnMouseMove(nil)
		if table.showHoverCursor {
			t.Error("OnMouseMove(nil) should hide hover cursor")
		}
		table.OnMouseMove(newMove(nil))
		if table.showHoverCursor {
			t.Error("OnMouseMove with empty style meta should hide hover cursor")
		}
		table.OnMouseMove(newMove(newStyle(nil)))
		if table.showHoverCursor {
			t.Error("OnMouseMove with empty meta map should hide hover cursor")
		}
		_ = table.SetHoverCoordinate(txgeom.Coordinate{Row: 0, Column: 0})
		table.OnMouseMove(newMove(newStyle(map[string]any{"row": 1})))
		if !table.showHoverCursor {
			t.Error("OnMouseMove with missing column should still show hover cursor")
		}
		if got := table.HoverCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
			t.Errorf("hover after partial meta = %+v, want (0, 0)", got)
		}

		// Cell cursor: out-of-bounds meta hides hover cursor; in-bounds updates it.
		table.OnMouseMove(newMove(newStyle(map[string]any{"row": 1, "column": 1, "out_of_bounds": true})))
		if table.showHoverCursor {
			t.Error("out-of-bounds cell meta should hide hover cursor")
		}
		if got := table.HoverCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
			t.Errorf("hover after out-of-bounds meta = %+v, want (0, 0)", got)
		}
		table.OnMouseMove(newMove(newStyle(map[string]any{"row": 1, "column": 1})))
		if !table.showHoverCursor {
			t.Error("in-bounds meta should show hover cursor")
		}
		if got := table.HoverCoordinate(); got != (txgeom.Coordinate{Row: 1, Column: 1}) {
			t.Errorf("hover after cell meta = %+v, want (1, 1)", got)
		}

		// Row cursor ignores out_of_bounds.
		_ = table.SetCursorType(CursorTypeRow)
		dtSettle(pilot)
		_ = table.SetHoverCoordinate(txgeom.Coordinate{Row: 0, Column: 0})
		table.OnMouseMove(newMove(newStyle(map[string]any{"row": 1, "column": 0, "out_of_bounds": true})))
		if !table.showHoverCursor {
			t.Error("row cursor should show hover cursor for out_of_bounds meta")
		}
		if got := table.HoverCoordinate(); got != (txgeom.Coordinate{Row: 1, Column: 0}) {
			t.Errorf("row hover after out_of_bounds meta = %+v, want (1, 0)", got)
		}

		// Hidden cursor and cursor_type none do not update the hover coordinate.
		_ = table.SetShowCursor(false)
		_ = table.SetCursorType(CursorTypeCell)
		dtSettle(pilot)
		table.showHoverCursor = false
		table.OnMouseMove(newMove(newStyle(map[string]any{"row": 0, "column": 0})))
		if !table.showHoverCursor {
			t.Error("mouse move with hidden cursor should still show hover cursor")
		}
		if got := table.HoverCoordinate(); got != (txgeom.Coordinate{Row: 1, Column: 0}) {
			t.Errorf("hover with hidden cursor = %+v, want (1, 0)", got)
		}
		_ = table.SetShowCursor(true)
		_ = table.SetCursorType(CursorTypeNone)
		dtSettle(pilot)
		table.showHoverCursor = false
		table.OnMouseMove(newMove(newStyle(map[string]any{"row": 0, "column": 0})))
		if !table.showHoverCursor {
			t.Error("mouse move with cursor_type none should still show hover cursor")
		}
		if got := table.HoverCoordinate(); got != (txgeom.Coordinate{Row: 1, Column: 0}) {
			t.Errorf("hover with cursor_type none = %+v, want (1, 0)", got)
		}

		// OnLeave hides the hover cursor for every cursor type.
		for _, cursorType := range []CursorType{CursorTypeCell, CursorTypeRow, CursorTypeColumn} {
			_ = table.SetCursorType(cursorType)
			dtSettle(pilot)
			table.showHoverCursor = true
			table.OnLeave(NewLeave(table))
			if table.showHoverCursor {
				t.Errorf("OnLeave should hide hover cursor for cursor type %q", cursorType)
			}
		}

		// Reset to a visible cell cursor at the origin.
		_ = table.SetCursorType(CursorTypeCell)
		_ = table.SetShowCursor(true)
		_ = table.SetCursorCoordinate(txgeom.Coordinate{Row: 0, Column: 0})
		_ = table.SetShowHeader(true)
		_ = table.SetShowRowLabels(true)
		dtSettle(pilot)
		app.resetEvents()

		// OnClick with nil or empty meta only shows the hover cursor.
		table.showHoverCursor = false
		table.OnClick(nil)
		if !table.showHoverCursor {
			t.Error("OnClick(nil) should show hover cursor")
		}
		app.resetEvents()
		table.OnClick(newClick(nil))
		table.OnClick(newClick(newStyle(map[string]any{"row": 1})))
		dtSettle(pilot)
		if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
			t.Errorf("cursor after clicks with missing meta = %+v, want (0, 0)", got)
		}
		if got := app.eventKinds(); len(got) != 0 {
			t.Errorf("events after clicks with missing meta = %v, want none", got)
		}

		// Out-of-bounds cell clicks are ignored for the cell cursor.
		app.resetEvents()
		table.OnClick(newClick(newStyle(map[string]any{"row": 1, "column": 1, "out_of_bounds": true})))
		dtSettle(pilot)
		if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
			t.Errorf("cursor after out-of-bounds click = %+v, want (0, 0)", got)
		}
		if got := app.eventKinds(); len(got) != 0 {
			t.Errorf("events after out-of-bounds click = %v, want none", got)
		}

		// Clicking a new cell moves the cursor; clicking it again selects it.
		app.resetEvents()
		table.OnClick(newClick(newStyle(map[string]any{"row": 1, "column": 1})))
		dtWaitFor(t, pilot, "CellHighlighted after click", func() bool {
			return dtCountKind(app, "CellHighlighted") >= 1
		})
		dtSettle(pilot)
		if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 1, Column: 1}) {
			t.Errorf("cursor after cell click = %+v, want (1, 1)", got)
		}
		app.resetEvents()
		table.OnClick(newClick(newStyle(map[string]any{"row": 1, "column": 1})))
		dtWaitFor(t, pilot, "CellSelected after click", func() bool {
			return dtCountKind(app, "CellSelected") >= 1
		})
		dtSettle(pilot)
		selected, ok := dtLastOfKind(app, "CellSelected")
		if !ok || selected.Value != "012" || selected.Coordinate != (txgeom.Coordinate{Row: 1, Column: 1}) ||
			selected.CellKey != (CellKey{RowKey: rowTwoKey, ColumnKey: columnKeys[1]}) {
			t.Errorf("CellSelected after direct click = %+v", selected)
		}

		// Header clicks work even with the cursor hidden and don't move the cursor.
		_ = table.SetCursorCoordinate(txgeom.Coordinate{Row: 0, Column: 0})
		_ = table.SetShowCursor(false)
		dtSettle(pilot)
		app.resetEvents()
		table.OnClick(newClick(newStyle(map[string]any{"row": -1, "column": 1})))
		dtWaitFor(t, pilot, "HeaderSelected after direct click", func() bool {
			return dtCountKind(app, "HeaderSelected") >= 1
		})
		dtSettle(pilot)
		header, ok := dtLastOfKind(app, "HeaderSelected")
		if !ok || header.ColumnIndex != 1 || header.ColumnKey != columnKeys[1] ||
			header.Label == nil || header.Label.Plain() != "DEF" {
			t.Errorf("HeaderSelected after direct click = %+v", header)
		}
		if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
			t.Errorf("cursor after header click = %+v, want (0, 0)", got)
		}
		app.resetEvents()
		table.OnClick(newClick(newStyle(map[string]any{"row": -1, "column": 9})))
		dtSettle(pilot)
		if got := dtCountKind(app, "HeaderSelected"); got != 0 {
			t.Errorf("HeaderSelected count after invalid header click = %d, want 0", got)
		}

		// Row label clicks.
		app.resetEvents()
		table.OnClick(newClick(newStyle(map[string]any{"row": 1, "column": -1})))
		dtWaitFor(t, pilot, "RowLabelSelected after direct click", func() bool {
			return dtCountKind(app, "RowLabelSelected") >= 1
		})
		dtSettle(pilot)
		label, ok := dtLastOfKind(app, "RowLabelSelected")
		if !ok || label.RowIndex != 1 || label.RowKey != rowTwoKey ||
			label.Label == nil || label.Label.Plain() != "B" {
			t.Errorf("RowLabelSelected after direct click = %+v", label)
		}
		app.resetEvents()
		table.OnClick(newClick(newStyle(map[string]any{"row": 9, "column": -1})))
		dtSettle(pilot)
		if got := dtCountKind(app, "RowLabelSelected"); got != 0 {
			t.Errorf("RowLabelSelected count after invalid row label click = %d, want 0", got)
		}

		// Hidden header/row labels are not treated as header/label clicks.
		_ = table.SetShowHeader(false)
		dtSettle(pilot)
		app.resetEvents()
		table.OnClick(newClick(newStyle(map[string]any{"row": -1, "column": 0})))
		dtSettle(pilot)
		if got := dtCountKind(app, "HeaderSelected"); got != 0 {
			t.Errorf("HeaderSelected count after header hidden = %d, want 0", got)
		}
		_ = table.SetShowHeader(true)
		_ = table.SetShowRowLabels(false)
		dtSettle(pilot)
		app.resetEvents()
		table.OnClick(newClick(newStyle(map[string]any{"row": 0, "column": -1})))
		dtSettle(pilot)
		if got := dtCountKind(app, "RowLabelSelected"); got != 0 {
			t.Errorf("RowLabelSelected count after labels hidden = %d, want 0", got)
		}
		_ = table.SetShowRowLabels(true)
		dtSettle(pilot)

		// Hidden cursor and cursor_type none: clicks do nothing.
		_ = table.SetShowCursor(false)
		_ = table.SetCursorType(CursorTypeCell)
		dtSettle(pilot)
		app.resetEvents()
		table.OnClick(newClick(newStyle(map[string]any{"row": 1, "column": 0})))
		dtSettle(pilot)
		if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
			t.Errorf("cursor after click with hidden cursor = %+v, want (0, 0)", got)
		}
		if got := app.eventKinds(); len(got) != 0 {
			t.Errorf("events after click with hidden cursor = %v, want none", got)
		}
		_ = table.SetShowCursor(true)
		_ = table.SetCursorType(CursorTypeNone)
		dtSettle(pilot)
		app.resetEvents()
		table.OnClick(newClick(newStyle(map[string]any{"row": 1, "column": 0})))
		dtSettle(pilot)
		if got := table.CursorCoordinate(); got != (txgeom.Coordinate{Row: 0, Column: 0}) {
			t.Errorf("cursor after click with none cursor = %+v, want (0, 0)", got)
		}
		if got := app.eventKinds(); len(got) != 0 {
			t.Errorf("events after click with none cursor = %v, want none", got)
		}

		// Row cursor: out-of-bounds meta is not ignored, and clicking the current
		// row selects it.
		_ = table.SetCursorType(CursorTypeRow)
		_ = table.SetCursorCoordinate(txgeom.Coordinate{Row: 0, Column: 0})
		dtSettle(pilot)
		app.resetEvents()
		table.OnClick(newClick(newStyle(map[string]any{"row": 0, "column": 0, "out_of_bounds": true})))
		dtWaitFor(t, pilot, "RowSelected after direct row click", func() bool {
			return dtCountKind(app, "RowSelected") >= 1
		})
		dtSettle(pilot)
		rowSelected, ok := dtLastOfKind(app, "RowSelected")
		if !ok || rowSelected.CursorRow != 0 || rowSelected.RowKey != rowOneKey {
			t.Errorf("RowSelected after direct row click = %+v", rowSelected)
		}

		// Clicking a normal cell posts CellSelected for the cell cursor.
		_ = table.SetCursorType(CursorTypeCell)
		_ = table.SetCursorCoordinate(txgeom.Coordinate{Row: 0, Column: 0})
		dtSettle(pilot)
		app.resetEvents()
		clickEvent := newClick(newStyle(map[string]any{"row": 0, "column": 0}))
		table.OnClick(clickEvent)
		if !clickEvent.Stopped() {
			t.Error("OnClick should stop a handled cell click event")
		}
		dtWaitFor(t, pilot, "CellSelected after direct click", func() bool {
			return dtCountKind(app, "CellSelected") >= 1
		})
		dtSettle(pilot)
		if selected, ok := dtLastOfKind(app, "CellSelected"); !ok || selected.Value != "123" {
			t.Errorf("CellSelected after direct cell click = %+v", selected)
		}
	})
}

// ---------------------------------------------------------------------------
// Geometry, rendering helpers and cursor style priorities
// ---------------------------------------------------------------------------

func dtSegmentsText(segments []richcore.Segment) string {
	var builder strings.Builder
	for _, segment := range segments {
		builder.WriteString(segment.Text)
	}
	return builder.String()
}

func TestDataTableRegionsAndGeometry(t *testing.T) {
	t.Run("regions_and_offsets", func(t *testing.T) {
		table := NewDataTable(WithID("table"))
		app := dtNewTestApp(table)
		dtRun(t, app, txgeom.Size{Width: 24, Height: 8}, "", func(pilot *Pilot) {
			app.SetFocus(table)
			if _, err := table.AddColumn("A"); err != nil {
				t.Fatalf("AddColumn: %v", err)
			}
			rowOneKey, _ := table.AddRow([]any{"x"}, WithDataTableRowLabel("L1"))
			rowTwoKey, _ := table.AddRow([]any{"y"}, WithDataTableRowLabel("L2"))
			dtSettle(pilot)
			dtWaitFor(t, pilot, "table layout", func() bool {
				return table.Size() == (txgeom.Size{Width: 24, Height: 3}) &&
					table.VirtualSize() == (txgeom.Size{Width: 7, Height: 3})
			})

			regionChecks := []struct {
				name string
				got  txgeom.Region
				want txgeom.Region
			}{
				{"cell(0,0)", table.getCellRegion(txgeom.Coordinate{Row: 0, Column: 0}), txgeom.Region{X: 4, Y: 1, Width: 3, Height: 1}},
				{"cell(1,0)", table.getCellRegion(txgeom.Coordinate{Row: 1, Column: 0}), txgeom.Region{X: 4, Y: 2, Width: 3, Height: 1}},
				{"cell invalid col", table.getCellRegion(txgeom.Coordinate{Row: 0, Column: 1}), txgeom.Region{}},
				{"cell invalid row", table.getCellRegion(txgeom.Coordinate{Row: 2, Column: 0}), txgeom.Region{}},
				{"cell negative", table.getCellRegion(txgeom.Coordinate{Row: -1, Column: 0}), txgeom.Region{}},
				{"row(0)", table.getRowRegion(0), txgeom.Region{X: 0, Y: 1, Width: 24, Height: 1}},
				{"row(1)", table.getRowRegion(1), txgeom.Region{X: 0, Y: 2, Width: 24, Height: 1}},
				{"row invalid -1", table.getRowRegion(-1), txgeom.Region{}},
				{"row invalid 2", table.getRowRegion(2), txgeom.Region{}},
				{"column(0)", table.getColumnRegion(0), txgeom.Region{X: 4, Y: 0, Width: 3, Height: 3}},
				{"column invalid -1", table.getColumnRegion(-1), txgeom.Region{}},
				{"column invalid 1", table.getColumnRegion(1), txgeom.Region{}},
			}
			for _, check := range regionChecks {
				if check.got != check.want {
					t.Errorf("%s = %+v, want %+v", check.name, check.got, check.want)
				}
			}

			if got := table.getFixedOffset(); got != (txgeom.Spacing{Top: 1, Left: 4}) {
				t.Errorf("fixed offset = %+v, want {Top:1 Left:4}", got)
			}
			if err := table.SetFixedRows(1); err != nil {
				t.Fatalf("SetFixedRows: %v", err)
			}
			if err := table.SetFixedColumns(1); err != nil {
				t.Fatalf("SetFixedColumns: %v", err)
			}
			if got := table.getFixedOffset(); got != (txgeom.Spacing{Top: 2, Left: 7}) {
				t.Errorf("fixed offset with fixed rows/cols = %+v, want {Top:2 Left:7}", got)
			}

			offsetChecks := []struct {
				y      int
				key    RowKey
				offset int
				ok     bool
			}{
				{0, table.headerRowKey, 0, true},
				{1, rowOneKey, 0, true},
				{2, rowTwoKey, 0, true},
				{3, RowKey{}, 0, false},
				{4, RowKey{}, 0, false},
				{-1, table.headerRowKey, -1, true},
			}
			for _, check := range offsetChecks {
				key, offset, ok := table.getOffsets(check.y)
				if ok != check.ok || (ok && (key != check.key || offset != check.offset)) {
					t.Errorf("getOffsets(%d) = (%v, %d, %v), want (%v, %d, %v)",
						check.y, key, offset, ok, check.key, check.offset, check.ok)
				}
			}

			// Hiding the header changes fixed offsets and offset lookups.
			if err := table.SetShowHeader(false); err != nil {
				t.Fatalf("SetShowHeader: %v", err)
			}
			dtSettle(pilot)
			if got := table.getFixedOffset(); got != (txgeom.Spacing{Top: 1, Left: 7}) {
				t.Errorf("fixed offset without header = %+v, want {Top:1 Left:7}", got)
			}
			if key, offset, ok := table.getOffsets(0); !ok || key != rowOneKey || offset != 0 {
				t.Errorf("getOffsets(0) without header = (%v, %d, %v)", key, offset, ok)
			}
			if key, offset, ok := table.getOffsets(1); !ok || key != rowTwoKey || offset != 0 {
				t.Errorf("getOffsets(1) without header = (%v, %d, %v)", key, offset, ok)
			}
			if key, offset, ok := table.getOffsets(-1); !ok || key != rowTwoKey || offset != 0 {
				t.Errorf("getOffsets(-1) without header = (%v, %d, %v)", key, offset, ok)
			}

			if table.IsValidRowIndex(-1) || table.IsValidRowIndex(2) || !table.IsValidRowIndex(0) || !table.IsValidRowIndex(1) {
				t.Error("IsValidRowIndex returned unexpected result")
			}
			if table.IsValidColumnIndex(-1) || table.IsValidColumnIndex(1) || !table.IsValidColumnIndex(0) {
				t.Error("IsValidColumnIndex returned unexpected result")
			}
			if table.IsValidCoordinate(txgeom.Coordinate{Row: -1, Column: 0}) ||
				table.IsValidCoordinate(txgeom.Coordinate{Row: 0, Column: 1}) ||
				!table.IsValidCoordinate(txgeom.Coordinate{Row: 1, Column: 0}) {
				t.Error("IsValidCoordinate returned unexpected result")
			}
		})
	})

	t.Run("row_height_two_offsets", func(t *testing.T) {
		table := NewDataTable(WithID("table"))
		app := dtNewTestApp(table)
		dtRun(t, app, txgeom.Size{Width: 20, Height: 8}, "", func(pilot *Pilot) {
			app.SetFocus(table)
			if _, err := table.AddColumn("A"); err != nil {
				t.Fatalf("AddColumn: %v", err)
			}
			rowOneKey, _ := table.AddRow([]any{"x"}, WithDataTableRowHeight(2))
			rowTwoKey, _ := table.AddRow([]any{"y"})
			dtSettle(pilot)
			dtWaitFor(t, pilot, "table layout", func() bool {
				return table.Size() == (txgeom.Size{Width: 20, Height: 4}) &&
					table.VirtualSize() == (txgeom.Size{Width: 3, Height: 4})
			})

			if got, want := table.getCellRegion(txgeom.Coordinate{Row: 0, Column: 0}), (txgeom.Region{X: 0, Y: 1, Width: 3, Height: 2}); got != want {
				t.Errorf("cell(0,0) region = %+v, want %+v", got, want)
			}
			if got, want := table.getCellRegion(txgeom.Coordinate{Row: 1, Column: 0}), (txgeom.Region{X: 0, Y: 3, Width: 3, Height: 1}); got != want {
				t.Errorf("cell(1,0) region = %+v, want %+v", got, want)
			}
			if got, want := table.getRowRegion(0), (txgeom.Region{X: 0, Y: 1, Width: 20, Height: 2}); got != want {
				t.Errorf("row(0) region = %+v, want %+v", got, want)
			}
			if got, want := table.getColumnRegion(0), (txgeom.Region{X: 0, Y: 0, Width: 3, Height: 4}); got != want {
				t.Errorf("column(0) region = %+v, want %+v", got, want)
			}

			offsetChecks := []struct {
				y      int
				key    RowKey
				offset int
				ok     bool
			}{
				{0, table.headerRowKey, 0, true},
				{1, rowOneKey, 0, true},
				{2, rowOneKey, 1, true},
				{3, rowTwoKey, 0, true},
				{4, RowKey{}, 0, false},
			}
			for _, check := range offsetChecks {
				key, offset, ok := table.getOffsets(check.y)
				if ok != check.ok || (ok && (key != check.key || offset != check.offset)) {
					t.Errorf("getOffsets(%d) = (%v, %d, %v), want (%v, %d, %v)",
						check.y, key, offset, ok, check.key, check.offset, check.ok)
				}
			}

			if err := table.SetFixedRows(1); err != nil {
				t.Fatalf("SetFixedRows: %v", err)
			}
			if got := table.getFixedOffset(); got != (txgeom.Spacing{Top: 3}) {
				t.Errorf("fixed offset with two-line fixed row = %+v, want {Top:3}", got)
			}
		})
	})

	t.Run("empty_table_geometry", func(t *testing.T) {
		table := NewDataTable(WithID("table"))
		app := dtNewTestApp(table)
		dtRun(t, app, txgeom.Size{Width: 20, Height: 6}, "", func(pilot *Pilot) {
			app.SetFocus(table)
			dtSettle(pilot)
			if got := table.getCellRegion(txgeom.Coordinate{Row: 0, Column: 0}); got != (txgeom.Region{}) {
				t.Errorf("empty cell region = %+v, want zero", got)
			}
			if got := table.getRowRegion(0); got != (txgeom.Region{}) {
				t.Errorf("empty row region = %+v, want zero", got)
			}
			if got := table.getColumnRegion(0); got != (txgeom.Region{}) {
				t.Errorf("empty column region = %+v, want zero", got)
			}
			if got := table.getFixedOffset(); got != (txgeom.Spacing{Top: 1}) {
				t.Errorf("empty fixed offset = %+v, want {Top:1}", got)
			}
			if key, offset, ok := table.getOffsets(0); !ok || key != table.headerRowKey || offset != 0 {
				t.Errorf("empty getOffsets(0) = (%v, %d, %v)", key, offset, ok)
			}
			if _, _, ok := table.getOffsets(1); ok {
				t.Error("empty getOffsets(1) should be out of range")
			}
			if table.IsValidRowIndex(0) || table.IsValidColumnIndex(0) || table.IsValidCoordinate(txgeom.Coordinate{Row: 0, Column: 0}) {
				t.Error("empty table should have no valid row/column/coordinate")
			}
		})
	})
}

func TestDataTableRenderLineHelpers(t *testing.T) {
	table := NewDataTable(WithID("table"))
	app := dtNewTestApp(table)
	dtRun(t, app, txgeom.Size{Width: 24, Height: 8}, "", func(pilot *Pilot) {
		app.SetFocus(table)
		if _, err := table.AddColumn("A"); err != nil {
			t.Fatalf("AddColumn: %v", err)
		}
		_, _ = table.AddRow([]any{"x"}, WithDataTableRowLabel("L1"))
		_, _ = table.AddRow([]any{"y"}, WithDataTableRowLabel("L2"))
		dtSettle(pilot)
		dtWaitFor(t, pilot, "table layout", func() bool {
			return table.Size() == (txgeom.Size{Width: 24, Height: 3})
		})

		firstHeader := table.RenderLine(0)
		secondHeader := table.RenderLine(0)
		if firstHeader != secondHeader {
			t.Error("RenderLine(0) should return the cached strip pointer")
		}
		if got, want := firstHeader.Text(), "     A                  "; got != want {
			t.Errorf("RenderLine(0) = %q, want %q", got, want)
		}
		if got, want := table.RenderLine(1).Text(), " L1  x                  "; got != want {
			t.Errorf("RenderLine(1) = %q, want %q", got, want)
		}

		outOfRange := table.RenderLine(99)
		if outOfRange == nil {
			t.Fatal("RenderLine(99) returned nil")
		}
		if got := strings.TrimSpace(outOfRange.Text()); got != "" {
			t.Errorf("RenderLine(99) text = %q, want blank", got)
		}
		if got := outOfRange.CellLength(); got != 24 {
			t.Errorf("RenderLine(99) cell length = %d, want 24", got)
		}

		// Updating a cell invalidates the relevant cached lines.
		beforeUpdate := table.RenderLine(1)
		if err := table.UpdateCellAt(txgeom.Coordinate{Row: 0, Column: 0}, "z"); err != nil {
			t.Fatalf("UpdateCellAt: %v", err)
		}
		dtSettle(pilot)
		afterUpdate := table.RenderLine(1)
		if afterUpdate == beforeUpdate {
			t.Error("RenderLine should return a new strip after UpdateCellAt")
		}
		if got, want := afterUpdate.Text(), " L1  z                  "; got != want {
			t.Errorf("RenderLine(1) after update = %q, want %q", got, want)
		}

		// renderCell caching and direct header/label/out-of-range rendering.
		base := table.RichStyle()
		cell := table.renderCell(0, 0, base, 3, false, false)
		cellAgain := table.renderCell(0, 0, base, 3, false, false)
		if cell != cellAgain {
			t.Error("renderCell should return cached lines for identical arguments")
		}
		if got := dtSegmentsText(flattenSegmentLines(cell.Lines)); got != " z " {
			t.Errorf("renderCell(0,0) text = %q, want %q", got, " z ")
		}
		headerCell := table.renderCell(-1, 0, base, 3, false, false)
		if got := dtSegmentsText(flattenSegmentLines(headerCell.Lines)); got != " A " {
			t.Errorf("renderCell header text = %q, want %q", got, " A ")
		}
		labelCell := table.renderCell(0, -1, base, 4, false, false)
		if got := dtSegmentsText(flattenSegmentLines(labelCell.Lines)); got != " L1 " {
			t.Errorf("renderCell row label text = %q, want %q", got, " L1 ")
		}
		missingCell := table.renderCell(0, 5, base, 3, false, false)
		if got := dtSegmentsText(flattenSegmentLines(missingCell.Lines)); got != "   " {
			t.Errorf("renderCell missing column text = %q, want three spaces", got)
		}

		// dataTableLineAt follows Python list indexing (negative counts from end).
		segmentsCell := &dataTableCellLines{Lines: [][]richcore.Segment{
			{{Text: "first"}},
			{{Text: "second"}},
		}}
		if got := dtSegmentsText(dataTableLineAt(segmentsCell, 0)); got != "first" {
			t.Errorf("dataTableLineAt(0) = %q", got)
		}
		if got := dtSegmentsText(dataTableLineAt(segmentsCell, -1)); got != "second" {
			t.Errorf("dataTableLineAt(-1) = %q", got)
		}
		if got := dataTableLineAt(segmentsCell, -3); got != nil {
			t.Errorf("dataTableLineAt(-3) = %v, want nil", got)
		}
		if got := dataTableLineAt(segmentsCell, 2); got != nil {
			t.Errorf("dataTableLineAt(2) = %v, want nil", got)
		}
		if got := dataTableLineAt(nil, 0); got != nil {
			t.Errorf("dataTableLineAt(nil) = %v, want nil", got)
		}

		// shouldHighlight.
		origin := txgeom.Coordinate{Row: 0, Column: 0}
		otherColumn := txgeom.Coordinate{Row: 0, Column: 1}
		otherRow := txgeom.Coordinate{Row: 1, Column: 0}
		if !table.shouldHighlight(origin, origin, CursorTypeCell) || table.shouldHighlight(origin, otherColumn, CursorTypeCell) {
			t.Error("shouldHighlight cell cursor mismatch")
		}
		if !table.shouldHighlight(origin, otherColumn, CursorTypeRow) || table.shouldHighlight(origin, otherRow, CursorTypeRow) {
			t.Error("shouldHighlight row cursor mismatch")
		}
		if !table.shouldHighlight(origin, otherRow, CursorTypeColumn) || table.shouldHighlight(origin, otherColumn, CursorTypeColumn) {
			t.Error("shouldHighlight column cursor mismatch")
		}
		if table.shouldHighlight(origin, origin, CursorTypeNone) {
			t.Error("shouldHighlight none cursor should always be false")
		}
	})
}

func TestDataTableRowAndCellStyles(t *testing.T) {
	table := NewDataTable(WithID("table"))
	app := dtNewTestApp(table)
	dtRun(t, app, txgeom.Size{Width: 30, Height: 10}, "", func(pilot *Pilot) {
		app.SetFocus(table)
		if _, err := table.AddColumn("A"); err != nil {
			t.Fatalf("AddColumn: %v", err)
		}
		_, _ = table.AddRow([]any{"x"})
		_, _ = table.AddRow([]any{"y"})
		_, _ = table.AddRow([]any{"z"})
		dtSettle(pilot)
		dtWaitFor(t, pilot, "table layout", func() bool {
			return table.Size() == (txgeom.Size{Width: 30, Height: 4})
		})

		base := richstyle.NewStyle(richstyle.WithColor("#123456"))
		wantHeader := table.GetComponentRichStyle("datatable--header")
		if got := table.getRowStyle(-1, base); !got.Equal(wantHeader) {
			t.Errorf("getRowStyle(-1) = %+v, want header style %+v", got, wantHeader)
		}
		if got := table.getRowStyle(0, base); !got.Equal(base) {
			t.Errorf("getRowStyle(0) without zebra/fixed = %+v, want base %+v", got, base)
		}

		if err := table.SetFixedRows(1); err != nil {
			t.Fatalf("SetFixedRows: %v", err)
		}
		wantFixed := table.GetComponentRichStyle("datatable--fixed")
		if got := table.getRowStyle(0, base); !got.Equal(wantFixed) {
			t.Errorf("getRowStyle(0) fixed = %+v, want %+v", got, wantFixed)
		}

		if err := table.SetZebraStripes(true); err != nil {
			t.Fatalf("SetZebraStripes: %v", err)
		}
		dtSettle(pilot)
		wantOdd := table.GetComponentRichStyle("datatable--odd-row")
		wantEven := table.GetComponentRichStyle("datatable--even-row")
		if got := table.getRowStyle(0, base); !got.Equal(wantFixed) {
			t.Errorf("getRowStyle(0) fixed with zebra = %+v, want %+v", got, wantFixed)
		}
		if got := table.getRowStyle(1, base); !got.Equal(wantOdd) {
			t.Errorf("getRowStyle(1) zebra = %+v, want odd row %+v", got, wantOdd)
		}
		if got := table.getRowStyle(2, base); !got.Equal(wantEven) {
			t.Errorf("getRowStyle(2) zebra = %+v, want even row %+v", got, wantEven)
		}

		if err := table.SetFixedRows(0); err != nil {
			t.Fatalf("SetFixedRows 0: %v", err)
		}
		if got := table.getRowStyle(0, base); !got.Equal(wantEven) {
			t.Errorf("getRowStyle(0) zebra without fixed = %+v, want even row %+v", got, wantEven)
		}
		if got := table.getRowStyle(1, base); !got.Equal(wantOdd) {
			t.Errorf("getRowStyle(1) zebra without fixed = %+v, want odd row %+v", got, wantOdd)
		}
		if err := table.SetZebraStripes(false); err != nil {
			t.Fatalf("SetZebraStripes false: %v", err)
		}
		if got := table.getRowStyle(0, base); !got.Equal(base) {
			t.Errorf("getRowStyle(0) after disabling zebra = %+v, want base", got)
		}

		// _get_styles_to_render_cell branches.
		component, post := table.getStylesToRenderCell(false, false, false, false, false, true, false, false, false)
		if !component.IsNull() || !post.IsNull() {
			t.Errorf("plain cell styles = (%+v, %+v), want null", component, post)
		}
		component, _ = table.getStylesToRenderCell(false, false, false, true, false, false, true, false, false)
		if !component.IsNull() {
			t.Errorf("hover with hidden cursor should be null, got %+v", component)
		}
		component, _ = table.getStylesToRenderCell(false, false, false, false, true, false, false, false, false)
		if !component.IsNull() {
			t.Errorf("cursor with hidden show_cursor should be null, got %+v", component)
		}

		cursorStyle, cursorPost := table.getStylesToRenderCell(false, false, false, false, true, true, false, false, false)
		if cursorStyle.IsNull() || !cursorPost.IsNull() {
			t.Errorf("cursor cell styles = (%+v, %+v), want non-null component and null post", cursorStyle, cursorPost)
		}
		headerCursor, _ := table.getStylesToRenderCell(true, false, false, false, true, true, false, false, false)
		if headerCursor.IsNull() || headerCursor.Equal(cursorStyle) {
			t.Errorf("header cursor style = %+v, want distinct non-null style", headerCursor)
		}
		fixedCursor, _ := table.getStylesToRenderCell(false, false, true, false, true, true, false, false, false)
		fixedComponent := table.GetComponentRichStyle("datatable--fixed-cursor")
		wantFixedCursor := cursorStyle.Add(&fixedComponent)
		if fixedCursor.IsNull() || !fixedCursor.Equal(wantFixedCursor) {
			t.Errorf("fixed cursor style = %+v, want %+v", fixedCursor, wantFixedCursor)
		}
		labelCursor, _ := table.getStylesToRenderCell(false, true, false, false, true, true, false, false, false)
		if labelCursor.IsNull() || labelCursor.Equal(cursorStyle) {
			t.Errorf("row label cursor style = %+v, want distinct non-null style", labelCursor)
		}

		hoverStyle, _ := table.getStylesToRenderCell(false, false, false, true, false, true, true, false, false)
		if hoverStyle.IsNull() {
			t.Error("hover style should be non-null when cursor is shown")
		}
		headerHover, _ := table.getStylesToRenderCell(true, false, false, true, false, true, true, false, false)
		if headerHover.IsNull() || headerHover.Equal(hoverStyle) {
			t.Errorf("header hover style = %+v, want distinct non-null style", headerHover)
		}
		labelHover, _ := table.getStylesToRenderCell(false, true, false, true, false, true, true, false, false)
		if labelHover.IsNull() || labelHover.Equal(hoverStyle) {
			t.Errorf("row label hover style = %+v, want distinct non-null style", labelHover)
		}
		hoverCursor, _ := table.getStylesToRenderCell(false, false, false, true, true, true, true, false, false)
		if hoverCursor.IsNull() {
			t.Error("hover + cursor style should be non-null")
		}

		fgPost, fgOnlyPost := func() (richstyle.Style, richstyle.Style) {
			_, onlyForeground := table.getStylesToRenderCell(false, false, false, false, true, true, false, true, false)
			_, onlyBackground := table.getStylesToRenderCell(false, false, false, false, true, true, false, false, true)
			return onlyForeground, onlyBackground
		}()
		if fgPost.Color == nil || fgPost.Bgcolor != nil {
			t.Errorf("foreground-priority post style = %+v, want only foreground", fgPost)
		}
		if fgOnlyPost.Color != nil || fgOnlyPost.Bgcolor == nil {
			t.Errorf("background-priority post style = %+v, want only background", fgOnlyPost)
		}
		_, bothPost := table.getStylesToRenderCell(false, false, false, false, true, true, false, true, true)
		if bothPost.Color == nil || bothPost.Bgcolor == nil {
			t.Errorf("both-priority post style = %+v, want foreground and background", bothPost)
		}
		if dtColorHex(bothPost.Color) != dtColorHex(cursorStyle.Color) ||
			dtColorHex(bothPost.Bgcolor) != dtColorHex(cursorStyle.Bgcolor) {
			t.Errorf("both-priority post colors = (%s, %s), want cursor colors (%s, %s)",
				dtColorHex(bothPost.Color), dtColorHex(bothPost.Bgcolor),
				dtColorHex(cursorStyle.Color), dtColorHex(cursorStyle.Bgcolor))
		}
		cachedComponent, cachedPost := table.getStylesToRenderCell(false, false, false, false, true, true, false, false, false)
		if !cachedComponent.Equal(cursorStyle) || !cachedPost.Equal(cursorPost) {
			t.Error("getStylesToRenderCell cache should return identical styles")
		}
		if len(table.stylesToRenderCellCache) == 0 {
			t.Error("expected stylesToRenderCellCache to be populated")
		}
	})
}

func TestDataTableCursorColorPriorities(t *testing.T) {
	headerSegments := []dtWantSegment{
		{" A     ", "#e0e0e0", "#2d3740"},
		{"             ", "#e0e0e0", "#2b3339"},
	}
	cellText := richcore.NewText("hi", richcore.WithTextStyle(richstyle.NewStyle(
		richstyle.WithColor("#ff0000"),
		richstyle.WithBgcolor("#0000ff"),
	)))
	// Each case recreates the rich Text so tables don't share mutable renderables.
	makeTable := func(foreground, background CursorPriority) *DataTable {
		return NewDataTable(
			WithID("table"),
			WithDataTableCursorForegroundPriority(foreground),
			WithDataTableCursorBackgroundPriority(background),
		)
	}
	cases := []dtSnapshotCase{
		{
			name:      "default_css_renderable",
			size:      txgeom.Size{Width: 20, Height: 6},
			makeTable: func() *DataTable { return makeTable(CursorPriorityCSS, CursorPriorityRenderable) },
			setup: func(d *DataTable) {
				_, _ = d.AddColumn("A", WithDataTableColumnWidth(5))
				_, _ = d.AddRow([]any{richcore.NewText("hi", richcore.WithTextStyle(richstyle.NewStyle(
					richstyle.WithColor("#ff0000"),
					richstyle.WithBgcolor("#0000ff"),
				)))})
			},
			wantSize:    txgeom.Size{Width: 20, Height: 2},
			wantVirtual: txgeom.Size{Width: 7, Height: 2},
			wantSegs: map[int][]dtWantSegment{
				0: headerSegments,
				1: {
					{" ", "#ddedf9", "#0178d4"},
					{"hi", "#ddedf9", "#0000ff"},
					{"    ", "#ddedf9", "#0178d4"},
					{"             ", "#e0e0e0", "#272727"},
				},
			},
		},
		{
			name:      "renderable_fg",
			size:      txgeom.Size{Width: 20, Height: 6},
			makeTable: func() *DataTable { return makeTable(CursorPriorityRenderable, CursorPriorityRenderable) },
			setup: func(d *DataTable) {
				_, _ = d.AddColumn("A", WithDataTableColumnWidth(5))
				_, _ = d.AddRow([]any{cellText})
			},
			wantSize:    txgeom.Size{Width: 20, Height: 2},
			wantVirtual: txgeom.Size{Width: 7, Height: 2},
			wantSegs: map[int][]dtWantSegment{
				0: headerSegments,
				1: {
					{" ", "#ddedf9", "#0178d4"},
					{"hi", "#ff0000", "#0000ff"},
					{"    ", "#ddedf9", "#0178d4"},
					{"             ", "#e0e0e0", "#272727"},
				},
			},
		},
		{
			name:      "css_bg",
			size:      txgeom.Size{Width: 20, Height: 6},
			makeTable: func() *DataTable { return makeTable(CursorPriorityCSS, CursorPriorityCSS) },
			setup: func(d *DataTable) {
				_, _ = d.AddColumn("A", WithDataTableColumnWidth(5))
				_, _ = d.AddRow([]any{richcore.NewText("hi", richcore.WithTextStyle(richstyle.NewStyle(
					richstyle.WithColor("#ff0000"),
					richstyle.WithBgcolor("#0000ff"),
				)))})
			},
			wantSize:    txgeom.Size{Width: 20, Height: 2},
			wantVirtual: txgeom.Size{Width: 7, Height: 2},
			wantSegs: map[int][]dtWantSegment{
				0: headerSegments,
				1: {
					{" hi    ", "#ddedf9", "#0178d4"},
					{"             ", "#e0e0e0", "#272727"},
				},
			},
		},
		{
			name:      "renderable_bg",
			size:      txgeom.Size{Width: 20, Height: 6},
			makeTable: func() *DataTable { return makeTable(CursorPriorityCSS, CursorPriorityRenderable) },
			setup: func(d *DataTable) {
				_, _ = d.AddColumn("A", WithDataTableColumnWidth(5))
				_, _ = d.AddRow([]any{richcore.NewText("hi", richcore.WithTextStyle(richstyle.NewStyle(
					richstyle.WithColor("#ff0000"),
					richstyle.WithBgcolor("#0000ff"),
				)))})
			},
			wantSize:    txgeom.Size{Width: 20, Height: 2},
			wantVirtual: txgeom.Size{Width: 7, Height: 2},
			wantSegs: map[int][]dtWantSegment{
				0: headerSegments,
				1: {
					{" ", "#ddedf9", "#0178d4"},
					{"hi", "#ddedf9", "#0000ff"},
					{"    ", "#ddedf9", "#0178d4"},
					{"             ", "#e0e0e0", "#272727"},
				},
			},
		},
	}
	for _, testCase := range cases {
		dtRunSnapshot(t, testCase)
	}
}

func TestDataTableConsoleOptionsAndWidthUpdateGuards(t *testing.T) {
	table := NewDataTable()
	options := table.consoleOptions()
	if options.Size.Width <= 0 || options.Size.Height <= 0 || options.Encoding == "" {
		t.Errorf("unmounted consoleOptions = %+v, want valid default options", options)
	}
	if console := table.appConsole(); console == nil {
		t.Error("appConsole returned nil for unmounted table")
	}

	// updateColumnWidths ignores cell keys whose row or column no longer exists.
	table.updateColumnWidths(map[CellKey]struct{}{
		{RowKey: NewRowKey("missing-row"), ColumnKey: NewColumnKey("missing-column")}: {},
	})
	if !table.requireUpdateDimensions {
		t.Error("updateColumnWidths should mark dimensions as requiring update")
	}

	// Selecting with an empty table posts nothing and does not panic.
	table.SetCursorType(CursorTypeCell)
	if err := table.ActionSelectCursor(); err != nil {
		t.Errorf("ActionSelectCursor on empty unmounted table: %v", err)
	}
}

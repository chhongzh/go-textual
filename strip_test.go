package textual

import (
	"errors"
	"strings"
	"testing"

	richcolor "github.com/chhongzh/go-rich/color"
	richconsole "github.com/chhongzh/go-rich/console"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txrender "github.com/chhongzh/go-textualize/render"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

func mustStyle(t *testing.T, definition string) richstyle.Style {
	t.Helper()
	style, err := richstyle.ParseStyle(definition)
	if err != nil {
		t.Fatalf("ParseStyle(%q): %v", definition, err)
	}
	return style
}

func stylePtr(style richstyle.Style) *richstyle.Style {
	return &style
}

func seg(text string, style *richstyle.Style) richcore.Segment {
	return richcore.Segment{Text: text, Style: style}
}

func segmentsEqual(a, b []richcore.Segment) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if !a[index].Equal(b[index]) {
			return false
		}
	}
	return true
}

// segmentDump returns "text|style" strings for segments; a nil style is
// rendered as "<nil>" and a non-nil style as its definition ("none" for the
// null style), matching Python's str(style).
func segmentDump(segments []richcore.Segment) []string {
	result := make([]string, len(segments))
	for index, segment := range segments {
		style := "<nil>"
		if segment.Style != nil {
			style = segment.Style.String()
		}
		result[index] = segment.Text + "|" + style
	}
	return result
}

func stripDump(strip *txrender.Strip) []string {
	return segmentDump(strip.Segments)
}

func equalStrings(a, b []string) bool {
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

func assertDump(t *testing.T, label string, got, want []string) {
	t.Helper()
	if !equalStrings(got, want) {
		t.Errorf("%s:\n got  %#v\n want %#v", label, got, want)
	}
}

func assertStripSegments(t *testing.T, label string, got *txrender.Strip, want []richcore.Segment) {
	t.Helper()
	if !segmentsEqual(got.Segments, want) {
		t.Errorf("%s:\n got  %s\n want %s", label, got.Repr(), txrender.NewStrip(want).Repr())
	}
}

// ---------------------------------------------------------------------------
// Core Strip behaviour
// ---------------------------------------------------------------------------

func TestStripCellLength(t *testing.T) {
	strip := txrender.NewStrip([]richcore.Segment{seg("foo", nil), seg("💩", nil), seg("bar", nil)})
	if strip.CachedCellLength != nil {
		t.Fatalf("expected cell length to be unknown initially, got %d", *strip.CachedCellLength)
	}
	if got := strip.CellLength(); got != 8 {
		t.Errorf("CellLength() = %d, want 8", got)
	}
	if strip.CachedCellLength == nil || *strip.CachedCellLength != 8 {
		t.Errorf("expected cached cell length 8, got %v", strip.CachedCellLength)
	}

	// A known cell length is never recalculated.
	known := txrender.NewStrip([]richcore.Segment{seg("foo", nil)}, 99)
	if got := known.CellLength(); got != 99 {
		t.Errorf("CellLength() = %d, want 99", got)
	}
}

func TestGetLineLength(t *testing.T) {
	segments := []richcore.Segment{
		seg("foo", nil),
		seg("💩", nil),
		seg("bar", nil),
	}
	if got := txrender.GetLineLength(segments); got != 8 {
		t.Errorf("GetLineLength = %d, want 8", got)
	}

	// Control segments with codes are skipped.
	withControl := []richcore.Segment{
		seg("ab", nil),
		{Text: "ignored", Control: []richcore.ControlCode{{}}},
		seg("c", nil),
	}
	if got := txrender.GetLineLength(withControl); got != 3 {
		t.Errorf("GetLineLength with control = %d, want 3", got)
	}

	// An empty (non-nil) control list is falsy in Python and is counted.
	emptyControl := []richcore.Segment{{Text: "xy", Control: []richcore.ControlCode{}}}
	if got := txrender.GetLineLength(emptyControl); got != 2 {
		t.Errorf("GetLineLength with empty control = %d, want 2", got)
	}
}

func TestStripRepr(t *testing.T) {
	tests := []struct {
		name  string
		strip *txrender.Strip
		want  string
	}{
		{"plain", txrender.NewStrip([]richcore.Segment{seg("foo", nil)}), "Strip([Segment('foo')], 3)"},
		{"empty", txrender.NewStrip(nil), "Strip([], 0)"},
		{
			"bold",
			txrender.NewStrip([]richcore.Segment{seg("foo", stylePtr(richstyle.NewStyle(richstyle.WithBold(true))))}),
			"Strip([Segment('foo', Style(bold=True))], 3)",
		},
		{
			"multiple",
			txrender.NewStrip([]richcore.Segment{
				seg("foo", nil),
				seg("bar", stylePtr(mustStyle(t, "red"))),
			}),
			"Strip([Segment('foo'), Segment('bar', Style(color=Color('red', ColorType.STANDARD, number=1)))], 6)",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.strip.Repr(); got != test.want {
				t.Errorf("Repr() = %q, want %q", got, test.want)
			}
			if got := test.strip.String(); got != test.want {
				t.Errorf("String() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestStripJoin(t *testing.T) {
	strip1 := txrender.NewStrip([]richcore.Segment{seg("foo", nil)})
	strip2 := txrender.NewStrip([]richcore.Segment{seg("bar", nil)})
	strip := txrender.JoinStrips([]*txrender.Strip{strip1, strip2})
	if strip.Len() != 2 {
		t.Errorf("Len() = %d, want 2", strip.Len())
	}
	if strip.CellLength() != 6 {
		t.Errorf("CellLength() = %d, want 6", strip.CellLength())
	}
	assertStripSegments(t, "join", strip, []richcore.Segment{seg("foo", nil), seg("bar", nil)})

	// Nil and empty strips are ignored.
	empty := txrender.NewStrip(nil)
	joined := txrender.JoinStrips([]*txrender.Strip{nil, empty, strip1, nil})
	assertStripSegments(t, "join with nil", joined, []richcore.Segment{seg("foo", nil)})

	// Joining nothing produces a known cell length of 0 and a cached empty
	// render (Python: all([]) is True).
	none := txrender.JoinStrips(nil)
	if none.CachedCellLength == nil || *none.CachedCellLength != 0 {
		t.Errorf("join(nil) cell length = %v, want known 0", none.CachedCellLength)
	}
	if none.RenderCache == nil || *none.RenderCache != "" {
		t.Errorf("join(nil) render cache = %v, want cached empty string", none.RenderCache)
	}
	if none.CellLength() != 0 {
		t.Errorf("join(nil) CellLength() = %d, want 0", none.CellLength())
	}

	// A strip with cell count zero is ignored even if it has a segment.
	zeroChar := txrender.NewStrip([]richcore.Segment{seg("", nil)}, 0)
	joinedZero := txrender.JoinStrips([]*txrender.Strip{zeroChar, strip1})
	assertStripSegments(t, "join zero cell count", joinedZero, []richcore.Segment{seg("foo", nil)})
	if joinedZero.CachedCellLength != nil {
		t.Errorf("join should have unknown cell length when any input is unknown, got %d", *joinedZero.CachedCellLength)
	}

	// Known cell lengths are summed.
	known1 := txrender.NewStrip([]richcore.Segment{seg("foo", nil)}, 3)
	known2 := txrender.NewStrip([]richcore.Segment{seg("bar", nil)}, 5)
	knownJoin := txrender.JoinStrips([]*txrender.Strip{known1, known2})
	if knownJoin.CachedCellLength == nil || *knownJoin.CachedCellLength != 8 {
		t.Errorf("join known cell length = %v, want 8", knownJoin.CachedCellLength)
	}

	// Add is join of two strips.
	added := strip1.Add(strip2)
	if !added.Equal(strip) {
		t.Errorf("Add() = %s, want %s", added.Repr(), strip.Repr())
	}

	// Render caches are combined when every input has one.
	console := richconsole.NewConsole(richconsole.WithColorSystem("truecolor"))
	rendered1 := strip1.Render(console)
	rendered2 := strip2.Render(console)
	cachedJoin := txrender.JoinStrips([]*txrender.Strip{strip1, strip2})
	if cachedJoin.RenderCache == nil || *cachedJoin.RenderCache != rendered1+rendered2 {
		t.Errorf("join render cache = %v, want %q", cachedJoin.RenderCache, rendered1+rendered2)
	}

	// A missing render cache leaves the joined cache unset.
	strip3 := txrender.NewStrip([]richcore.Segment{seg("baz", nil)}, 3)
	partial := txrender.JoinStrips([]*txrender.Strip{strip1, strip3})
	if partial.RenderCache != nil {
		t.Errorf("expected no render cache, got %q", *partial.RenderCache)
	}

	// Aliases.
	if !txrender.StripJoin([]*txrender.Strip{strip1, strip2}).Equal(strip) {
		t.Error("StripJoin alias mismatch")
	}
}

func TestStripBoolLenReversedEqual(t *testing.T) {
	if txrender.NewStrip(nil).Bool() {
		t.Error("empty strip should be falsy")
	}
	if !txrender.NewStrip([]richcore.Segment{seg("foo", nil)}).Bool() {
		t.Error("non-empty strip should be truthy")
	}

	if got := txrender.NewStrip(nil).Len(); got != 0 {
		t.Errorf("Len() = %d, want 0", got)
	}
	if got := txrender.NewStrip([]richcore.Segment{seg("foo", nil), seg("bar", nil)}).Len(); got != 2 {
		t.Errorf("Len() = %d, want 2", got)
	}

	reversed := txrender.NewStrip([]richcore.Segment{seg("foo", nil), seg("bar", nil)}).Reversed()
	assertDump(t, "Reversed", segmentDump(reversed), []string{"bar|<nil>", "foo|<nil>"})
	if got := txrender.NewStrip(nil).Reversed(); len(got) != 0 {
		t.Errorf("Reversed empty = %v, want empty", got)
	}

	if !txrender.NewStrip(nil).Equal(txrender.NewStrip(nil)) {
		t.Error("empty strips should be equal")
	}
	if !txrender.NewStrip([]richcore.Segment{seg("foo", nil)}).Equal(txrender.NewStrip([]richcore.Segment{seg("foo", nil)})) {
		t.Error("identical strips should be equal")
	}
	if txrender.NewStrip([]richcore.Segment{seg("foo", nil)}).Equal(txrender.NewStrip([]richcore.Segment{seg("bar", nil)})) {
		t.Error("different strips should not be equal")
	}
	if txrender.NewStrip(nil).Equal(nil) {
		t.Error("strip should not equal nil")
	}
	// Style differences matter.
	bold := stylePtr(mustStyle(t, "bold"))
	if txrender.NewStrip([]richcore.Segment{seg("foo", nil)}).Equal(txrender.NewStrip([]richcore.Segment{seg("foo", bold)})) {
		t.Error("strips with different styles should not be equal")
	}
}

func TestStripText(t *testing.T) {
	tests := []struct {
		strip *txrender.Strip
		want  string
	}{
		{txrender.NewStrip(nil), ""},
		{txrender.NewStrip([]richcore.Segment{seg("foo", nil)}), "foo"},
		{txrender.NewStrip([]richcore.Segment{seg("foo", nil), seg("bar", nil)}), "foobar"},
	}
	for _, test := range tests {
		if got := test.strip.Text(); got != test.want {
			t.Errorf("Text() = %q, want %q", got, test.want)
		}
	}
}

func TestStripLinkIDs(t *testing.T) {
	linkStyle := stylePtr(mustStyle(t, "link https://example.com"))
	strip := txrender.NewStrip([]richcore.Segment{
		seg("a", nil),
		seg("b", stylePtr(mustStyle(t, "bold"))),
		seg("c", linkStyle),
		seg("d", linkStyle),
	})
	linkIDs := strip.LinkIDs()
	if len(linkIDs) != 2 {
		t.Errorf("LinkIDs() = %v, want 2 entries", linkIDs)
	}
	if _, ok := linkIDs[""]; !ok {
		t.Error("expected empty link id (for the bold segment) in LinkIDs")
	}
	if _, ok := linkIDs[linkStyle.LinkID()]; !ok {
		t.Error("expected link style's link id in LinkIDs")
	}
	// Cached result is returned on subsequent calls.
	again := strip.LinkIDs()
	if len(again) != len(linkIDs) {
		t.Error("cached LinkIDs mismatch")
	}
}

// ---------------------------------------------------------------------------
// Constructors and alignment
// ---------------------------------------------------------------------------

func TestStripBlank(t *testing.T) {
	blank := txrender.BlankStrip(3)
	assertStripSegments(t, "blank", blank, []richcore.Segment{seg("   ", nil)})
	if blank.CellLength() != 3 {
		t.Errorf("blank CellLength() = %d, want 3", blank.CellLength())
	}

	zero := txrender.BlankStrip(0)
	assertStripSegments(t, "blank zero", zero, []richcore.Segment{seg("", nil)})
	if zero.CellLength() != 0 {
		t.Errorf("blank zero CellLength() = %d, want 0", zero.CellLength())
	}

	negative := txrender.BlankStrip(-2)
	assertStripSegments(t, "blank negative", negative, []richcore.Segment{seg("", nil)})
	if negative.CellLength() != -2 {
		t.Errorf("blank negative CellLength() = %d, want -2", negative.CellLength())
	}

	styled := txrender.BlankStrip(3, mustStyle(t, "bold"))
	assertDump(t, "blank styled", stripDump(styled), []string{"   |bold"})

	fromString := txrender.BlankStrip(2, "red")
	assertDump(t, "blank string style", stripDump(fromString), []string{"  |red"})

	if !txrender.NewBlankStrip(2).Equal(txrender.BlankStrip(2)) || !txrender.StripBlank(2).Equal(txrender.BlankStrip(2)) {
		t.Error("blank aliases mismatch")
	}
}

func TestStripFromLines(t *testing.T) {
	lines := [][]richcore.Segment{
		{seg("a", nil)},
		{seg("bc", nil)},
	}
	strips := txrender.StripsFromLines(lines, 2)
	if len(strips) != 2 {
		t.Fatalf("len(strips) = %d, want 2", len(strips))
	}
	for index, strip := range strips {
		if strip.CachedCellLength == nil || *strip.CachedCellLength != 2 {
			t.Errorf("strips[%d] cell length = %v, want 2", index, strip.CachedCellLength)
		}
	}
	assertStripSegments(t, "from lines 0", strips[0], lines[0])
	assertStripSegments(t, "from lines 1", strips[1], lines[1])

	unknown := txrender.StripsFromLines(lines)
	for index, strip := range unknown {
		if strip.CachedCellLength != nil {
			t.Errorf("strips[%d] cell length = %v, want unknown", index, *strip.CachedCellLength)
		}
	}
	if len(txrender.StripFromLines(nil)) != 0 {
		t.Error("StripFromLines(nil) should be empty")
	}
	if len(txrender.StripsFromLines(nil)) != 0 {
		t.Error("StripsFromLines(nil) should be empty")
	}
}

func TestStripAlign(t *testing.T) {
	strips := []*txrender.Strip{
		txrender.NewStrip([]richcore.Segment{seg("ab", nil)}),
		txrender.NewStrip([]richcore.Segment{seg("abcd", nil)}),
	}
	style := mustStyle(t, "bold")
	intPtr := func(value int) *int { return &value }

	tests := []struct {
		horizontal txcsstypes.AlignHorizontal
		vertical   txcsstypes.AlignVertical
		height     *int
		want       []string
	}{
		{txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVerticalTop, nil, []string{"ab    ", "abcd  "}},
		{txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVerticalTop, intPtr(2), []string{"ab    ", "abcd  "}},
		{txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVerticalTop, intPtr(4), []string{"ab    ", "abcd  ", "      ", "      "}},
		{txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVerticalMiddle, nil, []string{"ab    ", "abcd  "}},
		{txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVerticalMiddle, intPtr(4), []string{"      ", "ab    ", "abcd  ", "      "}},
		{txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVerticalBottom, intPtr(4), []string{"      ", "      ", "ab    ", "abcd  "}},
		{txcsstypes.AlignHorizontalCenter, txcsstypes.AlignVerticalTop, nil, []string{" ab   ", " abcd "}},
		{txcsstypes.AlignHorizontalCenter, txcsstypes.AlignVerticalMiddle, intPtr(4), []string{"      ", " ab   ", " abcd ", "      "}},
		{txcsstypes.AlignHorizontalCenter, txcsstypes.AlignVerticalBottom, intPtr(4), []string{"      ", "      ", " ab   ", " abcd "}},
		{txcsstypes.AlignHorizontalRight, txcsstypes.AlignVerticalTop, nil, []string{"    ab", "  abcd"}},
		{txcsstypes.AlignHorizontalRight, txcsstypes.AlignVerticalMiddle, intPtr(4), []string{"      ", "    ab", "  abcd", "      "}},
		{txcsstypes.AlignHorizontalRight, txcsstypes.AlignVerticalBottom, intPtr(4), []string{"      ", "      ", "    ab", "  abcd"}},
		// Unknown horizontal alignment yields no strip lines (Python has no
		// else branch).
		{txcsstypes.AlignHorizontal("middle"), txcsstypes.AlignVerticalTop, nil, nil},
	}
	for _, test := range tests {
		result := txrender.AlignStrips(strips, style, 6, test.height, test.horizontal, test.vertical)
		got := make([]string, len(result))
		for index, strip := range result {
			got[index] = strip.Text()
			if strip.CellLength() != 6 {
				t.Errorf("%s/%s/%v: result[%d] cell length = %d, want 6",
					test.horizontal, test.vertical, test.height, index, strip.CellLength())
			}
		}
		assertDump(t, string(test.horizontal)+"/"+string(test.vertical), got, test.want)

		// Alias.
		alias := txrender.StripAlign(strips, style, 6, test.height, test.horizontal, test.vertical)
		if len(alias) != len(result) {
			t.Errorf("StripAlign alias length mismatch")
		}
	}

	// Blank lines are the same object repeated (Python yields the same blank
	// strip for each padding line).
	aligned := txrender.AlignStrips(strips, style, 6, intPtr(4), txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVerticalTop)
	if aligned[2] != aligned[3] {
		t.Error("expected top/bottom blank lines to share the same strip")
	}
	assertDump(t, "blank line style", stripDump(aligned[2]), []string{"      |bold"})

	// When height is nil no vertical padding is added regardless of vertical.
	noHeight := txrender.AlignStrips(strips, style, 6, nil, txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVerticalBottom)
	if len(noHeight) != 2 {
		t.Errorf("len(noHeight) = %d, want 2", len(noHeight))
	}

	// Already-fitting strips are returned unchanged (same pointer).
	alignedExact := txrender.AlignStrips(strips, style, 4, nil, txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVerticalTop)
	if alignedExact[1] != strips[1] {
		t.Error("expected fitting strip to be returned unchanged")
	}

	if got := txrender.AlignStrips(nil, style, 6, nil, txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVerticalTop); got != nil {
		t.Errorf("AlignStrips(nil) = %v, want nil", got)
	}
}

// ---------------------------------------------------------------------------
// Length operations
// ---------------------------------------------------------------------------

func TestStripExtendCellLength(t *testing.T) {
	strip := txrender.NewStrip([]richcore.Segment{seg("foo", nil), seg("bar", nil)})
	tests := []struct {
		cellLength int
		wantText   string
		same       bool
	}{
		{3, "foobar", true},
		{6, "foobar", true},
		{7, "foobar ", false},
		{9, "foobar   ", false},
	}
	for _, test := range tests {
		got := strip.ExtendCellLength(test.cellLength)
		if got.Text() != test.wantText {
			t.Errorf("ExtendCellLength(%d).Text() = %q, want %q", test.cellLength, got.Text(), test.wantText)
		}
		if (got == strip) != test.same {
			t.Errorf("ExtendCellLength(%d) same pointer = %v, want %v", test.cellLength, got == strip, test.same)
		}
		if !test.same && got.CellLength() != test.cellLength {
			t.Errorf("ExtendCellLength(%d).CellLength() = %d", test.cellLength, got.CellLength())
		}
	}

	styled := strip.ExtendCellLength(8, mustStyle(t, "red"))
	assertDump(t, "extend styled", stripDump(styled), []string{"foo|<nil>", "bar|<nil>", "  |red"})
}

func TestStripAdjustCellLength(t *testing.T) {
	tests := []struct {
		name   string
		strip  *txrender.Strip
		length int
		want   []string
	}{
		{"empty to 3", txrender.NewStrip(nil), 3, []string{"   |<nil>"}},
		{"f to 3", txrender.NewStrip([]richcore.Segment{seg("f", nil)}), 3, []string{"f|<nil>", "  |<nil>"}},
		{"poop to 3", txrender.NewStrip([]richcore.Segment{seg("💩", nil)}), 3, []string{"💩|<nil>", " |<nil>"}},
		{"two poop to 3", txrender.NewStrip([]richcore.Segment{seg("💩💩", nil)}), 3, []string{"💩 |<nil>"}},
		{"two poop to 4", txrender.NewStrip([]richcore.Segment{seg("💩💩", nil)}), 4, []string{"💩💩|<nil>"}},
		{"poop poops to 2", txrender.NewStrip([]richcore.Segment{seg("💩", nil), seg("💩💩", nil)}), 2, []string{"💩|<nil>"}},
		{"poop poops to 4", txrender.NewStrip([]richcore.Segment{seg("💩", nil), seg("💩💩", nil)}), 4, []string{"💩|<nil>", "💩|<nil>"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := test.strip.AdjustCellLength(test.length)
			assertDump(t, test.name, stripDump(got), test.want)
			if got.CellLength() != test.length {
				t.Errorf("CellLength() = %d, want %d", got.CellLength(), test.length)
			}
		})
	}

	// Padding uses the supplied style.
	strip := txrender.NewStrip([]richcore.Segment{seg("ab", stylePtr(mustStyle(t, "bold")))})
	padded := strip.AdjustCellLength(5, mustStyle(t, "red"))
	assertDump(t, "adjust pad", stripDump(padded), []string{"ab|bold", "   |red"})

	// Truncation across segments drops control information on the final
	// segment, as Python's `text, segment_style, _ = segment` does.
	multi := txrender.NewStrip([]richcore.Segment{
		seg("abc", stylePtr(mustStyle(t, "bold"))),
		seg("def", stylePtr(mustStyle(t, "italic"))),
	})
	truncated := multi.AdjustCellLength(4)
	assertDump(t, "adjust trunc", stripDump(truncated), []string{"abc|bold", "d|italic"})

	// Equal length returns the same strip.
	if multi.AdjustCellLength(6) != multi {
		t.Error("expected same strip when length is unchanged")
	}

	// The result is cached by (cell length, style).
	first := strip.AdjustCellLength(5, mustStyle(t, "red"))
	second := strip.AdjustCellLength(5, mustStyle(t, "red"))
	if first != second {
		t.Error("expected cached strip for equal style and length")
	}
	third := strip.AdjustCellLength(5)
	if third == first {
		t.Error("expected distinct strips for nil and red style")
	}
	// A null style (not nil) is a distinct cache key.
	fourth := strip.AdjustCellLength(5, richstyle.NullStyle())
	if fourth == third {
		t.Error("expected distinct strips for nil and null style")
	}
	if strip.LineLengthCache.Len() != 3 {
		t.Errorf("cache size = %d, want 3", strip.LineLengthCache.Len())
	}
}

// ---------------------------------------------------------------------------
// Style and meta operations
// ---------------------------------------------------------------------------

func TestStripSimplify(t *testing.T) {
	if got := txrender.NewStrip([]richcore.Segment{seg("foo", nil), seg("bar", nil)}).Simplify(); !got.Equal(txrender.NewStrip([]richcore.Segment{seg("foobar", nil)})) {
		t.Errorf("Simplify() = %s", got.Repr())
	}

	bold := stylePtr(mustStyle(t, "bold"))
	italic := stylePtr(mustStyle(t, "italic"))
	strip := txrender.NewStrip([]richcore.Segment{
		seg("a", bold),
		seg("b", bold),
		seg("c", italic),
		seg("d", nil),
	})
	simplified := strip.Simplify()
	assertDump(t, "simplify styled", stripDump(simplified), []string{"ab|bold", "c|italic", "d|<nil>"})
	if simplified.CellLength() != 4 {
		t.Errorf("CellLength() = %d, want 4", simplified.CellLength())
	}

	// Unknown cell length stays unknown.
	if strip.CachedCellLength != nil {
		t.Fatal("expected unknown cell length")
	}
	if strip.Simplify().CachedCellLength != nil {
		t.Error("expected simplified strip to keep unknown cell length")
	}
	known := txrender.NewStrip(strip.Segments, 4)
	if known.Simplify().CellLength() != 4 {
		t.Error("expected known cell length to be preserved")
	}
}

func TestStripDiscardMeta(t *testing.T) {
	metaStyle := stylePtr(richstyle.NewStyle(richstyle.WithBold(true), richstyle.WithMeta(map[string]any{"x": 1})))
	otherMeta := stylePtr(richstyle.NewStyle(richstyle.WithMeta(map[string]any{"y": 2})))
	strip := txrender.NewStrip([]richcore.Segment{
		seg("a", metaStyle),
		seg("b", nil),
		seg("c", otherMeta),
	}, 3)

	discarded := strip.DiscardMeta()
	if len(discarded.Segments) != 3 {
		t.Fatalf("len = %d, want 3", len(discarded.Segments))
	}
	if discarded.Segments[0].Style == nil || discarded.Segments[0].Style.Meta != nil {
		t.Errorf("segment a meta not removed: %+v", discarded.Segments[0].Style)
	}
	if discarded.Segments[0].Style.Bold == nil || !*discarded.Segments[0].Style.Bold {
		t.Error("segment a lost bold")
	}
	if discarded.Segments[1].Style != nil {
		t.Error("segment b style should remain nil")
	}
	if discarded.Segments[2].Style == nil || discarded.Segments[2].Style.Meta != nil {
		t.Errorf("segment c meta not removed: %+v", discarded.Segments[2].Style)
	}
	if !discarded.Segments[2].Style.IsNull() {
		t.Error("segment c style should be null after removing meta")
	}
	if discarded.CachedCellLength == nil || *discarded.CachedCellLength != 3 {
		t.Errorf("cell length = %v, want 3", discarded.CachedCellLength)
	}

	// Original styles are untouched.
	if metaStyle.Meta["x"] != 1 || otherMeta.Meta["y"] != 2 {
		t.Error("DiscardMeta mutated the original styles")
	}
	// The style is copied, not shared with the original segment.
	if discarded.Segments[0].Style == metaStyle {
		t.Error("expected a copied style")
	}
}

func TestStripApplyStyle(t *testing.T) {
	red := mustStyle(t, "red")
	strip := txrender.NewStrip([]richcore.Segment{seg("ab", nil), seg("cd", stylePtr(mustStyle(t, "bold")))})
	styled := strip.ApplyStyle(red)
	assertDump(t, "apply style", stripDump(styled), []string{"ab|red", "cd|bold red"})
	if styled.CellLength() != 4 {
		t.Errorf("CellLength() = %d, want 4", styled.CellLength())
	}

	// Cached by style value.
	if strip.ApplyStyle(mustStyle(t, "red")) != styled {
		t.Error("expected cached styled strip")
	}
	blue := mustStyle(t, "blue")
	if strip.ApplyStyle(blue) == styled {
		t.Error("expected different result for different style")
	}

	// Null style leaves segments unchanged.
	nullStyled := strip.ApplyStyle(richstyle.NullStyle())
	assertDump(t, "apply null style", stripDump(nullStyled), []string{"ab|<nil>", "cd|bold"})
}

func TestStripApplyMeta(t *testing.T) {
	strip := txrender.NewStrip([]richcore.Segment{seg("ab", nil), seg("cd", stylePtr(mustStyle(t, "bold")))})
	withMeta := strip.ApplyMeta(map[string]any{"foo": "bar"})
	if len(withMeta.Segments) != 2 {
		t.Fatalf("len = %d, want 2", len(withMeta.Segments))
	}
	for index, segment := range withMeta.Segments {
		if segment.Style == nil {
			t.Fatalf("segment %d has nil style", index)
		}
		if segment.Style.Meta["foo"] != "bar" {
			t.Errorf("segment %d meta = %v, want foo=bar", index, segment.Style.Meta)
		}
	}
	if withMeta.Segments[1].Style.Bold == nil || !*withMeta.Segments[1].Style.Bold {
		t.Error("bold was not preserved")
	}

	// Nil and empty meta leave styles unchanged.
	assertDump(t, "apply nil meta", stripDump(strip.ApplyMeta(nil)), []string{"ab|<nil>", "cd|bold"})
	assertDump(t, "apply empty meta", stripDump(strip.ApplyMeta(map[string]any{})), []string{"ab|<nil>", "cd|bold"})
}

func TestStripApplyLinkStyle(t *testing.T) {
	clickStyle := stylePtr(richstyle.StyleFromMeta(map[string]any{"@click": "foo"}))
	otherMeta := stylePtr(richstyle.StyleFromMeta(map[string]any{"other": 1}))
	bold := stylePtr(mustStyle(t, "bold"))
	strip := txrender.NewStrip([]richcore.Segment{
		seg("a", clickStyle),
		seg("b", otherMeta),
		seg("c", bold),
		seg("d", nil),
	})
	linkStyle := mustStyle(t, "underline")
	result := strip.ApplyLinkStyle(linkStyle)
	if result.Len() != 4 {
		t.Fatalf("len = %d, want 4", result.Len())
	}
	// a: style + link style.
	if result.Segments[0].Style.Underline == nil || !*result.Segments[0].Style.Underline {
		t.Error("segment a did not get underline")
	}
	if result.Segments[0].Style.Meta["@click"] != "foo" {
		t.Error("segment a lost @click meta")
	}
	// b: meta without @click unchanged.
	if result.Segments[1].Style != otherMeta {
		t.Error("segment b style should be unchanged")
	}
	// c: no meta unchanged.
	if result.Segments[2].Style != bold {
		t.Error("segment c style should be unchanged")
	}
	// d: nil style stays nil.
	if result.Segments[3].Style != nil {
		t.Error("segment d style should remain nil")
	}

	// applyLinkStyle (private name) matches.
	if !result.Equal(strip.ApplyLinkStyle(linkStyle)) {
		t.Error("applyLinkStyle mismatch")
	}

	// A nil style drops control information (Python: Segment(text)).
	control := richcore.NewControlCode(richcore.ControlTypeHome)
	withControl := txrender.NewStrip([]richcore.Segment{{Text: "e", Control: []richcore.ControlCode{control}}})
	fromControl := withControl.ApplyLinkStyle(linkStyle)
	if fromControl.Segments[0].Control != nil {
		t.Error("expected control to be dropped for nil style")
	}

	// The null Style() is falsy in Python, so it behaves like a nil style:
	// the segment is rebuilt as Segment(text) with no style or control.
	nullStyle := stylePtr(richstyle.NullStyle())
	withNull := txrender.NewStrip([]richcore.Segment{{Text: "f", Style: nullStyle, Control: []richcore.ControlCode{control}}})
	fromNull := withNull.ApplyLinkStyle(linkStyle)
	if fromNull.Segments[0].Style != nil {
		t.Errorf("expected nil style for null Style(), got %v", fromNull.Segments[0].Style)
	}
	if fromNull.Segments[0].Control != nil {
		t.Error("expected control to be dropped for null Style()")
	}
}

func TestStripStyleLinks(t *testing.T) {
	linkStyle := richstyle.StyleOn(nil, map[string]any{"click": "clicked"})
	strip := txrender.NewStrip([]richcore.Segment{
		seg("foo", nil),
		seg("bar", stylePtr(linkStyle)),
		seg("baz", nil),
	})
	hoverStyle := mustStyle(t, "underline")
	newStrip := strip.StyleLinks(linkStyle.LinkID(), hoverStyle)
	expected := txrender.NewStrip([]richcore.Segment{
		seg("foo", nil),
		seg("bar", stylePtr(linkStyle.Add(&hoverStyle))),
		seg("baz", nil),
	})
	if !newStrip.Equal(expected) {
		t.Errorf("StyleLinks() = %s, want %s", newStrip.Repr(), expected.Repr())
	}

	// Unknown link id returns the same strip.
	if strip.StyleLinks("does-not-exist", hoverStyle) != strip {
		t.Error("expected same strip for unknown link id")
	}

	// The empty link id matches all segments whose style has no link or meta.
	bold := stylePtr(mustStyle(t, "bold"))
	red := stylePtr(mustStyle(t, "red"))
	plain := txrender.NewStrip([]richcore.Segment{seg("a", bold), seg("b", red)})
	underlined := plain.StyleLinks("", mustStyle(t, "underline"))
	assertDump(t, "style links empty id", stripDump(underlined), []string{"a|bold underline", "b|underline red"})
}

// ---------------------------------------------------------------------------
// Cropping and dividing
// ---------------------------------------------------------------------------

func TestStripCropExtend(t *testing.T) {
	strip := txrender.NewStrip([]richcore.Segment{seg("abc", stylePtr(mustStyle(t, "bold")))})
	got := strip.CropExtend(1, 6, mustStyle(t, "red"))
	assertDump(t, "crop extend styled", stripDump(got), []string{"bc|bold", "   |red"})
	if got.CellLength() != 5 {
		t.Errorf("CellLength() = %d, want 5", got.CellLength())
	}

	noStyle := strip.CropExtend(1, 6)
	assertDump(t, "crop extend nil style", stripDump(noStyle), []string{"bc|bold", "   |<nil>"})

	// Cached by (start, end, style).
	if strip.CropExtend(1, 6, mustStyle(t, "red")) != got {
		t.Error("expected cached crop extend")
	}
	if strip.CropExtend(1, 6, mustStyle(t, "blue")) == got {
		t.Error("expected different result for different style")
	}

	// When the strip is already long enough no padding is added.
	short := strip.CropExtend(1, 3)
	assertDump(t, "crop extend no padding", stripDump(short), []string{"bc|bold"})
}

func TestStripCrop(t *testing.T) {
	foo := txrender.NewStrip([]richcore.Segment{seg("foo", nil)})
	if got := foo.Crop(0, 3); got != foo {
		t.Errorf("Crop(0, 3) should return self")
	}
	assertStripSegments(t, "Crop(0,2)", foo.Crop(0, 2), []richcore.Segment{seg("fo", nil)})
	assertStripSegments(t, "Crop(0,1)", foo.Crop(0, 1), []richcore.Segment{seg("f", nil)})
	assertStripSegments(t, "Crop(1,3)", foo.Crop(1, 3), []richcore.Segment{seg("oo", nil)})
	assertStripSegments(t, "Crop(1,2)", foo.Crop(1, 2), []richcore.Segment{seg("o", nil)})
	assertStripSegments(t, "Crop(1,1)", foo.Crop(1, 1), []richcore.Segment{})

	wide := txrender.NewStrip([]richcore.Segment{
		seg("foo💩", nil),
		seg("b💩ar", nil),
		seg("ba💩z", nil),
	})
	assertStripSegments(t, "wide crop", wide.Crop(1, 6), []richcore.Segment{
		seg("oo💩", nil),
		seg("b", nil),
	})

	outOfBounds := []struct {
		text string
		crop [2]int
		want []richcore.Segment
	}{
		{"foo", [2]int{0, 5}, []richcore.Segment{seg("foo", nil)}},
		{"foo", [2]int{2, 5}, []richcore.Segment{seg("o", nil)}},
		{"foo", [2]int{3, 5}, []richcore.Segment{}},
		{"foo", [2]int{4, 6}, []richcore.Segment{}},
	}
	for _, test := range outOfBounds {
		got := txrender.NewStrip([]richcore.Segment{seg(test.text, nil)}).Crop(test.crop[0], test.crop[1])
		assertStripSegments(t, "crop out of bounds", got, test.want)
	}

	// Omitted end crops to the cell length.
	assertStripSegments(t, "crop default end", foo.Crop(1), []richcore.Segment{seg("oo", nil)})
	if foo.Crop(0) != foo {
		t.Error("Crop(0) should return self")
	}
	// Negative start is clamped to zero.
	assertStripSegments(t, "crop negative start", foo.Crop(-5, 2), []richcore.Segment{seg("fo", nil)})
	// end > cell length is clamped.
	assertStripSegments(t, "crop clamped end", foo.Crop(1, 100), []richcore.Segment{seg("oo", nil)})

	// Styles are preserved across segment boundaries.
	multi := txrender.NewStrip([]richcore.Segment{
		seg("ab", stylePtr(mustStyle(t, "bold"))),
		seg("cd", stylePtr(mustStyle(t, "italic"))),
		seg("ef", nil),
	})
	across := multi.Crop(1, 5)
	assertDump(t, "crop across segments", stripDump(across), []string{"b|bold", "cd|italic", "e|<nil>"})
	if across.CellLength() != 4 {
		t.Errorf("CellLength() = %d, want 4", across.CellLength())
	}

	// Cache identity.
	firstCrop := foo.Crop(1, 2)
	secondCrop := foo.Crop(1, 2)
	if firstCrop != secondCrop {
		t.Error("expected cached crop")
	}

	// Index and Slice implement __getitem__.
	assertStripSegments(t, "Index", foo.Index(1), []richcore.Segment{seg("o", nil)})
	start, stop := 1, 2
	assertStripSegments(t, "Slice", foo.Slice(&start, &stop), []richcore.Segment{seg("o", nil)})
	stopDefault := foo.Slice(&start, nil)
	assertStripSegments(t, "Slice default stop", stopDefault, []richcore.Segment{seg("oo", nil)})
}

func TestStripDivide(t *testing.T) {
	foo := txrender.NewStrip([]richcore.Segment{seg("foo", nil)})
	divided := foo.Divide([]int{1, 2})
	if len(divided) != 2 {
		t.Fatalf("len(divide) = %d, want 2", len(divided))
	}
	assertStripSegments(t, "divide 0", divided[0], []richcore.Segment{seg("f", nil)})
	assertStripSegments(t, "divide 1", divided[1], []richcore.Segment{seg("o", nil)})

	abcdef := txrender.NewStrip([]richcore.Segment{seg("abcdef", nil)})
	tests := []struct {
		cuts []int
		want []string
	}{
		{[]int{}, []string{}},
		{[]int{0}, []string{""}},
		{[]int{0, 0}, []string{"", ""}},
		{[]int{2}, []string{"ab"}},
		{[]int{2, 2}, []string{"ab", ""}},
		{[]int{2, 4}, []string{"ab", "cd"}},
		{[]int{6}, []string{"abcdef"}},
		{[]int{7}, []string{}},
		{[]int{0, 3, 6}, []string{"", "abc", "def"}},
		{[]int{-1, 2}, []string{}},
	}
	for _, test := range tests {
		result := abcdef.Divide(test.cuts)
		got := make([]string, len(result))
		for index, strip := range result {
			got[index] = strip.Text()
		}
		assertDump(t, "divide", got, test.want)
	}

	// Cuts equal to the cell length return the strip itself.
	single := abcdef.Divide([]int{6})
	if len(single) != 1 || single[0] != abcdef {
		t.Errorf("Divide([6]) = %v, want [self]", single)
	}
	// Cell lengths of the results are cut - pos.
	parts := abcdef.Divide([]int{0, 3, 6})
	wantLengths := []int{0, 3, 3}
	for index, part := range parts {
		if part.CellLength() != wantLengths[index] {
			t.Errorf("parts[%d].CellLength() = %d, want %d", index, part.CellLength(), wantLengths[index])
		}
	}
	// Cuts beyond the cell length are filtered, so the same cache entry is
	// used.
	withFiltered := abcdef.Divide([]int{2, 100})
	plain := abcdef.Divide([]int{2})
	if len(withFiltered) != 1 || len(plain) != 1 || withFiltered[0] != plain[0] {
		t.Error("expected filtered cuts to share the cache entry")
	}
}

func TestStripIndexToCellPosition(t *testing.T) {
	strip := txrender.NewStrip([]richcore.Segment{
		seg("ab", nil),
		seg("cd日本語ef", nil),
		seg("gh", nil),
	})
	tests := []struct {
		index        int
		cellPosition int
	}{
		{0, 0}, {1, 1}, {2, 2}, {3, 3}, {4, 4}, {5, 6},
		{6, 8}, {7, 10}, {8, 11}, {9, 12}, {10, 13}, {11, 14},
	}
	for _, test := range tests {
		got, err := strip.IndexToCellPosition(test.index)
		if err != nil {
			t.Errorf("IndexToCellPosition(%d) error: %v", test.index, err)
			continue
		}
		if got != test.cellPosition {
			t.Errorf("IndexToCellPosition(%d) = %d, want %d", test.index, got, test.cellPosition)
		}
	}

	var target *txrender.NoCellPositionForIndex
	if _, err := txrender.NewStrip(nil).IndexToCellPosition(2); !errors.As(err, &target) {
		t.Errorf("expected NoCellPositionForIndex for empty strip, got %v", err)
	}
	if _, err := txrender.NewStrip(nil).IndexToCellPosition(0); !errors.As(err, &target) {
		t.Errorf("expected NoCellPositionForIndex for empty strip index 0, got %v", err)
	}
	big := txrender.NewStrip([]richcore.Segment{seg("abcdef", nil), seg("ghi", nil)})
	if _, err := big.IndexToCellPosition(100); !errors.As(err, &target) {
		t.Errorf("expected NoCellPositionForIndex for large index, got %v", err)
	}
	// Negative indices behave like Python (text[:negative] is empty).
	if got, err := big.IndexToCellPosition(-1); err != nil || got != 0 {
		t.Errorf("IndexToCellPosition(-1) = (%d, %v), want (0, nil)", got, err)
	}
	// Segments with empty text are skipped.
	withEmpty := []richcore.Segment{seg("", nil), seg("a", nil)}
	if got, err := txrender.IndexToCellPosition(withEmpty, 1); err != nil || got != 1 {
		t.Errorf("IndexToCellPosition with empty segment = (%d, %v), want (1, nil)", got, err)
	}
}

// ---------------------------------------------------------------------------
// Filters
// ---------------------------------------------------------------------------

// testMonochromeFilter mirrors textual.filter.Monochrome for tests.
type testMonochromeFilter struct {
	calls int
}

func (f *testMonochromeFilter) Apply(segments []richcore.Segment, background txcolor.Color) []richcore.Segment {
	f.calls++
	result := make([]richcore.Segment, len(segments))
	for index, segment := range segments {
		var color, bgcolor *richcolor.Color
		if segment.Style != nil {
			if segment.Style.Color != nil {
				mono := txrender.StripColorFromRich(segment.Style.Color).Monochrome()
				color = txrender.StripRichColor(mono)
			}
			if segment.Style.Bgcolor != nil {
				mono := txrender.StripColorFromRich(segment.Style.Bgcolor).Monochrome()
				bgcolor = txrender.StripRichColor(mono)
			}
		}
		monoStyle := richstyle.StyleFromColor(color, bgcolor)
		var style *richstyle.Style
		if segment.Style != nil {
			combined := segment.Style.Add(&monoStyle)
			style = &combined
		} else {
			style = &monoStyle
		}
		result[index] = richcore.Segment{Text: segment.Text, Style: style}
	}
	return result
}

func TestStripApplyFilter(t *testing.T) {
	strip := txrender.NewStrip([]richcore.Segment{seg("foo", stylePtr(mustStyle(t, "#990000")))})
	filter := &testMonochromeFilter{}
	background := txcolor.Color{R: 0, G: 0, B: 0}
	result := strip.ApplyFilter(filter, background)
	expected := txrender.NewStrip([]richcore.Segment{seg("foo", stylePtr(mustStyle(t, "#212121")))})
	if !result.Equal(expected) {
		t.Errorf("ApplyFilter = %s, want %s", result.Repr(), expected.Repr())
	}
	if filter.calls != 1 {
		t.Errorf("filter calls = %d, want 1", filter.calls)
	}

	// Cached by (filter, background).
	again := strip.ApplyFilter(filter, background)
	if again != result {
		t.Error("expected cached filtered strip")
	}
	if filter.calls != 1 {
		t.Errorf("filter calls after cache hit = %d, want 1", filter.calls)
	}
	otherBackground := txcolor.Color{R: 1, G: 2, B: 3}
	strip.ApplyFilter(filter, otherBackground)
	if filter.calls != 2 {
		t.Errorf("filter calls after new background = %d, want 2", filter.calls)
	}

	// Cell length is preserved (including unknown).
	if result.CachedCellLength != nil {
		t.Errorf("expected unknown cell length to be preserved, got %d", *result.CachedCellLength)
	}
	known := txrender.NewStrip(strip.Segments, 3)
	if got := known.ApplyFilter(filter, background); got.CellLength() != 3 {
		t.Errorf("CellLength() = %d, want 3", got.CellLength())
	}
}

// ---------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------

func TestStripRenderAnsi(t *testing.T) {
	tests := []struct {
		definition  string
		colorSystem richcolor.ColorSystem
		want        string
	}{
		{"bold red", richcolor.ColorSystemTruecolor, "1;31"},
		{"bold red", richcolor.ColorSystemEightBit, "1;31"},
		{"bold red", richcolor.ColorSystemStandard, "1;31"},
		{"italic #ff8800 on #00ff00", richcolor.ColorSystemTruecolor, "3;38;2;255;136;0;48;2;0;255;0"},
		{"italic #ff8800 on #00ff00", richcolor.ColorSystemEightBit, "3;38;5;208;48;5;46"},
		{"italic #ff8800 on #00ff00", richcolor.ColorSystemStandard, "3;91;42"},
		{"underline2 strike", richcolor.ColorSystemTruecolor, "9;21"},
		{"dim", richcolor.ColorSystemTruecolor, "2"},
		{"not bold", richcolor.ColorSystemTruecolor, ""},
		{"on blue", richcolor.ColorSystemTruecolor, "44"},
		{"reverse", richcolor.ColorSystemTruecolor, "7"},
		{"", richcolor.ColorSystemTruecolor, ""},
	}
	for _, test := range tests {
		got := txrender.StripRenderAnsi(mustStyle(t, test.definition), test.colorSystem)
		if got != test.want {
			t.Errorf("StripRenderAnsi(%q, %v) = %q, want %q", test.definition, test.colorSystem, got, test.want)
		}
	}
}

func TestStripRenderStyle(t *testing.T) {
	boldRed := mustStyle(t, "bold red")
	if got := txrender.StripRenderStyle(boldRed, "X", richcolor.ColorSystemTruecolor); got != "\x1b[1;31mX\x1b[0m" {
		t.Errorf("StripRenderStyle = %q", got)
	}
	if got := txrender.StripRenderStyle(richstyle.NullStyle(), "X", richcolor.ColorSystemTruecolor); got != "X" {
		t.Errorf("StripRenderStyle(null) = %q, want %q", got, "X")
	}
	// Empty text with a style still gets wrapped.
	if got := txrender.StripRenderStyle(boldRed, "", richcolor.ColorSystemTruecolor); got != "\x1b[1;31m\x1b[0m" {
		t.Errorf("StripRenderStyle empty text = %q", got)
	}

	// Links are wrapped in OSC 8 sequences with the style's link id.
	linkStyle := richstyle.NewStyle(richstyle.WithLink("https://example.com"), richstyle.WithBold(true))
	want := "\x1b]8;id=" + linkStyle.LinkID() + ";https://example.com\x1b\\\x1b[1mlink\x1b[0m\x1b]8;;\x1b\\"
	if got := txrender.StripRenderStyle(linkStyle, "link", richcolor.ColorSystemTruecolor); got != want {
		t.Errorf("StripRenderStyle(link) = %q, want %q", got, want)
	}

	// An empty link is not wrapped.
	emptyLink := richstyle.NewStyle(richstyle.WithLink(""))
	if got := txrender.StripRenderStyle(emptyLink, "text", richcolor.ColorSystemTruecolor); got != "text" {
		t.Errorf("StripRenderStyle(empty link) = %q, want %q", got, "text")
	}

	// Link with no ANSI codes.
	plainLink := richstyle.NewStyle(richstyle.WithLink("https://example.com"))
	wantPlain := "\x1b]8;id=" + plainLink.LinkID() + ";https://example.com\x1b\\text\x1b]8;;\x1b\\"
	if got := txrender.StripRenderStyle(plainLink, "text", richcolor.ColorSystemTruecolor); got != wantPlain {
		t.Errorf("StripRenderStyle(plain link) = %q, want %q", got, wantPlain)
	}
}

func TestStripRender(t *testing.T) {
	// Missing style renders plain text.
	if got := txrender.NewStrip([]richcore.Segment{seg("Hello", nil)}).Render(richconsole.NewConsole()); got != "Hello" {
		t.Errorf("Render() = %q, want %q", got, "Hello")
	}

	truecolor := richconsole.NewConsole(richconsole.WithColorSystem("truecolor"))
	eightBit := richconsole.NewConsole(richconsole.WithColorSystem("256"))
	standard := richconsole.NewConsole(richconsole.WithColorSystem("standard"))
	noColor := richconsole.NewConsole(richconsole.WithColorSystem("none"))

	tests := []struct {
		name       string
		definition string
		console    *richconsole.Console
		want       string
	}{
		{"bold red truecolor", "bold red", truecolor, "\x1b[1;31mX\x1b[0m"},
		{"truecolor", "italic #ff8800 on #00ff00", truecolor, "\x1b[3;38;2;255;136;0;48;2;0;255;0mX\x1b[0m"},
		{"256 color", "italic #ff8800 on #00ff00", eightBit, "\x1b[3;38;5;208;48;5;46mX\x1b[0m"},
		{"standard color", "italic #ff8800 on #00ff00", standard, "\x1b[3;91;42mX\x1b[0m"},
		{"underline2 strike", "underline2 strike", truecolor, "\x1b[9;21mX\x1b[0m"},
		{"dim", "dim", truecolor, "\x1b[2mX\x1b[0m"},
		{"not bold", "not bold", truecolor, "X"},
		{"on blue", "on blue", truecolor, "\x1b[44mX\x1b[0m"},
		{"reverse", "reverse", truecolor, "\x1b[7mX\x1b[0m"},
		// A console with no color system falls back to truecolor.
		{"no color falls back to truecolor", "bold #ff8800", noColor, "\x1b[1;38;2;255;136;0mX\x1b[0m"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			strip := txrender.NewStrip([]richcore.Segment{seg("X", stylePtr(mustStyle(t, test.definition)))})
			if got := strip.Render(test.console); got != test.want {
				t.Errorf("Render() = %q, want %q", got, test.want)
			}
		})
	}

	// The rendered string is cached.
	strip := txrender.NewStrip([]richcore.Segment{seg("X", stylePtr(mustStyle(t, "bold red")))})
	first := strip.Render(truecolor)
	if strip.RenderCache == nil || *strip.RenderCache != first {
		t.Errorf("expected render cache to be set to %q", first)
	}
	if strip.Render(standard) != first {
		t.Error("expected cached render to be returned for a different console")
	}

	// Nil console falls back to truecolor rather than panicking.
	if got := txrender.NewStrip([]richcore.Segment{seg("X", stylePtr(mustStyle(t, "bold #ff8800")))}).Render(nil); got != "\x1b[1;38;2;255;136;0mX\x1b[0m" {
		t.Errorf("Render(nil) = %q", got)
	}

	// Empty strip renders empty string.
	if got := txrender.NewStrip(nil).Render(truecolor); got != "" {
		t.Errorf("Render() empty = %q, want empty", got)
	}
}

func TestStripCropPad(t *testing.T) {
	red := mustStyle(t, "red")
	strip := txrender.NewStrip([]richcore.Segment{seg("ab", stylePtr(mustStyle(t, "bold")))})
	tests := []struct {
		cellLength int
		left       int
		right      int
		want       []string
		wantLength int
	}{
		{2, 0, 0, []string{"ab|bold"}, 2},
		{3, 1, 2, []string{" |red", "ab|bold", " |red", "  |red"}, 6},
		{4, 0, 1, []string{"ab|bold", "  |red", " |red"}, 5},
		{1, 2, 0, []string{"  |red", "a|bold"}, 3},
		{3, 2, 2, []string{"  |red", "ab|bold", " |red", "  |red"}, 7},
	}
	for _, test := range tests {
		got := strip.CropPad(test.cellLength, test.left, test.right, red)
		assertDump(t, "crop pad", stripDump(got), test.want)
		if got.CellLength() != test.wantLength {
			t.Errorf("CropPad(%d,%d,%d).CellLength() = %d, want %d", test.cellLength, test.left, test.right, got.CellLength(), test.wantLength)
		}
	}
	// Without padding the adjusted strip is returned directly.
	adjusted := strip.CropPad(5, 0, 0, red)
	if adjusted == strip {
		t.Error("expected a new strip when the length changes")
	}
	if strip.CropPad(2, 0, 0, red) != strip {
		t.Error("expected same strip when nothing changes")
	}
}

func TestStripTextAlign(t *testing.T) {
	strip := txrender.NewStrip([]richcore.Segment{seg("ab", stylePtr(mustStyle(t, "bold")))})
	tests := []struct {
		align txcsstypes.AlignHorizontal
		width int
		want  []string
		same  bool
	}{
		{txcsstypes.AlignHorizontalLeft, 1, []string{"ab|bold", "|none"}, false},
		{txcsstypes.AlignHorizontalLeft, 2, []string{"ab|bold"}, true},
		{txcsstypes.AlignHorizontalLeft, 3, []string{"ab|bold", " |none"}, false},
		{txcsstypes.AlignHorizontalLeft, 5, []string{"ab|bold", "   |none"}, false},
		{txcsstypes.AlignHorizontalCenter, 1, []string{"ab|bold", "|none"}, false},
		{txcsstypes.AlignHorizontalCenter, 2, []string{"ab|bold"}, true},
		{txcsstypes.AlignHorizontalCenter, 3, []string{"ab|bold", " |none"}, false},
		{txcsstypes.AlignHorizontalCenter, 5, []string{" |none", "ab|bold", "  |none"}, false},
		{txcsstypes.AlignHorizontalRight, 1, []string{"|none", "ab|bold"}, false},
		{txcsstypes.AlignHorizontalRight, 2, []string{"ab|bold"}, true},
		{txcsstypes.AlignHorizontalRight, 3, []string{" |none", "ab|bold"}, false},
		{txcsstypes.AlignHorizontalRight, 5, []string{"   |none", "ab|bold"}, false},
	}
	for _, test := range tests {
		got := strip.TextAlign(test.width, test.align)
		if got == nil {
			t.Errorf("TextAlign(%d, %s) returned nil", test.width, test.align)
			continue
		}
		assertDump(t, string(test.align), stripDump(got), test.want)
		if (got == strip) != test.same {
			t.Errorf("TextAlign(%d, %s) same pointer = %v, want %v", test.width, test.align, got == strip, test.same)
		}
		if got.CellLength() != test.width {
			t.Errorf("TextAlign(%d, %s).CellLength() = %d, want %d", test.width, test.align, got.CellLength(), test.width)
		}
	}

	// Unknown alignment returns nil, like Python returning None.
	if got := strip.TextAlign(3, txcsstypes.AlignHorizontal("justify")); got != nil {
		t.Errorf("TextAlign unknown = %v, want nil", got)
	}
}

func TestStripApplyOffsets(t *testing.T) {
	strip := txrender.NewStrip([]richcore.Segment{
		seg("ab", stylePtr(mustStyle(t, "bold"))),
		seg("cd", nil),
	}, 4)
	result := strip.ApplyOffsets(3, 4)
	if result.Len() != 2 {
		t.Fatalf("len = %d, want 2", result.Len())
	}
	first := result.Segments[0]
	if first.Text != "ab" {
		t.Errorf("text = %q, want ab", first.Text)
	}
	if first.Style == nil || first.Style.Bold == nil || !*first.Style.Bold {
		t.Error("bold was not preserved")
	}
	if got := first.Style.Meta["offset"]; got != (txgeom.Offset{X: 3, Y: 4}) {
		t.Errorf("first offset meta = %v, want Offset{3, 4}", got)
	}
	second := result.Segments[1]
	if second.Style == nil {
		t.Fatal("second style is nil")
	}
	if got := second.Style.Meta["offset"]; got != (txgeom.Offset{X: 5, Y: 4}) {
		t.Errorf("second offset meta = %v, want Offset{5, 4}", got)
	}
	if result.CachedCellLength == nil || *result.CachedCellLength != 4 {
		t.Errorf("cell length = %v, want 4", result.CachedCellLength)
	}

	// Cached by (x, y).
	if strip.ApplyOffsets(3, 4) != result {
		t.Error("expected cached offsets strip")
	}

	// The render cache is carried over.
	strip.RenderCache = nil
	console := richconsole.NewConsole(richconsole.WithColorSystem("truecolor"))
	rendered := strip.Render(console)
	offsets := strip.ApplyOffsets(1, 2)
	if offsets.RenderCache == nil || *offsets.RenderCache != rendered {
		t.Errorf("expected render cache %q to be copied, got %v", rendered, offsets.RenderCache)
	}

	// Control information is dropped.
	control := richcore.NewControlCode(richcore.ControlTypeHome)
	withControl := txrender.NewStrip([]richcore.Segment{{Text: "e", Control: []richcore.ControlCode{control}}})
	fromControl := withControl.ApplyOffsets(0, 0)
	if fromControl.Segments[0].Control != nil {
		t.Error("expected control to be dropped")
	}
}

// ---------------------------------------------------------------------------
// StripRenderable
// ---------------------------------------------------------------------------

func TestStripRenderable(t *testing.T) {
	// Compile-time interface checks.
	var _ richcore.Renderable = (*txrender.StripRenderable)(nil)
	var _ richcore.Measurable = (*txrender.StripRenderable)(nil)

	renderable := txrender.NewStripRenderable([]*txrender.Strip{
		txrender.NewStrip([]richcore.Segment{seg("ab", nil)}),
		txrender.NewStrip([]richcore.Segment{seg("cd", nil)}, 2),
	}, 5)
	segments := renderable.Render(nil, richgeometry.ConsoleOptions{})
	assertDump(t, "renderable render", segmentDump(segments), []string{
		"ab|<nil>", "\n|<nil>", "cd|<nil>", "\n|<nil>",
	})
	if got := renderable.Measure(nil, richgeometry.ConsoleOptions{}); got != (richcore.Measurement{Minimum: 5, Maximum: 5}) {
		t.Errorf("Measure() = %+v, want {5, 5}", got)
	}

	// Without an explicit width the widest strip is used.
	measured := txrender.NewStripRenderable([]*txrender.Strip{
		txrender.NewStrip([]richcore.Segment{seg("ab", nil)}),
		txrender.NewStrip([]richcore.Segment{seg("cde", nil)}),
	})
	if got := measured.Measure(nil, richgeometry.ConsoleOptions{}); got != (richcore.Measurement{Minimum: 3, Maximum: 3}) {
		t.Errorf("Measure() = %+v, want {3, 3}", got)
	}
	if got := measured.Render(nil, richgeometry.ConsoleOptions{}); len(got) != 4 {
		t.Errorf("len(Render()) = %d, want 4", len(got))
	}
	if got := txrender.NewStripRenderable(nil).Measure(nil, richgeometry.ConsoleOptions{}); got != (richcore.Measurement{}) {
		t.Errorf("empty Measure() = %+v, want zero", got)
	}
	if got := txrender.NewStripRenderable(nil).Render(nil, richgeometry.ConsoleOptions{}); len(got) != 0 {
		t.Errorf("empty Render() = %v, want empty", got)
	}
}

// ---------------------------------------------------------------------------
// Segment tools
// ---------------------------------------------------------------------------

func TestMakeBlank(t *testing.T) {
	bold := mustStyle(t, "bold")
	blank := txrender.MakeBlank(3, bold)
	assertDump(t, "make blank", segmentDump([]richcore.Segment{blank}), []string{"   |bold"})

	zero := txrender.MakeBlank(0, bold)
	assertDump(t, "make blank zero", segmentDump([]richcore.Segment{zero}), []string{"|bold"})
	negative := txrender.MakeBlank(-2, bold)
	assertDump(t, "make blank negative", segmentDump([]richcore.Segment{negative}), []string{"|bold"})
}

func TestLinePad(t *testing.T) {
	segments := []richcore.Segment{seg("foo", nil), seg("bar", nil)}
	red := mustStyle(t, "red")
	assertDump(t, "pad both", segmentDump(txrender.LinePad(segments, 2, 3, red)), []string{"  |red", "foo|<nil>", "bar|<nil>", "   |red"})
	assertDump(t, "pad right", segmentDump(txrender.LinePad(segments, 0, 3, red)), []string{"foo|<nil>", "bar|<nil>", "   |red"})
	assertDump(t, "pad left", segmentDump(txrender.LinePad(segments, 2, 0, red)), []string{"  |red", "foo|<nil>", "bar|<nil>"})
	none := txrender.LinePad(segments, 0, 0, red)
	assertDump(t, "pad none", segmentDump(none), []string{"foo|<nil>", "bar|<nil>"})
	// Returns a copy when no padding is applied.
	if &none[0] == &segments[0] {
		t.Error("expected LinePad to return a copy of the segments")
	}
	// Negative padding behaves like Python's " " * negative -> "".
	assertDump(t, "pad negative", segmentDump(txrender.LinePad([]richcore.Segment{seg("x", nil)}, -1, 0, mustStyle(t, "bold"))), []string{"|bold", "x|<nil>"})
}

func TestLineTrim(t *testing.T) {
	tests := []struct {
		texts      []string
		start, end bool
		want       []string
	}{
		{[]string{"foo"}, false, false, []string{"foo"}},
		{[]string{"foo"}, true, false, []string{"oo"}},
		{[]string{"foo"}, false, true, []string{"fo"}},
		{[]string{"foo"}, true, true, []string{"o"}},
		{[]string{"f", "o", "b"}, true, false, []string{"o", "b"}},
		{[]string{"f", "o", "b"}, false, true, []string{"f", "o"}},
		{[]string{"f", "o", "b"}, true, true, []string{"o"}},
		{[]string{}, true, true, []string{}},
		{[]string{"💩a"}, true, true, []string{" "}},
		{[]string{"💩a"}, true, false, []string{" a"}},
		{[]string{"💩a"}, false, true, []string{" "}},
		{[]string{"a💩"}, true, true, []string{}},
		{[]string{"a💩"}, true, false, []string{"💩"}},
		{[]string{"a💩"}, false, true, []string{"a"}},
		{[]string{"💩"}, true, false, []string{" "}},
		{[]string{"a💩b"}, true, true, []string{" "}},
		{[]string{"a💩b"}, false, true, []string{"a "}},
		{[]string{"ab", "💩"}, true, true, []string{"b"}},
		{[]string{"ab", "💩"}, false, true, []string{"ab"}},
		{[]string{"💩", "💩"}, true, true, []string{" "}},
		{[]string{"💩", "💩"}, false, true, []string{"💩"}},
		{[]string{"a", ""}, true, false, []string{""}},
	}
	for _, test := range tests {
		segments := make([]richcore.Segment, len(test.texts))
		for index, text := range test.texts {
			segments[index] = seg(text, nil)
		}
		got := txrender.LineTrim(segments, test.start, test.end)
		gotTexts := make([]string, len(got))
		for index, segment := range got {
			gotTexts[index] = segment.Text
		}
		assertDump(t, "line trim", gotTexts, test.want)
	}

	// The input slice is not modified.
	original := []richcore.Segment{seg("foo", nil)}
	_ = txrender.LineTrim(original, true, true)
	if original[0].Text != "foo" {
		t.Error("LineTrim modified its input")
	}
}

func TestLineCrop(t *testing.T) {
	bold := stylePtr(mustStyle(t, "bold"))
	italic := stylePtr(mustStyle(t, "italic"))
	segments := []richcore.Segment{seg("Hello", bold), seg(" World!", italic)}
	total := 12
	assertDump(t, "crop 1,2", segmentDump(txrender.LineCrop(segments, 1, 2, total)), []string{"e|bold"})
	assertDump(t, "crop 4,20", segmentDump(txrender.LineCrop(segments, 4, 20, total)), []string{"o|bold", " World!|italic"})

	emoji := []richcore.Segment{seg("Hello", bold), seg("💩💩💩", italic)}
	emojiTotal := 11
	assertDump(t, "crop emoji 8,11", segmentDump(txrender.LineCrop(emoji, 8, 11, emojiTotal)), []string{" 💩|italic"})
	assertDump(t, "crop emoji 9,11", segmentDump(txrender.LineCrop(emoji, 9, 11, emojiTotal)), []string{"💩|italic"})

	edge := []richcore.Segment{seg("foo", nil), seg("bar", nil), seg("baz", nil)}
	assertDump(t, "edge 2,9", segmentDump(txrender.LineCrop(edge, 2, 9, 9)), []string{"o|<nil>", "bar|<nil>", "baz|<nil>"})
	assertDump(t, "edge 3,9", segmentDump(txrender.LineCrop(edge, 3, 9, 9)), []string{"bar|<nil>", "baz|<nil>"})
	assertDump(t, "edge 4,9", segmentDump(txrender.LineCrop(edge, 4, 9, 9)), []string{"ar|<nil>", "baz|<nil>"})
	assertDump(t, "edge 4,8", segmentDump(txrender.LineCrop(edge, 4, 8, 9)), []string{"ar|<nil>", "ba|<nil>"})

	edge2 := []richcore.Segment{seg("╭─", nil), seg("────── Placeholder ───────", nil), seg("─╮", nil)}
	if got := txrender.LineCrop(edge2, 30, 60, 32); len(got) != 0 {
		t.Errorf("expected empty crop, got %v", segmentDump(got))
	}

	styled := []richcore.Segment{seg("ab", bold), seg("cd", italic), seg("ef", nil)}
	assertDump(t, "crop segments", segmentDump(txrender.LineCrop(styled, 1, 5, 6)), []string{"b|bold", "cd|italic", "e|<nil>"})
	assertDump(t, "crop 0,0", segmentDump(txrender.LineCrop(styled, 0, 0, 6)), []string{"|bold"})
	assertDump(t, "crop 0,1", segmentDump(txrender.LineCrop(styled, 0, 1, 6)), []string{"a|bold"})
	assertDump(t, "crop 5,6", segmentDump(txrender.LineCrop(styled, 5, 6, 6)), []string{"f|<nil>"})
	if got := txrender.LineCrop(styled, 6, 6, 6); len(got) != 0 {
		t.Errorf("crop 6,6 = %v, want empty", got)
	}
	if got := txrender.LineCrop(styled, 7, 8, 6); len(got) != 0 {
		t.Errorf("crop 7,8 = %v, want empty", got)
	}
	if got := txrender.LineCrop(nil, 0, 5, 0); len(got) != 0 {
		t.Errorf("crop empty = %v, want empty", got)
	}
}

func TestAlignLines(t *testing.T) {
	style := mustStyle(t, "bold")
	lines := [][]richcore.Segment{{seg("hi", nil)}, {seg("there", nil)}}
	size := txgeom.Size{Width: 8, Height: 4}

	tests := []struct {
		horizontal txcsstypes.AlignHorizontal
		vertical   txcsstypes.AlignVertical
		want       [][]string
	}{
		{txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVerticalTop, [][]string{
			{"hi|<nil>", "      |bold"},
			{"there|<nil>", "   |bold"},
			{"        |bold"},
			{"        |bold"},
		}},
		{txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVerticalMiddle, [][]string{
			{"        |bold"},
			{"hi|<nil>", "      |bold"},
			{"there|<nil>", "   |bold"},
			{"        |bold"},
		}},
		{txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVerticalBottom, [][]string{
			{"        |bold"},
			{"        |bold"},
			{"hi|<nil>", "      |bold"},
			{"there|<nil>", "   |bold"},
		}},
		{txcsstypes.AlignHorizontalCenter, txcsstypes.AlignVerticalTop, [][]string{
			{" |bold", "hi|<nil>", "     |bold"},
			{" |bold", "there|<nil>", "  |bold"},
			{"        |bold"},
			{"        |bold"},
		}},
		{txcsstypes.AlignHorizontalCenter, txcsstypes.AlignVerticalMiddle, [][]string{
			{"        |bold"},
			{" |bold", "hi|<nil>", "     |bold"},
			{" |bold", "there|<nil>", "  |bold"},
			{"        |bold"},
		}},
		{txcsstypes.AlignHorizontalCenter, txcsstypes.AlignVerticalBottom, [][]string{
			{"        |bold"},
			{"        |bold"},
			{" |bold", "hi|<nil>", "     |bold"},
			{" |bold", "there|<nil>", "  |bold"},
		}},
		{txcsstypes.AlignHorizontalRight, txcsstypes.AlignVerticalTop, [][]string{
			{"      |bold", "hi|<nil>"},
			{"   |bold", "there|<nil>"},
			{"        |bold"},
			{"        |bold"},
		}},
		{txcsstypes.AlignHorizontalRight, txcsstypes.AlignVerticalMiddle, [][]string{
			{"        |bold"},
			{"      |bold", "hi|<nil>"},
			{"   |bold", "there|<nil>"},
			{"        |bold"},
		}},
		{txcsstypes.AlignHorizontalRight, txcsstypes.AlignVerticalBottom, [][]string{
			{"        |bold"},
			{"        |bold"},
			{"      |bold", "hi|<nil>"},
			{"   |bold", "there|<nil>"},
		}},
	}
	for _, test := range tests {
		result := txrender.AlignLines(lines, style, size, test.horizontal, test.vertical)
		if len(result) != len(test.want) {
			t.Errorf("%s/%s: len = %d, want %d", test.horizontal, test.vertical, len(result), len(test.want))
			continue
		}
		for index := range result {
			assertDump(t, string(test.horizontal)+"/"+string(test.vertical), segmentDump(result[index]), test.want[index])
		}
	}

	if got := txrender.AlignLines(nil, style, size, txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVerticalTop); len(got) != 0 {
		t.Errorf("AlignLines(nil) = %v, want empty", got)
	}

	// Regression tests from upstream: perfect fit produces no extra padding.
	perfect := [][]richcore.Segment{{seg("  ", nil), seg("hello", nil), seg("   ", nil)}}
	for _, horizontal := range []txcsstypes.AlignHorizontal{txcsstypes.AlignHorizontalLeft, txcsstypes.AlignHorizontalCenter, txcsstypes.AlignHorizontalRight} {
		result := txrender.AlignLines(perfect, mustStyle(t, "bold"), txgeom.Size{Width: 10, Height: 1}, horizontal, txcsstypes.AlignVerticalMiddle)
		if len(result) != 1 {
			t.Fatalf("%s: len = %d, want 1", horizontal, len(result))
		}
		assertDump(t, "perfect fit "+string(horizontal), segmentDump(result[0]), []string{"  |<nil>", "hello|<nil>", "   |<nil>"})
	}

	// Regression test for a middle-aligned line in a height 3 container.
	middle := txrender.AlignLines(
		[][]richcore.Segment{{seg("  ", nil), seg("hello", nil), seg("   ", nil)}},
		richstyle.NullStyle(),
		txgeom.Size{Width: 10, Height: 3},
		txcsstypes.AlignHorizontalCenter,
		txcsstypes.AlignVerticalMiddle,
	)
	if len(middle) != 3 {
		t.Fatalf("len = %d, want 3", len(middle))
	}
	assertDump(t, "middle blank", segmentDump(middle[0]), []string{"          |none"})
	assertDump(t, "middle content", segmentDump(middle[1]), []string{"  |<nil>", "hello|<nil>", "   |<nil>"})

	// Blank lines share the same slice, as Python does.
	shared := txrender.AlignLines(lines, style, size, txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVerticalTop)
	if &shared[2][0] != &shared[3][0] {
		t.Error("expected blank lines to share the same segment slice")
	}
}

func TestApplyHatch(t *testing.T) {
	bold := stylePtr(mustStyle(t, "bold"))
	red := mustStyle(t, "red")
	segments := []richcore.Segment{seg("ab cd  ef", bold), seg("no spaces", nil)}
	result := txrender.ApplyHatch(segments, "x", red)
	assertDump(t, "hatch", segmentDump(result), []string{
		"ab|bold", "x|red", "cd|bold", "xx|red", "ef|bold", "no|<nil>", "x|red", "spaces|<nil>",
	})

	// Whitespace beyond ASCII space is matched by Python's \s.
	tab := txrender.ApplyHatch([]richcore.Segment{seg("a\tb \u00a0c", bold)}, "x", red)
	assertDump(t, "hatch unicode whitespace", segmentDump(tab), []string{
		"a|bold", "x|red", "b|bold", "xx|red", "c|bold",
	})

	// Segments without a space are yielded unchanged (same segment).
	plain := []richcore.Segment{seg("abc", bold)}
	unchanged := txrender.ApplyHatch(plain, "x", red)
	if len(unchanged) != 1 || !unchanged[0].Equal(plain[0]) {
		t.Errorf("ApplyHatch without spaces = %v", unchanged)
	}

	// A segment containing only spaces is fully replaced.
	spaces := txrender.ApplyHatch([]richcore.Segment{seg("   ", bold)}, "▀", red)
	assertDump(t, "hatch spaces", segmentDump(spaces), []string{"▀▀▀|red"})

	// Multi-character hatch strings are repeated per whitespace character.
	multi := txrender.ApplyHatch([]richcore.Segment{seg("a b", nil)}, "xy", red)
	assertDump(t, "hatch multi", segmentDump(multi), []string{"a|<nil>", "xy|red", "b|<nil>"})

	if got := txrender.ApplyHatch(nil, "x", red); len(got) != 0 {
		t.Errorf("ApplyHatch(nil) = %v, want empty", got)
	}
}

// ---------------------------------------------------------------------------
// Opacity
// ---------------------------------------------------------------------------

func TestApplyOpacity(t *testing.T) {
	base := txcolor.Color{R: 0, G: 0, B: 0, A: 1}
	segments := []richcore.Segment{
		seg("a", stylePtr(richstyle.NewStyle(richstyle.WithColor("#ffffff"), richstyle.WithBgcolor("#ff0000"), richstyle.WithBold(true)))),
		seg("b", stylePtr(richstyle.NewStyle(richstyle.WithColor("#00ff00")))),
		seg("c", stylePtr(richstyle.NewStyle(richstyle.WithBgcolor("#0000ff")))),
		seg("d", stylePtr(richstyle.NewStyle(richstyle.WithBold(true)))),
	}
	tests := []struct {
		opacity float64
		want    []string
	}{
		{1.0, []string{"a|bold #ffffff on #ff0000", "b|#00ff00", "c|on #0000ff", "d|bold"}},
		{0.5, []string{"a|bold #7f7f7f on #7f0000", "b|#007f00", "c|on #00007f", "d|bold"}},
		{0.25, []string{"a|bold #3f3f3f on #3f0000", "b|#003f00", "c|on #00003f", "d|bold"}},
		{0.0, []string{"a|bold #000000 on #000000", "b|#000000", "c|on #000000", "d|bold"}},
	}
	for _, test := range tests {
		result := txrender.ApplyOpacity(segments, base, test.opacity)
		assertDump(t, "opacity", segmentDump(result), test.want)
	}

	// Custom base background.
	base2 := txcolor.Color{R: 0x10, G: 0x20, B: 0x30, A: 1}
	segments2 := []richcore.Segment{seg("x", stylePtr(richstyle.NewStyle(richstyle.WithColor("#abcdef"), richstyle.WithBgcolor("#123456"))))}
	assertDump(t, "opacity 0.5", segmentDump(txrender.ApplyOpacity(segments2, base2, 0.5)), []string{"x|#5d768f on #112a43"})
	assertDump(t, "opacity 0.75", segmentDump(txrender.ApplyOpacity(segments2, base2, 0.75)), []string{"x|#84a1bf on #112f4c"})

	// ANSI colors are preserved by the blend.
	ansi := []richcore.Segment{seg("y", stylePtr(mustStyle(t, "red on blue")))}
	assertDump(t, "opacity ansi", segmentDump(txrender.ApplyOpacity(ansi, base, 0.5)), []string{"y|color(1) on color(4)"})

	// Segments without a style pass through unchanged (Python would raise
	// AttributeError; Go handles nil styles gracefully).
	plain := txrender.ApplyOpacity([]richcore.Segment{seg("z", nil)}, base, 0.5)
	assertDump(t, "opacity nil style", segmentDump(plain), []string{"z|<nil>"})

	// Control information is dropped.
	control := richcore.NewControlCode(richcore.ControlTypeHome)
	withControl := []richcore.Segment{{Text: "e", Style: stylePtr(mustStyle(t, "red")), Control: []richcore.ControlCode{control}}}
	if got := txrender.ApplyOpacity(withControl, base, 1.0); got[0].Control != nil {
		t.Error("expected control to be dropped")
	}

	// The private name matches.
	if !segmentsEqual(txrender.ApplyOpacityX(segments2, base2, 0.5), txrender.ApplyOpacity(segments2, base2, 0.5)) {
		t.Error("applyOpacity mismatch")
	}
	if got := txrender.ApplyOpacity(nil, base, 0.5); len(got) != 0 {
		t.Errorf("ApplyOpacity(nil) = %v, want empty", got)
	}
}

// ---------------------------------------------------------------------------
// Misc
// ---------------------------------------------------------------------------

func TestStripSpaces(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{
		{0, ""},
		{1, " "},
		{4, "    "},
		{-3, ""},
	}
	for _, test := range tests {
		if got := txrender.StripRepeatSpaces(test.n); got != test.want {
			t.Errorf("stripRepeatSpaces(%d) = %q, want %q", test.n, got, test.want)
		}
	}
}

func TestNoCellPositionForIndexError(t *testing.T) {
	err := &txrender.NoCellPositionForIndex{}
	if got := err.Error(); got != "NoCellPositionForIndex" {
		t.Errorf("Error() = %q", got)
	}
	var target *txrender.NoCellPositionForIndex
	wrapped := errors.Join(errors.New("outer"), err)
	if !errors.As(wrapped, &target) {
		t.Error("errors.As failed to match NoCellPositionForIndex")
	}
}

func TestSGRStyles(t *testing.T) {
	want := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "21", "51", "52", "53"}
	if len(txrender.SGRStyles) != len(want) {
		t.Fatalf("len(SGRStyles) = %d, want %d", len(txrender.SGRStyles), len(want))
	}
	for index := range want {
		if txrender.SGRStyles[index] != want[index] {
			t.Errorf("SGRStyles[%d] = %q, want %q", index, txrender.SGRStyles[index], want[index])
		}
	}
}

func TestStripLineFilterApplierInterface(t *testing.T) {
	// A filter implementing Apply satisfies LineFilterApplier.
	var filter txrender.LineFilterApplier = &testMonochromeFilter{}
	strip := txrender.NewStrip([]richcore.Segment{seg("x", stylePtr(mustStyle(t, "red")))})
	result := strip.ApplyFilter(filter, txcolor.Color{})
	if result.Text() != "x" {
		t.Errorf("unexpected text %q", result.Text())
	}
	if !strings.HasPrefix(result.Segments[0].Style.String(), "#") {
		t.Errorf("expected monochrome hex color, got %q", result.Segments[0].Style.String())
	}
}

func TestStripResolveStyleArguments(t *testing.T) {
	bold := mustStyle(t, "bold")
	strip := txrender.NewStrip([]richcore.Segment{seg("a", nil)})

	got := strip.ExtendCellLength(2, &bold)
	assertDump(t, "extend pointer style", stripDump(got), []string{"a|<nil>", " |bold"})

	gotNil := strip.ExtendCellLength(2, (*richstyle.Style)(nil))
	assertDump(t, "extend nil pointer style", stripDump(gotNil), []string{"a|<nil>", " |<nil>"})

	// A style value and an equal pointer share a cache entry.
	red := mustStyle(t, "red")
	first := strip.AdjustCellLength(4, red)
	second := strip.AdjustCellLength(4, &red)
	if first != second {
		t.Error("expected equal style value and pointer to share the cache entry")
	}

	// Invalid style strings and unsupported types panic.
	func() {
		defer func() {
			if recover() == nil {
				t.Error("expected panic for invalid style string")
			}
		}()
		txrender.BlankStrip(2, "not a valid style")
	}()
	func() {
		defer func() {
			if recover() == nil {
				t.Error("expected panic for unsupported style type")
			}
		}()
		txrender.BlankStrip(2, 42)
	}()
}

func TestStripAlignEdgeCases(t *testing.T) {
	style := mustStyle(t, "bold")
	strips := []*txrender.Strip{txrender.NewStrip([]richcore.Segment{seg("abcd", nil)})}
	intPtr := func(value int) *int { return &value }

	// A container narrower than the content clamps the left space and adds an
	// empty padding segment.
	tests := []struct {
		horizontal txcsstypes.AlignHorizontal
		want       []string
	}{
		{txcsstypes.AlignHorizontalLeft, []string{"abcd|<nil>", "|bold"}},
		{txcsstypes.AlignHorizontalCenter, []string{"abcd|<nil>", "|bold"}},
		{txcsstypes.AlignHorizontalRight, []string{"|bold", "abcd|<nil>"}},
	}
	for _, test := range tests {
		result := txrender.AlignStrips(strips, style, 2, intPtr(3), test.horizontal, txcsstypes.AlignVerticalMiddle)
		if len(result) != 3 {
			t.Fatalf("%s: len = %d, want 3", test.horizontal, len(result))
		}
		assertDump(t, string(test.horizontal)+" narrow", stripDump(result[1]), test.want)
		if result[1].CellLength() != 2 {
			t.Errorf("%s narrow: cell length = %d, want 2", test.horizontal, result[1].CellLength())
		}
		if result[0].Text() != "  " || result[2].Text() != "  " {
			t.Errorf("%s narrow: unexpected blank lines %q %q", test.horizontal, result[0].Text(), result[2].Text())
		}
	}

	// Unknown vertical alignment adds no padding.
	unknown := txrender.AlignStrips(strips, style, 2, intPtr(3), txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVertical("justify"))
	if len(unknown) != 1 {
		t.Errorf("unknown vertical: len = %d, want 1", len(unknown))
	}

	// Heights smaller than the content add no padding.
	for _, height := range []int{0, -2} {
		result := txrender.AlignStrips(strips, style, 6, intPtr(height), txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVerticalBottom)
		if len(result) != 1 || result[0].Text() != "abcd  " {
			t.Errorf("height %d: got %d strips", height, len(result))
		}
	}
}

func TestStripEqualEdgeCases(t *testing.T) {
	a := txrender.NewStrip([]richcore.Segment{seg("a", nil)})
	b := txrender.NewStrip([]richcore.Segment{seg("a", nil), seg("b", nil)})
	if a.Equal(b) {
		t.Error("strips of different lengths should not be equal")
	}
	var nilStrip *txrender.Strip
	if !nilStrip.Equal(nil) {
		t.Error("nil strips should be equal to nil")
	}
	if nilStrip.Equal(a) || a.Equal(nil) {
		t.Error("nil strip should not equal a non-nil strip")
	}
}

func TestStripRenderableNil(t *testing.T) {
	var renderable *txrender.StripRenderable
	if got := renderable.Render(nil, richgeometry.ConsoleOptions{}); got != nil {
		t.Errorf("nil Render() = %v, want nil", got)
	}
	if got := renderable.Measure(nil, richgeometry.ConsoleOptions{}); got != (richcore.Measurement{}) {
		t.Errorf("nil Measure() = %+v, want zero", got)
	}
}

func TestLineCropMismatchedTotal(t *testing.T) {
	// When total exceeds the real cell length the loop ends when segments run
	// out.
	segments := []richcore.Segment{seg("ab", nil)}
	assertDump(t, "mismatched total", segmentDump(txrender.LineCrop(segments, 1, 5, 10)), []string{"b|<nil>"})
	assertDump(t, "mismatched total 2", segmentDump(txrender.LineCrop(segments, 1, 5, 2)), []string{"b|<nil>"})
}

func TestAlignLinesUnknownAlignment(t *testing.T) {
	style := mustStyle(t, "bold")
	lines := [][]richcore.Segment{{seg("ab", nil)}}

	// Unknown horizontal alignment: only vertical blank lines are produced.
	unknownHorizontal := txrender.AlignLines(lines, style, txgeom.Size{Width: 4, Height: 2}, txcsstypes.AlignHorizontal("justify"), txcsstypes.AlignVerticalTop)
	if len(unknownHorizontal) != 1 {
		t.Fatalf("len = %d, want 1", len(unknownHorizontal))
	}
	assertDump(t, "unknown horizontal", segmentDump(unknownHorizontal[0]), []string{"    |bold"})

	// Unknown vertical alignment: no blank lines.
	unknownVertical := txrender.AlignLines(lines, style, txgeom.Size{Width: 4, Height: 2}, txcsstypes.AlignHorizontalLeft, txcsstypes.AlignVertical("justify"))
	if len(unknownVertical) != 1 {
		t.Fatalf("len = %d, want 1", len(unknownVertical))
	}
	assertDump(t, "unknown vertical", segmentDump(unknownVertical[0]), []string{"ab|<nil>", "  |bold"})

	// Negative excess space clamps to zero.
	negativeExcess := txrender.AlignLines(
		[][]richcore.Segment{{seg("ab", nil)}, {seg("cd", nil)}},
		style,
		txgeom.Size{Width: 4, Height: 1},
		txcsstypes.AlignHorizontalLeft,
		txcsstypes.AlignVerticalMiddle,
	)
	if len(negativeExcess) != 2 {
		t.Fatalf("len = %d, want 2", len(negativeExcess))
	}
	assertDump(t, "negative excess", segmentDump(negativeExcess[0]), []string{"ab|<nil>", "  |bold"})
}

func TestColorConversionHelpers(t *testing.T) {
	if got := txrender.StripColorFromRich(nil); got != txcolor.Transparent {
		t.Errorf("stripColorFromRich(nil) = %v, want Transparent", got)
	}

	defaultColor := richcolor.DefaultColor()
	gotDefault := txrender.StripColorFromRich(&defaultColor)
	wantDefault := txcolor.Color{R: 0, G: 0, B: 0, A: 1, ANSI: txcolor.ANSIIndex{Set: true, Index: -1}}
	if gotDefault != wantDefault {
		t.Errorf("stripColorFromRich(default) = %+v, want %+v", gotDefault, wantDefault)
	}

	standard := richcolor.ColorFromAnsi(1)
	gotStandard := txrender.StripColorFromRich(&standard)
	wantStandard := txcolor.Color{R: 0, G: 0, B: 0, A: 1, ANSI: txcolor.ANSIIndex{Set: true, Index: 1}}
	if gotStandard != wantStandard {
		t.Errorf("stripColorFromRich(standard) = %+v, want %+v", gotStandard, wantStandard)
	}

	eightBit := richcolor.ColorFromAnsi(200)
	gotEightBit := txrender.StripColorFromRich(&eightBit)
	wantEightBit := txcolor.Color{R: 255, G: 0, B: 215, A: 1}
	if gotEightBit != wantEightBit {
		t.Errorf("stripColorFromRich(eight bit) = %+v, want %+v", gotEightBit, wantEightBit)
	}

	truecolor := richcolor.ColorFromTriplet(richcolor.ColorTriplet{Red: 1, Green: 2, Blue: 3})
	gotTruecolor := txrender.StripColorFromRich(&truecolor)
	wantTruecolor := txcolor.Color{R: 1, G: 2, B: 3, A: 1}
	if gotTruecolor != wantTruecolor {
		t.Errorf("stripColorFromRich(truecolor) = %+v, want %+v", gotTruecolor, wantTruecolor)
	}

	richDefault := txrender.StripRichColor(txcolor.NewANSIColor(-1))
	if richDefault.Type != richcolor.ColorTypeDefault {
		t.Errorf("stripRichColor(default).Type = %v, want default", richDefault.Type)
	}
	richANSI := txrender.StripRichColor(txcolor.NewANSIColor(5))
	if richANSI.Type != richcolor.ColorTypeStandard || richANSI.Number != 5 {
		t.Errorf("stripRichColor(ansi 5) = %+v", richANSI)
	}
	richTruecolor := txrender.StripRichColor(txcolor.Color{R: 10, G: 20, B: 30, A: 1})
	if richTruecolor.Type != richcolor.ColorTypeTruecolor || !richTruecolor.HasTriplet ||
		richTruecolor.Triplet.Red != 10 || richTruecolor.Triplet.Green != 20 || richTruecolor.Triplet.Blue != 30 {
		t.Errorf("stripRichColor(rgb) = %+v", richTruecolor)
	}
}

func TestApplyOpacityDefaultAndEightBitColors(t *testing.T) {
	base, err := txcolor.ParseColor("#102030")
	if err != nil {
		t.Fatal(err)
	}
	segments := []richcore.Segment{
		seg("a", stylePtr(richstyle.NewStyle(richstyle.WithColor("default")))),
		seg("b", stylePtr(richstyle.NewStyle(richstyle.WithColor("color(200)")))),
		seg("c", stylePtr(richstyle.NewStyle(richstyle.WithColor("red"), richstyle.WithBgcolor("color(200)")))),
		seg("d", stylePtr(richstyle.NewStyle(richstyle.WithColor("#abcdef"), richstyle.WithBgcolor("default")))),
	}
	got := txrender.ApplyOpacity(segments, base, 0.5)
	want := []string{"a|default", "b|#871083", "c|color(1) on #871083", "d|#5d768f on default"}
	assertDump(t, "opacity default/eight bit", segmentDump(got), want)
}

package textual

import (
	"errors"
	"strings"
	"testing"

	rich "github.com/chhongzh/go-rich"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

func mustStyle(t *testing.T, definition string) rich.Style {
	t.Helper()
	style, err := rich.ParseStyle(definition)
	if err != nil {
		t.Fatalf("ParseStyle(%q): %v", definition, err)
	}
	return style
}

func stylePtr(style rich.Style) *rich.Style {
	return &style
}

func seg(text string, style *rich.Style) rich.Segment {
	return rich.Segment{Text: text, Style: style}
}

func segmentsEqual(a, b []rich.Segment) bool {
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
func segmentDump(segments []rich.Segment) []string {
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

func stripDump(strip *Strip) []string {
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

func assertStripSegments(t *testing.T, label string, got *Strip, want []rich.Segment) {
	t.Helper()
	if !segmentsEqual(got.Segments, want) {
		t.Errorf("%s:\n got  %s\n want %s", label, got.Repr(), NewStrip(want).Repr())
	}
}

// ---------------------------------------------------------------------------
// Core Strip behaviour
// ---------------------------------------------------------------------------

func TestStripCellLength(t *testing.T) {
	strip := NewStrip([]rich.Segment{seg("foo", nil), seg("💩", nil), seg("bar", nil)})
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
	known := NewStrip([]rich.Segment{seg("foo", nil)}, 99)
	if got := known.CellLength(); got != 99 {
		t.Errorf("CellLength() = %d, want 99", got)
	}
}

func TestGetLineLength(t *testing.T) {
	segments := []rich.Segment{
		seg("foo", nil),
		seg("💩", nil),
		seg("bar", nil),
	}
	if got := GetLineLength(segments); got != 8 {
		t.Errorf("GetLineLength = %d, want 8", got)
	}

	// Control segments with codes are skipped.
	withControl := []rich.Segment{
		seg("ab", nil),
		{Text: "ignored", Control: []rich.ControlCode{{}}},
		seg("c", nil),
	}
	if got := GetLineLength(withControl); got != 3 {
		t.Errorf("GetLineLength with control = %d, want 3", got)
	}

	// An empty (non-nil) control list is falsy in Python and is counted.
	emptyControl := []rich.Segment{{Text: "xy", Control: []rich.ControlCode{}}}
	if got := GetLineLength(emptyControl); got != 2 {
		t.Errorf("GetLineLength with empty control = %d, want 2", got)
	}
}

func TestStripRepr(t *testing.T) {
	tests := []struct {
		name  string
		strip *Strip
		want  string
	}{
		{"plain", NewStrip([]rich.Segment{seg("foo", nil)}), "Strip([Segment('foo')], 3)"},
		{"empty", NewStrip(nil), "Strip([], 0)"},
		{
			"bold",
			NewStrip([]rich.Segment{seg("foo", stylePtr(rich.NewStyle(rich.WithBold(true))))}),
			"Strip([Segment('foo', Style(bold=True))], 3)",
		},
		{
			"multiple",
			NewStrip([]rich.Segment{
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
	strip1 := NewStrip([]rich.Segment{seg("foo", nil)})
	strip2 := NewStrip([]rich.Segment{seg("bar", nil)})
	strip := JoinStrips([]*Strip{strip1, strip2})
	if strip.Len() != 2 {
		t.Errorf("Len() = %d, want 2", strip.Len())
	}
	if strip.CellLength() != 6 {
		t.Errorf("CellLength() = %d, want 6", strip.CellLength())
	}
	assertStripSegments(t, "join", strip, []rich.Segment{seg("foo", nil), seg("bar", nil)})

	// Nil and empty strips are ignored.
	empty := NewStrip(nil)
	joined := JoinStrips([]*Strip{nil, empty, strip1, nil})
	assertStripSegments(t, "join with nil", joined, []rich.Segment{seg("foo", nil)})

	// Joining nothing produces a known cell length of 0 and a cached empty
	// render (Python: all([]) is True).
	none := JoinStrips(nil)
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
	zeroChar := NewStrip([]rich.Segment{seg("", nil)}, 0)
	joinedZero := JoinStrips([]*Strip{zeroChar, strip1})
	assertStripSegments(t, "join zero cell count", joinedZero, []rich.Segment{seg("foo", nil)})
	if joinedZero.CachedCellLength != nil {
		t.Errorf("join should have unknown cell length when any input is unknown, got %d", *joinedZero.CachedCellLength)
	}

	// Known cell lengths are summed.
	known1 := NewStrip([]rich.Segment{seg("foo", nil)}, 3)
	known2 := NewStrip([]rich.Segment{seg("bar", nil)}, 5)
	knownJoin := JoinStrips([]*Strip{known1, known2})
	if knownJoin.CachedCellLength == nil || *knownJoin.CachedCellLength != 8 {
		t.Errorf("join known cell length = %v, want 8", knownJoin.CachedCellLength)
	}

	// Add is join of two strips.
	added := strip1.Add(strip2)
	if !added.Equal(strip) {
		t.Errorf("Add() = %s, want %s", added.Repr(), strip.Repr())
	}

	// Render caches are combined when every input has one.
	console := rich.NewConsole(rich.WithColorSystem("truecolor"))
	rendered1 := strip1.Render(console)
	rendered2 := strip2.Render(console)
	cachedJoin := JoinStrips([]*Strip{strip1, strip2})
	if cachedJoin.RenderCache == nil || *cachedJoin.RenderCache != rendered1+rendered2 {
		t.Errorf("join render cache = %v, want %q", cachedJoin.RenderCache, rendered1+rendered2)
	}

	// A missing render cache leaves the joined cache unset.
	strip3 := NewStrip([]rich.Segment{seg("baz", nil)}, 3)
	partial := JoinStrips([]*Strip{strip1, strip3})
	if partial.RenderCache != nil {
		t.Errorf("expected no render cache, got %q", *partial.RenderCache)
	}

	// Aliases.
	if !StripJoin([]*Strip{strip1, strip2}).Equal(strip) {
		t.Error("StripJoin alias mismatch")
	}
}

func TestStripBoolLenReversedEqual(t *testing.T) {
	if NewStrip(nil).Bool() {
		t.Error("empty strip should be falsy")
	}
	if !NewStrip([]rich.Segment{seg("foo", nil)}).Bool() {
		t.Error("non-empty strip should be truthy")
	}

	if got := NewStrip(nil).Len(); got != 0 {
		t.Errorf("Len() = %d, want 0", got)
	}
	if got := NewStrip([]rich.Segment{seg("foo", nil), seg("bar", nil)}).Len(); got != 2 {
		t.Errorf("Len() = %d, want 2", got)
	}

	reversed := NewStrip([]rich.Segment{seg("foo", nil), seg("bar", nil)}).Reversed()
	assertDump(t, "Reversed", segmentDump(reversed), []string{"bar|<nil>", "foo|<nil>"})
	if got := NewStrip(nil).Reversed(); len(got) != 0 {
		t.Errorf("Reversed empty = %v, want empty", got)
	}

	if !NewStrip(nil).Equal(NewStrip(nil)) {
		t.Error("empty strips should be equal")
	}
	if !NewStrip([]rich.Segment{seg("foo", nil)}).Equal(NewStrip([]rich.Segment{seg("foo", nil)})) {
		t.Error("identical strips should be equal")
	}
	if NewStrip([]rich.Segment{seg("foo", nil)}).Equal(NewStrip([]rich.Segment{seg("bar", nil)})) {
		t.Error("different strips should not be equal")
	}
	if NewStrip(nil).Equal(nil) {
		t.Error("strip should not equal nil")
	}
	// Style differences matter.
	bold := stylePtr(mustStyle(t, "bold"))
	if NewStrip([]rich.Segment{seg("foo", nil)}).Equal(NewStrip([]rich.Segment{seg("foo", bold)})) {
		t.Error("strips with different styles should not be equal")
	}
}

func TestStripText(t *testing.T) {
	tests := []struct {
		strip *Strip
		want  string
	}{
		{NewStrip(nil), ""},
		{NewStrip([]rich.Segment{seg("foo", nil)}), "foo"},
		{NewStrip([]rich.Segment{seg("foo", nil), seg("bar", nil)}), "foobar"},
	}
	for _, test := range tests {
		if got := test.strip.Text(); got != test.want {
			t.Errorf("Text() = %q, want %q", got, test.want)
		}
	}
}

func TestStripLinkIDs(t *testing.T) {
	linkStyle := stylePtr(mustStyle(t, "link https://example.com"))
	strip := NewStrip([]rich.Segment{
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
	blank := BlankStrip(3)
	assertStripSegments(t, "blank", blank, []rich.Segment{seg("   ", nil)})
	if blank.CellLength() != 3 {
		t.Errorf("blank CellLength() = %d, want 3", blank.CellLength())
	}

	zero := BlankStrip(0)
	assertStripSegments(t, "blank zero", zero, []rich.Segment{seg("", nil)})
	if zero.CellLength() != 0 {
		t.Errorf("blank zero CellLength() = %d, want 0", zero.CellLength())
	}

	negative := BlankStrip(-2)
	assertStripSegments(t, "blank negative", negative, []rich.Segment{seg("", nil)})
	if negative.CellLength() != -2 {
		t.Errorf("blank negative CellLength() = %d, want -2", negative.CellLength())
	}

	styled := BlankStrip(3, mustStyle(t, "bold"))
	assertDump(t, "blank styled", stripDump(styled), []string{"   |bold"})

	fromString := BlankStrip(2, "red")
	assertDump(t, "blank string style", stripDump(fromString), []string{"  |red"})

	if !NewBlankStrip(2).Equal(BlankStrip(2)) || !StripBlank(2).Equal(BlankStrip(2)) {
		t.Error("blank aliases mismatch")
	}
}

func TestStripFromLines(t *testing.T) {
	lines := [][]rich.Segment{
		{seg("a", nil)},
		{seg("bc", nil)},
	}
	strips := StripsFromLines(lines, 2)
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

	unknown := StripsFromLines(lines)
	for index, strip := range unknown {
		if strip.CachedCellLength != nil {
			t.Errorf("strips[%d] cell length = %v, want unknown", index, *strip.CachedCellLength)
		}
	}
	if len(StripFromLines(nil)) != 0 {
		t.Error("StripFromLines(nil) should be empty")
	}
	if len(StripsFromLines(nil)) != 0 {
		t.Error("StripsFromLines(nil) should be empty")
	}
}

func TestStripAlign(t *testing.T) {
	strips := []*Strip{
		NewStrip([]rich.Segment{seg("ab", nil)}),
		NewStrip([]rich.Segment{seg("abcd", nil)}),
	}
	style := mustStyle(t, "bold")
	intPtr := func(value int) *int { return &value }

	tests := []struct {
		horizontal AlignHorizontal
		vertical   AlignVertical
		height     *int
		want       []string
	}{
		{AlignHorizontalLeft, AlignVerticalTop, nil, []string{"ab    ", "abcd  "}},
		{AlignHorizontalLeft, AlignVerticalTop, intPtr(2), []string{"ab    ", "abcd  "}},
		{AlignHorizontalLeft, AlignVerticalTop, intPtr(4), []string{"ab    ", "abcd  ", "      ", "      "}},
		{AlignHorizontalLeft, AlignVerticalMiddle, nil, []string{"ab    ", "abcd  "}},
		{AlignHorizontalLeft, AlignVerticalMiddle, intPtr(4), []string{"      ", "ab    ", "abcd  ", "      "}},
		{AlignHorizontalLeft, AlignVerticalBottom, intPtr(4), []string{"      ", "      ", "ab    ", "abcd  "}},
		{AlignHorizontalCenter, AlignVerticalTop, nil, []string{" ab   ", " abcd "}},
		{AlignHorizontalCenter, AlignVerticalMiddle, intPtr(4), []string{"      ", " ab   ", " abcd ", "      "}},
		{AlignHorizontalCenter, AlignVerticalBottom, intPtr(4), []string{"      ", "      ", " ab   ", " abcd "}},
		{AlignHorizontalRight, AlignVerticalTop, nil, []string{"    ab", "  abcd"}},
		{AlignHorizontalRight, AlignVerticalMiddle, intPtr(4), []string{"      ", "    ab", "  abcd", "      "}},
		{AlignHorizontalRight, AlignVerticalBottom, intPtr(4), []string{"      ", "      ", "    ab", "  abcd"}},
		// Unknown horizontal alignment yields no strip lines (Python has no
		// else branch).
		{AlignHorizontal("middle"), AlignVerticalTop, nil, nil},
	}
	for _, test := range tests {
		result := AlignStrips(strips, style, 6, test.height, test.horizontal, test.vertical)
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
		alias := StripAlign(strips, style, 6, test.height, test.horizontal, test.vertical)
		if len(alias) != len(result) {
			t.Errorf("StripAlign alias length mismatch")
		}
	}

	// Blank lines are the same object repeated (Python yields the same blank
	// strip for each padding line).
	aligned := AlignStrips(strips, style, 6, intPtr(4), AlignHorizontalLeft, AlignVerticalTop)
	if aligned[2] != aligned[3] {
		t.Error("expected top/bottom blank lines to share the same strip")
	}
	assertDump(t, "blank line style", stripDump(aligned[2]), []string{"      |bold"})

	// When height is nil no vertical padding is added regardless of vertical.
	noHeight := AlignStrips(strips, style, 6, nil, AlignHorizontalLeft, AlignVerticalBottom)
	if len(noHeight) != 2 {
		t.Errorf("len(noHeight) = %d, want 2", len(noHeight))
	}

	// Already-fitting strips are returned unchanged (same pointer).
	alignedExact := AlignStrips(strips, style, 4, nil, AlignHorizontalLeft, AlignVerticalTop)
	if alignedExact[1] != strips[1] {
		t.Error("expected fitting strip to be returned unchanged")
	}

	if got := AlignStrips(nil, style, 6, nil, AlignHorizontalLeft, AlignVerticalTop); got != nil {
		t.Errorf("AlignStrips(nil) = %v, want nil", got)
	}
}

// ---------------------------------------------------------------------------
// Length operations
// ---------------------------------------------------------------------------

func TestStripExtendCellLength(t *testing.T) {
	strip := NewStrip([]rich.Segment{seg("foo", nil), seg("bar", nil)})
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
		strip  *Strip
		length int
		want   []string
	}{
		{"empty to 3", NewStrip(nil), 3, []string{"   |<nil>"}},
		{"f to 3", NewStrip([]rich.Segment{seg("f", nil)}), 3, []string{"f|<nil>", "  |<nil>"}},
		{"poop to 3", NewStrip([]rich.Segment{seg("💩", nil)}), 3, []string{"💩|<nil>", " |<nil>"}},
		{"two poop to 3", NewStrip([]rich.Segment{seg("💩💩", nil)}), 3, []string{"💩 |<nil>"}},
		{"two poop to 4", NewStrip([]rich.Segment{seg("💩💩", nil)}), 4, []string{"💩💩|<nil>"}},
		{"poop poops to 2", NewStrip([]rich.Segment{seg("💩", nil), seg("💩💩", nil)}), 2, []string{"💩|<nil>"}},
		{"poop poops to 4", NewStrip([]rich.Segment{seg("💩", nil), seg("💩💩", nil)}), 4, []string{"💩|<nil>", "💩|<nil>"}},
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
	strip := NewStrip([]rich.Segment{seg("ab", stylePtr(mustStyle(t, "bold")))})
	padded := strip.AdjustCellLength(5, mustStyle(t, "red"))
	assertDump(t, "adjust pad", stripDump(padded), []string{"ab|bold", "   |red"})

	// Truncation across segments drops control information on the final
	// segment, as Python's `text, segment_style, _ = segment` does.
	multi := NewStrip([]rich.Segment{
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
	fourth := strip.AdjustCellLength(5, rich.NullStyle())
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
	if got := NewStrip([]rich.Segment{seg("foo", nil), seg("bar", nil)}).Simplify(); !got.Equal(NewStrip([]rich.Segment{seg("foobar", nil)})) {
		t.Errorf("Simplify() = %s", got.Repr())
	}

	bold := stylePtr(mustStyle(t, "bold"))
	italic := stylePtr(mustStyle(t, "italic"))
	strip := NewStrip([]rich.Segment{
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
	known := NewStrip(strip.Segments, 4)
	if known.Simplify().CellLength() != 4 {
		t.Error("expected known cell length to be preserved")
	}
}

func TestStripDiscardMeta(t *testing.T) {
	metaStyle := stylePtr(rich.NewStyle(rich.WithBold(true), rich.WithMeta(map[string]any{"x": 1})))
	otherMeta := stylePtr(rich.NewStyle(rich.WithMeta(map[string]any{"y": 2})))
	strip := NewStrip([]rich.Segment{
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
	strip := NewStrip([]rich.Segment{seg("ab", nil), seg("cd", stylePtr(mustStyle(t, "bold")))})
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
	nullStyled := strip.ApplyStyle(rich.NullStyle())
	assertDump(t, "apply null style", stripDump(nullStyled), []string{"ab|<nil>", "cd|bold"})
}

func TestStripApplyMeta(t *testing.T) {
	strip := NewStrip([]rich.Segment{seg("ab", nil), seg("cd", stylePtr(mustStyle(t, "bold")))})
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
	clickStyle := stylePtr(rich.StyleFromMeta(map[string]any{"@click": "foo"}))
	otherMeta := stylePtr(rich.StyleFromMeta(map[string]any{"other": 1}))
	bold := stylePtr(mustStyle(t, "bold"))
	strip := NewStrip([]rich.Segment{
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
	control := rich.NewControlCode(rich.ControlTypeHome)
	withControl := NewStrip([]rich.Segment{{Text: "e", Control: []rich.ControlCode{control}}})
	fromControl := withControl.ApplyLinkStyle(linkStyle)
	if fromControl.Segments[0].Control != nil {
		t.Error("expected control to be dropped for nil style")
	}

	// The null Style() is falsy in Python, so it behaves like a nil style:
	// the segment is rebuilt as Segment(text) with no style or control.
	nullStyle := stylePtr(rich.NullStyle())
	withNull := NewStrip([]rich.Segment{{Text: "f", Style: nullStyle, Control: []rich.ControlCode{control}}})
	fromNull := withNull.ApplyLinkStyle(linkStyle)
	if fromNull.Segments[0].Style != nil {
		t.Errorf("expected nil style for null Style(), got %v", fromNull.Segments[0].Style)
	}
	if fromNull.Segments[0].Control != nil {
		t.Error("expected control to be dropped for null Style()")
	}
}

func TestStripStyleLinks(t *testing.T) {
	linkStyle := rich.StyleOn(nil, map[string]any{"click": "clicked"})
	strip := NewStrip([]rich.Segment{
		seg("foo", nil),
		seg("bar", stylePtr(linkStyle)),
		seg("baz", nil),
	})
	hoverStyle := mustStyle(t, "underline")
	newStrip := strip.StyleLinks(linkStyle.LinkID(), hoverStyle)
	expected := NewStrip([]rich.Segment{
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
	plain := NewStrip([]rich.Segment{seg("a", bold), seg("b", red)})
	underlined := plain.StyleLinks("", mustStyle(t, "underline"))
	assertDump(t, "style links empty id", stripDump(underlined), []string{"a|bold underline", "b|underline red"})
}

// ---------------------------------------------------------------------------
// Cropping and dividing
// ---------------------------------------------------------------------------

func TestStripCropExtend(t *testing.T) {
	strip := NewStrip([]rich.Segment{seg("abc", stylePtr(mustStyle(t, "bold")))})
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
	foo := NewStrip([]rich.Segment{seg("foo", nil)})
	if got := foo.Crop(0, 3); got != foo {
		t.Errorf("Crop(0, 3) should return self")
	}
	assertStripSegments(t, "Crop(0,2)", foo.Crop(0, 2), []rich.Segment{seg("fo", nil)})
	assertStripSegments(t, "Crop(0,1)", foo.Crop(0, 1), []rich.Segment{seg("f", nil)})
	assertStripSegments(t, "Crop(1,3)", foo.Crop(1, 3), []rich.Segment{seg("oo", nil)})
	assertStripSegments(t, "Crop(1,2)", foo.Crop(1, 2), []rich.Segment{seg("o", nil)})
	assertStripSegments(t, "Crop(1,1)", foo.Crop(1, 1), []rich.Segment{})

	wide := NewStrip([]rich.Segment{
		seg("foo💩", nil),
		seg("b💩ar", nil),
		seg("ba💩z", nil),
	})
	assertStripSegments(t, "wide crop", wide.Crop(1, 6), []rich.Segment{
		seg("oo💩", nil),
		seg("b", nil),
	})

	outOfBounds := []struct {
		text string
		crop [2]int
		want []rich.Segment
	}{
		{"foo", [2]int{0, 5}, []rich.Segment{seg("foo", nil)}},
		{"foo", [2]int{2, 5}, []rich.Segment{seg("o", nil)}},
		{"foo", [2]int{3, 5}, []rich.Segment{}},
		{"foo", [2]int{4, 6}, []rich.Segment{}},
	}
	for _, test := range outOfBounds {
		got := NewStrip([]rich.Segment{seg(test.text, nil)}).Crop(test.crop[0], test.crop[1])
		assertStripSegments(t, "crop out of bounds", got, test.want)
	}

	// Omitted end crops to the cell length.
	assertStripSegments(t, "crop default end", foo.Crop(1), []rich.Segment{seg("oo", nil)})
	if foo.Crop(0) != foo {
		t.Error("Crop(0) should return self")
	}
	// Negative start is clamped to zero.
	assertStripSegments(t, "crop negative start", foo.Crop(-5, 2), []rich.Segment{seg("fo", nil)})
	// end > cell length is clamped.
	assertStripSegments(t, "crop clamped end", foo.Crop(1, 100), []rich.Segment{seg("oo", nil)})

	// Styles are preserved across segment boundaries.
	multi := NewStrip([]rich.Segment{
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
	assertStripSegments(t, "Index", foo.Index(1), []rich.Segment{seg("o", nil)})
	start, stop := 1, 2
	assertStripSegments(t, "Slice", foo.Slice(&start, &stop), []rich.Segment{seg("o", nil)})
	stopDefault := foo.Slice(&start, nil)
	assertStripSegments(t, "Slice default stop", stopDefault, []rich.Segment{seg("oo", nil)})
}

func TestStripDivide(t *testing.T) {
	foo := NewStrip([]rich.Segment{seg("foo", nil)})
	divided := foo.Divide([]int{1, 2})
	if len(divided) != 2 {
		t.Fatalf("len(divide) = %d, want 2", len(divided))
	}
	assertStripSegments(t, "divide 0", divided[0], []rich.Segment{seg("f", nil)})
	assertStripSegments(t, "divide 1", divided[1], []rich.Segment{seg("o", nil)})

	abcdef := NewStrip([]rich.Segment{seg("abcdef", nil)})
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
	strip := NewStrip([]rich.Segment{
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

	var target *NoCellPositionForIndex
	if _, err := NewStrip(nil).IndexToCellPosition(2); !errors.As(err, &target) {
		t.Errorf("expected NoCellPositionForIndex for empty strip, got %v", err)
	}
	if _, err := NewStrip(nil).IndexToCellPosition(0); !errors.As(err, &target) {
		t.Errorf("expected NoCellPositionForIndex for empty strip index 0, got %v", err)
	}
	big := NewStrip([]rich.Segment{seg("abcdef", nil), seg("ghi", nil)})
	if _, err := big.IndexToCellPosition(100); !errors.As(err, &target) {
		t.Errorf("expected NoCellPositionForIndex for large index, got %v", err)
	}
	// Negative indices behave like Python (text[:negative] is empty).
	if got, err := big.IndexToCellPosition(-1); err != nil || got != 0 {
		t.Errorf("IndexToCellPosition(-1) = (%d, %v), want (0, nil)", got, err)
	}
	// Segments with empty text are skipped.
	withEmpty := []rich.Segment{seg("", nil), seg("a", nil)}
	if got, err := IndexToCellPosition(withEmpty, 1); err != nil || got != 1 {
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

func (f *testMonochromeFilter) Apply(segments []rich.Segment, background Color) []rich.Segment {
	f.calls++
	result := make([]rich.Segment, len(segments))
	for index, segment := range segments {
		var color, bgcolor *rich.Color
		if segment.Style != nil {
			if segment.Style.Color != nil {
				mono := stripColorFromRich(segment.Style.Color).Monochrome()
				color = stripRichColor(mono)
			}
			if segment.Style.Bgcolor != nil {
				mono := stripColorFromRich(segment.Style.Bgcolor).Monochrome()
				bgcolor = stripRichColor(mono)
			}
		}
		monoStyle := rich.StyleFromColor(color, bgcolor)
		var style *rich.Style
		if segment.Style != nil {
			combined := segment.Style.Add(&monoStyle)
			style = &combined
		} else {
			style = &monoStyle
		}
		result[index] = rich.Segment{Text: segment.Text, Style: style}
	}
	return result
}

func TestStripApplyFilter(t *testing.T) {
	strip := NewStrip([]rich.Segment{seg("foo", stylePtr(mustStyle(t, "#990000")))})
	filter := &testMonochromeFilter{}
	background := Color{R: 0, G: 0, B: 0}
	result := strip.ApplyFilter(filter, background)
	expected := NewStrip([]rich.Segment{seg("foo", stylePtr(mustStyle(t, "#212121")))})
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
	otherBackground := Color{R: 1, G: 2, B: 3}
	strip.ApplyFilter(filter, otherBackground)
	if filter.calls != 2 {
		t.Errorf("filter calls after new background = %d, want 2", filter.calls)
	}

	// Cell length is preserved (including unknown).
	if result.CachedCellLength != nil {
		t.Errorf("expected unknown cell length to be preserved, got %d", *result.CachedCellLength)
	}
	known := NewStrip(strip.Segments, 3)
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
		colorSystem rich.ColorSystem
		want        string
	}{
		{"bold red", rich.ColorSystemTruecolor, "1;31"},
		{"bold red", rich.ColorSystemEightBit, "1;31"},
		{"bold red", rich.ColorSystemStandard, "1;31"},
		{"italic #ff8800 on #00ff00", rich.ColorSystemTruecolor, "3;38;2;255;136;0;48;2;0;255;0"},
		{"italic #ff8800 on #00ff00", rich.ColorSystemEightBit, "3;38;5;208;48;5;46"},
		{"italic #ff8800 on #00ff00", rich.ColorSystemStandard, "3;91;42"},
		{"underline2 strike", rich.ColorSystemTruecolor, "9;21"},
		{"dim", rich.ColorSystemTruecolor, "2"},
		{"not bold", rich.ColorSystemTruecolor, ""},
		{"on blue", rich.ColorSystemTruecolor, "44"},
		{"reverse", rich.ColorSystemTruecolor, "7"},
		{"", rich.ColorSystemTruecolor, ""},
	}
	for _, test := range tests {
		got := StripRenderAnsi(mustStyle(t, test.definition), test.colorSystem)
		if got != test.want {
			t.Errorf("StripRenderAnsi(%q, %v) = %q, want %q", test.definition, test.colorSystem, got, test.want)
		}
	}
}

func TestStripRenderStyle(t *testing.T) {
	boldRed := mustStyle(t, "bold red")
	if got := StripRenderStyle(boldRed, "X", rich.ColorSystemTruecolor); got != "\x1b[1;31mX\x1b[0m" {
		t.Errorf("StripRenderStyle = %q", got)
	}
	if got := StripRenderStyle(rich.NullStyle(), "X", rich.ColorSystemTruecolor); got != "X" {
		t.Errorf("StripRenderStyle(null) = %q, want %q", got, "X")
	}
	// Empty text with a style still gets wrapped.
	if got := StripRenderStyle(boldRed, "", rich.ColorSystemTruecolor); got != "\x1b[1;31m\x1b[0m" {
		t.Errorf("StripRenderStyle empty text = %q", got)
	}

	// Links are wrapped in OSC 8 sequences with the style's link id.
	linkStyle := rich.NewStyle(rich.WithLink("https://example.com"), rich.WithBold(true))
	want := "\x1b]8;id=" + linkStyle.LinkID() + ";https://example.com\x1b\\\x1b[1mlink\x1b[0m\x1b]8;;\x1b\\"
	if got := StripRenderStyle(linkStyle, "link", rich.ColorSystemTruecolor); got != want {
		t.Errorf("StripRenderStyle(link) = %q, want %q", got, want)
	}

	// An empty link is not wrapped.
	emptyLink := rich.NewStyle(rich.WithLink(""))
	if got := StripRenderStyle(emptyLink, "text", rich.ColorSystemTruecolor); got != "text" {
		t.Errorf("StripRenderStyle(empty link) = %q, want %q", got, "text")
	}

	// Link with no ANSI codes.
	plainLink := rich.NewStyle(rich.WithLink("https://example.com"))
	wantPlain := "\x1b]8;id=" + plainLink.LinkID() + ";https://example.com\x1b\\text\x1b]8;;\x1b\\"
	if got := StripRenderStyle(plainLink, "text", rich.ColorSystemTruecolor); got != wantPlain {
		t.Errorf("StripRenderStyle(plain link) = %q, want %q", got, wantPlain)
	}
}

func TestStripRender(t *testing.T) {
	// Missing style renders plain text.
	if got := NewStrip([]rich.Segment{seg("Hello", nil)}).Render(rich.NewConsole()); got != "Hello" {
		t.Errorf("Render() = %q, want %q", got, "Hello")
	}

	truecolor := rich.NewConsole(rich.WithColorSystem("truecolor"))
	eightBit := rich.NewConsole(rich.WithColorSystem("256"))
	standard := rich.NewConsole(rich.WithColorSystem("standard"))
	noColor := rich.NewConsole(rich.WithColorSystem("none"))

	tests := []struct {
		name       string
		definition string
		console    *rich.Console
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
			strip := NewStrip([]rich.Segment{seg("X", stylePtr(mustStyle(t, test.definition)))})
			if got := strip.Render(test.console); got != test.want {
				t.Errorf("Render() = %q, want %q", got, test.want)
			}
		})
	}

	// The rendered string is cached.
	strip := NewStrip([]rich.Segment{seg("X", stylePtr(mustStyle(t, "bold red")))})
	first := strip.Render(truecolor)
	if strip.RenderCache == nil || *strip.RenderCache != first {
		t.Errorf("expected render cache to be set to %q", first)
	}
	if strip.Render(standard) != first {
		t.Error("expected cached render to be returned for a different console")
	}

	// Nil console falls back to truecolor rather than panicking.
	if got := NewStrip([]rich.Segment{seg("X", stylePtr(mustStyle(t, "bold #ff8800")))}).Render(nil); got != "\x1b[1;38;2;255;136;0mX\x1b[0m" {
		t.Errorf("Render(nil) = %q", got)
	}

	// Empty strip renders empty string.
	if got := NewStrip(nil).Render(truecolor); got != "" {
		t.Errorf("Render() empty = %q, want empty", got)
	}
}

func TestStripCropPad(t *testing.T) {
	red := mustStyle(t, "red")
	strip := NewStrip([]rich.Segment{seg("ab", stylePtr(mustStyle(t, "bold")))})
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
	strip := NewStrip([]rich.Segment{seg("ab", stylePtr(mustStyle(t, "bold")))})
	tests := []struct {
		align AlignHorizontal
		width int
		want  []string
		same  bool
	}{
		{AlignHorizontalLeft, 1, []string{"ab|bold", "|none"}, false},
		{AlignHorizontalLeft, 2, []string{"ab|bold"}, true},
		{AlignHorizontalLeft, 3, []string{"ab|bold", " |none"}, false},
		{AlignHorizontalLeft, 5, []string{"ab|bold", "   |none"}, false},
		{AlignHorizontalCenter, 1, []string{"ab|bold", "|none"}, false},
		{AlignHorizontalCenter, 2, []string{"ab|bold"}, true},
		{AlignHorizontalCenter, 3, []string{"ab|bold", " |none"}, false},
		{AlignHorizontalCenter, 5, []string{" |none", "ab|bold", "  |none"}, false},
		{AlignHorizontalRight, 1, []string{"|none", "ab|bold"}, false},
		{AlignHorizontalRight, 2, []string{"ab|bold"}, true},
		{AlignHorizontalRight, 3, []string{" |none", "ab|bold"}, false},
		{AlignHorizontalRight, 5, []string{"   |none", "ab|bold"}, false},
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
	if got := strip.TextAlign(3, AlignHorizontal("justify")); got != nil {
		t.Errorf("TextAlign unknown = %v, want nil", got)
	}
}

func TestStripApplyOffsets(t *testing.T) {
	strip := NewStrip([]rich.Segment{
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
	if got := first.Style.Meta["offset"]; got != (Offset{X: 3, Y: 4}) {
		t.Errorf("first offset meta = %v, want Offset{3, 4}", got)
	}
	second := result.Segments[1]
	if second.Style == nil {
		t.Fatal("second style is nil")
	}
	if got := second.Style.Meta["offset"]; got != (Offset{X: 5, Y: 4}) {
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
	console := rich.NewConsole(rich.WithColorSystem("truecolor"))
	rendered := strip.Render(console)
	offsets := strip.ApplyOffsets(1, 2)
	if offsets.RenderCache == nil || *offsets.RenderCache != rendered {
		t.Errorf("expected render cache %q to be copied, got %v", rendered, offsets.RenderCache)
	}

	// Control information is dropped.
	control := rich.NewControlCode(rich.ControlTypeHome)
	withControl := NewStrip([]rich.Segment{{Text: "e", Control: []rich.ControlCode{control}}})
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
	var _ rich.Renderable = (*StripRenderable)(nil)
	var _ rich.Measurable = (*StripRenderable)(nil)

	renderable := NewStripRenderable([]*Strip{
		NewStrip([]rich.Segment{seg("ab", nil)}),
		NewStrip([]rich.Segment{seg("cd", nil)}, 2),
	}, 5)
	segments := renderable.Render(nil, rich.ConsoleOptions{})
	assertDump(t, "renderable render", segmentDump(segments), []string{
		"ab|<nil>", "\n|<nil>", "cd|<nil>", "\n|<nil>",
	})
	if got := renderable.Measure(nil, rich.ConsoleOptions{}); got != (rich.Measurement{Minimum: 5, Maximum: 5}) {
		t.Errorf("Measure() = %+v, want {5, 5}", got)
	}

	// Without an explicit width the widest strip is used.
	measured := NewStripRenderable([]*Strip{
		NewStrip([]rich.Segment{seg("ab", nil)}),
		NewStrip([]rich.Segment{seg("cde", nil)}),
	})
	if got := measured.Measure(nil, rich.ConsoleOptions{}); got != (rich.Measurement{Minimum: 3, Maximum: 3}) {
		t.Errorf("Measure() = %+v, want {3, 3}", got)
	}
	if got := measured.Render(nil, rich.ConsoleOptions{}); len(got) != 4 {
		t.Errorf("len(Render()) = %d, want 4", len(got))
	}
	if got := NewStripRenderable(nil).Measure(nil, rich.ConsoleOptions{}); got != (rich.Measurement{}) {
		t.Errorf("empty Measure() = %+v, want zero", got)
	}
	if got := NewStripRenderable(nil).Render(nil, rich.ConsoleOptions{}); len(got) != 0 {
		t.Errorf("empty Render() = %v, want empty", got)
	}
}

// ---------------------------------------------------------------------------
// Segment tools
// ---------------------------------------------------------------------------

func TestMakeBlank(t *testing.T) {
	bold := mustStyle(t, "bold")
	blank := MakeBlank(3, bold)
	assertDump(t, "make blank", segmentDump([]rich.Segment{blank}), []string{"   |bold"})

	zero := MakeBlank(0, bold)
	assertDump(t, "make blank zero", segmentDump([]rich.Segment{zero}), []string{"|bold"})
	negative := MakeBlank(-2, bold)
	assertDump(t, "make blank negative", segmentDump([]rich.Segment{negative}), []string{"|bold"})
}

func TestLinePad(t *testing.T) {
	segments := []rich.Segment{seg("foo", nil), seg("bar", nil)}
	red := mustStyle(t, "red")
	assertDump(t, "pad both", segmentDump(LinePad(segments, 2, 3, red)), []string{"  |red", "foo|<nil>", "bar|<nil>", "   |red"})
	assertDump(t, "pad right", segmentDump(LinePad(segments, 0, 3, red)), []string{"foo|<nil>", "bar|<nil>", "   |red"})
	assertDump(t, "pad left", segmentDump(LinePad(segments, 2, 0, red)), []string{"  |red", "foo|<nil>", "bar|<nil>"})
	none := LinePad(segments, 0, 0, red)
	assertDump(t, "pad none", segmentDump(none), []string{"foo|<nil>", "bar|<nil>"})
	// Returns a copy when no padding is applied.
	if &none[0] == &segments[0] {
		t.Error("expected LinePad to return a copy of the segments")
	}
	// Negative padding behaves like Python's " " * negative -> "".
	assertDump(t, "pad negative", segmentDump(LinePad([]rich.Segment{seg("x", nil)}, -1, 0, mustStyle(t, "bold"))), []string{"|bold", "x|<nil>"})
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
		segments := make([]rich.Segment, len(test.texts))
		for index, text := range test.texts {
			segments[index] = seg(text, nil)
		}
		got := LineTrim(segments, test.start, test.end)
		gotTexts := make([]string, len(got))
		for index, segment := range got {
			gotTexts[index] = segment.Text
		}
		assertDump(t, "line trim", gotTexts, test.want)
	}

	// The input slice is not modified.
	original := []rich.Segment{seg("foo", nil)}
	_ = LineTrim(original, true, true)
	if original[0].Text != "foo" {
		t.Error("LineTrim modified its input")
	}
}

func TestLineCrop(t *testing.T) {
	bold := stylePtr(mustStyle(t, "bold"))
	italic := stylePtr(mustStyle(t, "italic"))
	segments := []rich.Segment{seg("Hello", bold), seg(" World!", italic)}
	total := 12
	assertDump(t, "crop 1,2", segmentDump(LineCrop(segments, 1, 2, total)), []string{"e|bold"})
	assertDump(t, "crop 4,20", segmentDump(LineCrop(segments, 4, 20, total)), []string{"o|bold", " World!|italic"})

	emoji := []rich.Segment{seg("Hello", bold), seg("💩💩💩", italic)}
	emojiTotal := 11
	assertDump(t, "crop emoji 8,11", segmentDump(LineCrop(emoji, 8, 11, emojiTotal)), []string{" 💩|italic"})
	assertDump(t, "crop emoji 9,11", segmentDump(LineCrop(emoji, 9, 11, emojiTotal)), []string{"💩|italic"})

	edge := []rich.Segment{seg("foo", nil), seg("bar", nil), seg("baz", nil)}
	assertDump(t, "edge 2,9", segmentDump(LineCrop(edge, 2, 9, 9)), []string{"o|<nil>", "bar|<nil>", "baz|<nil>"})
	assertDump(t, "edge 3,9", segmentDump(LineCrop(edge, 3, 9, 9)), []string{"bar|<nil>", "baz|<nil>"})
	assertDump(t, "edge 4,9", segmentDump(LineCrop(edge, 4, 9, 9)), []string{"ar|<nil>", "baz|<nil>"})
	assertDump(t, "edge 4,8", segmentDump(LineCrop(edge, 4, 8, 9)), []string{"ar|<nil>", "ba|<nil>"})

	edge2 := []rich.Segment{seg("╭─", nil), seg("────── Placeholder ───────", nil), seg("─╮", nil)}
	if got := LineCrop(edge2, 30, 60, 32); len(got) != 0 {
		t.Errorf("expected empty crop, got %v", segmentDump(got))
	}

	styled := []rich.Segment{seg("ab", bold), seg("cd", italic), seg("ef", nil)}
	assertDump(t, "crop segments", segmentDump(LineCrop(styled, 1, 5, 6)), []string{"b|bold", "cd|italic", "e|<nil>"})
	assertDump(t, "crop 0,0", segmentDump(LineCrop(styled, 0, 0, 6)), []string{"|bold"})
	assertDump(t, "crop 0,1", segmentDump(LineCrop(styled, 0, 1, 6)), []string{"a|bold"})
	assertDump(t, "crop 5,6", segmentDump(LineCrop(styled, 5, 6, 6)), []string{"f|<nil>"})
	if got := LineCrop(styled, 6, 6, 6); len(got) != 0 {
		t.Errorf("crop 6,6 = %v, want empty", got)
	}
	if got := LineCrop(styled, 7, 8, 6); len(got) != 0 {
		t.Errorf("crop 7,8 = %v, want empty", got)
	}
	if got := LineCrop(nil, 0, 5, 0); len(got) != 0 {
		t.Errorf("crop empty = %v, want empty", got)
	}
}

func TestAlignLines(t *testing.T) {
	style := mustStyle(t, "bold")
	lines := [][]rich.Segment{{seg("hi", nil)}, {seg("there", nil)}}
	size := Size{Width: 8, Height: 4}

	tests := []struct {
		horizontal AlignHorizontal
		vertical   AlignVertical
		want       [][]string
	}{
		{AlignHorizontalLeft, AlignVerticalTop, [][]string{
			{"hi|<nil>", "      |bold"},
			{"there|<nil>", "   |bold"},
			{"        |bold"},
			{"        |bold"},
		}},
		{AlignHorizontalLeft, AlignVerticalMiddle, [][]string{
			{"        |bold"},
			{"hi|<nil>", "      |bold"},
			{"there|<nil>", "   |bold"},
			{"        |bold"},
		}},
		{AlignHorizontalLeft, AlignVerticalBottom, [][]string{
			{"        |bold"},
			{"        |bold"},
			{"hi|<nil>", "      |bold"},
			{"there|<nil>", "   |bold"},
		}},
		{AlignHorizontalCenter, AlignVerticalTop, [][]string{
			{" |bold", "hi|<nil>", "     |bold"},
			{" |bold", "there|<nil>", "  |bold"},
			{"        |bold"},
			{"        |bold"},
		}},
		{AlignHorizontalCenter, AlignVerticalMiddle, [][]string{
			{"        |bold"},
			{" |bold", "hi|<nil>", "     |bold"},
			{" |bold", "there|<nil>", "  |bold"},
			{"        |bold"},
		}},
		{AlignHorizontalCenter, AlignVerticalBottom, [][]string{
			{"        |bold"},
			{"        |bold"},
			{" |bold", "hi|<nil>", "     |bold"},
			{" |bold", "there|<nil>", "  |bold"},
		}},
		{AlignHorizontalRight, AlignVerticalTop, [][]string{
			{"      |bold", "hi|<nil>"},
			{"   |bold", "there|<nil>"},
			{"        |bold"},
			{"        |bold"},
		}},
		{AlignHorizontalRight, AlignVerticalMiddle, [][]string{
			{"        |bold"},
			{"      |bold", "hi|<nil>"},
			{"   |bold", "there|<nil>"},
			{"        |bold"},
		}},
		{AlignHorizontalRight, AlignVerticalBottom, [][]string{
			{"        |bold"},
			{"        |bold"},
			{"      |bold", "hi|<nil>"},
			{"   |bold", "there|<nil>"},
		}},
	}
	for _, test := range tests {
		result := AlignLines(lines, style, size, test.horizontal, test.vertical)
		if len(result) != len(test.want) {
			t.Errorf("%s/%s: len = %d, want %d", test.horizontal, test.vertical, len(result), len(test.want))
			continue
		}
		for index := range result {
			assertDump(t, string(test.horizontal)+"/"+string(test.vertical), segmentDump(result[index]), test.want[index])
		}
	}

	if got := AlignLines(nil, style, size, AlignHorizontalLeft, AlignVerticalTop); len(got) != 0 {
		t.Errorf("AlignLines(nil) = %v, want empty", got)
	}

	// Regression tests from upstream: perfect fit produces no extra padding.
	perfect := [][]rich.Segment{{seg("  ", nil), seg("hello", nil), seg("   ", nil)}}
	for _, horizontal := range []AlignHorizontal{AlignHorizontalLeft, AlignHorizontalCenter, AlignHorizontalRight} {
		result := AlignLines(perfect, mustStyle(t, "bold"), Size{Width: 10, Height: 1}, horizontal, AlignVerticalMiddle)
		if len(result) != 1 {
			t.Fatalf("%s: len = %d, want 1", horizontal, len(result))
		}
		assertDump(t, "perfect fit "+string(horizontal), segmentDump(result[0]), []string{"  |<nil>", "hello|<nil>", "   |<nil>"})
	}

	// Regression test for a middle-aligned line in a height 3 container.
	middle := AlignLines(
		[][]rich.Segment{{seg("  ", nil), seg("hello", nil), seg("   ", nil)}},
		rich.NullStyle(),
		Size{Width: 10, Height: 3},
		AlignHorizontalCenter,
		AlignVerticalMiddle,
	)
	if len(middle) != 3 {
		t.Fatalf("len = %d, want 3", len(middle))
	}
	assertDump(t, "middle blank", segmentDump(middle[0]), []string{"          |none"})
	assertDump(t, "middle content", segmentDump(middle[1]), []string{"  |<nil>", "hello|<nil>", "   |<nil>"})

	// Blank lines share the same slice, as Python does.
	shared := AlignLines(lines, style, size, AlignHorizontalLeft, AlignVerticalTop)
	if &shared[2][0] != &shared[3][0] {
		t.Error("expected blank lines to share the same segment slice")
	}
}

func TestApplyHatch(t *testing.T) {
	bold := stylePtr(mustStyle(t, "bold"))
	red := mustStyle(t, "red")
	segments := []rich.Segment{seg("ab cd  ef", bold), seg("no spaces", nil)}
	result := ApplyHatch(segments, "x", red)
	assertDump(t, "hatch", segmentDump(result), []string{
		"ab|bold", "x|red", "cd|bold", "xx|red", "ef|bold", "no|<nil>", "x|red", "spaces|<nil>",
	})

	// Whitespace beyond ASCII space is matched by Python's \s.
	tab := ApplyHatch([]rich.Segment{seg("a\tb \u00a0c", bold)}, "x", red)
	assertDump(t, "hatch unicode whitespace", segmentDump(tab), []string{
		"a|bold", "x|red", "b|bold", "xx|red", "c|bold",
	})

	// Segments without a space are yielded unchanged (same segment).
	plain := []rich.Segment{seg("abc", bold)}
	unchanged := ApplyHatch(plain, "x", red)
	if len(unchanged) != 1 || !unchanged[0].Equal(plain[0]) {
		t.Errorf("ApplyHatch without spaces = %v", unchanged)
	}

	// A segment containing only spaces is fully replaced.
	spaces := ApplyHatch([]rich.Segment{seg("   ", bold)}, "▀", red)
	assertDump(t, "hatch spaces", segmentDump(spaces), []string{"▀▀▀|red"})

	// Multi-character hatch strings are repeated per whitespace character.
	multi := ApplyHatch([]rich.Segment{seg("a b", nil)}, "xy", red)
	assertDump(t, "hatch multi", segmentDump(multi), []string{"a|<nil>", "xy|red", "b|<nil>"})

	if got := ApplyHatch(nil, "x", red); len(got) != 0 {
		t.Errorf("ApplyHatch(nil) = %v, want empty", got)
	}
}

// ---------------------------------------------------------------------------
// Opacity
// ---------------------------------------------------------------------------

func TestApplyOpacity(t *testing.T) {
	base := Color{R: 0, G: 0, B: 0, A: 1}
	segments := []rich.Segment{
		seg("a", stylePtr(rich.NewStyle(rich.WithColor("#ffffff"), rich.WithBgcolor("#ff0000"), rich.WithBold(true)))),
		seg("b", stylePtr(rich.NewStyle(rich.WithColor("#00ff00")))),
		seg("c", stylePtr(rich.NewStyle(rich.WithBgcolor("#0000ff")))),
		seg("d", stylePtr(rich.NewStyle(rich.WithBold(true)))),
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
		result := ApplyOpacity(segments, base, test.opacity)
		assertDump(t, "opacity", segmentDump(result), test.want)
	}

	// Custom base background.
	base2 := Color{R: 0x10, G: 0x20, B: 0x30, A: 1}
	segments2 := []rich.Segment{seg("x", stylePtr(rich.NewStyle(rich.WithColor("#abcdef"), rich.WithBgcolor("#123456"))))}
	assertDump(t, "opacity 0.5", segmentDump(ApplyOpacity(segments2, base2, 0.5)), []string{"x|#5d768f on #112a43"})
	assertDump(t, "opacity 0.75", segmentDump(ApplyOpacity(segments2, base2, 0.75)), []string{"x|#84a1bf on #112f4c"})

	// ANSI colors are preserved by the blend.
	ansi := []rich.Segment{seg("y", stylePtr(mustStyle(t, "red on blue")))}
	assertDump(t, "opacity ansi", segmentDump(ApplyOpacity(ansi, base, 0.5)), []string{"y|color(1) on color(4)"})

	// Segments without a style pass through unchanged (Python would raise
	// AttributeError; Go handles nil styles gracefully).
	plain := ApplyOpacity([]rich.Segment{seg("z", nil)}, base, 0.5)
	assertDump(t, "opacity nil style", segmentDump(plain), []string{"z|<nil>"})

	// Control information is dropped.
	control := rich.NewControlCode(rich.ControlTypeHome)
	withControl := []rich.Segment{{Text: "e", Style: stylePtr(mustStyle(t, "red")), Control: []rich.ControlCode{control}}}
	if got := ApplyOpacity(withControl, base, 1.0); got[0].Control != nil {
		t.Error("expected control to be dropped")
	}

	// The private name matches.
	if !segmentsEqual(applyOpacity(segments2, base2, 0.5), ApplyOpacity(segments2, base2, 0.5)) {
		t.Error("applyOpacity mismatch")
	}
	if got := ApplyOpacity(nil, base, 0.5); len(got) != 0 {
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
		if got := stripRepeatSpaces(test.n); got != test.want {
			t.Errorf("stripRepeatSpaces(%d) = %q, want %q", test.n, got, test.want)
		}
	}
}

func TestNoCellPositionForIndexError(t *testing.T) {
	err := &NoCellPositionForIndex{}
	if got := err.Error(); got != "NoCellPositionForIndex" {
		t.Errorf("Error() = %q", got)
	}
	var target *NoCellPositionForIndex
	wrapped := errors.Join(errors.New("outer"), err)
	if !errors.As(wrapped, &target) {
		t.Error("errors.As failed to match NoCellPositionForIndex")
	}
}

func TestSGRStyles(t *testing.T) {
	want := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "21", "51", "52", "53"}
	if len(SGRStyles) != len(want) {
		t.Fatalf("len(SGRStyles) = %d, want %d", len(SGRStyles), len(want))
	}
	for index := range want {
		if SGRStyles[index] != want[index] {
			t.Errorf("SGRStyles[%d] = %q, want %q", index, SGRStyles[index], want[index])
		}
	}
}

func TestStripLineFilterApplierInterface(t *testing.T) {
	// A filter implementing Apply satisfies LineFilterApplier.
	var filter LineFilterApplier = &testMonochromeFilter{}
	strip := NewStrip([]rich.Segment{seg("x", stylePtr(mustStyle(t, "red")))})
	result := strip.ApplyFilter(filter, Color{})
	if result.Text() != "x" {
		t.Errorf("unexpected text %q", result.Text())
	}
	if !strings.HasPrefix(result.Segments[0].Style.String(), "#") {
		t.Errorf("expected monochrome hex color, got %q", result.Segments[0].Style.String())
	}
}

func TestStripResolveStyleArguments(t *testing.T) {
	bold := mustStyle(t, "bold")
	strip := NewStrip([]rich.Segment{seg("a", nil)})

	got := strip.ExtendCellLength(2, &bold)
	assertDump(t, "extend pointer style", stripDump(got), []string{"a|<nil>", " |bold"})

	gotNil := strip.ExtendCellLength(2, (*rich.Style)(nil))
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
		BlankStrip(2, "not a valid style")
	}()
	func() {
		defer func() {
			if recover() == nil {
				t.Error("expected panic for unsupported style type")
			}
		}()
		BlankStrip(2, 42)
	}()
}

func TestStripAlignEdgeCases(t *testing.T) {
	style := mustStyle(t, "bold")
	strips := []*Strip{NewStrip([]rich.Segment{seg("abcd", nil)})}
	intPtr := func(value int) *int { return &value }

	// A container narrower than the content clamps the left space and adds an
	// empty padding segment.
	tests := []struct {
		horizontal AlignHorizontal
		want       []string
	}{
		{AlignHorizontalLeft, []string{"abcd|<nil>", "|bold"}},
		{AlignHorizontalCenter, []string{"abcd|<nil>", "|bold"}},
		{AlignHorizontalRight, []string{"|bold", "abcd|<nil>"}},
	}
	for _, test := range tests {
		result := AlignStrips(strips, style, 2, intPtr(3), test.horizontal, AlignVerticalMiddle)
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
	unknown := AlignStrips(strips, style, 2, intPtr(3), AlignHorizontalLeft, AlignVertical("justify"))
	if len(unknown) != 1 {
		t.Errorf("unknown vertical: len = %d, want 1", len(unknown))
	}

	// Heights smaller than the content add no padding.
	for _, height := range []int{0, -2} {
		result := AlignStrips(strips, style, 6, intPtr(height), AlignHorizontalLeft, AlignVerticalBottom)
		if len(result) != 1 || result[0].Text() != "abcd  " {
			t.Errorf("height %d: got %d strips", height, len(result))
		}
	}
}

func TestStripEqualEdgeCases(t *testing.T) {
	a := NewStrip([]rich.Segment{seg("a", nil)})
	b := NewStrip([]rich.Segment{seg("a", nil), seg("b", nil)})
	if a.Equal(b) {
		t.Error("strips of different lengths should not be equal")
	}
	var nilStrip *Strip
	if !nilStrip.Equal(nil) {
		t.Error("nil strips should be equal to nil")
	}
	if nilStrip.Equal(a) || a.Equal(nil) {
		t.Error("nil strip should not equal a non-nil strip")
	}
}

func TestStripRenderableNil(t *testing.T) {
	var renderable *StripRenderable
	if got := renderable.Render(nil, rich.ConsoleOptions{}); got != nil {
		t.Errorf("nil Render() = %v, want nil", got)
	}
	if got := renderable.Measure(nil, rich.ConsoleOptions{}); got != (rich.Measurement{}) {
		t.Errorf("nil Measure() = %+v, want zero", got)
	}
}

func TestLineCropMismatchedTotal(t *testing.T) {
	// When total exceeds the real cell length the loop ends when segments run
	// out.
	segments := []rich.Segment{seg("ab", nil)}
	assertDump(t, "mismatched total", segmentDump(LineCrop(segments, 1, 5, 10)), []string{"b|<nil>"})
	assertDump(t, "mismatched total 2", segmentDump(LineCrop(segments, 1, 5, 2)), []string{"b|<nil>"})
}

func TestAlignLinesUnknownAlignment(t *testing.T) {
	style := mustStyle(t, "bold")
	lines := [][]rich.Segment{{seg("ab", nil)}}

	// Unknown horizontal alignment: only vertical blank lines are produced.
	unknownHorizontal := AlignLines(lines, style, Size{Width: 4, Height: 2}, AlignHorizontal("justify"), AlignVerticalTop)
	if len(unknownHorizontal) != 1 {
		t.Fatalf("len = %d, want 1", len(unknownHorizontal))
	}
	assertDump(t, "unknown horizontal", segmentDump(unknownHorizontal[0]), []string{"    |bold"})

	// Unknown vertical alignment: no blank lines.
	unknownVertical := AlignLines(lines, style, Size{Width: 4, Height: 2}, AlignHorizontalLeft, AlignVertical("justify"))
	if len(unknownVertical) != 1 {
		t.Fatalf("len = %d, want 1", len(unknownVertical))
	}
	assertDump(t, "unknown vertical", segmentDump(unknownVertical[0]), []string{"ab|<nil>", "  |bold"})

	// Negative excess space clamps to zero.
	negativeExcess := AlignLines(
		[][]rich.Segment{{seg("ab", nil)}, {seg("cd", nil)}},
		style,
		Size{Width: 4, Height: 1},
		AlignHorizontalLeft,
		AlignVerticalMiddle,
	)
	if len(negativeExcess) != 2 {
		t.Fatalf("len = %d, want 2", len(negativeExcess))
	}
	assertDump(t, "negative excess", segmentDump(negativeExcess[0]), []string{"ab|<nil>", "  |bold"})
}

func TestColorConversionHelpers(t *testing.T) {
	if got := stripColorFromRich(nil); got != Transparent {
		t.Errorf("stripColorFromRich(nil) = %v, want Transparent", got)
	}

	defaultColor := rich.DefaultColor()
	gotDefault := stripColorFromRich(&defaultColor)
	wantDefault := Color{R: 0, G: 0, B: 0, A: 1, ANSI: ANSIIndex{Set: true, Index: -1}}
	if gotDefault != wantDefault {
		t.Errorf("stripColorFromRich(default) = %+v, want %+v", gotDefault, wantDefault)
	}

	standard := rich.ColorFromAnsi(1)
	gotStandard := stripColorFromRich(&standard)
	wantStandard := Color{R: 0, G: 0, B: 0, A: 1, ANSI: ANSIIndex{Set: true, Index: 1}}
	if gotStandard != wantStandard {
		t.Errorf("stripColorFromRich(standard) = %+v, want %+v", gotStandard, wantStandard)
	}

	eightBit := rich.ColorFromAnsi(200)
	gotEightBit := stripColorFromRich(&eightBit)
	wantEightBit := Color{R: 255, G: 0, B: 215, A: 1}
	if gotEightBit != wantEightBit {
		t.Errorf("stripColorFromRich(eight bit) = %+v, want %+v", gotEightBit, wantEightBit)
	}

	truecolor := rich.ColorFromTriplet(rich.ColorTriplet{Red: 1, Green: 2, Blue: 3})
	gotTruecolor := stripColorFromRich(&truecolor)
	wantTruecolor := Color{R: 1, G: 2, B: 3, A: 1}
	if gotTruecolor != wantTruecolor {
		t.Errorf("stripColorFromRich(truecolor) = %+v, want %+v", gotTruecolor, wantTruecolor)
	}

	richDefault := stripRichColor(NewANSIColor(-1))
	if richDefault.Type != rich.ColorTypeDefault {
		t.Errorf("stripRichColor(default).Type = %v, want default", richDefault.Type)
	}
	richANSI := stripRichColor(NewANSIColor(5))
	if richANSI.Type != rich.ColorTypeStandard || richANSI.Number != 5 {
		t.Errorf("stripRichColor(ansi 5) = %+v", richANSI)
	}
	richTruecolor := stripRichColor(Color{R: 10, G: 20, B: 30, A: 1})
	if richTruecolor.Type != rich.ColorTypeTruecolor || !richTruecolor.HasTriplet ||
		richTruecolor.Triplet.Red != 10 || richTruecolor.Triplet.Green != 20 || richTruecolor.Triplet.Blue != 30 {
		t.Errorf("stripRichColor(rgb) = %+v", richTruecolor)
	}
}

func TestApplyOpacityDefaultAndEightBitColors(t *testing.T) {
	base, err := ParseColor("#102030")
	if err != nil {
		t.Fatal(err)
	}
	segments := []rich.Segment{
		seg("a", stylePtr(rich.NewStyle(rich.WithColor("default")))),
		seg("b", stylePtr(rich.NewStyle(rich.WithColor("color(200)")))),
		seg("c", stylePtr(rich.NewStyle(rich.WithColor("red"), rich.WithBgcolor("color(200)")))),
		seg("d", stylePtr(rich.NewStyle(rich.WithColor("#abcdef"), rich.WithBgcolor("default")))),
	}
	got := ApplyOpacity(segments, base, 0.5)
	want := []string{"a|default", "b|#871083", "c|color(1) on #871083", "d|#5d768f on default"}
	assertDump(t, "opacity default/eight bit", segmentDump(got), want)
}

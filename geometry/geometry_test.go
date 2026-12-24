package geometry

import (
	"errors"
	"iter"
	"slices"
	"strings"
	"testing"
)

// geomAssertEqual is a small generic assertion helper used by geometry tests.
func geomAssertEqual[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func geomAssertSliceEqual[T comparable](t *testing.T, got, want []T) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func geomCollect(seq iter.Seq[int]) []int {
	var values []int
	for value := range seq {
		values = append(values, value)
	}
	return values
}

func TestClamp(t *testing.T) {
	t.Run("ints", func(t *testing.T) {
		cases := []struct {
			value, minimum, maximum, want int
		}{
			{5, 0, 10, 5},
			{-1, 0, 10, 0},
			{11, 0, 10, 10},
			{0, 0, 10, 0},
			{10, 0, 10, 10},
			// Range in reverse order.
			{5, 10, 0, 5},
			{-1, 10, 0, 0},
			{11, 10, 0, 10},
			{0, 10, 0, 0},
			{10, 10, 0, 10},
			// Negative ranges.
			{-5, -10, -2, -5},
			{-20, -10, -2, -10},
			{0, -10, -2, -2},
			{-20, -2, -10, -10},
			// Degenerate bounds.
			{5, 3, 3, 3},
			{2, 3, 3, 3},
			{3, 3, 3, 3},
		}
		for _, c := range cases {
			if got := Clamp(c.value, c.minimum, c.maximum); got != c.want {
				t.Errorf("Clamp(%d, %d, %d) = %d, want %d", c.value, c.minimum, c.maximum, got, c.want)
			}
		}
	})

	t.Run("floats", func(t *testing.T) {
		cases := []struct {
			value, minimum, maximum, want float64
		}{
			{1.5, 0.0, 2.0, 1.5},
			{-0.5, 0.0, 2.0, 0.0},
			{2.5, 0.0, 2.0, 2.0},
			{1.5, 2.0, 0.0, 1.5},
			{-0.5, 2.0, 0.0, 0.0},
			{2.5, 2.0, 0.0, 2.0},
			{-1.5, -2.0, -0.5, -1.5},
			{-3.0, -2.0, -0.5, -2.0},
		}
		for _, c := range cases {
			if got := Clamp(c.value, c.minimum, c.maximum); got != c.want {
				t.Errorf("Clamp(%v, %v, %v) = %v, want %v", c.value, c.minimum, c.maximum, got, c.want)
			}
		}
	})

	t.Run("named_int_type", func(t *testing.T) {
		type cell int
		geomAssertEqual(t, Clamp(cell(5), cell(0), cell(10)), cell(5))
		geomAssertEqual(t, Clamp(cell(-5), cell(0), cell(10)), cell(0))
		geomAssertEqual(t, Clamp(cell(15), cell(0), cell(10)), cell(10))
	})
}

func TestOffset(t *testing.T) {
	t.Run("bool_and_origin", func(t *testing.T) {
		cases := []struct {
			offset   Offset
			truthy   bool
			isOrigin bool
		}{
			{Offset{1, 0}, true, false},
			{Offset{0, 1}, true, false},
			{Offset{0, -1}, true, false},
			{Offset{0, 0}, false, true},
		}
		for _, c := range cases {
			geomAssertEqual(t, !c.offset.IsZero(), c.truthy)
			geomAssertEqual(t, c.offset.IsOrigin(), c.isOrigin)
		}
	})

	t.Run("clamped", func(t *testing.T) {
		cases := []struct {
			offset Offset
			want   Offset
		}{
			{Offset{-10, 0}, Offset{0, 0}},
			{Offset{-10, -5}, Offset{0, 0}},
			{Offset{5, -5}, Offset{5, 0}},
			{Offset{5, 10}, Offset{5, 10}},
			{Offset{0, 0}, Offset{0, 0}},
		}
		for _, c := range cases {
			geomAssertEqual(t, c.offset.Clamped(), c.want)
		}
	})

	t.Run("transpose", func(t *testing.T) {
		x, y := Offset{1, 2}.Transpose()
		geomAssertEqual(t, x, 2)
		geomAssertEqual(t, y, 1)
		x, y = Offset{5, 10}.Transpose()
		geomAssertEqual(t, x, 10)
		geomAssertEqual(t, y, 5)
	})

	t.Run("add_sub", func(t *testing.T) {
		addCases := []struct {
			a, b, want Offset
		}{
			{Offset{1, 1}, Offset{2, 2}, Offset{3, 3}},
			{Offset{1, 2}, Offset{3, 4}, Offset{4, 6}},
			{Offset{-1, 2}, Offset{3, -4}, Offset{2, -2}},
		}
		for _, c := range addCases {
			geomAssertEqual(t, c.a.Add(c.b), c.want)
		}
		subCases := []struct {
			a, b, want Offset
		}{
			{Offset{1, 1}, Offset{2, 2}, Offset{-1, -1}},
			{Offset{3, 4}, Offset{2, 1}, Offset{1, 3}},
			{Offset{0, 0}, Offset{5, 7}, Offset{-5, -7}},
		}
		for _, c := range subCases {
			geomAssertEqual(t, c.a.Sub(c.b), c.want)
		}
	})

	t.Run("negate", func(t *testing.T) {
		geomAssertEqual(t, (Offset{2, -3}).Negate(), Offset{-2, 3})
		geomAssertEqual(t, (Offset{}).Negate(), Offset{0, 0})
		geomAssertEqual(t, Offset{0, 0}.Negate(), Offset{0, 0})
	})

	t.Run("mul", func(t *testing.T) {
		cases := []struct {
			offset Offset
			factor int
			want   Offset
		}{
			{Offset{2, 1}, 2, Offset{4, 2}},
			{Offset{2, 1}, -2, Offset{-4, -2}},
			{Offset{2, 1}, 0, Offset{0, 0}},
			{Offset{-3, 4}, 3, Offset{-9, 12}},
		}
		for _, c := range cases {
			geomAssertEqual(t, c.offset.Mul(c.factor), c.want)
		}

		floatCases := []struct {
			offset Offset
			factor float64
			want   Offset
		}{
			{Offset{3, 2}, 0.5, Offset{1, 1}},
			{Offset{-3, -2}, 0.5, Offset{-1, -1}},
			{Offset{3, 2}, 2.0, Offset{6, 4}},
			{Offset{1, 1}, 1.9, Offset{1, 1}},
			{Offset{-1, -1}, 1.9, Offset{-1, -1}},
		}
		for _, c := range floatCases {
			geomAssertEqual(t, c.offset.MulFloat(c.factor), c.want)
		}

		geomAssertEqual(t, Offset{2, -3}.Scale(4, 5), Offset{8, -15})
	})

	t.Run("blend", func(t *testing.T) {
		cases := []struct {
			start, destination Offset
			factor             float64
			want               Offset
		}{
			{Offset{1, 2}, Offset{3, 4}, 0, Offset{1, 2}},
			{Offset{1, 2}, Offset{3, 4}, 1, Offset{3, 4}},
			{Offset{1, 2}, Offset{3, 4}, 0.5, Offset{2, 3}},
			{Offset{1, 2}, Offset{3, 4}, 0.25, Offset{1, 2}},
			{Offset{-1, -2}, Offset{2, 2}, 0.5, Offset{0, 0}},
		}
		for _, c := range cases {
			geomAssertEqual(t, c.start.Blend(c.destination, c.factor), c.want)
		}
	})

	t.Run("get_distance_to", func(t *testing.T) {
		cases := []struct {
			a, b Offset
			want float64
		}{
			{Offset{20, 30}, Offset{20, 30}, 0},
			{Offset{0, 0}, Offset{1, 0}, 1.0},
			{Offset{2, 1}, Offset{5, 5}, 5.0},
			{Offset{0, 0}, Offset{-3, -4}, 5.0},
			{Offset{0, 0}, Offset{1, 1}, 1.4142135623730951},
		}
		for _, c := range cases {
			geomAssertEqual(t, c.a.GetDistanceTo(c.b), c.want)
			geomAssertEqual(t, c.a.DistanceTo(c.b), c.want)
		}
	})

	t.Run("clamp", func(t *testing.T) {
		cases := []struct {
			offset        Offset
			width, height int
			want          Offset
		}{
			{Offset{1, 2}, 3, 3, Offset{1, 2}},
			{Offset{3, 2}, 3, 3, Offset{2, 2}},
			{Offset{-3, 2}, 3, 3, Offset{0, 2}},
			{Offset{5, 4}, 3, 3, Offset{2, 2}},
			{Offset{5, 5}, 0, 0, Offset{0, 0}},
			{Offset{-5, -5}, 0, 0, Offset{-1, -1}},
		}
		for _, c := range cases {
			geomAssertEqual(t, c.offset.Clamp(c.width, c.height), c.want)
		}
	})

	t.Run("string", func(t *testing.T) {
		geomAssertEqual(t, (Offset{3, 2}).String(), "Offset(x=3, y=2)")
		geomAssertEqual(t, (Offset{-1, 0}).String(), "Offset(x=-1, y=0)")
	})

	t.Run("comparable", func(t *testing.T) {
		seen := map[Offset]string{{1, 2}: "a", {3, 4}: "b"}
		geomAssertEqual(t, seen[Offset{1, 2}], "a")
		geomAssertEqual(t, seen[Offset{3, 4}], "b")
	})
}

func TestSize(t *testing.T) {
	t.Run("bool", func(t *testing.T) {
		cases := []struct {
			size  Size
			truth bool
		}{
			{Size{1, 1}, true},
			{Size{3, 4}, true},
			{Size{0, 1}, false},
			{Size{1, 0}, false},
			{Size{0, 0}, false},
		}
		for _, c := range cases {
			geomAssertEqual(t, !c.size.IsZero(), c.truth)
			geomAssertEqual(t, !c.size.IsEmpty(), c.truth)
		}
	})

	t.Run("area", func(t *testing.T) {
		cases := []struct {
			size Size
			want int
		}{
			{Size{0, 0}, 0},
			{Size{1, 0}, 0},
			{Size{1, 1}, 1},
			{Size{4, 5}, 20},
		}
		for _, c := range cases {
			geomAssertEqual(t, c.size.Area(), c.want)
		}
	})

	t.Run("region", func(t *testing.T) {
		geomAssertEqual(t, Size{30, 40}.Region(), Region{0, 0, 30, 40})
	})

	t.Run("line_range", func(t *testing.T) {
		geomAssertSliceEqual(t, geomCollect(Size{20, 0}.LineRange()), []int{})
		geomAssertSliceEqual(t, geomCollect(Size{0, 4}.LineRange()), []int{0, 1, 2, 3})
		geomAssertSliceEqual(t, geomCollect(Size{-1, 3}.LineRange()), []int{0, 1, 2})
	})

	t.Run("line_range_early_break", func(t *testing.T) {
		var values []int
		for y := range (Size{0, 10}).LineRange() {
			values = append(values, y)
			if y == 2 {
				break
			}
		}
		geomAssertSliceEqual(t, values, []int{0, 1, 2})
	})

	t.Run("with_width_with_height", func(t *testing.T) {
		geomAssertEqual(t, Size{1, 2}.WithHeight(10), Size{1, 10})
		geomAssertEqual(t, Size{1, 2}.WithWidth(10), Size{10, 2})
	})

	t.Run("add_sub", func(t *testing.T) {
		geomAssertEqual(t, Size{5, 10}.Add(Size{2, 3}), Size{7, 13})
		geomAssertEqual(t, Size{5, 10}.Sub(Size{2, 3}), Size{3, 7})
		geomAssertEqual(t, Size{1, 2}.Add(Size{5, 1}), Size{6, 3})
		geomAssertEqual(t, Size{1, 2}.Sub(Size{5, 1}), Size{0, 1})
		geomAssertEqual(t, Size{3, 3}.Sub(Size{3, 3}), Size{0, 0})
		geomAssertEqual(t, Size{3, 3}.Sub(Size{10, 10}), Size{0, 0})
	})

	t.Run("contains", func(t *testing.T) {
		size := Size{10, 10}
		cases := []struct {
			x, y int
			want bool
		}{
			{5, 5, true},
			{9, 9, true},
			{0, 0, true},
			{10, 9, false},
			{9, 10, false},
			{-1, 0, false},
			{0, -1, false},
			{10, 10, false},
		}
		for _, c := range cases {
			geomAssertEqual(t, size.Contains(c.x, c.y), c.want)
			geomAssertEqual(t, size.ContainsPoint(Offset{c.x, c.y}), c.want)
		}
	})

	t.Run("clamp_offset", func(t *testing.T) {
		size := Size{3, 3}
		cases := []struct {
			offset Offset
			want   Offset
		}{
			{Offset{1, 2}, Offset{1, 2}},
			{Offset{3, 2}, Offset{2, 2}},
			{Offset{-3, 2}, Offset{0, 2}},
			{Offset{5, 4}, Offset{2, 2}},
		}
		for _, c := range cases {
			geomAssertEqual(t, size.ClampOffset(c.offset), c.want)
		}
	})

	t.Run("string", func(t *testing.T) {
		geomAssertEqual(t, (Size{2, 3}).String(), "Size(width=2, height=3)")
	})
}

func TestRegionConstruction(t *testing.T) {
	t.Run("zero_value", func(t *testing.T) {
		region := Region{}
		geomAssertEqual(t, region, Region{0, 0, 0, 0})
		geomAssertEqual(t, region, NullRegion)
		if !region.IsZero() {
			t.Errorf("zero region should have IsZero() == true")
		}
	})

	t.Run("from_union", func(t *testing.T) {
		if _, err := RegionFromUnion(nil); !errors.Is(err, ErrEmptyUnion) {
			t.Errorf("expected ErrEmptyUnion, got %v", err)
		} else if err.Error() != "At least one region expected" {
			t.Errorf("unexpected error message: %q", err.Error())
		}
		if _, err := RegionFromUnion([]Region{}); !errors.Is(err, ErrEmptyUnion) {
			t.Errorf("expected ErrEmptyUnion for empty slice, got %v", err)
		}

		regions := []Region{
			{10, 20, 30, 40},
			{15, 25, 5, 5},
			{30, 25, 20, 10},
		}
		got, err := RegionFromUnion(regions)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		geomAssertEqual(t, got, Region{10, 20, 40, 40})

		got, err = RegionFromUnion([]Region{{5, 5, 10, 10}, {20, 30, 10, 5}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		geomAssertEqual(t, got, Region{5, 5, 25, 30})

		got, err = RegionFromUnion([]Region{{5, 5, 0, 0}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		geomAssertEqual(t, got, Region{5, 5, 0, 0})

		got, err = RegionFromUnion([]Region{{0, 0, 10, 10}, {-5, -3, 2, 2}, {20, 20, 3, 3}})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		geomAssertEqual(t, got, Region{-5, -3, 28, 26})
	})

	t.Run("from_corners", func(t *testing.T) {
		geomAssertEqual(t, RegionFromCorners(10, 20, 30, 50), Region{10, 20, 20, 30})
		geomAssertEqual(t, RegionFromCorners(0, 0, 0, 0), Region{0, 0, 0, 0})
		// Corners in reverse order produce negative dimensions (matching Python).
		geomAssertEqual(t, RegionFromCorners(30, 50, 10, 20), Region{30, 50, -20, -30})
	})

	t.Run("from_offset", func(t *testing.T) {
		geomAssertEqual(t, RegionFromOffset(Offset{3, 4}, Size{5, 6}), Region{3, 4, 5, 6})
	})
}

func TestRegionProperties(t *testing.T) {
	region := Region{5, 10, 20, 30}

	start, end := region.ColumnSpan()
	geomAssertEqual(t, start, 5)
	geomAssertEqual(t, end, 25)

	start, end = region.LineSpan()
	geomAssertEqual(t, start, 10)
	geomAssertEqual(t, end, 40)

	geomAssertEqual(t, region.Right(), 25)
	geomAssertEqual(t, region.Bottom(), 40)
	geomAssertEqual(t, region.Area(), 600)
	geomAssertEqual(t, region.Offset(), Offset{5, 10})
	geomAssertEqual(t, region.BottomLeft(), Offset{5, 40})
	geomAssertEqual(t, region.TopRight(), Offset{25, 10})
	geomAssertEqual(t, region.BottomRight(), Offset{25, 40})
	geomAssertEqual(t, region.BottomRightInclusive(), Offset{24, 39})
	geomAssertEqual(t, region.Size(), Size{20, 30})
	geomAssertEqual(t, region.ResetOffset(), Region{0, 0, 20, 30})

	x1, y1, x2, y2 := region.Corners()
	geomAssertEqual(t, x1, 5)
	geomAssertEqual(t, y1, 10)
	geomAssertEqual(t, x2, 25)
	geomAssertEqual(t, y2, 40)

	geomAssertSliceEqual(t, geomCollect(region.ColumnRange()), []int{5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24})
	geomAssertSliceEqual(t, geomCollect(region.LineRange()), []int{10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39})

	// Empty ranges for zero-width / zero-height regions.
	geomAssertSliceEqual(t, geomCollect((Region{1, 2, 0, 3}).ColumnRange()), []int{})
	geomAssertSliceEqual(t, geomCollect((Region{1, 2, 3, 0}).LineRange()), []int{})

	t.Run("center", func(t *testing.T) {
		cases := []struct {
			region Region
			cx, cy float64
		}{
			{Region{10, 10, 20, 30}, 20.0, 25.0},
			{Region{3, 4, 5, 6}, 5.5, 7.0},
			{Region{0, 0, 1, 1}, 0.5, 0.5},
			{Region{0, 0, 0, 0}, 0.0, 0.0},
		}
		for _, c := range cases {
			cx, cy := c.region.Center()
			geomAssertEqual(t, cx, c.cx)
			geomAssertEqual(t, cy, c.cy)
		}
	})

	t.Run("is_zero", func(t *testing.T) {
		geomAssertEqual(t, (Region{3, 4, 0, 0}).IsZero(), true)
		geomAssertEqual(t, (Region{3, 4, 5, 6}).IsZero(), false)
		geomAssertEqual(t, (Region{3, 4, 5, 6}).IsEmpty(), false)
		geomAssertEqual(t, (Region{3, 4, 5, 0}).IsZero(), true)
	})

	t.Run("string", func(t *testing.T) {
		geomAssertEqual(t, (Region{4, 5, 20, 10}).String(), "Region(x=4, y=5, width=20, height=10)")
	})

	t.Run("comparable", func(t *testing.T) {
		seen := map[Region]int{{1, 2, 3, 4}: 7}
		geomAssertEqual(t, seen[Region{1, 2, 3, 4}], 7)
	})
}

func TestRegionOperators(t *testing.T) {
	t.Run("add_sub", func(t *testing.T) {
		geomAssertEqual(t, Region{1, 2, 3, 4}.Add(Offset{10, 20}), Region{11, 22, 3, 4})
		geomAssertEqual(t, Region{11, 22, 3, 4}.Sub(Offset{10, 20}), Region{1, 2, 3, 4})
	})

	t.Run("translate", func(t *testing.T) {
		cases := []struct {
			region Region
			offset Offset
			want   Region
		}{
			{Region{1, 2, 3, 4}, Offset{10, 20}, Region{11, 22, 3, 4}},
			{Region{1, 2, 3, 4}, Offset{0, 20}, Region{1, 22, 3, 4}},
			{Region{1, 2, 3, 4}, Offset{-1, -2}, Region{0, 0, 3, 4}},
			{Region{5, 5, 5, 5}, Offset{0, 0}, Region{5, 5, 5, 5}},
		}
		for _, c := range cases {
			geomAssertEqual(t, c.region.Translate(c.offset), c.want)
			geomAssertEqual(t, c.region.Add(c.offset), c.want)
		}
	})

	t.Run("at_offset", func(t *testing.T) {
		geomAssertEqual(t, (Region{10, 10, 30, 40}).AtOffset(Offset{0, 0}), Region{0, 0, 30, 40})
		geomAssertEqual(t, (Region{10, 10, 30, 40}).AtOffset(Offset{-15, 30}), Region{-15, 30, 30, 40})
	})

	t.Run("crop_size", func(t *testing.T) {
		geomAssertEqual(t, (Region{10, 20, 100, 200}).CropSize(Size{50, 40}), Region{10, 20, 50, 40})
		geomAssertEqual(t, (Region{10, 20, 100, 200}).CropSize(Size{500, 40}), Region{10, 20, 100, 40})
		geomAssertEqual(t, (Region{10, 20, 100, 200}).CropSize(Size{0, 0}), Region{10, 20, 0, 0})
	})

	t.Run("expand", func(t *testing.T) {
		geomAssertEqual(t, (Region{50, 10, 10, 5}).Expand(Size{2, 3}), Region{48, 7, 14, 11})
		geomAssertEqual(t, (Region{50, 10, 10, 5}).Expand(Size{0, 0}), Region{50, 10, 10, 5})
		geomAssertEqual(t, (Region{0, 0, 10, 10}).Expand(Size{-1, -1}), Region{1, 1, 8, 8})
	})

	t.Run("reset_offset", func(t *testing.T) {
		geomAssertEqual(t, (Region{5, 10, 20, 30}).ResetOffset(), Region{0, 0, 20, 30})
	})
}

func TestRegionGetScrollToVisible(t *testing.T) {
	t.Run("python_suite", func(t *testing.T) {
		cases := []struct {
			window, region Region
			want           Offset
		}{
			{Region{0, 0, 200, 100}, Region{0, 0, 200, 100}, Offset{0, 0}},
			{Region{0, 0, 200, 100}, Region{0, -100, 10, 10}, Offset{0, -100}},
			{Region{10, 15, 20, 10}, Region{0, 0, 50, 50}, Offset{-10, -15}},
		}
		for _, c := range cases {
			scroll := c.window.GetScrollToVisible(c.region, false)
			geomAssertEqual(t, scroll, c.want)
			if !c.region.Overlaps(c.window.Add(scroll)) {
				t.Errorf("region %v does not overlap scrolled window %v (scroll %v)", c.region, c.window.Add(scroll), scroll)
			}
		}
	})

	t.Run("top", func(t *testing.T) {
		window := Region{0, 0, 10, 10}
		region := Region{2, 5, 3, 3}
		geomAssertEqual(t, window.GetScrollToVisible(region, false), Offset{0, 0})
		geomAssertEqual(t, window.GetScrollToVisible(region, true), Offset{0, 5})
		// Method expression form mirrors Python's classmethod call Style.
		geomAssertEqual(t, Region.GetScrollToVisible(window, region, true), Offset{0, 5})
	})

	t.Run("oracle_vectors", func(t *testing.T) {
		cases := []struct {
			window, region Region
			top            bool
			want           Offset
		}{
			{Region{-3, 1, 2, 13}, Region{3, -2, 3, 1}, false, Offset{6, -3}},
			{Region{5, 5, 6, 6}, Region{-9, -5, 4, 10}, false, Offset{-14, -10}},
			{Region{0, -1, 1, 15}, Region{3, 14, 2, 12}, true, Offset{3, 15}},
			{Region{-3, 2, 12, 8}, Region{-7, -9, 2, 4}, true, Offset{-4, -11}},
			{Region{-3, 1, 15, 7}, Region{8, 5, 8, 15}, true, Offset{4, 4}},
			{Region{1, 2, 9, 13}, Region{5, -4, 10, 0}, false, Offset{4, -6}},
			{Region{5, 3, 11, 9}, Region{10, 15, 15, 13}, false, Offset{5, 12}},
			{Region{5, -3, 14, 13}, Region{10, -5, 2, 15}, false, Offset{0, -2}},
			{Region{-1, 2, 6, 9}, Region{2, -8, 14, 12}, false, Offset{3, -10}},
			{Region{-3, 0, 10, 2}, Region{10, 1, 0, 11}, true, Offset{3, 1}},
			{Region{3, 5, 9, 12}, Region{-9, 10, 9, 15}, true, Offset{-12, 5}},
			{Region{5, 4, 3, 3}, Region{7, 4, 12, 14}, true, Offset{2, 0}},
			{Region{-3, -1, 8, 4}, Region{-10, -2, 11, 8}, false, Offset{-7, -1}},
			{Region{3, -3, 2, 10}, Region{-8, 6, 11, 2}, true, Offset{-11, 9}},
			{Region{3, -3, 13, 9}, Region{2, -8, 12, 0}, false, Offset{-1, -5}},
			{Region{1, 4, 1, 13}, Region{7, 0, 13, 11}, true, Offset{6, -4}},
			// Region below the window: the second candidate is closer.
			{Region{0, 0, 10, 10}, Region{0, 12, 10, 3}, false, Offset{0, 5}},
		}
		for _, c := range cases {
			got := c.window.GetScrollToVisible(c.region, c.top)
			if got != c.want {
				t.Errorf("GetScrollToVisible(%v, %v, %v) = %v, want %v", c.window, c.region, c.top, got, c.want)
			}
		}
	})
}

func TestRegionOverlaps(t *testing.T) {
	t.Run("python_suite", func(t *testing.T) {
		cases := []struct {
			a, b Region
			want bool
		}{
			{Region{10, 10, 30, 20}, Region{0, 0, 20, 20}, true},
			{Region{10, 10, 5, 5}, Region{15, 15, 20, 20}, false},
			{Region{10, 10, 5, 5}, Region{0, 0, 50, 10}, false},
			{Region{10, 10, 5, 5}, Region{0, 0, 50, 11}, true},
			{Region{10, 10, 5, 5}, Region{0, 15, 50, 10}, false},
			{Region{10, 10, 5, 5}, Region{0, 14, 50, 10}, true},
			// Zero-area quirks preserved from Python.
			{Region{10, 10, 0, 0}, Region{5, 5, 10, 10}, true},
			{Region{4, 2, 0, 3}, Region{-3, -3, 11, 7}, true},
			{Region{5, -5, 9, 8}, Region{2, 2, 0, 1}, false},
		}
		for _, c := range cases {
			geomAssertEqual(t, c.a.Overlaps(c.b), c.want)
		}
	})

	t.Run("oracle_vectors", func(t *testing.T) {
		cases := []struct {
			a, b Region
			want bool
		}{
			{Region{-2, -1, 10, 2}, Region{8, -3, 6, 6}, false},
			{Region{9, 3, 8, 0}, Region{-2, 3, 12, 10}, false},
			{Region{5, -2, 4, 6}, Region{0, 9, 0, 11}, false},
			{Region{3, 0, 8, 1}, Region{4, 1, 2, 5}, false},
			{Region{0, -5, 9, 5}, Region{10, -5, 1, 5}, false},
			{Region{4, 2, 0, 3}, Region{-3, -3, 11, 7}, true},
			{Region{-3, -1, 2, 10}, Region{10, 0, 4, 8}, false},
			{Region{8, 1, 8, 12}, Region{1, 4, 6, 10}, false},
			{Region{6, 9, 8, 7}, Region{-2, 2, 3, 1}, false},
			{Region{5, -5, 9, 8}, Region{2, 2, 0, 1}, false},
			{Region{-4, 2, 1, 0}, Region{5, -3, 8, 3}, false},
			{Region{3, 10, 3, 8}, Region{-1, 10, 3, 12}, false},
			{Region{10, 8, 3, 1}, Region{-2, 8, 5, 6}, false},
			{Region{8, 9, 11, 0}, Region{-2, -4, 6, 11}, false},
			{Region{5, -2, 3, 3}, Region{1, 9, 2, 6}, false},
		}
		for _, c := range cases {
			if got := c.a.Overlaps(c.b); got != c.want {
				t.Errorf("(%v).Overlaps(%v) = %v, want %v", c.a, c.b, got, c.want)
			}
		}
	})
}

func TestRegionContains(t *testing.T) {
	region := Region{10, 10, 20, 30}
	geomAssertEqual(t, region.Contains(10, 10), true)
	geomAssertEqual(t, region.Contains(29, 39), true)
	geomAssertEqual(t, region.Contains(30, 40), false)
	geomAssertEqual(t, region.Contains(9, 10), false)
	geomAssertEqual(t, region.Contains(10, 9), false)
	geomAssertEqual(t, region.Contains(29, 40), false)

	geomAssertEqual(t, region.ContainsPoint(Offset{10, 10}), true)
	geomAssertEqual(t, region.ContainsPoint(Offset{29, 39}), true)
	geomAssertEqual(t, region.ContainsPoint(Offset{30, 40}), false)
	geomAssertEqual(t, region.ContainsPoint(Offset{9, 10}), false)

	// A region with no area contains no points.
	empty := Region{0, 0, 0, 0}
	geomAssertEqual(t, empty.Contains(0, 0), false)
	geomAssertEqual(t, empty.ContainsPoint(Offset{0, 0}), false)

	t.Run("contains_region", func(t *testing.T) {
		cases := []struct {
			a, b Region
			want bool
		}{
			{Region{10, 10, 20, 30}, Region{10, 10, 5, 5}, true},
			{Region{10, 10, 20, 30}, Region{10, 9, 5, 5}, false},
			{Region{10, 10, 20, 30}, Region{9, 10, 5, 5}, false},
			{Region{10, 10, 20, 30}, Region{10, 10, 20, 30}, true},
			{Region{10, 10, 20, 30}, Region{10, 10, 21, 30}, false},
			{Region{10, 10, 20, 30}, Region{10, 10, 20, 31}, false},
			{Region{10, 10, 20, 30}, Region{10, 10, 0, 0}, true},
			{Region{0, 0, 0, 0}, Region{0, 0, 0, 0}, true},
			{Region{10, 10, 20, 30}, Region{5, 10, 20, 30}, false},
		}
		for _, c := range cases {
			geomAssertEqual(t, c.a.ContainsRegion(c.b), c.want)
		}
	})
}

func TestRegionClip(t *testing.T) {
	cases := []struct {
		region Region
		width  int
		height int
		want   Region
	}{
		{Region{10, 10, 20, 30}, 20, 25, Region{10, 10, 10, 15}},
		{Region{0, 3, 7, 3}, 1, 7, Region{0, 3, 1, 3}},
		{Region{-2, -4, 10, 8}, 0, 1, Region{0, 0, 0, 1}},
		{Region{2, 0, 6, 7}, 7, 3, Region{2, 0, 5, 3}},
		{Region{7, -4, 2, 6}, 0, 6, Region{0, 0, 0, 2}},
		{Region{3, 9, 4, 6}, 8, 10, Region{3, 9, 4, 1}},
		{Region{10, -1, 3, 4}, 3, 0, Region{3, 0, 0, 0}},
		{Region{-4, 5, 0, 0}, 9, 7, Region{0, 5, 0, 0}},
		{Region{0, -4, 8, 1}, 2, 1, Region{0, 0, 2, 0}},
		{Region{-3, 2, 6, 1}, 9, 3, Region{0, 2, 3, 1}},
		{Region{-4, -3, 6, 10}, 9, 9, Region{0, 0, 2, 7}},
	}
	for _, c := range cases {
		if got := c.region.Clip(c.width, c.height); got != c.want {
			t.Errorf("(%v).Clip(%d, %d) = %v, want %v", c.region, c.width, c.height, got, c.want)
		}
	}
}

func TestRegionGrowShrink(t *testing.T) {
	margin := Spacing{1, 2, 3, 4}
	region := Region{10, 10, 50, 50}
	geomAssertEqual(t, region.Grow(margin), Region{6, 9, 56, 54})
	geomAssertEqual(t, region.Shrink(margin), Region{14, 11, 44, 46})
	geomAssertEqual(t, region.Grow(NullSpacing), region)
	geomAssertEqual(t, region.Shrink(NullSpacing), region)

	cases := []struct {
		region Region
		margin Spacing
		grown  Region
		shrunk Region
	}{
		{Region{7, -5, 4, 11}, Spacing{4, 2, 3, 0}, Region{7, -9, 6, 18}, Region{7, -1, 2, 4}},
		{Region{-1, -5, 12, 12}, Spacing{4, 2, -2, -3}, Region{2, -9, 11, 14}, Region{-4, -1, 13, 10}},
		{Region{6, 9, 5, 10}, Spacing{3, 2, 2, 0}, Region{6, 6, 7, 15}, Region{6, 12, 3, 5}},
		{Region{9, 5, 12, 12}, Spacing{0, -1, 3, -3}, Region{12, 5, 8, 15}, Region{6, 5, 16, 9}},
		{Region{8, 7, 8, 4}, Spacing{-1, 5, 3, 2}, Region{6, 8, 15, 6}, Region{10, 6, 1, 2}},
		{Region{-3, 4, 1, 4}, Spacing{5, 2, -3, 3}, Region{-6, -1, 6, 6}, Region{0, 9, 0, 2}},
		{Region{-4, 7, 4, 1}, Spacing{4, 2, 0, 4}, Region{-8, 3, 10, 5}, Region{0, 11, 0, 0}},
		{Region{3, 9, 9, 9}, Spacing{2, 0, 4, 5}, Region{-2, 7, 14, 15}, Region{8, 11, 4, 3}},
		{Region{3, 5, 0, 2}, Spacing{-2, -3, 3, 4}, Region{-1, 7, 1, 3}, Region{7, 3, 0, 1}},
		{Region{-1, 10, 8, 0}, Spacing{4, 5, -1, 2}, Region{-3, 6, 15, 3}, Region{1, 14, 1, 0}},
	}
	for _, c := range cases {
		if got := c.region.Grow(c.margin); got != c.grown {
			t.Errorf("(%v).Grow(%v) = %v, want %v", c.region, c.margin, got, c.grown)
		}
		if got := c.region.Shrink(c.margin); got != c.shrunk {
			t.Errorf("(%v).Shrink(%v) = %v, want %v", c.region, c.margin, got, c.shrunk)
		}
	}
}

func TestRegionIntersection(t *testing.T) {
	cases := []struct {
		a, b Region
		want Region
	}{
		// Python test suite.
		{Region{0, 0, 100, 50}, Region{10, 10, 10, 10}, Region{10, 10, 10, 10}},
		{Region{10, 10, 30, 20}, Region{20, 15, 60, 40}, Region{20, 15, 20, 15}},
		{Region{10, 10, 20, 30}, Region{50, 50, 100, 200}, Region{50, 50, 0, 0}},
		// Oracle vectors.
		{Region{-2, -5, 11, 4}, Region{2, 2, 2, 11}, Region{2, 2, 2, 0}},
		{Region{-2, -3, 9, 6}, Region{-4, -5, 1, 3}, Region{-3, -3, 0, 1}},
		{Region{2, -5, 8, 3}, Region{8, 2, 7, 9}, Region{8, 2, 2, 0}},
		{Region{3, -5, 12, 12}, Region{0, 8, 5, 4}, Region{3, 8, 2, 0}},
		{Region{-1, 1, 12, 5}, Region{-2, -3, 6, 1}, Region{-1, -2, 5, 0}},
		{Region{6, 6, 9, 4}, Region{-4, 9, 8, 1}, Region{4, 9, 0, 1}},
		{Region{7, -3, 8, 4}, Region{6, 1, 11, 1}, Region{7, 1, 8, 0}},
		{Region{-4, 2, 12, 4}, Region{-3, 2, 1, 6}, Region{-3, 2, 1, 4}},
		{Region{3, 9, 10, 5}, Region{0, 6, 5, 3}, Region{3, 9, 2, 0}},
		{Region{3, -3, 9, 10}, Region{0, 2, 2, 7}, Region{2, 2, 0, 5}},
		{Region{7, 3, 10, 11}, Region{2, 5, 12, 12}, Region{7, 5, 7, 9}},
		{Region{-4, 2, 0, 12}, Region{5, 7, 4, 1}, Region{5, 7, 0, 1}},
		{Region{1, 5, 3, 10}, Region{10, 7, 10, 7}, Region{10, 7, 0, 7}},
		{Region{-1, 3, 2, 3}, Region{3, 8, 9, 6}, Region{3, 8, 0, 0}},
		{Region{6, 2, 2, 8}, Region{10, -3, 12, 0}, Region{10, -3, 0, 0}},
		// Identical and contained regions.
		{Region{1, 2, 3, 4}, Region{1, 2, 3, 4}, Region{1, 2, 3, 4}},
		{Region{0, 0, 10, 10}, Region{2, 2, 3, 3}, Region{2, 2, 3, 3}},
	}
	for _, c := range cases {
		if got := c.a.Intersection(c.b); got != c.want {
			t.Errorf("(%v).Intersection(%v) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestRegionUnion(t *testing.T) {
	cases := []struct {
		a, b Region
		want Region
	}{
		{Region{5, 5, 10, 10}, Region{20, 30, 10, 5}, Region{5, 5, 25, 30}},
		{Region{10, -2, 2, 1}, Region{9, 6, 8, 9}, Region{9, -2, 8, 17}},
		{Region{-5, 9, 8, 5}, Region{4, 6, 3, 6}, Region{-5, 6, 12, 8}},
		{Region{-4, -2, 8, 12}, Region{-2, 5, 11, 1}, Region{-4, -2, 13, 12}},
		{Region{1, 7, 2, 6}, Region{-1, 10, 2, 0}, Region{-1, 7, 4, 6}},
		{Region{0, -3, 5, 0}, Region{-2, -1, 3, 7}, Region{-2, -3, 7, 9}},
		{Region{8, 1, 10, 6}, Region{-4, -4, 2, 1}, Region{-4, -4, 22, 11}},
		{Region{9, -3, 2, 10}, Region{-4, 6, 7, 12}, Region{-4, -3, 15, 21}},
		{Region{1, 2, 3, 12}, Region{8, 5, 10, 2}, Region{1, 2, 17, 12}},
		{Region{-3, -5, 4, 5}, Region{7, 6, 12, 3}, Region{-3, -5, 22, 14}},
		{Region{-4, -4, 8, 1}, Region{-2, 2, 4, 3}, Region{-4, -4, 8, 9}},
		{Region{2, 2, 4, 4}, Region{2, 2, 4, 4}, Region{2, 2, 4, 4}},
	}
	for _, c := range cases {
		if got := c.a.Union(c.b); got != c.want {
			t.Errorf("(%v).Union(%v) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestRegionSplit(t *testing.T) {
	t.Run("python_suite", func(t *testing.T) {
		r := Region{10, 5, 22, 15}

		q0, q1, q2, q3 := r.Split(10, 5)
		geomAssertEqual(t, q0, Region{10, 5, 10, 5})
		geomAssertEqual(t, q1, Region{20, 5, 12, 5})
		geomAssertEqual(t, q2, Region{10, 10, 10, 10})
		geomAssertEqual(t, q3, Region{20, 10, 12, 10})

		q0, q1, q2, q3 = r.Split(-1, -1)
		geomAssertEqual(t, q0, Region{10, 5, 21, 14})
		geomAssertEqual(t, q1, Region{31, 5, 1, 14})
		geomAssertEqual(t, q2, Region{10, 19, 21, 1})
		geomAssertEqual(t, q3, Region{31, 19, 1, 1})
	})

	t.Run("oracle_vectors", func(t *testing.T) {
		cases := []struct {
			region     Region
			cutX, cutY int
			a, b, c, d Region
		}{
			{Region{0, 8, 1, 11}, -6, 1, Region{0, 8, -5, 1}, Region{-5, 8, 6, 1}, Region{0, 9, -5, 10}, Region{-5, 9, 6, 10}},
			{Region{2, -3, 10, 0}, 6, 2, Region{2, -3, 6, 2}, Region{8, -3, 4, 2}, Region{2, -1, 6, -2}, Region{8, -1, 4, -2}},
			{Region{4, -1, 10, 12}, -1, 2, Region{4, -1, 9, 2}, Region{13, -1, 1, 2}, Region{4, 1, 9, 10}, Region{13, 1, 1, 10}},
			{Region{6, -1, 8, 5}, 6, -7, Region{6, -1, 6, -2}, Region{12, -1, 2, -2}, Region{6, -3, 6, 7}, Region{12, -3, 2, 7}},
			{Region{0, 7, 6, 0}, -6, 4, Region{0, 7, 0, 4}, Region{0, 7, 6, 4}, Region{0, 11, 0, -4}, Region{0, 11, 6, -4}},
			{Region{-5, 6, 7, 11}, 4, -1, Region{-5, 6, 4, 10}, Region{-1, 6, 3, 10}, Region{-5, 16, 4, 1}, Region{-1, 16, 3, 1}},
			{Region{8, -5, 2, 8}, 0, 6, Region{8, -5, 0, 6}, Region{8, -5, 2, 6}, Region{8, 1, 0, 2}, Region{8, 1, 2, 2}},
			{Region{-1, 5, 8, 1}, 7, 1, Region{-1, 5, 7, 1}, Region{6, 5, 1, 1}, Region{-1, 6, 7, 0}, Region{6, 6, 1, 0}},
		}
		for _, tc := range cases {
			a, b, c, d := tc.region.Split(tc.cutX, tc.cutY)
			if a != tc.a || b != tc.b || c != tc.c || d != tc.d {
				t.Errorf("(%v).Split(%d, %d) = (%v, %v, %v, %v), want (%v, %v, %v, %v)",
					tc.region, tc.cutX, tc.cutY, a, b, c, d, tc.a, tc.b, tc.c, tc.d)
			}
		}
	})

	t.Run("split_vertical", func(t *testing.T) {
		r := Region{10, 5, 22, 15}
		a, b := r.SplitVertical(10)
		geomAssertEqual(t, a, Region{10, 5, 10, 15})
		geomAssertEqual(t, b, Region{20, 5, 12, 15})
		a, b = r.SplitVertical(-1)
		geomAssertEqual(t, a, Region{10, 5, 21, 15})
		geomAssertEqual(t, b, Region{31, 5, 1, 15})

		cases := []struct {
			region Region
			cut    int
			a, b   Region
		}{
			{Region{2, 5, 1, 4}, 6, Region{2, 5, 6, 4}, Region{8, 5, -5, 4}},
			{Region{2, 1, 5, 4}, 2, Region{2, 1, 2, 4}, Region{4, 1, 3, 4}},
			{Region{-4, -3, 3, 8}, -4, Region{-4, -3, -1, 8}, Region{-5, -3, 4, 8}},
			{Region{-5, 1, 4, 9}, -3, Region{-5, 1, 1, 9}, Region{-4, 1, 3, 9}},
			{Region{-3, 5, 1, 5}, 7, Region{-3, 5, 7, 5}, Region{4, 5, -6, 5}},
			{Region{-1, -1, 12, 7}, 5, Region{-1, -1, 5, 7}, Region{4, -1, 7, 7}},
		}
		for _, c := range cases {
			a, b := c.region.SplitVertical(c.cut)
			if a != c.a || b != c.b {
				t.Errorf("(%v).SplitVertical(%d) = (%v, %v), want (%v, %v)", c.region, c.cut, a, b, c.a, c.b)
			}
		}
	})

	t.Run("split_horizontal", func(t *testing.T) {
		r := Region{10, 5, 22, 15}
		a, b := r.SplitHorizontal(5)
		geomAssertEqual(t, a, Region{10, 5, 22, 5})
		geomAssertEqual(t, b, Region{10, 10, 22, 10})
		a, b = r.SplitHorizontal(-1)
		geomAssertEqual(t, a, Region{10, 5, 22, 14})
		geomAssertEqual(t, b, Region{10, 19, 22, 1})

		cases := []struct {
			region Region
			cut    int
			a, b   Region
		}{
			{Region{2, 5, 1, 4}, 6, Region{2, 5, 1, 6}, Region{2, 11, 1, -2}},
			{Region{2, 1, 5, 4}, 2, Region{2, 1, 5, 2}, Region{2, 3, 5, 2}},
			{Region{-4, -3, 3, 8}, -4, Region{-4, -3, 3, 4}, Region{-4, 1, 3, 4}},
			{Region{-5, 1, 4, 9}, -3, Region{-5, 1, 4, 6}, Region{-5, 7, 4, 3}},
			{Region{-3, 5, 1, 5}, 7, Region{-3, 5, 1, 7}, Region{-3, 12, 1, -2}},
			{Region{-1, -1, 12, 7}, 5, Region{-1, -1, 12, 5}, Region{-1, 4, 12, 2}},
		}
		for _, c := range cases {
			a, b := c.region.SplitHorizontal(c.cut)
			if a != c.a || b != c.b {
				t.Errorf("(%v).SplitHorizontal(%d) = (%v, %v), want (%v, %v)", c.region, c.cut, a, b, c.a, c.b)
			}
		}
	})
}

func TestRegionTranslateInside(t *testing.T) {
	cases := []struct {
		region    Region
		container Region
		xAxis     bool
		yAxis     bool
		want      Region
	}{
		// Python test suite.
		{Region{10, 20, 10, 20}, Region{0, 0, 30, 25}, true, true, Region{10, 5, 10, 20}},
		{Region{10, 10, 20, 5}, Region{0, 0, 100, 100}, true, true, Region{10, 10, 20, 5}},
		// Oracle vectors.
		{Region{5, 3, 3, 10}, Region{5, 2, 4, 6}, true, false, Region{5, 3, 3, 10}},
		{Region{9, 5, 12, 1}, Region{-5, 9, 9, 9}, true, true, Region{-5, 9, 12, 1}},
		{Region{1, 3, 2, 5}, Region{-3, 2, 5, 4}, true, false, Region{0, 3, 2, 5}},
		{Region{4, -5, 10, 8}, Region{4, -2, 2, 4}, true, true, Region{4, -2, 10, 8}},
		{Region{-1, 3, 4, 9}, Region{1, 5, 3, 10}, false, false, Region{-1, 3, 4, 9}},
		{Region{3, -4, 1, 10}, Region{8, 3, 0, 0}, false, true, Region{3, 3, 1, 10}},
		{Region{3, 0, 11, 7}, Region{8, -5, 1, 1}, true, true, Region{8, -5, 11, 7}},
		{Region{6, -1, 6, 2}, Region{-4, 4, 5, 12}, true, false, Region{-4, -1, 6, 2}},
		{Region{1, 2, 10, 1}, Region{6, 8, 9, 11}, true, true, Region{6, 8, 10, 1}},
		{Region{0, 0, 6, 0}, Region{0, 5, 12, 6}, true, false, Region{0, 0, 6, 0}},
	}
	for _, c := range cases {
		if got := c.region.TranslateInside(c.container, c.xAxis, c.yAxis); got != c.want {
			t.Errorf("(%v).TranslateInside(%v, %v, %v) = %v, want %v",
				c.region, c.container, c.xAxis, c.yAxis, got, c.want)
		}
	}
}

func TestRegionInflect(t *testing.T) {
	t.Run("python_suite", func(t *testing.T) {
		geomAssertEqual(t, (Region{0, 0, 1, 1}).InflectDefault(NullSpacing), Region{1, 1, 1, 1})
		geomAssertEqual(t, (Region{0, 0, 1, 1}).InflectDefault(SpacingAll(1)), Region{2, 2, 1, 1})
		geomAssertEqual(t, (Region{10, 10, 30, 20}).InflectDefault(SpacingAll(2)), Region{42, 32, 30, 20})
		geomAssertEqual(t, (Region{10, 10, 30, 20}).Inflect(1, -1, SpacingAll(2)), Region{42, -12, 30, 20})
		geomAssertEqual(t, (Region{10, 10, 30, 20}).Inflect(-1, 1, SpacingAll(2)), Region{-22, 32, 30, 20})
		geomAssertEqual(t, (Region{10, 10, 30, 20}).Inflect(0, 0, SpacingAll(2)), Region{10, 10, 30, 20})
	})

	cases := []struct {
		region       Region
		xAxis, yAxis int
		margin       Spacing
		want         Region
	}{
		{Region{6, 2, 9, 0}, 1, 0, Spacing{3, 2, 0, 2}, Region{17, 2, 9, 0}},
		{Region{2, -3, 4, 4}, -1, 1, Spacing{1, 3, 2, 3}, Region{-5, 3, 4, 4}},
		{Region{-5, 10, 10, 2}, 1, 1, Spacing{1, 0, 2, 1}, Region{6, 14, 10, 2}},
		{Region{1, 4, 7, 7}, 0, 1, Spacing{1, 2, 0, 0}, Region{1, 12, 7, 7}},
		{Region{3, 1, 8, 1}, -1, 1, Spacing{3, 3, 3, 0}, Region{-8, 5, 8, 1}},
		{Region{8, 8, 8, 5}, -1, -1, Spacing{1, 3, 1, 1}, Region{-3, 2, 8, 5}},
		{Region{-4, 2, 3, 1}, 1, 0, Spacing{3, 0, 0, 3}, Region{2, 2, 3, 1}},
		{Region{-5, -4, 3, 11}, -1, 0, Spacing{3, 2, 1, 2}, Region{-10, -4, 3, 11}},
		{Region{5, 1, 8, 0}, 0, -1, Spacing{2, 1, 3, 1}, Region{5, -2, 8, 0}},
		{Region{8, 7, 8, 3}, 0, -1, Spacing{3, 0, 3, 0}, Region{8, 1, 8, 3}},
	}
	for _, c := range cases {
		if got := c.region.Inflect(c.xAxis, c.yAxis, c.margin); got != c.want {
			t.Errorf("(%v).Inflect(%d, %d, %v) = %v, want %v",
				c.region, c.xAxis, c.yAxis, c.margin, got, c.want)
		}
	}
}

func TestRegionConstrain(t *testing.T) {
	t.Run("python_suite", func(t *testing.T) {
		cases := []struct {
			constrainX, constrainY ConstrainAxis
			margin                 Spacing
			region, container      Region
			want                   Region
		}{
			{
				ConstrainNone, ConstrainNone, NullSpacing,
				Region{0, 0, 10, 10}, Region{0, 0, 100, 100}, Region{0, 0, 10, 10},
			},
			{
				ConstrainInside, ConstrainInside, SpacingAll(1),
				Region{-5, -5, 10, 10}, Region{0, 0, 100, 100}, Region{1, 1, 10, 10},
			},
			{
				ConstrainInside, ConstrainInside, SpacingAll(1),
				Region{95, 95, 10, 10}, Region{0, 0, 100, 100}, Region{89, 89, 10, 10},
			},
			{
				ConstrainInside, ConstrainInflect, SpacingAll(1),
				Region{-5, -5, 10, 10}, Region{0, 0, 100, 100}, Region{1, 6, 10, 10},
			},
		}
		for _, c := range cases {
			if got := c.region.Constrain(c.constrainX, c.constrainY, c.margin, c.container); got != c.want {
				t.Errorf("(%v).Constrain(%q, %q, %v, %v) = %v, want %v",
					c.region, c.constrainX, c.constrainY, c.margin, c.container, got, c.want)
			}
		}
	})

	t.Run("oracle_vectors", func(t *testing.T) {
		cases := []struct {
			region    Region
			container Region
			margin    Spacing
			cx, cy    ConstrainAxis
			want      Region
		}{
			{Region{0, -2, 6, 0}, Region{10, 2, 3, 7}, Spacing{2, 2, 1, 1}, ConstrainNone, ConstrainInflect, Region{0, 4, 6, 0}},
			{Region{1, 7, 5, 4}, Region{-3, 3, 5, 10}, Spacing{3, 2, 0, 0}, ConstrainInside, ConstrainNone, Region{-3, 7, 5, 4}},
			{Region{3, -4, 1, 9}, Region{8, 6, 11, 12}, Spacing{2, 3, 0, 3}, ConstrainInflect, ConstrainNone, Region{11, -4, 1, 9}},
			{Region{3, -4, 11, 6}, Region{-5, 1, 5, 6}, Spacing{0, 2, 2, 0}, ConstrainInflect, ConstrainInside, Region{-5, 1, 11, 6}},
			{Region{4, 8, 5, 6}, Region{4, -1, 3, 6}, Spacing{3, 1, 2, 3}, ConstrainInflect, ConstrainNone, Region{7, 8, 5, 6}},
			{Region{4, 4, 3, 6}, Region{5, 9, 7, 7}, Spacing{1, 3, 1, 0}, ConstrainInside, ConstrainInflect, Region{5, 10, 3, 6}},
			{Region{5, -3, 12, 3}, Region{4, 2, 12, 3}, Spacing{1, 0, 0, 1}, ConstrainInside, ConstrainInflect, Region{5, 3, 12, 3}},
			{Region{-3, 9, 6, 10}, Region{1, 7, 7, 6}, Spacing{1, 1, 0, 0}, ConstrainInside, ConstrainNone, Region{1, 9, 6, 10}},
			{Region{0, 9, 0, 8}, Region{2, -2, 7, 2}, Spacing{3, 2, 3, 3}, ConstrainInflect, ConstrainInside, Region{5, 1, 0, 8}},
			{Region{0, 10, 7, 4}, Region{2, 3, 12, 12}, Spacing{3, 1, 2, 3}, ConstrainNone, ConstrainInflect, Region{0, 6, 7, 4}},
			{Region{4, 2, 4, 5}, Region{5, -3, 2, 2}, Spacing{1, 3, 1, 1}, ConstrainNone, ConstrainInside, Region{4, -2, 4, 5}},
			{Region{8, 5, 8, 7}, Region{8, -4, 3, 6}, Spacing{3, 0, 3, 3}, ConstrainNone, ConstrainInside, Region{8, -1, 8, 7}},
			{Region{4, 7, 6, 8}, Region{2, 10, 3, 4}, Spacing{3, 3, 0, 3}, ConstrainInside, ConstrainInflect, Region{5, 13, 6, 8}},
			{Region{7, 0, 7, 2}, Region{-5, 7, 9, 9}, Spacing{0, 0, 3, 1}, ConstrainInside, ConstrainNone, Region{-3, 0, 7, 2}},
			{Region{-4, 3, 6, 5}, Region{1, 9, 5, 5}, Spacing{3, 2, 3, 2}, ConstrainNone, ConstrainInside, Region{-4, 12, 6, 5}},
			{Region{-5, -4, 5, 3}, Region{-3, -4, 12, 0}, Spacing{1, 1, 0, 1}, ConstrainNone, ConstrainNone, Region{-5, -4, 5, 3}},
			// Span overflows the far edge: compareSpan returns +1 and the region inflects negatively.
			{Region{12, 0, 5, 5}, Region{0, 0, 10, 10}, NullSpacing, ConstrainInflect, ConstrainNone, Region{5, 0, 5, 5}},
			// Span already fits: compareSpan returns 0, so no inflection is applied.
			{Region{2, 2, 3, 3}, Region{0, 0, 10, 10}, NullSpacing, ConstrainInflect, ConstrainInflect, Region{2, 2, 3, 3}},
		}
		for _, c := range cases {
			got := c.region.Constrain(c.cx, c.cy, c.margin, c.container)
			if got != c.want {
				t.Errorf("(%v).Constrain(%q, %q, %v, %v) = %v, want %v",
					c.region, c.cx, c.cy, c.margin, c.container, got, c.want)
			}
		}
	})

	t.Run("raw_string_axis_values", func(t *testing.T) {
		// Untyped string constants convert to ConstrainAxis.
		r := Region{-5, -5, 10, 10}.Constrain("inside", "inflect", SpacingAll(1), Region{0, 0, 100, 100})
		geomAssertEqual(t, r, Region{1, 6, 10, 10})
	})
}

func TestRegionGetSpacingBetween(t *testing.T) {
	cases := []struct {
		r1, r2 Region
		want   Spacing
	}{
		{Region{0, 0, 100, 80}, Region{0, 0, 100, 80}, Spacing{0, 0, 0, 0}},
		{Region{0, 0, 100, 80}, Region{10, 10, 10, 10}, Spacing{10, 80, 60, 10}},
		{Region{-1, -5, 12, 9}, Region{3, 8, 8, 5}, Spacing{13, 0, -9, 4}},
		{Region{6, -1, 6, 0}, Region{4, 6, 5, 11}, Spacing{7, 3, -18, -2}},
		{Region{-5, 6, 8, 12}, Region{-5, 4, 1, 6}, Spacing{-2, 7, 8, 0}},
		{Region{0, 5, 7, 1}, Region{1, 7, 10, 10}, Spacing{2, -4, -11, 1}},
		{Region{-3, 1, 3, 11}, Region{6, 8, 12, 7}, Spacing{7, -18, -3, 9}},
		{Region{4, 0, 6, 0}, Region{3, -5, 12, 10}, Spacing{-5, -5, -5, -1}},
	}
	for _, c := range cases {
		if got := c.r1.GetSpacingBetween(c.r2); got != c.want {
			t.Errorf("(%v).GetSpacingBetween(%v) = %v, want %v", c.r1, c.r2, got, c.want)
		}
	}

	// Round trip for well-formed nesting.
	r1 := Region{0, 0, 100, 80}
	r2 := Region{10, 10, 10, 10}
	geomAssertEqual(t, r1.Shrink(r1.GetSpacingBetween(r2)), r2)
}

func TestSpacing(t *testing.T) {
	t.Run("bool", func(t *testing.T) {
		cases := []struct {
			spacing Spacing
			truthy  bool
		}{
			{Spacing{1, 0, 0, 0}, true},
			{Spacing{0, 1, 0, 0}, true},
			{Spacing{0, 0, 1, 0}, true},
			{Spacing{0, 0, 0, 1}, true},
			{Spacing{0, 0, 0, 0}, false},
		}
		for _, c := range cases {
			geomAssertEqual(t, !c.spacing.IsZero(), c.truthy)
			geomAssertEqual(t, !c.spacing.IsEmpty(), c.truthy)
		}
	})

	t.Run("dimensions", func(t *testing.T) {
		s := Spacing{2, 3, 4, 5}
		geomAssertEqual(t, s.Width(), 8)
		geomAssertEqual(t, s.Height(), 6)
		geomAssertEqual(t, s.MaxWidth(), 5)
		geomAssertEqual(t, s.MaxHeight(), 4)
		geomAssertEqual(t, Spacing{1, 5, 2, 4}.MaxWidth(), 5)
		geomAssertEqual(t, Spacing{1, 5, 7, 4}.MaxHeight(), 7)
		geomAssertEqual(t, Spacing{}.MaxWidth(), 0)
		geomAssertEqual(t, Spacing{}.MaxHeight(), 0)
	})

	t.Run("top_left_bottom_right_totals", func(t *testing.T) {
		s := Spacing{2, 3, 4, 5}
		x, y := s.TopLeft()
		geomAssertEqual(t, x, 5)
		geomAssertEqual(t, y, 2)
		x, y = s.BottomRight()
		geomAssertEqual(t, x, 3)
		geomAssertEqual(t, y, 4)
		h, v := s.Totals()
		geomAssertEqual(t, h, 8)
		geomAssertEqual(t, v, 6)
	})

	t.Run("css", func(t *testing.T) {
		cases := []struct {
			spacing Spacing
			want    string
		}{
			{Spacing{1, 1, 1, 1}, "1"},
			{Spacing{1, 2, 1, 2}, "1 2"},
			{Spacing{1, 2, 3, 4}, "1 2 3 4"},
			{Spacing{0, 1, 0, 1}, "0 1"},
			{Spacing{1, 2, 2, 1}, "1 2 2 1"},
			{Spacing{3, 4, 3, 4}, "3 4"},
			{Spacing{5, 5, 5, 5}, "5"},
			{Spacing{0, 0, 0, 0}, "0"},
		}
		for _, c := range cases {
			geomAssertEqual(t, c.spacing.CSS(), c.want)
		}
	})

	t.Run("unpack", func(t *testing.T) {
		cases := []struct {
			values []int
			want   Spacing
		}{
			{[]int{1}, Spacing{1, 1, 1, 1}},
			{[]int{1, 2}, Spacing{1, 2, 1, 2}},
			{[]int{1, 2, 3, 4}, Spacing{1, 2, 3, 4}},
			{[]int{0}, Spacing{0, 0, 0, 0}},
			{[]int{-1, 2}, Spacing{-1, 2, -1, 2}},
		}
		for _, c := range cases {
			got, err := SpacingUnpack(c.values...)
			if err != nil {
				t.Errorf("SpacingUnpack(%v) unexpected error: %v", c.values, err)
				continue
			}
			geomAssertEqual(t, got, c.want)
		}

		for _, count := range []int{0, 3, 5} {
			values := make([]int, count)
			if _, err := SpacingUnpack(values...); err == nil {
				t.Errorf("SpacingUnpack with %d values: expected error", count)
			} else if !strings.Contains(err.Error(), "1, 2 or 4 integers required for spacing properties") {
				t.Errorf("unexpected error message: %q", err.Error())
			}
		}
		if _, err := SpacingUnpack(); err == nil || err.Error() != "1, 2 or 4 integers required for spacing properties; 0 given" {
			t.Errorf("unexpected error for empty unpack: %v", err)
		}
	})

	t.Run("convenience_constructors", func(t *testing.T) {
		geomAssertEqual(t, SpacingVertical(2), Spacing{2, 0, 2, 0})
		geomAssertEqual(t, SpacingHorizontal(2), Spacing{0, 2, 0, 2})
		geomAssertEqual(t, SpacingAll(2), Spacing{2, 2, 2, 2})
		geomAssertEqual(t, SpacingAll(0), NullSpacing)
	})

	t.Run("add_sub", func(t *testing.T) {
		geomAssertEqual(t, Spacing{1, 2, 3, 4}.Add(Spacing{5, 6, 7, 8}), Spacing{6, 8, 10, 12})
		geomAssertEqual(t, Spacing{1, 2, 3, 4}.Sub(Spacing{5, 6, 7, 8}), Spacing{-4, -4, -4, -4})
		geomAssertEqual(t, Spacing{1, 2, 3, 4}.Add(NullSpacing), Spacing{1, 2, 3, 4})
		geomAssertEqual(t, Spacing{1, 2, 3, 4}.Sub(NullSpacing), Spacing{1, 2, 3, 4})
	})

	t.Run("grow_maximum", func(t *testing.T) {
		geomAssertEqual(t, Spacing{1, 5, 2, 3}.GrowMaximum(Spacing{4, 2, 6, 1}), Spacing{4, 5, 6, 3})
		geomAssertEqual(t, Spacing{}.GrowMaximum(Spacing{1, 2, 3, 4}), Spacing{1, 2, 3, 4})
		geomAssertEqual(t, Spacing{1, 2, 3, 4}.GrowMaximum(Spacing{}), Spacing{1, 2, 3, 4})
	})

	t.Run("string", func(t *testing.T) {
		geomAssertEqual(t, (Spacing{1, 2, 3, 4}).String(), "Spacing(top=1, right=2, bottom=3, left=4)")
	})

	t.Run("comparable", func(t *testing.T) {
		seen := map[Spacing]bool{{1, 2, 3, 4}: true}
		if !seen[Spacing{1, 2, 3, 4}] {
			t.Errorf("expected spacing to be usable as a map key")
		}
	})
}

func TestShape(t *testing.T) {
	t.Run("null", func(t *testing.T) {
		shapes := []Shape{NewShape(nil), NewShape([]Region{}), {}}
		for _, shape := range shapes {
			if !shape.IsZero() || !shape.IsEmpty() {
				t.Errorf("null shape should be falsy")
			}
			if shape.ContainsPoint(Offset{}) {
				t.Errorf("null shape should not contain any point")
			}
			if shape.Overlaps(Region{0, 0, 100, 100}) {
				t.Errorf("null shape should not overlap any region")
			}
			geomAssertEqual(t, shape.Bounds(), NullRegion)
			geomAssertEqual(t, shape.Area(), 0)
			geomAssertEqual(t, len(shape.Regions()), 0)
			geomAssertEqual(t, shape.Draw(Size{3, 2}), "...\n...")
			geomAssertEqual(t, shape.Draw(Size{0, 0}), "")
		}
	})

	t.Run("contains_point_simple", func(t *testing.T) {
		shape := NewShape([]Region{{10, 10, 5, 5}})
		cases := []struct {
			point Offset
			want  bool
		}{
			{Offset{0, 0}, false},
			{Offset{10, 0}, false},
			{Offset{10, 1}, false},
			{Offset{10, 10}, true},
			{Offset{14, 10}, true},
			{Offset{14, 14}, true},
			{Offset{15, 10}, false},
			{Offset{10, 15}, false},
			{Offset{9, 10}, false},
		}
		for _, c := range cases {
			if got := shape.ContainsPoint(c.point); got != c.want {
				t.Errorf("ContainsPoint(%v) = %v, want %v", c.point, got, c.want)
			}
		}
	})

	t.Run("multi_region_grid_snapshot", func(t *testing.T) {
		shape := NewShape([]Region{
			{2, 2, 4, 4},
			{3, 5, 5, 3},
		})
		expected := strings.Join([]string{
			"..........",
			"..........",
			"..XXXX....",
			"..XXXX....",
			"..XXXX....",
			"..XXXXXX..",
			"...XXXXX..",
			"...XXXXX..",
			"..........",
			"..........",
		}, "\n")
		geomAssertEqual(t, geomBuildGridSnapshot(shape), expected)
		geomAssertEqual(t, shape.Draw(Size{11, 10}), strings.Join([]string{
			"...........",
			"...........",
			"..XXXX.....",
			"..XXXX.....",
			"..XXXX.....",
			"..XXXXXX...",
			"...XXXXX...",
			"...XXXXX...",
			"...........",
			"...........",
		}, "\n"))
		geomAssertEqual(t, shape.Bounds(), Region{2, 2, 6, 6})
		geomAssertEqual(t, shape.Area(), 16+15)
		geomAssertEqual(t, shape.Overlaps(Region{7, 5, 1, 1}), true)
		geomAssertEqual(t, shape.Overlaps(Region{8, 5, 1, 1}), false)
		geomAssertEqual(t, shape.Overlaps(Region{7, 2, 1, 1}), false)
	})

	t.Run("selection_bounds_contains_point", func(t *testing.T) {
		shape := ShapeSelectionBounds(
			Region{0, 0, 10, 8},
			Offset{4, 1},
			Offset{6, 4},
		)
		expected := strings.Join([]string{
			"............",
			"....XXXXXX..",
			"XXXXXXXXXX..",
			"XXXXXXXXXX..",
			"XXXXXX......",
			"............",
			"............",
		}, "\n")
		geomAssertEqual(t, geomBuildGridSnapshot(shape), expected)
		geomAssertEqual(t, shape.Draw(Size{12, 7}), expected)
		geomAssertEqual(t, shape.Bounds(), Region{0, 1, 10, 4})
		geomAssertEqual(t, len(shape.Regions()), 3)
		geomAssertEqual(t, shape.Area(), 32)
		geomAssertSliceEqual(t, shape.Regions(), []Region{
			{4, 1, 6, 1},
			{0, 2, 10, 2},
			{0, 4, 6, 1},
		})
		// Method expression form mirrors Python's classmethod call style.
		geomAssertSliceEqual(t, ShapeSelectionBounds(Region{0, 0, 10, 8}, Offset{4, 1}, Offset{6, 4}).Regions(), shape.Regions())
	})

	t.Run("selection_bounds_simple_case", func(t *testing.T) {
		shape := ShapeSelectionBounds(
			Region{0, 0, 10, 8},
			Offset{0, 1},
			Offset{10, 4},
		)
		geomAssertEqual(t, len(shape.Regions()), 1)
		geomAssertSliceEqual(t, shape.Regions(), []Region{{0, 1, 10, 4}})
		geomAssertEqual(t, shape.Bounds(), Region{0, 1, 10, 4})
		expected := strings.Join([]string{
			"............",
			"XXXXXXXXXX..",
			"XXXXXXXXXX..",
			"XXXXXXXXXX..",
			"XXXXXXXXXX..",
			"............",
			"............",
		}, "\n")
		geomAssertEqual(t, geomBuildGridSnapshot(shape), expected)
	})

	t.Run("selection_bounds_single_line", func(t *testing.T) {
		shape := ShapeSelectionBounds(
			Region{0, 0, 10, 8},
			Offset{2, 1},
			Offset{6, 1},
		)
		geomAssertSliceEqual(t, shape.Regions(), []Region{{2, 1, 4, 1}})
		expected := strings.Join([]string{
			"........",
			"..XXXX..",
			"........",
			"........",
		}, "\n")
		geomAssertEqual(t, geomBuildGridSnapshot(shape), expected)
	})

	t.Run("selection_bounds_two_lines", func(t *testing.T) {
		shape := ShapeSelectionBounds(
			Region{0, 0, 10, 8},
			Offset{2, 1},
			Offset{6, 2},
		)
		geomAssertSliceEqual(t, shape.Regions(), []Region{
			{2, 1, 8, 1},
			{0, 2, 6, 1},
		})
		expected := strings.Join([]string{
			"............",
			"..XXXXXXXX..",
			"XXXXXX......",
			"............",
			"............",
		}, "\n")
		geomAssertEqual(t, geomBuildGridSnapshot(shape), expected)
	})

	t.Run("selection_bounds_swaps_reversed_offsets", func(t *testing.T) {
		forward := ShapeSelectionBounds(Region{0, 0, 10, 8}, Offset{4, 1}, Offset{6, 4})
		reversed := ShapeSelectionBounds(Region{0, 0, 10, 8}, Offset{6, 4}, Offset{4, 1})
		geomAssertSliceEqual(t, reversed.Regions(), forward.Regions())
		geomAssertEqual(t, reversed.Bounds(), forward.Bounds())
	})

	t.Run("selection_bounds_edges", func(t *testing.T) {
		cases := []struct {
			container  Region
			start, end Offset
			want       []Region
			area       int
		}{
			{
				Region{2, 3, 10, 8}, Offset{4, 4}, Offset{0, 4},
				[]Region{{0, 4, 4, 1}}, 4,
			},
			{
				Region{2, 3, 10, 8}, Offset{4, 4}, Offset{12, 4},
				[]Region{{4, 4, 8, 1}}, 8,
			},
			{
				Region{0, 0, 10, 8}, Offset{2, 1}, Offset{2, 1},
				[]Region{{2, 1, 0, 1}}, 0,
			},
			{
				Region{0, 0, 10, 8}, Offset{0, 0}, Offset{0, 6},
				[]Region{{0, 0, 10, 1}, {0, 1, 10, 5}, {0, 6, 0, 1}}, 60,
			},
		}
		for _, c := range cases {
			shape := ShapeSelectionBounds(c.container, c.start, c.end)
			geomAssertSliceEqual(t, shape.Regions(), c.want)
			geomAssertEqual(t, shape.Area(), c.area)
		}
	})

	t.Run("selection_bounds_area", func(t *testing.T) {
		cases := []struct {
			start, end Offset
			want       int
		}{
			{Offset{0, 0}, Offset{10, 2}, 30},
			{Offset{1, 0}, Offset{10, 2}, 29},
			{Offset{1, 0}, Offset{9, 2}, 28},
		}
		for _, c := range cases {
			shape := ShapeSelectionBounds(Region{0, 0, 10, 8}, c.start, c.end)
			geomAssertEqual(t, shape.Area(), c.want)
		}
	})

	t.Run("selection_bounds_overlaps", func(t *testing.T) {
		cases := []struct {
			start, end Offset
			region     Region
			want       bool
		}{
			{Offset{0, 0}, Offset{0, 6}, Region{0, 0, 1, 1}, true},
			{Offset{2, 0}, Offset{0, 6}, Region{0, 0, 1, 1}, false},
			{Offset{2, 0}, Offset{0, 6}, Region{2, 0, 1, 1}, true},
		}
		for _, c := range cases {
			shape := ShapeSelectionBounds(Region{0, 0, 10, 8}, c.start, c.end)
			geomAssertEqual(t, shape.Overlaps(c.region), c.want)
		}
	})

	t.Run("regions_copy", func(t *testing.T) {
		source := []Region{{0, 0, 1, 1}, {2, 2, 3, 3}}
		shape := NewShape(source)
		source[0] = Region{99, 99, 99, 99}
		geomAssertEqual(t, shape.Regions()[0], Region{0, 0, 1, 1})

		returned := shape.Regions()
		returned[0] = Region{88, 88, 88, 88}
		geomAssertEqual(t, shape.Regions()[0], Region{0, 0, 1, 1})
	})

	t.Run("overlapping_regions_area", func(t *testing.T) {
		// Area does not de-duplicate overlapping regions (matching Python).
		shape := NewShape([]Region{{0, 0, 4, 4}, {2, 2, 4, 4}})
		geomAssertEqual(t, shape.Area(), 32)
		geomAssertEqual(t, shape.Bounds(), Region{0, 0, 6, 6})
	})

	t.Run("hash_and_string", func(t *testing.T) {
		a := NewShape([]Region{{0, 0, 4, 4}, {2, 2, 4, 4}})
		b := NewShape([]Region{{0, 0, 4, 4}, {2, 2, 4, 4}})
		c := NewShape([]Region{{0, 0, 4, 4}})
		geomAssertEqual(t, a.Hash(), b.Hash())
		if a.Hash() == c.Hash() {
			t.Errorf("expected different hashes for different shapes")
		}
		geomAssertEqual(t, (Shape{}).Hash(), (NewShape(nil)).Hash())
		geomAssertEqual(t, (NewShape([]Region{{1, 2, 3, 4}})).String(), "Shape(regions=[Region(x=1, y=2, width=3, height=4)])")
		geomAssertEqual(t, (Shape{}).String(), "Shape(regions=[])")
		geomAssertEqual(t, a.String(), "Shape(regions=[Region(x=0, y=0, width=4, height=4), Region(x=2, y=2, width=4, height=4)])")
	})

	t.Run("zero_value_shape", func(t *testing.T) {
		var shape Shape
		geomAssertEqual(t, shape.Bounds(), NullRegion)
		geomAssertEqual(t, shape.Area(), 0)
		geomAssertEqual(t, shape.ContainsPoint(Offset{0, 0}), false)
		geomAssertEqual(t, shape.Draw(Size{2, 1}), "..")
	})
}

// geomBuildGridSnapshot mirrors build_grid_snapshot from tests/test_geometry.py.
func geomBuildGridSnapshot(shape Shape) string {
	width := shape.Bounds().Right() + 2
	height := shape.Bounds().Bottom() + 2
	var lines []string
	for y := 0; y < height; y++ {
		var line strings.Builder
		for x := 0; x < width; x++ {
			if shape.ContainsPoint(Offset{x, y}) {
				line.WriteByte('X')
			} else {
				line.WriteByte('.')
			}
		}
		lines = append(lines, line.String())
	}
	return strings.Join(lines, "\n")
}

func TestGeometryConstants(t *testing.T) {
	geomAssertEqual(t, NullOffset, Offset{0, 0})
	geomAssertEqual(t, NullRegion, Region{0, 0, 0, 0})
	geomAssertEqual(t, NullSize, Size{0, 0})
	geomAssertEqual(t, NullSpacing, Spacing{0, 0, 0, 0})
	geomAssertEqual(t, NullOffset.String(), "Offset(x=0, y=0)")
	geomAssertEqual(t, NullRegion.String(), "Region(x=0, y=0, width=0, height=0)")
	geomAssertEqual(t, NullSize.String(), "Size(width=0, height=0)")
	geomAssertEqual(t, NullSpacing.String(), "Spacing(top=0, right=0, bottom=0, left=0)")
}

package textual

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	rich "github.com/chhongzh/go-rich"
)

// ---------------------------------------------------------------------------
// Fake widgets for layout tests
// ---------------------------------------------------------------------------

// ltApp is a minimal app stand-in (Python's App used by layouts).
type ltApp struct {
	Size         Size
	ViewportSize Size
	Filters      []Filter
}

// GetLineFilters implements the app line filter lookup.
func (a *ltApp) GetLineFilters() []Filter {
	if a == nil {
		return nil
	}
	return a.Filters
}

// ltScreen is a minimal screen stand-in (Python's Screen).
type ltScreen struct {
	layoutWidgets map[any]map[any]struct{}
}

func (s *ltScreen) LayoutWidgetsFor(parent any) map[any]struct{} {
	if s == nil || s.layoutWidgets == nil {
		return nil
	}
	return s.layoutWidgets[parent]
}

// ltWidget is a fake widget implementing the members consulted by the layout,
// compositor and styles cache helpers through the layout* reflection helpers.
type ltWidget struct {
	Name string

	StylesField *RenderStyles
	AppField    *ltApp
	ScreenField *ltScreen
	ParentField any

	ChildrenField  []any
	DisplayedField []any

	Mounted      bool
	DisplayValue bool
	VisibleValue bool
	Container    bool
	Scrollable   bool
	ShrinkValue  bool
	LoadingValue bool
	LayerValue   string
	LayersValue  []string

	AbsoluteOffsetValue *Offset

	ContentWidth       int
	ContentHeight      int
	GetContentWidthFn  func(container, viewport Size) int
	GetContentHeightFn func(container, viewport Size, width int) int

	Lines          []*Strip
	RenderLinesFn  func(crop Region) []*Strip
	RenderLineFn   func(y int) *Strip
	RepaintRegions []Region
	ExchangeFn     func() []Region

	LayoutValue Layout

	ShowV bool
	ShowH bool

	VirtualSizeValue   Size
	ContainerSizeValue Size
	OuterSizeValue     Size
	RegionValue        Region
	ContentRegionValue *Region
	ScrollOffsetValue  Offset

	AnchoredValue       bool
	AnchorReleasedValue bool
	CoverWidgetValue    any
	VScrollbar          any
	HScrollbar          any
	Corner              any

	HoverStyleValue     Style
	LinkStyleHoverValue *rich.Style
	RichStyleValue      rich.Style
	BackgroundValue     [2]Color
	AutoLinksValue      *bool
	Filters             []Filter

	TitleValue    *Content
	SubtitleValue *Content

	PreLayoutFn     func(Layout)
	ProcessLayoutFn func([]WidgetPlacement) ([]WidgetPlacement, error)
	ArrangeFn       func(size Size, optimal bool) (DockArrangeResult, error)
	ArrangeResult   DockArrangeResult

	// Recording.
	PreLayoutCalls int
}

func ltNewWidget(name string, base, inline *Styles) *ltWidget {
	if base == nil {
		base = NewStyles()
	}
	if inline == nil {
		inline = NewStyles()
	}
	return &ltWidget{
		Name:            name,
		StylesField:     NewRenderStyles(nil, base, inline),
		Mounted:         true,
		DisplayValue:    true,
		VisibleValue:    true,
		ShrinkValue:     true,
		LayerValue:      "default",
		LayersValue:     []string{"default"},
		BackgroundValue: [2]Color{Transparent, Transparent},
	}
}

// ltStyled creates a widget with inline styles set by the given callbacks.
func ltStyled(name string, setup func(s *Styles)) *ltWidget {
	inline := NewStyles()
	if setup != nil {
		setup(inline)
	}
	return ltNewWidget(name, NewStyles(), inline)
}

func (w *ltWidget) Styles() *RenderStyles         { return w.StylesField }
func (w *ltWidget) App() any                      { return w.AppField }
func (w *ltWidget) Screen() any                   { return w.ScreenField }
func (w *ltWidget) Parent() any                   { return w.ParentField }
func (w *ltWidget) Children() []any               { return w.ChildrenField }
func (w *ltWidget) IsMounted() bool               { return w.Mounted }
func (w *ltWidget) Display() bool                 { return w.DisplayValue }
func (w *ltWidget) Visible() bool                 { return w.VisibleValue }
func (w *ltWidget) IsContainer() bool             { return w.Container }
func (w *ltWidget) IsScrollable() bool            { return w.Scrollable }
func (w *ltWidget) Shrink() bool                  { return w.ShrinkValue }
func (w *ltWidget) Loading() bool                 { return w.LoadingValue }
func (w *ltWidget) AbsoluteOffset() *Offset       { return w.AbsoluteOffsetValue }
func (w *ltWidget) Layout() Layout                { return w.LayoutValue }
func (w *ltWidget) VirtualSize() Size             { return w.VirtualSizeValue }
func (w *ltWidget) ContainerSize() Size           { return w.ContainerSizeValue }
func (w *ltWidget) OuterSize() Size               { return w.OuterSizeValue }
func (w *ltWidget) Region() Region                { return w.RegionValue }
func (w *ltWidget) ScrollOffset() Offset          { return w.ScrollOffsetValue }
func (w *ltWidget) ShowVerticalScrollbar() bool   { return w.ShowV }
func (w *ltWidget) ShowHorizontalScrollbar() bool { return w.ShowH }
func (w *ltWidget) Anchored() bool                { return w.AnchoredValue }
func (w *ltWidget) AnchorReleased() bool          { return w.AnchorReleasedValue }
func (w *ltWidget) CoverWidget() any              { return w.CoverWidgetValue }
func (w *ltWidget) VerticalScrollbar() any        { return w.VScrollbar }
func (w *ltWidget) HorizontalScrollbar() any      { return w.HScrollbar }
func (w *ltWidget) ScrollbarCorner() any          { return w.Corner }
func (w *ltWidget) RichStyle() rich.Style         { return w.RichStyleValue }
func (w *ltWidget) HoverStyle() Style             { return w.HoverStyleValue }
func (w *ltWidget) LinkStyleHover() *rich.Style   { return w.LinkStyleHoverValue }
func (w *ltWidget) BorderTitle() *Content         { return w.TitleValue }
func (w *ltWidget) BorderSubtitle() *Content      { return w.SubtitleValue }
func (w *ltWidget) GetLineFilters() []Filter      { return w.Filters }

func (w *ltWidget) DisplayedChildren() []any {
	if w.DisplayedField != nil {
		return w.DisplayedField
	}
	return w.ChildrenField
}

func (w *ltWidget) Layer() string {
	if w.LayerValue == "" {
		return "default"
	}
	return w.LayerValue
}

func (w *ltWidget) Layers() []string {
	if len(w.LayersValue) == 0 {
		return []string{"default"}
	}
	return w.LayersValue
}

func (w *ltWidget) AutoLinks() bool {
	if w.AutoLinksValue != nil {
		return *w.AutoLinksValue
	}
	return true
}

func (w *ltWidget) BackgroundColors() (Color, Color) {
	return w.BackgroundValue[0], w.BackgroundValue[1]
}

func (w *ltWidget) ContentRegion() Region {
	if w.ContentRegionValue != nil {
		return *w.ContentRegionValue
	}
	if w.StylesField != nil {
		return w.RegionValue.Shrink(w.StylesField.Gutter())
	}
	return w.RegionValue
}

func (w *ltWidget) ScrollableContentRegion() Region {
	if w.StylesField != nil {
		return w.RegionValue.Shrink(w.StylesField.Gutter()).Shrink(layoutWidgetScrollbarGutter(w))
	}
	return w.RegionValue
}

func (w *ltWidget) GetContentWidth(container, viewport Size) int {
	if w.GetContentWidthFn != nil {
		return w.GetContentWidthFn(container, viewport)
	}
	return w.ContentWidth
}

func (w *ltWidget) GetContentHeight(container, viewport Size, width int) int {
	if w.GetContentHeightFn != nil {
		return w.GetContentHeightFn(container, viewport, width)
	}
	return w.ContentHeight
}

func (w *ltWidget) RenderLines(crop Region) []*Strip {
	if w.RenderLinesFn != nil {
		return w.RenderLinesFn(crop)
	}
	strips := make([]*Strip, 0, max(0, crop.Height))
	for index := 0; index < crop.Height; index++ {
		y := crop.Y + index
		var strip *Strip
		if y >= 0 && y < len(w.Lines) {
			strip = w.Lines[y]
		}
		if strip == nil {
			strip = NewStrip(nil)
		}
		strips = append(strips, strip)
	}
	return strips
}

func (w *ltWidget) RenderLine(y int) *Strip {
	if w.RenderLineFn != nil {
		return w.RenderLineFn(y)
	}
	if y >= 0 && y < len(w.Lines) && w.Lines[y] != nil {
		return w.Lines[y]
	}
	return NewStrip(nil)
}

func (w *ltWidget) ExchangeRepaintRegions() []Region {
	if w.ExchangeFn != nil {
		return w.ExchangeFn()
	}
	regions := w.RepaintRegions
	w.RepaintRegions = nil
	return regions
}

func (w *ltWidget) PreLayout(layout Layout) {
	w.PreLayoutCalls++
	if w.PreLayoutFn != nil {
		w.PreLayoutFn(layout)
	}
}

func (w *ltWidget) ProcessLayout(placements []WidgetPlacement) ([]WidgetPlacement, error) {
	if w.ProcessLayoutFn != nil {
		return w.ProcessLayoutFn(placements)
	}
	return placements, nil
}

func (w *ltWidget) Arrange(size Size, optimal bool) (DockArrangeResult, error) {
	if w.ArrangeFn != nil {
		return w.ArrangeFn(size, optimal)
	}
	return w.ArrangeResult, nil
}

// ltSet applies style setters, failing the test on error.
func ltSet(t *testing.T, styles *Styles, setters ...func() error) {
	t.Helper()
	for _, setter := range setters {
		if err := setter(); err != nil {
			t.Fatalf("style setter failed: %v", err)
		}
	}
}

// ltWantPlacement is a comparable expectation for a WidgetPlacement.
type ltWantPlacement struct {
	Region   Region
	Offset   Offset
	Margin   Spacing
	Order    int
	Fixed    bool
	Overlay  bool
	Absolute bool
}

func ltAssertPlacements(t *testing.T, got []WidgetPlacement, want []ltWantPlacement) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d placements, want %d", len(got), len(want))
	}
	for index, expected := range want {
		actual := got[index]
		if actual.Region != expected.Region ||
			actual.Offset != expected.Offset ||
			actual.Margin != expected.Margin ||
			actual.Order != expected.Order ||
			actual.Fixed != expected.Fixed ||
			actual.Overlay != expected.Overlay ||
			actual.Absolute != expected.Absolute {
			t.Errorf(
				"placement %d =\n  region=%s offset=%s margin=%s order=%d fixed=%v overlay=%v absolute=%v\nwant:\n  region=%s offset=%s margin=%s order=%d fixed=%v overlay=%v absolute=%v",
				index,
				actual.Region, actual.Offset, actual.Margin, actual.Order, actual.Fixed, actual.Overlay, actual.Absolute,
				expected.Region, expected.Offset, expected.Margin, expected.Order, expected.Fixed, expected.Overlay, expected.Absolute,
			)
		}
	}
}

// ---------------------------------------------------------------------------
// WidgetPlacement
// ---------------------------------------------------------------------------

func TestLtWidgetPlacementResetOriginAndTranslate(t *testing.T) {
	plain := ltNewWidget("plain", nil, nil)
	absWidget := ltNewWidget("abs", nil, nil)
	absOffset := Offset{X: 3, Y: 4}
	absWidget.AbsoluteOffsetValue = &absOffset

	placement := WidgetPlacement{
		Region:   Region{X: 10, Y: 20, Width: 30, Height: 40},
		Offset:   Offset{X: 1, Y: 2},
		Margin:   Spacing{Top: 1, Right: 2, Bottom: 3, Left: 4},
		Widget:   plain,
		Order:    5,
		Fixed:    true,
		Overlay:  true,
		Absolute: true,
	}
	reset := placement.ResetOrigin()
	if reset.Region != (Region{X: 0, Y: 0, Width: 30, Height: 40}) {
		t.Errorf("ResetOrigin region = %s", reset.Region)
	}
	if reset.Offset != placement.Offset || reset.Margin != placement.Margin || reset.Widget != plain ||
		reset.Order != placement.Order || reset.Fixed != placement.Fixed || reset.Overlay != placement.Overlay || reset.Absolute != placement.Absolute {
		t.Errorf("ResetOrigin changed other fields: %+v", reset)
	}

	placements := []WidgetPlacement{
		{Region: Region{X: 1, Y: 2, Width: 3, Height: 4}, Widget: plain},
		{Region: Region{X: 5, Y: 6, Width: 7, Height: 8}, Widget: absWidget},
	}

	// A zero offset returns the same slice unchanged.
	same := WidgetPlacement{}.Translate(placements, Offset{})
	if len(same) != 2 || same[0] != placements[0] || same[1] != placements[1] {
		t.Errorf("Translate with zero offset should return the same placements")
	}

	translated := WidgetPlacement{}.Translate(placements, Offset{X: 10, Y: -5})
	ltAssertPlacements(t, translated, []ltWantPlacement{
		{Region: Region{X: 11, Y: -3, Width: 3, Height: 4}},
		{Region: Region{X: 5, Y: 6, Width: 7, Height: 8}}, // absolute widget is not translated
	})
	// The input slice is not modified.
	if placements[0].Region != (Region{X: 1, Y: 2, Width: 3, Height: 4}) {
		t.Errorf("Translate mutated input")
	}
}

func TestLtWidgetPlacementApplyAbsoluteAndBounds(t *testing.T) {
	w := ltNewWidget("w", nil, nil)
	placements := []WidgetPlacement{
		{Region: Region{X: 10, Y: 20, Width: 3, Height: 4}, Widget: w, Absolute: false},
		{Region: Region{X: 1, Y: 2, Width: 5, Height: 6}, Widget: w, Absolute: true},
	}
	WidgetPlacement{}.ApplyAbsolute(placements)
	if placements[0].Region != (Region{X: 10, Y: 20, Width: 3, Height: 4}) {
		t.Errorf("non-absolute placement was reset: %s", placements[0].Region)
	}
	if placements[1].Region != (Region{X: 0, Y: 0, Width: 5, Height: 6}) {
		t.Errorf("absolute placement = %s, want origin reset", placements[1].Region)
	}

	// GetBounds grows regions by their margins and unions them.
	boundsPlacements := []WidgetPlacement{
		{Region: Region{X: 2, Y: 3, Width: 4, Height: 5}, Margin: Spacing{Top: 1, Right: 2, Bottom: 1, Left: 2}},
		{Region: Region{X: 10, Y: 1, Width: 2, Height: 2}},
	}
	bounds, err := WidgetPlacement{}.GetBounds(boundsPlacements)
	if err != nil {
		t.Fatalf("GetBounds: %v", err)
	}
	// First grows to (0, 2, 8, 7); second is (10, 1, 2, 2); union is (0, 1, 12, 8).
	want := Region{X: 0, Y: 1, Width: 12, Height: 8}
	if bounds != want {
		t.Errorf("GetBounds = %s, want %s", bounds, want)
	}

	if _, err := (WidgetPlacement{}).GetBounds(nil); err == nil {
		t.Errorf("GetBounds(nil) should return an error (Python ValueError)")
	}
}

func TestLtWidgetPlacementProcessOffset(t *testing.T) {
	// Bail early: no absolute offset, no constrain rules.
	plain := ltNewWidget("plain", nil, nil)
	placement := WidgetPlacement{
		Region: Region{X: 10, Y: 10, Width: 4, Height: 4},
		Offset: Offset{X: 1, Y: 2},
		Widget: plain,
	}
	got := placement.ProcessOffset(Region{X: 0, Y: 0, Width: 80, Height: 24}, Offset{X: 2, Y: 3})
	if got != placement {
		t.Errorf("ProcessOffset should return the placement unchanged when nothing to do")
	}

	// Absolute offset moves the region.
	absWidget := ltNewWidget("abs", nil, nil)
	absOffset := Offset{X: 5, Y: 7}
	absWidget.AbsoluteOffsetValue = &absOffset
	absPlacement := WidgetPlacement{
		Region: Region{X: 10, Y: 10, Width: 4, Height: 4},
		Offset: Offset{},
		Margin: Spacing{Top: 1, Right: 2, Bottom: 3, Left: 4},
		Widget: absWidget,
	}
	got = absPlacement.ProcessOffset(Region{X: 0, Y: 0, Width: 80, Height: 24}, Offset{X: 2, Y: 3})
	// region.at_offset(abs + margin.top_left - absolute_offset) = (5+4-2, 7+1-3) = (7, 5)
	wantRegion := Region{X: 7, Y: 5, Width: 4, Height: 4}
	if got.Region != wantRegion {
		t.Errorf("absolute ProcessOffset region = %s, want %s", got.Region, wantRegion)
	}
	wantOffset := Offset{X: 7 - 10, Y: 5 - 10}
	if got.Offset != wantOffset {
		t.Errorf("absolute ProcessOffset offset = %s, want %s", got.Offset, wantOffset)
	}
	if got.Margin != absPlacement.Margin || got.Widget != absWidget {
		t.Errorf("ProcessOffset changed unrelated fields")
	}

	// Constrain inside: region outside the constrain region is translated inside.
	constrained := ltStyled("constrained", func(s *Styles) {
		if err := s.SetConstrainX(ConstrainInside); err != nil {
			t.Fatal(err)
		}
		if err := s.SetConstrainY(ConstrainInside); err != nil {
			t.Fatal(err)
		}
	})
	constrainedPlacement := WidgetPlacement{
		Region: Region{X: -5, Y: 30, Width: 10, Height: 10},
		Offset: Offset{},
		Widget: constrained,
	}
	got = constrainedPlacement.ProcessOffset(Region{X: 0, Y: 0, Width: 80, Height: 24}, Offset{})
	// Margin 0: translate_inside container (0,0,80,24): x -5 -> 0; y 30 -> 24-10=14.
	wantRegion = Region{X: 0, Y: 14, Width: 10, Height: 10}
	if got.Region != wantRegion {
		t.Errorf("constrained ProcessOffset region = %s, want %s", got.Region, wantRegion)
	}
	wantOffset = Offset{X: 0 - (-5), Y: 14 - 30}
	if got.Offset != wantOffset {
		t.Errorf("constrained ProcessOffset offset = %s, want %s", got.Offset, wantOffset)
	}

	// Placement offset is added before constraining and included in offset delta.
	constrainedPlacement.Offset = Offset{X: 100, Y: 0}
	got = constrainedPlacement.ProcessOffset(Region{X: 0, Y: 0, Width: 80, Height: 24}, Offset{})
	// region.translate(offset) = (95, 30, 10, 10) -> constrained to (70, 14, 10, 10)
	// offset = (70, 14) - (-5, 30) = (75, -16)
	wantRegion = Region{X: 70, Y: 14, Width: 10, Height: 10}
	wantOffset = Offset{X: 75, Y: -16}
	if got.Region != wantRegion || got.Offset != wantOffset {
		t.Errorf("constrained+offset ProcessOffset = %s offset %s, want %s offset %s", got.Region, got.Offset, wantRegion, wantOffset)
	}
}

func TestLtWidgetPlacementString(t *testing.T) {
	placement := WidgetPlacement{
		Region:   Region{X: 1, Y: 2, Width: 3, Height: 4},
		Offset:   Offset{X: 5, Y: 6},
		Margin:   Spacing{Top: 1, Right: 2, Bottom: 3, Left: 4},
		Widget:   "W",
		Order:    7,
		Fixed:    true,
		Overlay:  true,
		Absolute: true,
	}
	got := placement.String()
	for _, want := range []string{
		"WidgetPlacement(",
		"region=Region(x=1, y=2, width=3, height=4)",
		"offset=Offset(x=5, y=6)",
		"margin=Spacing(top=1, right=2, bottom=3, left=4)",
		"widget=W",
		"order=7",
		"fixed=true",
		"overlay=true",
		"absolute=true",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("String() = %q, missing %q", got, want)
		}
	}
}

// ---------------------------------------------------------------------------
// DockArrangeResult
// ---------------------------------------------------------------------------

func TestLtDockArrangeResultSpatialMapAndTotalRegion(t *testing.T) {
	w1 := ltNewWidget("w1", nil, nil)
	w2 := ltNewWidget("w2", nil, nil)
	result := DockArrangeResult{
		Placements: []WidgetPlacement{
			{Region: Region{X: 0, Y: 0, Width: 10, Height: 4}, Widget: w1},
			{Region: Region{X: 0, Y: 4, Width: 20, Height: 6}, Widget: w2, Margin: Spacing{Top: 1, Bottom: 2, Left: 3, Right: 4}},
		},
		ScrollSpacing: Spacing{Right: 2, Bottom: 3},
	}
	spatial := result.SpatialMap()
	if spatial == nil {
		t.Fatal("SpatialMap() returned nil")
	}
	// spatial map caches its value.
	if result.SpatialMap() != spatial {
		t.Errorf("SpatialMap() should be cached")
	}
	// Placements are grown by their margins in the spatial map:
	// w1 (0,0,10,4); w2 (0,4,20,6) grown by (top=1,right=4,bottom=2,left=3) = (-3,3,27,9).
	// Union = (-3,0,30,12); then TotalRegion grows by scroll spacing (right=2, bottom=3) = (-3,0,32,15).
	// Union = (-3, 0, 27, 12); then TotalRegion grows by scroll spacing (right=2, bottom=3) = (-3, 0, 29, 15).
	wantTotal := Region{X: -3, Y: 0, Width: 29, Height: 15}
	if got := result.TotalRegion(); got != wantTotal {
		t.Errorf("TotalRegion() = %s, want %s", got, wantTotal)
	}

	// A region containing the total region short-circuits and returns all placements.
	all := result.GetVisiblePlacements(Region{X: -10, Y: -10, Width: 100, Height: 100})
	if len(all) != 2 {
		t.Errorf("GetVisiblePlacements(all) = %d placements, want 2", len(all))
	}
	// A region overlapping only w2 returns w2 (grown region overlaps).
	visible := result.GetVisiblePlacements(Region{X: 15, Y: 8, Width: 5, Height: 2})
	if len(visible) != 1 || visible[0].Widget != w2 {
		t.Errorf("GetVisiblePlacements(overlap w2) = %v", visible)
	}
	// A region overlapping neither returns nothing.
	empty := result.GetVisiblePlacements(Region{X: 50, Y: 50, Width: 5, Height: 5})
	if len(empty) != 0 {
		t.Errorf("GetVisiblePlacements(empty) = %v, want none", empty)
	}
	// Fixed placements are always returned.
	w2Fixed := result.Placements[1]
	w2Fixed.Fixed = true
	result2 := DockArrangeResult{Placements: []WidgetPlacement{result.Placements[0], w2Fixed}}
	fixedVisible := result2.GetVisiblePlacements(Region{X: 50, Y: 50, Width: 5, Height: 5})
	if len(fixedVisible) != 1 || fixedVisible[0].Widget != w2 {
		t.Errorf("GetVisiblePlacements should include fixed placements, got %v", fixedVisible)
	}
}

// ---------------------------------------------------------------------------
// VerticalLayout
// ---------------------------------------------------------------------------

func TestLtVerticalLayoutBasic(t *testing.T) {
	app := &ltApp{Size: Size{Width: 80, Height: 24}, ViewportSize: Size{Width: 80, Height: 24}}
	parent := ltStyled("parent", func(s *Styles) {
		_ = s.SetLayout("vertical")
		_ = s.SetHeight(24)
	})
	parent.AppField = app

	c1 := ltStyled("c1", func(s *Styles) {
		_ = s.SetWidth(10)
		_ = s.SetHeight(5)
		_ = s.SetMargin(1)
		_ = s.SetPadding(1)
		_ = s.SetBorder(EdgeStyle{Edge: EdgeTypeSolid, Color: NewColor(255, 0, 0)})
	})
	c2 := ltStyled("c2", func(s *Styles) {
		_ = s.SetHeight("2fr")
		_ = s.SetMargin(Spacing{Top: 2, Right: 0, Bottom: 1, Left: 0})
	})
	c3 := ltStyled("c3", func(s *Styles) {
		_ = s.SetHeight("auto")
		_ = s.SetMargin(Spacing{Top: 0, Right: 1, Bottom: 0, Left: 1})
	})
	c3.GetContentHeightFn = func(container, viewport Size, width int) int { return 3 }
	c4 := ltStyled("c4", func(s *Styles) {
		_ = s.SetHeight(4)
		_ = s.SetOverlay(OverlayScreen)
	})
	c5 := ltStyled("c5", func(s *Styles) {
		_ = s.SetHeight(3)
		_ = s.SetPosition(PositionAbsolute)
		_ = s.SetOffset(Offset{X: 2, Y: 3})
	})

	layout := NewVerticalLayout()
	placements, err := layout.Arrange(parent, []any{c1, c2, c3, c4, c5}, Size{Width: 80, Height: 24}, true)
	if err != nil {
		t.Fatalf("Arrange: %v", err)
	}
	ltAssertPlacements(t, placements, []ltWantPlacement{
		{Region: Region{X: 1, Y: 1, Width: 10, Height: 5}, Margin: Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}},
		{Region: Region{X: 0, Y: 8, Width: 80, Height: 9}, Margin: Spacing{Top: 2, Right: 0, Bottom: 1, Left: 0}},
		{Region: Region{X: 1, Y: 18, Width: 78, Height: 3}, Margin: Spacing{Top: 0, Right: 1, Bottom: 0, Left: 1}},
		{Region: Region{X: 0, Y: 21, Width: 80, Height: 4}, Overlay: true},
		{Region: Region{X: 0, Y: 21, Width: 80, Height: 3}, Offset: Offset{X: 2, Y: 3}, Absolute: true},
	})
	if parent.PreLayoutCalls != 1 {
		t.Errorf("pre_layout called %d times, want 1", parent.PreLayoutCalls)
	}
	if layout.LayoutName() != "vertical" || layout.String() != "<vertical>" {
		t.Errorf("layout name/repr = %q/%q", layout.LayoutName(), layout.String())
	}
}

func TestLtVerticalLayoutMarginsAndGreedy(t *testing.T) {
	app := &ltApp{Size: Size{Width: 80, Height: 24}, ViewportSize: Size{Width: 80, Height: 24}}
	parent := ltNewWidget("parent", nil, nil)
	parent.AppField = app

	a := ltStyled("a", func(s *Styles) {
		_ = s.SetHeight(2)
		_ = s.SetMargin(Spacing{Top: 1, Right: 2, Bottom: 3, Left: 4})
	})
	b := ltStyled("b", func(s *Styles) {
		_ = s.SetHeight("1fr")
		_ = s.SetMargin(Spacing{Top: 2, Right: 1, Bottom: 1, Left: 3})
	})
	c := ltStyled("c", func(s *Styles) {
		_ = s.SetHeight(2)
		_ = s.SetMargin(Spacing{Top: 5, Right: 0, Bottom: 0, Left: 0})
	})

	layout := NewVerticalLayout()
	placements, err := layout.Arrange(parent, []any{a, b, c}, Size{Width: 80, Height: 24}, true)
	if err != nil {
		t.Fatal(err)
	}
	ltAssertPlacements(t, placements, []ltWantPlacement{
		{Region: Region{X: 4, Y: 1, Width: 74, Height: 2}, Margin: Spacing{Top: 1, Right: 2, Bottom: 3, Left: 4}},
		{Region: Region{X: 3, Y: 6, Width: 76, Height: 11}, Margin: Spacing{Top: 2, Right: 1, Bottom: 1, Left: 3}},
		{Region: Region{X: 0, Y: 22, Width: 80, Height: 2}, Margin: Spacing{Top: 5, Right: 0, Bottom: 0, Left: 0}},
	})

	// Greedy false/true with fractional heights.
	fa := ltStyled("fa", func(s *Styles) {
		_ = s.SetHeight("1fr")
		_ = s.SetMargin(1)
	})
	fb := ltStyled("fb", func(s *Styles) { _ = s.SetHeight("1fr") })
	for _, greedy := range []bool{false, true} {
		placements, err = layout.Arrange(parent, []any{fa, fb}, Size{Width: 80, Height: 24}, greedy)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, placements, []ltWantPlacement{
			{Region: Region{X: 1, Y: 1, Width: 78, Height: 11}, Margin: Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}},
			{Region: Region{X: 0, Y: 13, Width: 80, Height: 11}},
		})
	}
}

// ---------------------------------------------------------------------------
// HorizontalLayout
// ---------------------------------------------------------------------------

func TestLtHorizontalLayoutBasic(t *testing.T) {
	app := &ltApp{Size: Size{Width: 80, Height: 24}, ViewportSize: Size{Width: 80, Height: 24}}
	parent := ltNewWidget("parent", nil, nil)
	parent.AppField = app

	c1 := ltStyled("c1", func(s *Styles) {
		_ = s.SetWidth(10)
		_ = s.SetHeight(5)
		_ = s.SetMargin(1)
	})
	c2 := ltStyled("c2", func(s *Styles) {
		_ = s.SetWidth("2fr")
		_ = s.SetMargin(Spacing{Top: 2, Right: 0, Bottom: 1, Left: 3})
	})
	c3 := ltStyled("c3", func(s *Styles) {
		_ = s.SetWidth("auto")
		_ = s.SetMargin(Spacing{Top: 0, Right: 1, Bottom: 0, Left: 1})
	})
	c3.GetContentWidthFn = func(container, viewport Size) int { return 6 }
	c4 := ltStyled("c4", func(s *Styles) {
		_ = s.SetWidth(4)
		_ = s.SetOverlay(OverlayScreen)
	})
	c5 := ltStyled("c5", func(s *Styles) {
		_ = s.SetWidth(3)
		_ = s.SetPosition(PositionAbsolute)
		_ = s.SetOffset(Offset{X: 2, Y: 3})
	})

	layout := NewHorizontalLayout()
	placements, err := layout.Arrange(parent, []any{c1, c2, c3, c4, c5}, Size{Width: 80, Height: 24}, true)
	if err != nil {
		t.Fatal(err)
	}
	ltAssertPlacements(t, placements, []ltWantPlacement{
		{Region: Region{X: 1, Y: 1, Width: 10, Height: 5}, Margin: Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}},
		{Region: Region{X: 14, Y: 2, Width: 55, Height: 21}, Margin: Spacing{Top: 2, Right: 0, Bottom: 1, Left: 3}},
		{Region: Region{X: 70, Y: 0, Width: 6, Height: 24}, Margin: Spacing{Top: 0, Right: 1, Bottom: 0, Left: 1}},
		{Region: Region{X: 77, Y: 0, Width: 4, Height: 24}, Overlay: true},
		{Region: Region{X: 77, Y: 0, Width: 3, Height: 24}, Offset: Offset{X: 2, Y: 3}, Absolute: true},
	})
	if layout.LayoutName() != "horizontal" || layout.String() != "<horizontal>" {
		t.Errorf("layout name/repr = %q/%q", layout.LayoutName(), layout.String())
	}

	// Simple widths.
	w1 := ltStyled("w1", func(s *Styles) { _ = s.SetWidth(4) })
	w2 := ltStyled("w2", func(s *Styles) { _ = s.SetWidth(6) })
	w3 := ltStyled("w3", func(s *Styles) { _ = s.SetWidth(5) })
	placements, err = layout.Arrange(parent, []any{w1, w2, w3}, Size{Width: 80, Height: 24}, true)
	if err != nil {
		t.Fatal(err)
	}
	ltAssertPlacements(t, placements, []ltWantPlacement{
		{Region: Region{X: 0, Y: 0, Width: 4, Height: 24}},
		{Region: Region{X: 4, Y: 0, Width: 6, Height: 24}},
		{Region: Region{X: 10, Y: 0, Width: 5, Height: 24}},
	})
}

// ---------------------------------------------------------------------------
// GridLayout
// ---------------------------------------------------------------------------

func TestLtGridLayoutBasic(t *testing.T) {
	app := &ltApp{Size: Size{Width: 80, Height: 24}, ViewportSize: Size{Width: 80, Height: 24}}

	t.Run("default", func(t *testing.T) {
		parent := ltNewWidget("parent", nil, nil)
		parent.AppField = app
		children := make([]any, 3)
		for i := range children {
			children[i] = ltStyled("c", func(s *Styles) { _ = s.SetHeight(2) })
		}
		g := NewGridLayout()
		if _, _, ok := g.GridSize(); ok {
			t.Errorf("GridSize() before arrange should not be ok")
		}
		placements, err := g.Arrange(parent, children, Size{Width: 80, Height: 24}, true)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, placements, []ltWantPlacement{
			{Region: Region{X: 0, Y: 0, Width: 80, Height: 2}},
			{Region: Region{X: 0, Y: 8, Width: 80, Height: 2}},
			{Region: Region{X: 0, Y: 16, Width: 80, Height: 2}},
		})
		w, h, ok := g.GridSize()
		if !ok || w != 1 || h != 3 {
			t.Errorf("GridSize() = (%d, %d, %v), want (1, 3, true)", w, h, ok)
		}
	})

	t.Run("3x3 rows", func(t *testing.T) {
		parent := ltStyled("parent", func(s *Styles) {
			_ = s.SetGridSizeColumns(3)
			_ = s.SetGridRows("1 2 3")
		})
		parent.AppField = app
		children := make([]any, 7)
		for i := range children {
			children[i] = ltNewWidget("c", nil, nil)
		}
		g := NewGridLayout()
		placements, err := g.Arrange(parent, children, Size{Width: 30, Height: 10}, true)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, placements, []ltWantPlacement{
			{Region: Region{X: 0, Y: 0, Width: 10, Height: 1}},
			{Region: Region{X: 10, Y: 0, Width: 10, Height: 1}},
			{Region: Region{X: 20, Y: 0, Width: 10, Height: 1}},
			{Region: Region{X: 0, Y: 1, Width: 10, Height: 2}},
			{Region: Region{X: 10, Y: 1, Width: 10, Height: 2}},
			{Region: Region{X: 20, Y: 1, Width: 10, Height: 2}},
			{Region: Region{X: 0, Y: 3, Width: 10, Height: 3}},
		})
		w, h, ok := g.GridSize()
		if !ok || w != 3 || h != 3 {
			t.Errorf("GridSize() = (%d, %d, %v), want (3, 3, true)", w, h, ok)
		}
	})

	t.Run("spans", func(t *testing.T) {
		parent := ltStyled("parent", func(s *Styles) {
			_ = s.SetGridSizeColumns(3)
			_ = s.SetGridRows("1 2")
			_ = s.SetGridColumns("5 10 15")
		})
		parent.AppField = app
		c0 := ltStyled("c0", func(s *Styles) {
			_ = s.SetColumnSpan(2)
			_ = s.SetRowSpan(2)
		})
		c1 := ltNewWidget("c1", nil, nil)
		c2 := ltNewWidget("c2", nil, nil)
		c3 := ltNewWidget("c3", nil, nil)
		g := NewGridLayout()
		placements, err := g.Arrange(parent, []any{c0, c1, c2, c3}, Size{Width: 30, Height: 10}, true)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, placements, []ltWantPlacement{
			{Region: Region{X: 0, Y: 0, Width: 15, Height: 3}},
			{Region: Region{X: 15, Y: 0, Width: 15, Height: 1}},
			{Region: Region{X: 15, Y: 1, Width: 15, Height: 2}},
			{Region: Region{X: 0, Y: 3, Width: 5, Height: 1}},
		})
		w, h, ok := g.GridSize()
		if !ok || w != 3 || h != 3 {
			t.Errorf("GridSize() = (%d, %d, %v), want (3, 3, true)", w, h, ok)
		}
	})

	t.Run("gutters and keyline", func(t *testing.T) {
		parent := ltStyled("parent", func(s *Styles) {
			_ = s.SetGridSizeColumns(2)
			_ = s.SetGridRows("2 2")
			_ = s.SetGridColumns("10 20")
			_ = s.SetGridGutterHorizontal(1)
			_ = s.SetGridGutterVertical(2)
			_ = s.SetKeyline(EdgeStyle{Edge: EdgeType("thin"), Color: NewColor(255, 0, 0)})
		})
		parent.AppField = app
		children := make([]any, 4)
		for i := range children {
			children[i] = ltNewWidget("c", nil, nil)
		}
		g := NewGridLayout()
		placements, err := g.Arrange(parent, children, Size{Width: 40, Height: 10}, true)
		if err != nil {
			t.Fatal(err)
		}
		margin := Spacing{Top: 2, Right: 1, Bottom: 2, Left: 1}
		ltAssertPlacements(t, placements, []ltWantPlacement{
			{Region: Region{X: 1, Y: 1, Width: 10, Height: 2}, Margin: margin},
			{Region: Region{X: 13, Y: 1, Width: 20, Height: 2}, Margin: margin},
			{Region: Region{X: 1, Y: 4, Width: 10, Height: 2}, Margin: margin},
			{Region: Region{X: 13, Y: 4, Width: 20, Height: 2}, Margin: margin},
		})
	})

	t.Run("auto columns", func(t *testing.T) {
		parent := ltStyled("parent", func(s *Styles) {
			_ = s.SetGridSizeColumns(2)
			_ = s.SetGridColumns("auto auto")
			_ = s.SetGridRows("2 2")
		})
		parent.AppField = app
		widths := []int{5, 8, 4, 6}
		children := make([]any, 4)
		for i, width := range widths {
			child := ltNewWidget("c", nil, nil)
			w := width
			child.GetContentWidthFn = func(container, viewport Size) int { return w }
			children[i] = child
		}
		g := NewGridLayout()
		placements, err := g.Arrange(parent, children, Size{Width: 40, Height: 10}, true)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, placements, []ltWantPlacement{
			{Region: Region{X: 0, Y: 0, Width: 5, Height: 2}},
			{Region: Region{X: 5, Y: 0, Width: 8, Height: 2}},
			{Region: Region{X: 0, Y: 2, Width: 5, Height: 2}},
			{Region: Region{X: 5, Y: 2, Width: 8, Height: 2}},
		})
	})

	t.Run("auto rows", func(t *testing.T) {
		parent := ltStyled("parent", func(s *Styles) {
			_ = s.SetGridSizeColumns(2)
			_ = s.SetGridColumns("10 20")
			_ = s.SetGridRows("auto auto")
		})
		parent.AppField = app
		heights := []int{3, 5, 2, 7}
		children := make([]any, 4)
		for i, height := range heights {
			child := ltNewWidget("c", nil, nil)
			h := height
			child.GetContentHeightFn = func(container, viewport Size, width int) int { return h }
			children[i] = child
		}
		g := NewGridLayout()
		placements, err := g.Arrange(parent, children, Size{Width: 40, Height: 10}, true)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, placements, []ltWantPlacement{
			{Region: Region{X: 0, Y: 0, Width: 10, Height: 5}},
			{Region: Region{X: 10, Y: 0, Width: 20, Height: 5}},
			{Region: Region{X: 0, Y: 5, Width: 10, Height: 7}},
			{Region: Region{X: 10, Y: 5, Width: 20, Height: 7}},
		})
	})

	t.Run("min_column_width regular", func(t *testing.T) {
		parent := ltStyled("parent", func(s *Styles) { _ = s.SetGridRows("2") })
		parent.AppField = app
		children := make([]any, 7)
		for i := range children {
			children[i] = ltNewWidget("c", nil, nil)
		}
		g := NewGridLayout()
		minWidth := 10
		g.MinColumnWidth = &minWidth
		g.Regular = true
		placements, err := g.Arrange(parent, children, Size{Width: 40, Height: 10}, true)
		if err != nil {
			t.Fatal(err)
		}
		want := make([]ltWantPlacement, 7)
		for i := range want {
			want[i] = ltWantPlacement{Region: Region{X: 0, Y: i * 2, Width: 40, Height: 2}}
		}
		ltAssertPlacements(t, placements, want)
		w, h, ok := g.GridSize()
		if !ok || w != 1 || h != 7 {
			t.Errorf("GridSize() = (%d, %d, %v), want (1, 7, true)", w, h, ok)
		}
	})

	t.Run("max_column_width", func(t *testing.T) {
		parent := ltStyled("parent", func(s *Styles) { _ = s.SetGridRows("2") })
		parent.AppField = app
		children := make([]any, 7)
		for i := range children {
			children[i] = ltNewWidget("c", nil, nil)
		}
		g := NewGridLayout()
		maxWidth := 10
		g.MaxColumnWidth = &maxWidth
		placements, err := g.Arrange(parent, children, Size{Width: 40, Height: 10}, true)
		if err != nil {
			t.Fatal(err)
		}
		want := make([]ltWantPlacement, 7)
		for i := range want {
			want[i] = ltWantPlacement{Region: Region{X: 0, Y: i * 2, Width: 40, Height: 2}}
		}
		ltAssertPlacements(t, placements, want)
		w, h, ok := g.GridSize()
		if !ok || w != 1 || h != 7 {
			t.Errorf("GridSize() = (%d, %d, %v), want (1, 7, true)", w, h, ok)
		}
	})

	t.Run("expand shrink stretch", func(t *testing.T) {
		makeParent := func() *ltWidget {
			parent := ltStyled("parent", func(s *Styles) {
				_ = s.SetGridSizeColumns(2)
				_ = s.SetGridColumns("10 10")
				_ = s.SetGridRows("2 2")
			})
			parent.AppField = app
			return parent
		}
		makeChildren := func() []any {
			children := make([]any, 4)
			for i := range children {
				children[i] = ltNewWidget("c", nil, nil)
			}
			return children
		}

		g := NewGridLayout()
		g.Expand = true
		placements, err := g.Arrange(makeParent(), makeChildren(), Size{Width: 40, Height: 10}, true)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, placements, []ltWantPlacement{
			{Region: Region{X: 0, Y: 0, Width: 20, Height: 2}},
			{Region: Region{X: 20, Y: 0, Width: 20, Height: 2}},
			{Region: Region{X: 0, Y: 2, Width: 20, Height: 2}},
			{Region: Region{X: 20, Y: 2, Width: 20, Height: 2}},
		})

		g = NewGridLayout()
		g.Shrink = true
		placements, err = g.Arrange(makeParent(), makeChildren(), Size{Width: 15, Height: 10}, true)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, placements, []ltWantPlacement{
			{Region: Region{X: 0, Y: 0, Width: 7, Height: 2}},
			{Region: Region{X: 7, Y: 0, Width: 8, Height: 2}},
			{Region: Region{X: 0, Y: 2, Width: 7, Height: 2}},
			{Region: Region{X: 7, Y: 2, Width: 8, Height: 2}},
		})

		g = NewGridLayout()
		g.StretchHeight = true
		placements, err = g.Arrange(makeParent(), makeChildren(), Size{Width: 40, Height: 10}, true)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, placements, []ltWantPlacement{
			{Region: Region{X: 0, Y: 0, Width: 10, Height: 2}},
			{Region: Region{X: 10, Y: 0, Width: 10, Height: 2}},
			{Region: Region{X: 0, Y: 2, Width: 10, Height: 2}},
			{Region: Region{X: 10, Y: 2, Width: 10, Height: 2}},
		})
	})

	t.Run("child limits and offset", func(t *testing.T) {
		parent := ltStyled("parent", func(s *Styles) {
			_ = s.SetGridSizeColumns(2)
			_ = s.SetGridColumns("10 20")
			_ = s.SetGridRows("5 5")
		})
		parent.AppField = app
		c0 := ltStyled("c0", func(s *Styles) {
			_ = s.SetMinWidth(8)
			_ = s.SetMaxWidth(8)
			_ = s.SetOffset(Offset{X: 1, Y: 1})
		})
		c1 := ltStyled("c1", func(s *Styles) {
			_ = s.SetHeight(2)
			_ = s.SetPosition(PositionAbsolute)
		})
		g := NewGridLayout()
		placements, err := g.Arrange(parent, []any{c0, c1}, Size{Width: 40, Height: 10}, true)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, placements, []ltWantPlacement{
			{Region: Region{X: 0, Y: 0, Width: 8, Height: 5}, Offset: Offset{X: 1, Y: 1}},
			{Region: Region{X: 10, Y: 0, Width: 20, Height: 2}},
		})
	})

	t.Run("parent position absolute sets order", func(t *testing.T) {
		// Mirrors the upstream behaviour where the `absolute` flag is passed
		// positionally as WidgetPlacement.order (and absolute stays False).
		parent := ltStyled("parent", func(s *Styles) {
			_ = s.SetGridSizeColumns(2)
			_ = s.SetGridColumns("10 20")
			_ = s.SetGridRows("5 5")
			_ = s.SetPosition(PositionAbsolute)
		})
		parent.AppField = app
		c0 := ltStyled("c0", func(s *Styles) {
			_ = s.SetMinWidth(8)
			_ = s.SetMaxWidth(8)
			_ = s.SetOffset(Offset{X: 1, Y: 1})
		})
		c1 := ltStyled("c1", func(s *Styles) {
			_ = s.SetHeight(2)
			_ = s.SetPosition(PositionAbsolute)
		})
		g := NewGridLayout()
		placements, err := g.Arrange(parent, []any{c0, c1}, Size{Width: 40, Height: 10}, true)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, placements, []ltWantPlacement{
			{Region: Region{X: 0, Y: 0, Width: 8, Height: 5}, Offset: Offset{X: 1, Y: 1}},
			{Region: Region{X: 10, Y: 0, Width: 20, Height: 2}, Order: 1},
		})
	})

	t.Run("fractional rows", func(t *testing.T) {
		parent := ltStyled("parent", func(s *Styles) {
			_ = s.SetGridSizeColumns(2)
			_ = s.SetGridColumns("10 10")
			_ = s.SetGridRows("1fr 2fr")
		})
		parent.AppField = app
		children := make([]any, 4)
		for i := range children {
			children[i] = ltNewWidget("c", nil, nil)
		}
		g := NewGridLayout()
		placements, err := g.Arrange(parent, children, Size{Width: 40, Height: 9}, true)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, placements, []ltWantPlacement{
			{Region: Region{X: 0, Y: 0, Width: 10, Height: 3}},
			{Region: Region{X: 10, Y: 0, Width: 10, Height: 3}},
			{Region: Region{X: 0, Y: 3, Width: 10, Height: 6}},
			{Region: Region{X: 10, Y: 3, Width: 10, Height: 6}},
		})
	})
}

// ---------------------------------------------------------------------------
// StreamLayout
// ---------------------------------------------------------------------------

func TestLtStreamLayout(t *testing.T) {
	app := &ltApp{Size: Size{Width: 80, Height: 24}, ViewportSize: Size{Width: 80, Height: 24}}
	screen := &ltScreen{layoutWidgets: make(map[any]map[any]struct{})}
	parent := ltNewWidget("parent", nil, nil)
	parent.AppField = app
	parent.ScreenField = screen

	makeBase := func(margin Spacing, padding int, maxHeight, minHeight any, contentHeight int) *ltWidget {
		base := NewStyles()
		if err := base.SetMargin(margin); err != nil {
			t.Fatal(err)
		}
		if padding != 0 {
			if err := base.SetPadding(padding); err != nil {
				t.Fatal(err)
			}
		}
		if maxHeight != nil {
			if err := base.SetMaxHeight(maxHeight); err != nil {
				t.Fatal(err)
			}
		}
		if minHeight != nil {
			if err := base.SetMinHeight(minHeight); err != nil {
				t.Fatal(err)
			}
		}
		w := ltNewWidget("child", base, NewStyles())
		h := contentHeight
		w.GetContentHeightFn = func(container, viewport Size, width int) int { return h }
		return w
	}

	c0 := makeBase(Spacing{Top: 1, Right: 0, Bottom: 1, Left: 0}, 1, nil, nil, 3)
	c1 := makeBase(Spacing{Top: 2, Right: 1, Bottom: 0, Left: 1}, 0, nil, nil, 2)
	c2 := makeBase(Spacing{}, 0, 4, nil, 10)
	c3 := makeBase(Spacing{}, 0, nil, 5, 2)

	layout := NewStreamLayout()
	if layout.LayoutName() != "stream" || layout.String() != "<stream>" {
		t.Errorf("layout name/repr = %q/%q", layout.LayoutName(), layout.String())
	}
	placements, err := layout.Arrange(parent, []any{c0, c1, c2, c3}, Size{Width: 40, Height: 20}, true)
	if err != nil {
		t.Fatal(err)
	}
	ltAssertPlacements(t, placements, []ltWantPlacement{
		{Region: Region{X: 0, Y: 1, Width: 40, Height: 5}, Margin: Spacing{Top: 1, Right: 0, Bottom: 1, Left: 0}},
		{Region: Region{X: 1, Y: 8, Width: 38, Height: 2}, Margin: Spacing{Top: 2, Right: 1, Bottom: 0, Left: 1}},
		{Region: Region{X: 0, Y: 10, Width: 40, Height: 4}},
		{Region: Region{X: 0, Y: 14, Width: 40, Height: 5}},
	})

	// Inline styles are ignored by the stream layout (only base styles are
	// read in the loop), while the initial previous margin uses merged styles.
	t.Run("inline styles ignored", func(t *testing.T) {
		base := NewStyles()
		inline := NewStyles()
		if err := inline.SetMargin(Spacing{Top: 5, Right: 5, Bottom: 5, Left: 5}); err != nil {
			t.Fatal(err)
		}
		if err := inline.SetMaxHeight(1); err != nil {
			t.Fatal(err)
		}
		w := ltNewWidget("inline", base, inline)
		w.GetContentHeightFn = func(container, viewport Size, width int) int { return 3 }
		placements, err := layout.Arrange(parent, []any{w}, Size{Width: 40, Height: 20}, true)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, placements, []ltWantPlacement{
			{Region: Region{X: 0, Y: 5, Width: 40, Height: 3}},
		})
	})

	// Prepopulate from cached placements.
	c4 := makeBase(Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}, 0, nil, nil, 1)
	placements, err = layout.Arrange(parent, []any{c0, c1, c2, c3, c4}, Size{Width: 40, Height: 20}, true)
	if err != nil {
		t.Fatal(err)
	}
	ltAssertPlacements(t, placements, []ltWantPlacement{
		{Region: Region{X: 0, Y: 1, Width: 40, Height: 5}, Margin: Spacing{Top: 1, Right: 0, Bottom: 1, Left: 0}},
		{Region: Region{X: 1, Y: 8, Width: 38, Height: 2}, Margin: Spacing{Top: 2, Right: 1, Bottom: 0, Left: 1}},
		{Region: Region{X: 0, Y: 10, Width: 40, Height: 4}},
		{Region: Region{X: 0, Y: 14, Width: 40, Height: 5}},
		{Region: Region{X: 1, Y: 20, Width: 38, Height: 1}, Margin: Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}},
	})

	// Widgets registered in screen._layout_widgets stop prepopulation.
	screen.layoutWidgets[parent] = map[any]struct{}{c2: {}}
	c5 := makeBase(Spacing{}, 0, nil, nil, 2)
	placements, err = layout.Arrange(parent, []any{c0, c1, c2, c3, c4, c5}, Size{Width: 40, Height: 20}, true)
	if err != nil {
		t.Fatal(err)
	}
	ltAssertPlacements(t, placements, []ltWantPlacement{
		{Region: Region{X: 0, Y: 1, Width: 40, Height: 5}, Margin: Spacing{Top: 1, Right: 0, Bottom: 1, Left: 0}},
		{Region: Region{X: 1, Y: 8, Width: 38, Height: 2}, Margin: Spacing{Top: 2, Right: 1, Bottom: 0, Left: 1}},
		{Region: Region{X: 0, Y: 10, Width: 40, Height: 4}},
		{Region: Region{X: 0, Y: 14, Width: 40, Height: 5}},
		{Region: Region{X: 1, Y: 20, Width: 38, Height: 1}, Margin: Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}},
		{Region: Region{X: 0, Y: 22, Width: 40, Height: 2}},
	})

	// A changed margin after caching uses the cached placement for
	// prepopulated widgets.
	if err := c1.StylesField.Base().SetMargin(Spacing{}); err != nil {
		t.Fatal(err)
	}
	placements, err = layout.Arrange(parent, []any{c0, c1, c2, c3, c4, c5}, Size{Width: 40, Height: 20}, true)
	if err != nil {
		t.Fatal(err)
	}
	if placements[1].Region != (Region{X: 1, Y: 8, Width: 38, Height: 2}) {
		t.Errorf("cached margin placement = %s, want unchanged (1,8,38,2)", placements[1].Region)
	}

	// Width change invalidates the cache.
	layout2 := NewStreamLayout()
	if _, err := layout2.Arrange(parent, []any{c0, c1}, Size{Width: 40, Height: 20}, true); err != nil {
		t.Fatal(err)
	}
	placements, err = layout2.Arrange(parent, []any{c0, c1}, Size{Width: 30, Height: 20}, true)
	if err != nil {
		t.Fatal(err)
	}
	ltAssertPlacements(t, placements, []ltWantPlacement{
		{Region: Region{X: 0, Y: 1, Width: 30, Height: 5}, Margin: Spacing{Top: 1, Right: 0, Bottom: 1, Left: 0}},
		{Region: Region{X: 0, Y: 7, Width: 30, Height: 2}},
	})

	// Empty children returns an empty slice.
	empty, err := layout2.Arrange(parent, nil, Size{Width: 40, Height: 20}, true)
	if err != nil || len(empty) != 0 {
		t.Errorf("Arrange(empty) = %v, %v", empty, err)
	}

	// get_content_width uses the scrollable content region width.
	t.Run("content width", func(t *testing.T) {
		w := ltNewWidget("w", nil, nil)
		w.RegionValue = Region{X: 0, Y: 0, Width: 33, Height: 7}
		width, err := layout2.GetContentWidth(w, Size{Width: 80, Height: 24}, Size{Width: 80, Height: 24})
		if err != nil {
			t.Fatal(err)
		}
		if width != 33 {
			t.Errorf("GetContentWidth = %d, want 33", width)
		}
	})

	// get_content_height arranges the widget's children.
	t.Run("content height", func(t *testing.T) {
		emptyHolder := ltNewWidget("empty", nil, nil)
		height, err := layout2.GetContentHeight(emptyHolder, Size{Width: 80, Height: 24}, Size{Width: 80, Height: 24}, 10)
		if err != nil || height != 0 {
			t.Errorf("GetContentHeight(empty) = %d, %v; want 0", height, err)
		}
		child := ltStyled("child", func(s *Styles) { _ = s.SetHeight(2) })
		holder := ltNewWidget("holder", nil, nil)
		holder.ChildrenField = []any{child}
		holder.LayoutValue = NewVerticalLayout()
		holder.ArrangeFn = func(size Size, optimal bool) (DockArrangeResult, error) {
			placements, err := holder.LayoutValue.Arrange(holder, holder.ChildrenField, size, !optimal)
			if err != nil {
				return DockArrangeResult{}, err
			}
			return DockArrangeResult{Placements: placements}, nil
		}
		height, err = layout2.GetContentHeight(holder, Size{Width: 80, Height: 24}, Size{Width: 80, Height: 24}, 10)
		if err != nil || height != 2 {
			t.Errorf("GetContentHeight(holder) = %d, %v; want 2", height, err)
		}
	})
}

// ltCustomLayout is a minimal custom layout used to test the factory.
type ltCustomLayout struct{ BaseLayout }

// Arrange implements Layout.
func (l *ltCustomLayout) Arrange(parent any, children []any, size Size, greedy bool) (ArrangeResult, error) {
	return nil, nil
}

// ---------------------------------------------------------------------------
// Layout factory
// ---------------------------------------------------------------------------

func TestLtLayoutFactory(t *testing.T) {
	for _, name := range []string{"horizontal", "grid", "vertical", "stream"} {
		layout, err := GetLayout(name)
		if err != nil {
			t.Fatalf("GetLayout(%q): %v", name, err)
		}
		if layout.LayoutName() != name {
			t.Errorf("GetLayout(%q).LayoutName() = %q", name, layout.LayoutName())
		}
	}
	switch layout, _ := GetLayout("horizontal"); layout.(type) {
	case *HorizontalLayout:
	default:
		t.Errorf("GetLayout(horizontal) = %T, want *HorizontalLayout", layout)
	}
	switch layout, _ := GetLayout("grid"); layout.(type) {
	case *GridLayout:
	default:
		t.Errorf("GetLayout(grid) = %T, want *GridLayout", layout)
	}
	switch layout, _ := GetLayout("vertical"); layout.(type) {
	case *VerticalLayout:
	default:
		t.Errorf("GetLayout(vertical) = %T, want *VerticalLayout", layout)
	}
	switch layout, _ := GetLayout("stream"); layout.(type) {
	case *StreamLayout:
	default:
		t.Errorf("GetLayout(stream) = %T, want *StreamLayout", layout)
	}

	_, err := GetLayout("nope")
	if err == nil {
		t.Fatal("GetLayout(nope) should fail")
	}
	var missing *MissingLayout
	if !errors.As(err, &missing) {
		t.Fatalf("GetLayout(nope) error = %T, want *MissingLayout", err)
	}
	if want := "no layout called 'nope', valid layouts"; err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
	if missing.Name != "nope" {
		t.Errorf("MissingLayout.Name = %q", missing.Name)
	}

	// RegisterLayout adds and removes layouts.
	RegisterLayout("lt-custom", func() Layout {
		return &ltCustomLayout{BaseLayout: BaseLayout{Name: "lt-custom"}}
	})
	layout, err := GetLayout("lt-custom")
	if err != nil || layout.LayoutName() != "lt-custom" {
		t.Errorf("GetLayout(lt-custom) = %v, %v", layout, err)
	}
	if _, ok := LayoutMap()["lt-custom"]; !ok {
		t.Errorf("LayoutMap() missing lt-custom")
	}
	RegisterLayout("lt-custom", nil)
	if _, err := GetLayout("lt-custom"); err == nil {
		t.Errorf("GetLayout(lt-custom) should fail after removal")
	}
	// LayoutMap returns a copy.
	m := LayoutMap()
	delete(m, "vertical")
	if _, err := GetLayout("vertical"); err != nil {
		t.Errorf("mutating LayoutMap() result affected the registry")
	}
}

// ---------------------------------------------------------------------------
// BaseLayout content size and keyline
// ---------------------------------------------------------------------------

func TestLtBaseLayoutContentSize(t *testing.T) {
	layout := &VerticalLayout{BaseLayout: BaseLayout{Name: "vertical"}}

	empty := ltNewWidget("empty", nil, nil)
	width, err := layout.GetContentWidth(empty, Size{Width: 80, Height: 24}, Size{Width: 80, Height: 24})
	if err != nil || width != 0 {
		t.Errorf("GetContentWidth(empty) = %d, %v; want 0", width, err)
	}
	height, err := layout.GetContentHeight(empty, Size{Width: 80, Height: 24}, Size{Width: 80, Height: 24}, 10)
	if err != nil || height != 0 {
		t.Errorf("GetContentHeight(empty) = %d, %v; want 0", height, err)
	}

	parent := ltNewWidget("parent", nil, nil)
	children := []any{
		ltStyled("c1", func(s *Styles) { _ = s.SetHeight(2) }),
		ltStyled("c2", func(s *Styles) { _ = s.SetHeight(3) }),
	}
	parent.ChildrenField = children
	parent.LayoutValue = layout
	parent.ArrangeFn = func(size Size, optimal bool) (DockArrangeResult, error) {
		placements, err := layout.Arrange(parent, children, size, !optimal)
		if err != nil {
			return DockArrangeResult{}, err
		}
		return DockArrangeResult{Placements: placements}, nil
	}

	width, err = layout.GetContentWidth(parent, Size{Width: 80, Height: 24}, Size{Width: 80, Height: 24})
	if err != nil || width != 0 {
		t.Errorf("GetContentWidth(shrink) = %d, %v; want 0", width, err)
	}
	parent.ShrinkValue = false
	width, err = layout.GetContentWidth(parent, Size{Width: 80, Height: 24}, Size{Width: 80, Height: 24})
	if err != nil || width != 80 {
		t.Errorf("GetContentWidth(no shrink) = %d, %v; want 80", width, err)
	}
	height, err = layout.GetContentHeight(parent, Size{Width: 80, Height: 24}, Size{Width: 80, Height: 24}, 10)
	if err != nil || height != 5 {
		t.Errorf("GetContentHeight = %d, %v; want 5", height, err)
	}
}

func TestLtBaseLayoutRenderKeyline(t *testing.T) {
	layout := &VerticalLayout{BaseLayout: BaseLayout{Name: "vertical"}}

	parent := ltStyled("parent", func(s *Styles) {
		_ = s.SetKeyline(EdgeStyle{Edge: EdgeType("thin"), Color: NewColor(255, 0, 0)})
		_ = s.SetBackground(NewColor(0, 0, 0))
	})
	parent.RegionValue = Region{X: 0, Y: 0, Width: 20, Height: 10}
	parent.ContainerSizeValue = Size{Width: 20, Height: 10}
	parent.OuterSizeValue = Size{Width: 20, Height: 10}
	parent.RichStyleValue = rich.NewStyle(rich.WithBgcolor("#000000"))

	c1 := ltNewWidget("c1", nil, nil)
	c1.RegionValue = Region{X: 2, Y: 1, Width: 10, Height: 3}
	c2 := ltNewWidget("c2", nil, nil)
	c2.RegionValue = Region{X: 4, Y: 5, Width: 12, Height: 2}
	hidden := ltNewWidget("hidden", nil, nil)
	hidden.RegionValue = Region{X: 0, Y: 0, Width: 1, Height: 1}
	hidden.VisibleValue = false
	parent.ChildrenField = []any{c1, c2, hidden}

	keyline, err := layout.RenderKeyline(parent)
	if err != nil {
		t.Fatalf("RenderKeyline: %v", err)
	}
	if keyline == nil {
		t.Fatal("RenderKeyline returned nil")
	}
	segments := keyline.Render(nil, rich.ConsoleOptions{})
	var lines []string
	var builder strings.Builder
	for _, segment := range segments {
		if segment.Text == "\n" {
			lines = append(lines, builder.String())
			builder.Reset()
			continue
		}
		builder.WriteString(segment.Text)
	}
	if builder.Len() > 0 {
		lines = append(lines, builder.String())
	}
	wantLines := []string{
		" ┌──────────┐       ",
		" │          │       ",
		" │          │       ",
		" │          │       ",
		" └─┬────────┴───┐   ",
		"   │            │   ",
		"   │            │   ",
		"   └────────────┘   ",
		"                    ",
		"                    ",
	}
	if len(lines) != len(wantLines) {
		t.Fatalf("keyline rendered %d lines, want %d: %q", len(lines), len(wantLines), lines)
	}
	for index, want := range wantLines {
		if lines[index] != want {
			t.Errorf("keyline line %d = %q, want %q", index, lines[index], want)
		}
	}

	// An invalid keyline edge type returns an error (Python raises KeyError).
	bad := ltStyled("bad", func(s *Styles) {
		_ = s.SetKeyline(EdgeStyle{Edge: EdgeType("ascii"), Color: NewColor(255, 0, 0)})
	})
	bad.RegionValue = Region{X: 0, Y: 0, Width: 5, Height: 5}
	if _, err := layout.RenderKeyline(bad); err == nil {
		t.Errorf("RenderKeyline with invalid edge type should error")
	}
}

// ---------------------------------------------------------------------------
// Reflection helpers: value conversions and member lookup
// ---------------------------------------------------------------------------

type ltTestError struct{ msg string }

func (e *ltTestError) Error() string { return e.msg }

// ltReflectTarget provides methods exercising the reflection call helpers.
type ltReflectTarget struct {
	Exported int
}

func (ltReflectTarget) Zero() string           { return "zero" }
func (ltReflectTarget) ValueWithArg(a int) int { return a }
func (ltReflectTarget) Variadic(base int, rest ...int) int {
	total := base
	for _, value := range rest {
		total += value
	}
	return total
}
func (ltReflectTarget) TakesPointer(p *Offset) bool { return p == nil }
func (ltReflectTarget) TakesAny(v any) bool         { return v == nil }
func (ltReflectTarget) TakesInt(v int) int          { return v }
func (ltReflectTarget) NilResult() any              { return nil }

func TestLtPaintOrderHelpers(t *testing.T) {
	compareCases := []struct {
		name string
		a, b []PaintOrder
		want int
	}{
		{"equal", []PaintOrder{{0, 0, 0}}, []PaintOrder{{0, 0, 0}}, 0},
		{"empty", nil, nil, 0},
		{"first less", []PaintOrder{{0, 0, 0}}, []PaintOrder{{1, 0, 0}}, -1},
		{"first greater", []PaintOrder{{2, 0, 0}}, []PaintOrder{{1, 0, 0}}, 1},
		{"second less", []PaintOrder{{0, 1, 0}}, []PaintOrder{{0, 2, 0}}, -1},
		{"second greater", []PaintOrder{{0, 3, 0}}, []PaintOrder{{0, 2, 0}}, 1},
		{"third less", []PaintOrder{{0, 0, -1}}, []PaintOrder{{0, 0, 0}}, -1},
		{"third greater", []PaintOrder{{0, 0, 2}}, []PaintOrder{{0, 0, 0}}, 1},
		{"shorter prefix", []PaintOrder{{0, 0, 0}}, []PaintOrder{{0, 0, 0}, {0, 0, -1}}, -1},
		{"longer prefix", []PaintOrder{{0, 0, 0}, {0, 0, -1}}, []PaintOrder{{0, 0, 0}}, 1},
		{"second tuple differs", []PaintOrder{{0, 0, 0}, {1, 0, 0}}, []PaintOrder{{0, 0, 0}, {0, 1, 0}}, 1},
	}
	for _, testCase := range compareCases {
		if got := layoutComparePaintOrder(testCase.a, testCase.b); got != testCase.want {
			t.Errorf("%s: layoutComparePaintOrder = %d, want %d", testCase.name, got, testCase.want)
		}
	}

	orders := [][]PaintOrder{
		{{0, 0, 0}},
		{{1, 0, 0}},
		{{0, 0, 0}},
		{{0, 1, 0}},
	}
	indices := []int{0, 1, 2, 3}
	layoutSortByPaintOrderDesc(orders, indices)
	wantIndices := []int{1, 3, 0, 2}
	for index := range wantIndices {
		if indices[index] != wantIndices[index] {
			t.Errorf("sorted indices = %v, want %v", indices, wantIndices)
			break
		}
	}
}

func TestLtSameWidget(t *testing.T) {
	type ltSliceHolder struct{ data []int }
	p1 := &ltSliceHolder{}
	p2 := &ltSliceHolder{}
	other := "other"
	slice := []int{1, 2}
	cases := []struct {
		name string
		a, b any
		want bool
	}{
		{"both nil", nil, nil, true},
		{"a nil", nil, p1, false},
		{"b nil", p1, nil, false},
		{"same pointer", p1, p1, true},
		{"different pointers", p1, p2, false},
		{"different types", p1, &other, false},
		{"equal comparable values", 5, 5, true},
		{"different comparable values", 5, 6, false},
		{"strings", "a", "a", true},
		{"slices are not pointers", slice, slice, false},
	}
	for _, testCase := range cases {
		if got := layoutSameWidget(testCase.a, testCase.b); got != testCase.want {
			t.Errorf("%s: layoutSameWidget = %v, want %v", testCase.name, got, testCase.want)
		}
	}
}

// ---------------------------------------------------------------------------
// Reactive / numeric scroll setters
// ---------------------------------------------------------------------------

type ltReactive struct {
	name  string
	value any
}

func (r *ltReactive) Name() string  { return r.name }
func (r *ltReactive) Set(value any) { r.value = value }

type ltReactiveTarget struct {
	ScrollY          *ltReactive
	ScrollTargetY    *ltReactive
	Position         *ltReactive
	ReactivePosition *ltReactive
}

type ltScrollFields struct {
	ScrollY       float64
	ScrollTargetY float64
	Position      float64
	Float32Value  float32
	IntValue      int
	label         float64
}

type ltScrollSetters struct {
	ScrollYValue  float64
	TargetValue   float64
	PositionValue float64
}

func (w *ltScrollSetters) SetScrollY(value float64) error       { w.ScrollYValue = value; return nil }
func (w *ltScrollSetters) SetScrollTargetY(value float64) error { w.TargetValue = value; return nil }
func (w *ltScrollSetters) SetPosition(value float64) error      { w.PositionValue = value; return nil }

// ---------------------------------------------------------------------------
// Field-only widget accessors
// ---------------------------------------------------------------------------

type ltFieldWidget struct {
	Styles                   *RenderStyles
	App                      any
	Screen                   any
	Parent                   any
	Children                 []any
	DisplayedChildren        []any
	Display                  bool
	Visible                  bool
	Shrink                   bool
	Loading                  bool
	IsMounted                bool
	IsContainer              bool
	IsScrollable             bool
	Layer                    string
	Layers                   []string
	AbsoluteOffset           *Offset
	OuterSize                Size
	ContainerSize            Size
	VirtualSize              Size
	Region                   Region
	ContentRegion            Region
	ScrollableContentRegion  Region
	ScrollOffset             Offset
	ScrollbarGutterSpacing   Spacing
	Gutter                   Spacing
	ShowVerticalScrollbar    bool
	ShowHorizontalScrollbar  bool
	ScrollbarSizeVertical    int
	ScrollbarSizeHorizontal  int
	Anchored                 bool
	AnchorReleased           bool
	CoverWidget              any
	VerticalScrollbar        any
	HorizontalScrollbar      any
	ScrollbarCorner          any
	RichStyle                rich.Style
	HoverStyle               rich.Style
	LinkStyleHover           *rich.Style
	BorderTitle              *Content
	BorderSubtitle           *Content
	TitleStyleInformation    []any
	SubtitleStyleInformation []any
	AutoLinks                bool
	Opacity                  float64
	Extrema                  Extrema
	Layout                   Layout
}

type ltChildrenOnly struct {
	Children []any
}

type ltContainerFallback struct {
	Styles   *RenderStyles
	Children []any
}

type ltOpacityHolder struct {
	Styles *RenderStyles
	Parent any
}

type ltExtremaSetter struct {
	value Extrema
	calls int
}

func (w *ltExtremaSetter) SetExtrema(extrema Extrema) {
	w.calls++
	w.value = extrema
}

type ltLabelStyleWidget struct {
	*ltWidget
	titleCalls    int
	subtitleCalls int
}

func (w *ltLabelStyleWidget) GetTitleStyleInformation(background Color) (Color, Color, Style) {
	w.titleCalls++
	return NewColor(1, 1, 1), background, NewStyle(WithStyleItalic(true))
}

func (w *ltLabelStyleWidget) GetSubtitleStyleInformation(background Color) (Color, Color, Style) {
	w.subtitleCalls++
	return NewColor(2, 2, 2), background, NewStyle(WithStyleUnderline(true))
}

func TestLtLabelStyleInformation(t *testing.T) {
	background := NewColor(0, 0, 0)

	// Method-based lookup.
	widget := &ltLabelStyleWidget{ltWidget: ltNewWidget("label", nil, nil)}
	color, bg, style := layoutWidgetTitleStyleInformation(widget, background)
	if widget.titleCalls != 1 || color != NewColor(1, 1, 1) || bg != background || !style.Equal(NewStyle(WithStyleItalic(true))) {
		t.Errorf("title style information = %v, %v, %v (calls=%d)", color, bg, style, widget.titleCalls)
	}
	color, bg, style = layoutWidgetSubtitleStyleInformation(widget, background)
	if widget.subtitleCalls != 1 || color != NewColor(2, 2, 2) || bg != background || !style.Equal(NewStyle(WithStyleUnderline(true))) {
		t.Errorf("subtitle style information = %v, %v, %v (calls=%d)", color, bg, style, widget.subtitleCalls)
	}

	// Styles fallback.
	plain := ltStyled("plain", func(s *Styles) {
		_ = s.SetBorderTitleColor(NewColor(9, 9, 9))
		_ = s.SetBorderTitleBackground(NewColor(8, 8, 8))
		_ = s.SetBorderSubtitleColor(NewColor(7, 7, 7))
		_ = s.SetBorderSubtitleBackground(NewColor(6, 6, 6))
	})
	color, bg, _ = layoutWidgetTitleStyleInformation(plain, background)
	if color != NewColor(9, 9, 9) || bg != NewColor(8, 8, 8) {
		t.Errorf("title style fallback = %v, %v", color, bg)
	}
	color, bg, _ = layoutWidgetSubtitleStyleInformation(plain, background)
	if color != NewColor(7, 7, 7) || bg != NewColor(6, 6, 6) {
		t.Errorf("subtitle style fallback = %v, %v", color, bg)
	}

	// Automatic contrast colors.
	autoTitle := ltStyled("auto", func(s *Styles) {
		_ = s.SetAutoBorderTitleColor(true)
		_ = s.SetBorderTitleColor(NewColorAlpha(200, 100, 50, 0.7))
		_ = s.SetAutoBorderSubtitleColor(true)
		_ = s.SetBorderSubtitleColor(NewColorAlpha(50, 100, 200, 0.7))
	})
	wantTitleColor := background.GetContrastText(autoTitle.StylesField.BorderTitleColor().A)
	color, _, _ = layoutWidgetTitleStyleInformation(autoTitle, background)
	if color != wantTitleColor {
		t.Errorf("auto title color = %v, want %v", color, wantTitleColor)
	}
	wantSubtitleColor := background.GetContrastText(autoTitle.StylesField.BorderSubtitleColor().A)
	color, _, _ = layoutWidgetSubtitleStyleInformation(autoTitle, background)
	if color != wantSubtitleColor {
		t.Errorf("auto subtitle color = %v, want %v", color, wantSubtitleColor)
	}

	// No styles at all.
	color, bg, style = layoutWidgetTitleStyleInformation(struct{}{}, background)
	if color != Transparent || bg != Transparent || !style.Equal(NullStyle) {
		t.Errorf("title style no styles = %v, %v, %v", color, bg, style)
	}
}

// ---------------------------------------------------------------------------
// Line filters
// ---------------------------------------------------------------------------

type ltFilterStub struct{ enabled bool }

func (f *ltFilterStub) Apply(segments []rich.Segment, background Color) []rich.Segment {
	return segments
}
func (f *ltFilterStub) IsEnabled() bool { return f.enabled }

type ltFilterApplier struct{ calls int }

func (a *ltFilterApplier) Apply(segments []rich.Segment, background Color) []rich.Segment {
	a.calls++
	return segments
}

// ---------------------------------------------------------------------------
// Box model providers
// ---------------------------------------------------------------------------

type ltConstrainProvider struct {
	ltWidget
	model BoxModel
	err   error
	calls int
}

func (w *ltConstrainProvider) GetBoxModelConstrain(container Size, viewport Size, widthFraction, heightFraction *big.Rat, constrainWidth bool, greedy bool) (BoxModel, error) {
	w.calls++
	return w.model, w.err
}

type ltConstrainedMethodWidget struct {
	ltWidget
	model BoxModel
	err   error
	calls int
}

func (w *ltConstrainedMethodWidget) GetBoxModelWithConstrain(container Size, viewport Size, widthFraction, heightFraction *big.Rat, constrainWidth bool, greedy bool) (BoxModel, error) {
	w.calls++
	return w.model, w.err
}

type ltBoxProvider struct {
	styles *RenderStyles
	model  BoxModel
	err    error
	calls  int
}

func (p *ltBoxProvider) Styles() *RenderStyles { return p.styles }
func (p *ltBoxProvider) GetBoxModel(size Size, viewport Size, widthFraction, heightFraction *big.Rat, greedy bool) (BoxModel, error) {
	p.calls++
	return p.model, p.err
}

type ltBoxReflected struct {
	model *BoxModel
	err   error
	calls int
}

func (p *ltBoxReflected) GetBoxModel(size Size, viewport Size, widthFraction, heightFraction *big.Rat, greedy bool) (*BoxModel, error) {
	p.calls++
	return p.model, p.err
}

type ltBoxWrong struct {
	calls int
}

func (p *ltBoxWrong) GetBoxModel(size Size, viewport Size, widthFraction, heightFraction *big.Rat, greedy bool) (string, error) {
	p.calls++
	return "not a box model", nil
}

func TestLtBoxModelProviders(t *testing.T) {
	container := Size{Width: 100, Height: 50}
	viewport := Size{Width: 80, Height: 24}
	widthFraction := resolveRatFromInt(12)
	heightFraction := resolveRatFromInt(34)
	model := NewBoxModel(resolveRatFromInt(22), resolveRatFromInt(44), Spacing{Top: 1})

	// nil widget returns an empty box model.
	if got, err := layoutWidgetGetBoxModel(nil, container, viewport, widthFraction, heightFraction, false, false); err != nil || !got.Equal(NewBoxModel(resolveRatFromInt(0), resolveRatFromInt(0), Spacing{})) {
		t.Errorf("layoutWidgetGetBoxModel(nil) = %v, %v", got, err)
	}

	// boxModelConstrainProvider interface.
	constrainProvider := &ltConstrainProvider{model: model}
	got, err := layoutWidgetGetBoxModel(constrainProvider, container, viewport, widthFraction, heightFraction, true, false)
	if err != nil || !got.Equal(model) || constrainProvider.calls != 1 {
		t.Errorf("constrain provider = %v, %v (calls=%d)", got, err, constrainProvider.calls)
	}
	constrainProviderErr := &ltConstrainProvider{err: errors.New("constrain boom")}
	if _, err := layoutWidgetGetBoxModel(constrainProviderErr, container, viewport, widthFraction, heightFraction, true, false); err == nil || err.Error() != "constrain boom" {
		t.Errorf("constrain provider error = %v", err)
	}

	// Named constrain methods found by reflection.
	constrained := &ltConstrainedMethodWidget{model: model}
	got, err = layoutWidgetGetBoxModel(constrained, container, viewport, widthFraction, heightFraction, true, false)
	if err != nil || !got.Equal(model) || constrained.calls != 1 {
		t.Errorf("constrain method widget = %v, %v (calls=%d)", got, err, constrained.calls)
	}
	constrainedErr := &ltConstrainedMethodWidget{err: errors.New("method boom")}
	if _, err := layoutWidgetGetBoxModel(constrainedErr, container, viewport, widthFraction, heightFraction, false, false); err == nil || err.Error() != "method boom" {
		t.Errorf("constrain method error = %v", err)
	}

	// BoxModelProvider interface (GetBoxModel with value return).
	provider := &ltBoxProvider{model: model}
	got, err = layoutWidgetGetBoxModel(provider, container, viewport, widthFraction, heightFraction, false, false)
	if err != nil || !got.Equal(model) || provider.calls != 1 {
		t.Errorf("box provider = %v, %v (calls=%d)", got, err, provider.calls)
	}
	providerErr := &ltBoxProvider{err: errors.New("provider boom")}
	if _, err := layoutWidgetGetBoxModel(providerErr, container, viewport, widthFraction, heightFraction, false, false); err == nil || err.Error() != "provider boom" {
		t.Errorf("box provider error = %v", err)
	}

	// Reflected GetBoxModel returning a pointer.
	reflected := &ltBoxReflected{model: &model}
	got, err = layoutWidgetGetBoxModel(reflected, container, viewport, widthFraction, heightFraction, false, false)
	if err != nil || !got.Equal(model) || reflected.calls != 1 {
		t.Errorf("reflected box = %v, %v (calls=%d)", got, err, reflected.calls)
	}
	if _, err := layoutWidgetGetBoxModel(&ltBoxReflected{model: &model, err: errors.New("reflect boom")}, container, viewport, widthFraction, heightFraction, false, false); err == nil || err.Error() != "reflect boom" {
		t.Errorf("reflected box error = %v", err)
	}
	if _, err := layoutWidgetGetBoxModel(&ltBoxReflected{}, container, viewport, widthFraction, heightFraction, false, false); err != nil {
		t.Errorf("reflected box nil model error: %v", err)
	}

	// Fallback without styles uses the container size when fractions are nil.
	got, err = layoutWidgetGetBoxModel(struct{}{}, container, viewport, nil, nil, false, false)
	if err != nil || !got.Equal(NewBoxModel(resolveRatFromInt(100), resolveRatFromInt(50), Spacing{})) {
		t.Errorf("fallback box without fractions = %v, %v", got, err)
	}
	got, err = layoutWidgetGetBoxModel(struct{}{}, container, viewport, widthFraction, heightFraction, true, false)
	if err != nil || !got.Equal(NewBoxModel(widthFraction, heightFraction, Spacing{})) {
		t.Errorf("fallback box constrainWidth = %v, %v", got, err)
	}
}

// ---------------------------------------------------------------------------
// Relative children / parent auto dimensions
// ---------------------------------------------------------------------------

func TestLtRelativeChildrenAndParentAuto(t *testing.T) {
	if layoutScalarIsCells(nil) {
		t.Errorf("layoutScalarIsCells(nil) should be false")
	}
	cells := NewScalar(5, UnitCells, UnitWidth)
	auto := NewScalar(1, UnitAuto, UnitWidth)
	if !layoutScalarIsCells(&cells) {
		t.Errorf("layoutScalarIsCells(cells) should be true")
	}
	if layoutScalarIsCells(&auto) {
		t.Errorf("layoutScalarIsCells(auto) should be false")
	}

	// Parent auto dimensions.
	if layoutWidgetParentAutoWidth(nil) || layoutWidgetParentAutoHeight(nil) {
		t.Errorf("nil widget should not have auto parent")
	}
	if layoutWidgetParentAutoWidth(struct{}{}) || layoutWidgetParentAutoHeight(struct{}{}) {
		t.Errorf("widget without parent should not have auto parent")
	}
	autoWidthParent := ltStyled("aw", func(s *Styles) { _ = s.SetWidth("auto") })
	child := ltNewWidget("child", nil, nil)
	child.ParentField = autoWidthParent
	if !layoutWidgetParentAutoWidth(child) || layoutWidgetParentAutoHeight(child) {
		t.Errorf("auto width parent mismatch: width=%v height=%v", layoutWidgetParentAutoWidth(child), layoutWidgetParentAutoHeight(child))
	}
	autoHeightParent := ltStyled("ah", func(s *Styles) { _ = s.SetHeight("auto") })
	child2 := ltNewWidget("child2", nil, nil)
	child2.ParentField = autoHeightParent
	if layoutWidgetParentAutoWidth(child2) || !layoutWidgetParentAutoHeight(child2) {
		t.Errorf("auto height parent mismatch")
	}

	// Non-container always false.
	relativeWidth := ltStyled("rw", func(s *Styles) { _ = s.SetWidth("1fr") })
	relativeHeight := ltStyled("rh", func(s *Styles) { _ = s.SetHeight("1fr") })
	plainChild := ltNewWidget("plain", nil, nil)
	nonContainer := ltNewWidget("nc", nil, nil)
	nonContainer.Container = false
	nonContainer.ChildrenField = []any{relativeWidth}
	if layoutWidgetHasRelativeChildrenWidth(nonContainer) || layoutWidgetHasRelativeChildrenHeight(nonContainer) {
		t.Errorf("non-container should have no relative children")
	}

	containerWith := func(children ...any) *ltWidget {
		widget := ltNewWidget("container", nil, nil)
		widget.Container = true
		widget.ChildrenField = children
		return widget
	}
	if !layoutWidgetHasRelativeChildrenWidth(containerWith(plainChild, relativeWidth)) {
		t.Errorf("expected relative width child")
	}
	if !layoutWidgetHasRelativeChildrenHeight(containerWith(plainChild, relativeHeight)) {
		t.Errorf("expected relative height child")
	}
	if layoutWidgetHasRelativeChildrenWidth(containerWith(plainChild)) {
		t.Errorf("plain child should not be relative")
	}
	if layoutWidgetHasRelativeChildrenHeight(containerWith(plainChild)) {
		t.Errorf("plain child should not be relative in height")
	}
	// Hidden children are skipped (styles display none).
	hiddenRelativeWidth := ltStyled("hidden", func(s *Styles) {
		_ = s.SetWidth("1fr")
		_ = s.SetDisplay("none")
	})
	hiddenRelativeHeight := ltStyled("hidden", func(s *Styles) {
		_ = s.SetHeight("1fr")
		_ = s.SetDisplay("none")
	})
	if layoutWidgetHasRelativeChildrenWidth(containerWith(hiddenRelativeWidth)) {
		t.Errorf("display none width child should be skipped")
	}
	if layoutWidgetHasRelativeChildrenHeight(containerWith(hiddenRelativeHeight)) {
		t.Errorf("display none height child should be skipped")
	}
	// expand: optimal skips width children.
	optimalChild := ltStyled("optimal", func(s *Styles) {
		_ = s.SetWidth("1fr")
		_ = s.SetExpand("optimal")
	})
	if layoutWidgetHasRelativeChildrenWidth(containerWith(optimalChild)) {
		t.Errorf("expand optimal width child should be skipped")
	}
	// Children without styles are skipped.
	if layoutWidgetHasRelativeChildrenWidth(containerWith(struct{}{})) {
		t.Errorf("child without styles should be skipped")
	}
	// Recursion through auto-sized containers.
	leafWidth := ltStyled("leaf", func(s *Styles) { _ = s.SetWidth("1fr") })
	middle := ltNewWidget("middle", nil, nil)
	middle.Container = true
	middle.ChildrenField = []any{leafWidth}
	middle.StylesField = NewRenderStyles(nil, NewStyles(), NewStyles())
	if err := middle.StylesField.Inline().SetWidth("auto"); err != nil {
		t.Fatal(err)
	}
	if !layoutWidgetHasRelativeChildrenWidth(containerWith(middle)) {
		t.Errorf("nested auto width child should be detected")
	}
	leafHeight := ltStyled("leaf", func(s *Styles) { _ = s.SetHeight("1fr") })
	middleHeight := ltNewWidget("middle-height", nil, nil)
	middleHeight.Container = true
	middleHeight.ChildrenField = []any{leafHeight}
	middleHeight.StylesField = NewRenderStyles(nil, NewStyles(), NewStyles())
	if err := middleHeight.StylesField.Inline().SetHeight("auto"); err != nil {
		t.Fatal(err)
	}
	if !layoutWidgetHasRelativeChildrenHeight(containerWith(middleHeight)) {
		t.Errorf("nested auto height child should be detected")
	}
}

// ---------------------------------------------------------------------------
// Scrollbar placement conversions
// ---------------------------------------------------------------------------

type ltTwoField struct {
	Widget any
	Region Region
}

type ltTwoFieldReverse struct {
	Region Region
	Widget any
}

type ltAnyPair struct {
	A any
	B any
}

// ---------------------------------------------------------------------------
// Render, visual and misc helpers
// ---------------------------------------------------------------------------

type ltRenderOnly struct{ value any }

func (w ltRenderOnly) Render() any { return w.value }

type ltRenderWithError struct {
	value any
	err   error
}

func (w ltRenderWithError) Render() (any, error) { return w.value, w.err }

type ltRenderWidget struct {
	*ltWidget
	Renderable any
}

func (w *ltRenderWidget) Render() any { return w.Renderable }

func TestLtRenderAndVisualHelpers(t *testing.T) {
	if value, ok := layoutWidgetRender(ltRenderOnly{value: "hello"}); !ok || value != "hello" {
		t.Errorf("layoutWidgetRender = %v, %v", value, ok)
	}
	if value, ok := layoutWidgetRender(ltRenderWithError{value: "world"}); !ok || value != "world" {
		t.Errorf("layoutWidgetRender with error return = %v, %v", value, ok)
	}
	if _, ok := layoutWidgetRender(struct{}{}); ok {
		t.Errorf("layoutWidgetRender(no render) should fail")
	}
	if _, ok := layoutWidgetRender(nil); ok {
		t.Errorf("layoutWidgetRender(nil) should fail")
	}

	visual, err := layoutWidgetVisual(ltRenderOnly{value: "hello world"})
	if err != nil || visual == nil {
		t.Errorf("layoutWidgetVisual = %v, %v", visual, err)
	}
	if _, err := layoutWidgetVisual(ltRenderOnly{value: struct{}{}}); err == nil {
		t.Errorf("layoutWidgetVisual with unsupported renderable should error")
	}
	if _, err := layoutWidgetVisual(ltRenderOnly{value: nil}); err == nil {
		t.Errorf("layoutWidgetVisual with nil renderable should error")
	}

	// layoutWidgetIsSplit.
	if layoutWidgetIsSplit(ltNewWidget("plain", nil, nil)) {
		t.Errorf("plain widget should not be split")
	}
	splitWidget := ltStyled("split", func(s *Styles) { _ = s.SetSplit(DockEdgeTop) })
	if !layoutWidgetIsSplit(splitWidget) {
		t.Errorf("split widget should be split")
	}

	// layoutWidgetLayout fallbacks.
	if got := layoutWidgetLayout(nil); got == nil || got.LayoutName() != "vertical" {
		t.Errorf("layoutWidgetLayout(nil) = %v", got)
	}
	if got := layoutWidgetLayout(struct{}{}); got == nil || got.LayoutName() != "vertical" {
		t.Errorf("layoutWidgetLayout(empty) = %v", got)
	}
	horizontal := ltStyled("horizontal", func(s *Styles) { _ = s.SetLayout("horizontal") })
	if got := layoutWidgetLayout(horizontal); got == nil || got.LayoutName() != "horizontal" {
		t.Errorf("layoutWidgetLayout(horizontal) = %v", got)
	}
	vertical := ltStyled("vertical", func(s *Styles) { _ = s.SetLayout("vertical") })
	if got := layoutWidgetLayout(vertical); got == nil || got.LayoutName() != "vertical" {
		t.Errorf("layoutWidgetLayout(vertical) = %v", got)
	}
	fieldLayout := ltNewWidget("field-layout", nil, nil)
	fieldLayout.LayoutValue = NewHorizontalLayout()
	if got := layoutWidgetLayout(fieldLayout); got == nil || got.LayoutName() != "horizontal" {
		t.Errorf("layoutWidgetLayout(field) = %v", got)
	}

	// layoutWidgetIsDocked.
	if layoutWidgetIsDocked(ltNewWidget("plain", nil, nil)) {
		t.Errorf("plain widget should not be docked")
	}
	docked := ltStyled("docked", func(s *Styles) { _ = s.SetDock(DockEdgeTop) })
	if !layoutWidgetIsDocked(docked) {
		t.Errorf("docked widget should be docked")
	}
	if layoutWidgetIsDocked(nil) {
		t.Errorf("nil widget should not be docked")
	}

	// layoutWidgetNodes delegates to children.
	parentWithKids := ltNewWidget("parent", nil, nil)
	parentWithKids.ChildrenField = []any{parentWithKids, shownWidgetForTest()}
	if got := layoutWidgetNodes(parentWithKids); len(got) != 2 {
		t.Errorf("layoutWidgetNodes = %v", got)
	}
	if got := layoutWidgetNodes(nil); got != nil {
		t.Errorf("layoutWidgetNodes(nil) = %v", got)
	}
}

func shownWidgetForTest() *ltWidget { return ltNewWidget("shown", nil, nil) }

func TestLtGridLayoutAutoMinimum(t *testing.T) {
	app := &ltApp{Size: Size{Width: 80, Height: 24}, ViewportSize: Size{Width: 80, Height: 24}}
	parent := ltStyled("parent", func(s *Styles) {
		_ = s.SetGridSizeColumns(2)
		_ = s.SetGridColumns("1fr 1fr")
		_ = s.SetGridRows("2")
	})
	parent.AppField = app
	c0 := &ltRenderWidget{ltWidget: ltStyled("c0", nil), Renderable: "hello world"}
	c1 := &ltRenderWidget{ltWidget: ltStyled("c1", nil), Renderable: "hi there!"}

	g := NewGridLayout()
	g.AutoMinimum = true
	g.Shrink = true
	placements, err := g.Arrange(parent, []any{c0, c1}, Size{Width: 6, Height: 10}, true)
	if err != nil {
		t.Fatal(err)
	}
	ltAssertPlacements(t, placements, []ltWantPlacement{
		{Region: Region{X: 0, Y: 0, Width: 3, Height: 2}},
		{Region: Region{X: 3, Y: 0, Width: 3, Height: 2}},
	})

	g2 := NewGridLayout()
	g2.AutoMinimum = true
	g2.Shrink = true
	placements, err = g2.Arrange(parent, []any{c0, c1}, Size{Width: 40, Height: 10}, true)
	if err != nil {
		t.Fatal(err)
	}
	ltAssertPlacements(t, placements, []ltWantPlacement{
		{Region: Region{X: 0, Y: 0, Width: 20, Height: 2}},
		{Region: Region{X: 20, Y: 0, Width: 20, Height: 2}},
	})

	// A widget without a renderable propagates the visual error.
	bad := &ltRenderWidget{ltWidget: ltStyled("bad", nil), Renderable: nil}
	g3 := NewGridLayout()
	g3.AutoMinimum = true
	g3.Shrink = true
	if _, err := g3.Arrange(parent, []any{bad}, Size{Width: 6, Height: 10}, true); err == nil {
		t.Errorf("expected visual error from auto_minimum")
	}
}

// ---------------------------------------------------------------------------
// Remaining helper edge cases
// ---------------------------------------------------------------------------

type ltThemePointerApp struct{}

func (ltThemePointerApp) ANSITheme() *rich.TerminalTheme { return Monokai }

type ltThemeNilApp struct{}

func (ltThemeNilApp) ANSITheme() *rich.TerminalTheme { return nil }

type ltThemeValueApp struct{}

func (ltThemeValueApp) ANSITheme() rich.TerminalTheme { return *Monokai }

type ltOneArgArrange struct{ calls int }

func (w *ltOneArgArrange) Arrange(size Size) DockArrangeResult {
	w.calls++
	return DockArrangeResult{Placements: []WidgetPlacement{{Region: size.Region()}}}
}

type ltErrorArrange struct{}

func (ltErrorArrange) Arrange(size Size, optimal bool) (DockArrangeResult, error) {
	return DockArrangeResult{}, errors.New("arrange error")
}

type ltPointerArrange struct {
	result DockArrangeResult
}

func (w *ltPointerArrange) Arrange(size Size, optimal bool) *DockArrangeResult {
	return &w.result
}

type ltProcessLayoutError struct{}

func (ltProcessLayoutError) ProcessLayout(placements []WidgetPlacement) ([]WidgetPlacement, error) {
	return nil, errors.New("process error")
}

type ltProcessLayoutBad struct{}

func (ltProcessLayoutBad) ProcessLayout(placements []WidgetPlacement) string { return "bad" }

type ltProcessLayoutPointers struct{}

func (ltProcessLayoutPointers) ProcessLayout(placements []WidgetPlacement) []*WidgetPlacement {
	result := make([]*WidgetPlacement, len(placements))
	for index := range placements {
		result[index] = &placements[index]
	}
	return result
}

type ltProcessLayoutInvalid struct{}

func (ltProcessLayoutInvalid) ProcessLayout(placements []WidgetPlacement) []any {
	return []any{"bad"}
}

type ltContentError struct {
	widthErr  error
	heightErr error
}

func (w *ltContentError) GetContentWidth(container Size, viewport Size) (int, error) {
	return 0, w.widthErr
}

func (w *ltContentError) GetContentHeight(container Size, viewport Size, width int) (int, error) {
	return 0, w.heightErr
}

type ltNoResultExchange struct{}

func (ltNoResultExchange) ExchangeRepaintRegions() {}

type ltBadExchange struct{}

func (ltBadExchange) ExchangeRepaintRegions() string { return "bad" }

type ltScreenMethodScreen struct {
	sets map[any]map[any]struct{}
}

func (s *ltScreenMethodScreen) LayoutWidgetsFor(parent any) map[any]struct{} {
	if set, ok := s.sets[parent]; ok {
		return set
	}
	return nil
}

type ltBadScreenMethod struct{}

func (ltBadScreenMethod) LayoutWidgetsFor(parent any) string { return "bad" }

func TestLtScreenLayoutWidgets(t *testing.T) {
	parent := ltNewWidget("parent", nil, nil)
	childA := ltNewWidget("a", nil, nil)
	childB := ltNewWidget("b", nil, nil)

	if got := layoutScreenLayoutWidgets(nil, parent); len(got) != 0 {
		t.Errorf("layoutScreenLayoutWidgets(nil) = %v", got)
	}

	methodScreen := &ltScreenMethodScreen{sets: map[any]map[any]struct{}{
		parent: {childA: {}},
	}}
	if got := layoutScreenLayoutWidgets(methodScreen, parent); len(got) != 1 {
		t.Errorf("layoutScreenLayoutWidgets(method) = %v", got)
	}
	if got := layoutScreenLayoutWidgets(&ltScreenMethodScreen{}, parent); len(got) != 0 {
		t.Errorf("layoutScreenLayoutWidgets(method missing) = %v", got)
	}
	if got := layoutScreenLayoutWidgets(ltBadScreenMethod{}, parent); len(got) != 0 {
		t.Errorf("layoutScreenLayoutWidgets(bad method) = %v", got)
	}

	fieldScreen := &ltScreen{layoutWidgets: map[any]map[any]struct{}{
		parent: {childA: {}, childB: {}},
	}}
	if got := layoutScreenLayoutWidgets(fieldScreen, parent); len(got) != 2 {
		t.Errorf("layoutScreenLayoutWidgets(field) = %v", got)
	}
	if got := layoutScreenLayoutWidgets(fieldScreen, childA); len(got) != 0 {
		t.Errorf("layoutScreenLayoutWidgets(field missing parent) = %v", got)
	}
	if got := layoutScreenLayoutWidgets(struct{ LayoutWidgets string }{"x"}, parent); len(got) != 0 {
		t.Errorf("layoutScreenLayoutWidgets(non-map) = %v", got)
	}
	wrongKeyScreen := struct{ LayoutWidgets map[string]map[any]struct{} }{
		LayoutWidgets: map[string]map[any]struct{}{"parent": {childA: {}}},
	}
	if got := layoutScreenLayoutWidgets(wrongKeyScreen, parent); len(got) != 0 {
		t.Errorf("layoutScreenLayoutWidgets(wrong key type) = %v", got)
	}
	if got := layoutScreenLayoutWidgets(struct{}{}, parent); len(got) != 0 {
		t.Errorf("layoutScreenLayoutWidgets(empty screen) = %v", got)
	}
}

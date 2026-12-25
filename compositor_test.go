package textual

import (
	"context"
	"errors"
	"strings"
	"testing"

	richcolor "github.com/chhongzh/go-rich/color"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	txansi "github.com/chhongzh/go-textualize/ansi"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txappctx "github.com/chhongzh/go-textualize/internal/appctx"
	txrender "github.com/chhongzh/go-textualize/render"
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func ctSetup() (*ltApp, *ltScreen) {
	app := &ltApp{Size: txgeom.Size{Width: 80, Height: 24}, ViewportSize: txgeom.Size{Width: 80, Height: 24}}
	screen := &ltScreen{layoutWidgets: make(map[any]map[any]struct{})}
	return app, screen
}

// ctNewRoot creates a fake root container widget wired up for arranging.
func ctNewRoot(app *ltApp, screen *ltScreen, setup func(*txcss.Styles), children []any) *ltWidget {
	root := ltStyled("root", setup)
	root.AppField = app
	root.ScreenField = screen
	root.ParentField = screen
	root.Container = true
	root.Scrollable = true
	root.ChildrenField = children
	for _, child := range children {
		if w, ok := child.(*ltWidget); ok {
			w.AppField = app
			w.ScreenField = screen
			w.ParentField = root
		}
	}
	root.ArrangeFn = func(size txgeom.Size, optimal bool) (DockArrangeResult, error) {
		return Arrange(root, root.DisplayedChildren(), size, app.ViewportSize, optimal)
	}
	return root
}

// ctPatch makes a fake widget render lines filled with the given character.
func ctPatch(w *ltWidget, ch string) {
	w.RenderLinesFn = func(crop txgeom.Region) []*txrender.Strip {
		strips := make([]*txrender.Strip, 0, max(0, crop.Height))
		for index := 0; index < crop.Height; index++ {
			strips = append(strips, txrender.NewStrip([]richcore.Segment{{Text: strings.Repeat(ch, max(0, crop.Width))}}))
		}
		return strips
	}
	w.RenderLineFn = func(y int) *txrender.Strip {
		return txrender.NewStrip([]richcore.Segment{{Text: strings.Repeat(ch, 80)}})
	}
}

func ctStripTexts(strips []*txrender.Strip) []string {
	texts := make([]string, len(strips))
	for index, strip := range strips {
		if strip != nil {
			texts[index] = strip.Text()
		}
	}
	return texts
}

func ctAssertStrings(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d values, want %d:\n got: %q\nwant: %q", len(got), len(want), got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("value %d = %q, want %q", index, got[index], want[index])
		}
	}
}

func ctAssertGeometry(t *testing.T, name string, got txgeom.MapGeometry, want txgeom.MapGeometry) {
	t.Helper()
	if !mapGeometryEqual(got, want) {
		t.Errorf("%s geometry =\n  %+v\nwant:\n  %+v", name, got, want)
	}
}

// ctDefaultScene mirrors the oracle scene: a vertical scrollable root with
// children a (10x5) and b (20x3).
func ctDefaultScene(t *testing.T) (*Compositor, *ltWidget, *ltWidget, *ltWidget) {
	t.Helper()
	app, screen := ctSetup()
	a := ltStyled("a", func(s *txcss.Styles) {
		_ = s.SetWidth(10)
		_ = s.SetHeight(5)
	})
	b := ltStyled("b", func(s *txcss.Styles) {
		_ = s.SetWidth(20)
		_ = s.SetHeight(3)
	})
	root := ctNewRoot(app, screen, func(s *txcss.Styles) {
		_ = s.SetLayout("vertical")
		_ = s.SetOverflowY("scroll")
		_ = s.SetOverflowX("hidden")
	}, []any{a, b})
	ctPatch(root, ".")
	ctPatch(a, "A")
	ctPatch(b, "B")
	compositor := NewCompositor()
	if _, err := compositor.Reflow(root, txgeom.Size{Width: 80, Height: 24}); err != nil {
		t.Fatalf("Reflow: %v", err)
	}
	rootRegion := txgeom.Region{X: 0, Y: 0, Width: 80, Height: 24}
	aRegion := txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}
	bRegion := txgeom.Region{X: 0, Y: 5, Width: 20, Height: 3}
	root.RegionValue, root.ContentRegionValue = rootRegion, &rootRegion
	a.RegionValue, a.ContentRegionValue = aRegion, &aRegion
	b.RegionValue, b.ContentRegionValue = bRegion, &bRegion
	return compositor, root, a, b
}

// ---------------------------------------------------------------------------
// RegionsToSpans
// ---------------------------------------------------------------------------

func TestCtRegionsToSpans(t *testing.T) {
	type span [3]int
	collect := func(regions []txgeom.Region) []span {
		spans := make([]span, 0)
		for s := range RegionsToSpans(regions) {
			spans = append(spans, span{s.Y, s.X1, s.X2})
		}
		return spans
	}

	testCases := []struct {
		name    string
		regions []txgeom.Region
		want    []span
	}{
		{"no regions", nil, []span{}},
		{"single region", []txgeom.Region{{X: 0, Y: 0, Width: 3, Height: 2}}, []span{{0, 0, 3}, {1, 0, 3}}},
		{"partially overlapping", []txgeom.Region{{X: 0, Y: 0, Width: 2, Height: 2}, {X: 1, Y: 1, Width: 2, Height: 2}}, []span{{0, 0, 2}, {1, 0, 3}, {2, 1, 3}}},
		{"fully overlapping", []txgeom.Region{{X: 1, Y: 1, Width: 3, Height: 3}, {X: 2, Y: 2, Width: 1, Height: 1}, {X: 0, Y: 2, Width: 3, Height: 1}}, []span{{1, 1, 4}, {2, 0, 4}, {3, 1, 4}}},
		{"disjoint different lines", []txgeom.Region{{X: 0, Y: 0, Width: 2, Height: 1}, {X: 2, Y: 2, Width: 2, Height: 1}}, []span{{0, 0, 2}, {2, 2, 4}}},
		{"disjoint same line", []txgeom.Region{{X: 0, Y: 0, Width: 1, Height: 2}, {X: 2, Y: 0, Width: 1, Height: 1}}, []span{{0, 0, 1}, {0, 2, 3}, {1, 0, 1}}},
		{"adjacent merged", []txgeom.Region{{X: 0, Y: 0, Width: 1, Height: 2}, {X: 1, Y: 0, Width: 1, Height: 2}}, []span{{0, 0, 2}, {1, 0, 2}}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got := collect(testCase.regions)
			if len(got) != len(testCase.want) {
				t.Fatalf("spans = %v, want %v", got, testCase.want)
			}
			for index := range got {
				if got[index] != testCase.want[index] {
					t.Errorf("span %d = %v, want %v", index, got[index], testCase.want[index])
				}
			}
			// The method wrapper matches the package function.
			compositor := NewCompositor()
			count := 0
			for range compositor.RegionsToSpans(testCase.regions) {
				count++
			}
			if count != len(testCase.want) {
				t.Errorf("method yielded %d spans, want %d", count, len(testCase.want))
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Compositor reflow and queries
// ---------------------------------------------------------------------------

func TestCtCompositorReflowAndQueries(t *testing.T) {
	compositor, root, a, b := ctDefaultScene(t)

	// Full map insertion order mirrors Python: children (reversed placement
	// order) followed by the root.
	fullMap := compositor.fullMap
	keys := fullMap.Keys()
	if len(keys) != 3 || keys[0] != b || keys[1] != a || keys[2] != root {
		t.Fatalf("full map key order = %v, want [b a root]", keys)
	}

	ctAssertGeometry(t, "b", mustGeometry(t, fullMap, b), txgeom.MapGeometry{
		Region:        txgeom.Region{X: 0, Y: 5, Width: 20, Height: 3},
		Order:         []txgeom.PaintOrder{{0, 0, 0}, {0, 0, 0}},
		Clip:          txgeom.Region{X: 0, Y: 0, Width: 80, Height: 24},
		VirtualSize:   txgeom.Size{Width: 20, Height: 3},
		ContainerSize: txgeom.Size{Width: 20, Height: 3},
		VirtualRegion: txgeom.Region{X: 0, Y: 5, Width: 20, Height: 3},
	})
	ctAssertGeometry(t, "a", mustGeometry(t, fullMap, a), txgeom.MapGeometry{
		Region:        txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5},
		Order:         []txgeom.PaintOrder{{0, 0, 0}, {0, 0, -1}},
		Clip:          txgeom.Region{X: 0, Y: 0, Width: 80, Height: 24},
		VirtualSize:   txgeom.Size{Width: 10, Height: 5},
		ContainerSize: txgeom.Size{Width: 10, Height: 5},
		VirtualRegion: txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5},
	})
	ctAssertGeometry(t, "root", mustGeometry(t, fullMap, root), txgeom.MapGeometry{
		Region:        txgeom.Region{X: 0, Y: 0, Width: 80, Height: 24},
		Order:         []txgeom.PaintOrder{{0, 0, 0}},
		Clip:          txgeom.Region{X: 0, Y: 0, Width: 80, Height: 24},
		VirtualSize:   txgeom.Size{Width: 80, Height: 24},
		ContainerSize: txgeom.Size{Width: 80, Height: 24},
		VirtualRegion: txgeom.Region{X: 0, Y: 0, Width: 80, Height: 24},
	})

	// visible_widgets order: paint order descending (b, a, root).
	visible := compositor.VisibleWidgets()
	if visible.Len() != 3 {
		t.Fatalf("visible widgets = %d, want 3", visible.Len())
	}
	ctAssertStrings(t, widgetNames(visible.Widgets(), map[any]string{root: "root", a: "a", b: "b"}), []string{"b", "a", "root"})
	region, clip, ok := visible.Get(a)
	if !ok || region != (txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}) || clip != (txgeom.Region{X: 0, Y: 0, Width: 80, Height: 24}) {
		t.Errorf("visible.Get(a) = %s, %s, %v", region, clip, ok)
	}
	if !visible.Has(b) || visible.Has("nope") {
		t.Errorf("visible.Has mismatch")
	}

	// widgets set.
	if len(compositor.Widgets) != 3 {
		t.Errorf("widgets = %d, want 3", len(compositor.Widgets))
	}
	for _, widget := range []any{root, a, b} {
		if _, ok := compositor.Widgets[widget]; !ok {
			t.Errorf("widgets missing %v", widget)
		}
	}

	// dirty regions.
	dirty := compositor.DirtyRegions()
	if len(dirty) != 3 {
		t.Errorf("dirty regions = %v, want 3", dirty)
	}
	for _, region := range []txgeom.Region{
		{X: 0, Y: 0, Width: 10, Height: 5},
		{X: 0, Y: 5, Width: 20, Height: 3},
		{X: 0, Y: 0, Width: 80, Height: 24},
	} {
		if _, ok := dirty[region]; !ok {
			t.Errorf("dirty regions missing %s", region)
		}
	}

	// cuts.
	cuts := compositor.Cuts()
	if len(cuts) != 24 {
		t.Fatalf("cuts lines = %d, want 24", len(cuts))
	}
	for y := 0; y < 24; y++ {
		want := []int{0, 80}
		switch {
		case y < 5:
			want = []int{0, 10, 80}
		case y < 8:
			want = []int{0, 20, 80}
		}
		if len(cuts[y]) != len(want) {
			t.Errorf("cuts[%d] = %v, want %v", y, cuts[y], want)
			continue
		}
		for i := range want {
			if cuts[y][i] != want[i] {
				t.Errorf("cuts[%d] = %v, want %v", y, cuts[y], want)
				break
			}
		}
	}

	// layers_visible.
	layersVisible := compositor.LayersVisible()
	if len(layersVisible) != 24 {
		t.Fatalf("layers_visible lines = %d, want 24", len(layersVisible))
	}
	if len(layersVisible[0]) != 2 || layersVisible[0][0].Widget != a || layersVisible[0][1].Widget != root {
		t.Errorf("layers_visible[0] = %v", layersVisible[0])
	}
	if layersVisible[0][0].CroppedRegion != (txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}) ||
		layersVisible[0][0].Region != (txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}) {
		t.Errorf("layers_visible[0][0] regions = %+v", layersVisible[0][0])
	}
	if len(layersVisible[5]) != 2 || layersVisible[5][0].Widget != b || layersVisible[5][0].CroppedRegion != (txgeom.Region{X: 0, Y: 5, Width: 20, Height: 3}) {
		t.Errorf("layers_visible[5] = %v", layersVisible[5])
	}

	// layers.
	layers := compositor.Layers()
	if len(layers) != 3 || layers[0].Widget != b || layers[1].Widget != a || layers[2].Widget != root {
		t.Errorf("layers order wrong: %v", layers)
	}

	// get_widget_at.
	widget, region, err := compositor.GetWidgetAt(5, 2)
	if err != nil || widget != a || region != (txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}) {
		t.Errorf("GetWidgetAt(5,2) = %v, %s, %v", widget, region, err)
	}
	if _, _, err = compositor.GetWidgetAt(80, 24); err == nil {
		t.Errorf("GetWidgetAt(80,24) should error")
	} else {
		var noWidget *txtexterrors.NoWidget
		if !errors.As(err, &noWidget) {
			t.Errorf("GetWidgetAt error = %T, want *NoWidget", err)
		}
		if want := "No widget under screen coordinate (80, 24)"; err.Error() != want {
			t.Errorf("GetWidgetAt error = %q, want %q", err.Error(), want)
		}
	}
	widget, _, err = compositor.GetWidgetAt(50, 10)
	if err != nil || widget != root {
		t.Errorf("GetWidgetAt(50,10) = %v, %v; want root", widget, err)
	}

	// get_widgets_at.
	var widgetsAt []WidgetRegion
	for item := range compositor.GetWidgetsAt(5, 2) {
		widgetsAt = append(widgetsAt, item)
	}
	if len(widgetsAt) != 2 || widgetsAt[0].Widget != a || widgetsAt[1].Widget != root {
		t.Errorf("GetWidgetsAt(5,2) = %v", widgetsAt)
	}
	if widgetsAt[0].Region != (txgeom.Region{X: 0, Y: 0, Width: 10, Height: 5}) {
		t.Errorf("GetWidgetsAt(5,2)[0].Region = %s", widgetsAt[0].Region)
	}
	// Out of bounds yields nothing.
	for range compositor.GetWidgetsAt(5, 100) {
		t.Errorf("GetWidgetsAt(5,100) should yield nothing")
	}

	// get_offset.
	if offset, offErr := compositor.GetOffset(a); offErr != nil || offset != (txgeom.Offset{X: 0, Y: 0}) {
		t.Errorf("GetOffset(a) = %s, %v", offset, offErr)
	}
	if offset, offErr := compositor.GetOffset(b); offErr != nil || offset != (txgeom.Offset{X: 0, Y: 5}) {
		t.Errorf("GetOffset(b) = %s, %v", offset, offErr)
	}
	if _, offErr := compositor.GetOffset("missing"); offErr == nil || offErr.Error() != "Widget is not in layout" {
		t.Errorf("GetOffset(missing) = %v, want NoWidget", offErr)
	}

	// find_widget.
	geometry, err := compositor.FindWidget(b)
	if err != nil {
		t.Fatalf("FindWidget(b): %v", err)
	}
	ctAssertGeometry(t, "find b", geometry, mustGeometry(t, fullMap, b))
	if _, err := compositor.FindWidget("missing"); err == nil || err.Error() != "Widget is not in layout" {
		t.Errorf("FindWidget(missing) = %v", err)
	}

	// contains.
	for _, widget := range []any{root, a, b} {
		if !compositor.Contains(widget) {
			t.Errorf("Contains(%v) = false, want true", widget)
		}
	}
	if compositor.Contains("missing") {
		t.Errorf("Contains(missing) = true, want false")
	}

	// get_style_at: no styled segments -> null style.
	if style := compositor.GetStyleAt(5, 2); !style.IsNull() {
		t.Errorf("GetStyleAt(5,2) = %v, want null", style)
	}
	if style := compositor.GetStyleAt(100, 100); !style.IsNull() {
		t.Errorf("GetStyleAt(100,100) = %v, want null", style)
	}

	// get_widget_and_offset_at: no meta offsets -> nil offset.
	widget, offset := compositor.GetWidgetAndOffsetAt(5, 2)
	if widget != a || offset != nil {
		t.Errorf("GetWidgetAndOffsetAt(5,2) = %v, %v; want a, nil", widget, offset)
	}
	if widget, offset := compositor.GetWidgetAndOffsetAt(100, 100); widget != nil || offset != nil {
		t.Errorf("GetWidgetAndOffsetAt(100,100) = %v, %v; want nil, nil", widget, offset)
	}

	// String.
	if !strings.Contains(compositor.String(), "Compositor(size=Size(width=80, height=24)") {
		t.Errorf("String() = %q", compositor.String())
	}
}

func mustGeometry(t *testing.T, m *CompositorMap, widget any) txgeom.MapGeometry {
	t.Helper()
	geometry, ok := m.Get(widget)
	if !ok {
		t.Fatalf("widget not found in map")
	}
	return geometry
}

func widgetNames(widgets []any, names map[any]string) []string {
	result := make([]string, len(widgets))
	for index, widget := range widgets {
		result[index] = names[widget]
	}
	return result
}

func TestCtCompositorEmptyAndClear(t *testing.T) {
	compositor := NewCompositor()
	// No root yet.
	if _, err := compositor.FindWidget("w"); err == nil || err.Error() != "Widget is not in layout" {
		t.Errorf("FindWidget on empty compositor = %v", err)
	}
	if compositor.Contains("w") {
		t.Errorf("Contains on empty compositor = true")
	}
	fullMap, err := compositor.FullMap()
	if err != nil || fullMap.Len() != 0 {
		t.Errorf("FullMap on empty compositor = %v, %v", fullMap, err)
	}
	if compositor.VisibleWidgets().Len() != 0 {
		t.Errorf("VisibleWidgets on empty compositor should be empty")
	}
	if len(compositor.Layers()) != 0 {
		t.Errorf("Layers on empty compositor should be empty")
	}

	_, root, a, b := ctDefaultScene(t)
	compositor.Clear()
	if len(compositor.Widgets) != 0 {
		t.Errorf("Clear did not clear widgets")
	}
	if compositor.fullMap.Len() != 0 {
		t.Errorf("Clear did not clear full map")
	}
	if compositor.Contains(root) || compositor.Contains(a) || compositor.Contains(b) {
		t.Errorf("Contains after Clear should be false")
	}
	if len(compositor.Layers()) != 0 {
		t.Errorf("Layers after Clear should be empty")
	}
	if len(compositor.DirtyRegions()) != 0 {
		t.Errorf("Clear should not add dirty regions")
	}
}

// ---------------------------------------------------------------------------
// Compositor rendering
// ---------------------------------------------------------------------------

func TestCtCompositorRenderStripsAndUpdates(t *testing.T) {
	compositor, _, a, b := ctDefaultScene(t)

	// render_strips.
	strips, err := compositor.RenderStrips(nil)
	if err != nil {
		t.Fatalf("RenderStrips: %v", err)
	}
	if len(strips) != 24 {
		t.Fatalf("RenderStrips returned %d strips, want 24", len(strips))
	}
	wantLine0 := strings.Repeat("A", 10) + strings.Repeat(".", 70)
	wantLine5 := strings.Repeat("B", 20) + strings.Repeat(".", 60)
	wantLine8 := strings.Repeat(".", 80)
	for index, strip := range strips {
		if strip.CellLength() != 80 {
			t.Errorf("strip %d cell length = %d, want 80", index, strip.CellLength())
		}
		switch {
		case index < 5:
			if strip.Text() != wantLine0 {
				t.Errorf("strip %d = %q, want %q", index, strip.Text(), wantLine0)
			}
		case index < 8:
			if strip.Text() != wantLine5 {
				t.Errorf("strip %d = %q, want %q", index, strip.Text(), wantLine5)
			}
		default:
			if strip.Text() != wantLine8 {
				t.Errorf("strip %d = %q, want %q", index, strip.Text(), wantLine8)
			}
		}
	}

	// render_update: the screen region is dirty, so it returns a full update.
	update, err := compositor.RenderUpdate(false, nil, false)
	if err != nil {
		t.Fatalf("RenderUpdate: %v", err)
	}
	layoutUpdate, ok := update.(*LayoutUpdate)
	if !ok {
		t.Fatalf("RenderUpdate returned %T, want *LayoutUpdate", update)
	}
	if layoutUpdate.Region != (txgeom.Region{X: 0, Y: 0, Width: 80, Height: 24}) {
		t.Errorf("LayoutUpdate.Region = %s", layoutUpdate.Region)
	}
	if len(layoutUpdate.Strips) != 24 {
		t.Fatalf("LayoutUpdate strips = %d, want 24", len(layoutUpdate.Strips))
	}
	if len(layoutUpdate.Strips[0]) != 2 {
		t.Errorf("line 0 has %d strips, want 2 (a and root chops)", len(layoutUpdate.Strips[0]))
	}
	// Dirty regions were cleared.
	if len(compositor.DirtyRegions()) != 0 {
		t.Errorf("RenderFullUpdate should clear dirty regions")
	}
	// No further updates required.
	if nextUpdate, nextErr := compositor.RenderUpdate(false, nil, false); nextErr != nil || nextUpdate != nil {
		t.Errorf("RenderUpdate with no dirty regions = %v, %v; want nil", nextUpdate, nextErr)
	}

	// LayoutUpdate render_segments and rich rendering.
	var layoutText strings.Builder
	for index, line := range layoutUpdate.Strips {
		if index > 0 {
			layoutText.WriteString("\n")
		}
		for _, strip := range line {
			layoutText.WriteString(strip.Text())
		}
	}
	segments := layoutUpdate.RenderSegments(nil)
	if !strings.HasPrefix(segments, "\x1b[1;1H"+wantLine0+"\n\x1b[2;1H") {
		t.Errorf("LayoutUpdate.RenderSegments prefix = %q", segments[:min(len(segments), 60)])
	}
	richSegments := layoutUpdate.Render(nil, richgeometry.ConsoleOptions{})
	if len(richSegments) == 0 || richSegments[0].Text != "\x1b[1;1H" {
		t.Errorf("LayoutUpdate.Render first segment = %+v", richSegments)
	}
	if layoutUpdate.Repr() != "LayoutUpdate(region=Region(x=0, y=0, width=80, height=24))" {
		t.Errorf("LayoutUpdate.Repr() = %q", layoutUpdate.Repr())
	}

	// simplify produces one strip per line.
	compositor2, _, _, _ := ctDefaultScene(t)
	simplified, err := compositor2.RenderFullUpdate(true)
	if err != nil {
		t.Fatal(err)
	}
	for index, line := range simplified.Strips {
		if len(line) != 1 {
			t.Errorf("simplified line %d has %d strips, want 1", index, len(line))
		}
	}
	if simplified.Strips[0][0].Text() != wantLine0 || simplified.Strips[5][0].Text() != wantLine5 {
		t.Errorf("simplified line text mismatch")
	}

	// Partial update after marking a region dirty.
	compositor3, _, _, _ := ctDefaultScene(t)
	compositor3.ClearDirtyRegions()
	compositor3.DirtyRegions()[txgeom.Region{X: 2, Y: 1, Width: 6, Height: 2}] = struct{}{}
	partial, err := compositor3.RenderPartialUpdate()
	if err != nil {
		t.Fatalf("RenderPartialUpdate: %v", err)
	}
	if partial == nil {
		t.Fatal("RenderPartialUpdate returned nil")
	}
	if len(partial.Spans) != 2 || partial.Spans[0] != (CompositorSpan{Y: 1, X1: 2, X2: 8}) || partial.Spans[1] != (CompositorSpan{Y: 2, X1: 2, X2: 8}) {
		t.Errorf("partial spans = %v", partial.Spans)
	}
	if len(partial.ChopEnds) != 24 || len(partial.ChopEnds[1]) != 2 || partial.ChopEnds[1][0] != 10 || partial.ChopEnds[1][1] != 80 {
		t.Errorf("partial chop ends line 1 = %v", partial.ChopEnds[1])
	}
	if len(partial.ChopEnds[5]) != 2 || partial.ChopEnds[5][0] != 20 || partial.ChopEnds[5][1] != 80 {
		t.Errorf("partial chop ends line 5 = %v", partial.ChopEnds[5])
	}
	if partial.Chops[1].Len() != 2 {
		t.Fatalf("partial chops line 1 len = %d, want 2", partial.Chops[1].Len())
	}
	if partial.Chops[1].Items[0].Cut != 0 || partial.Chops[1].Items[1].Cut != 10 {
		t.Errorf("partial chop keys = %v", partial.Chops[1].Items)
	}
	if got := partial.Chops[1].Items[0].Strip.Text(); got != strings.Repeat("A", 10) {
		t.Errorf("chop 0 line 1 = %q", got)
	}
	if got := partial.Chops[1].Items[1].Strip.Text(); got != strings.Repeat(".", 70) {
		t.Errorf("chop 10 line 1 = %q", got)
	}
	// Lines not rendered keep nil chops.
	if partial.Chops[0].Get(0) != nil {
		t.Errorf("line 0 should not be rendered")
	}
	// Partial update render_segments.
	if got := partial.RenderSegments(nil); got != "\x1b[2;1HAAAAAAAA\n\x1b[3;1HAAAAAAAA" {
		t.Errorf("partial RenderSegments = %q", got)
	}
	// Partial update rich rendering yields whole segments with move-to.
	partSegments := partial.Render(nil, richgeometry.ConsoleOptions{})
	partTexts := make([]string, 0, len(partSegments))
	for _, segment := range partSegments {
		partTexts = append(partTexts, segment.Text)
	}
	ctAssertStrings(t, partTexts, []string{
		"\x1b[2;1H", strings.Repeat("A", 10),
		"\n",
		"\x1b[3;1H", strings.Repeat("A", 10),
	})
	if len(partSegments[0].Control) == 0 {
		t.Errorf("partial first segment should be a control segment")
	}
	// Dirty regions cleared and a second partial update returns nil.
	if nextUpdate, nextErr := compositor3.RenderPartialUpdate(); nextErr != nil || nextUpdate != nil {
		t.Errorf("second RenderPartialUpdate = %v, %v; want nil", nextUpdate, nextErr)
	}
	// RenderUpdate routes to partial update when screen is not dirty.
	compositor4, _, _, _ := ctDefaultScene(t)
	compositor4.ClearDirtyRegions()
	compositor4.DirtyRegions()[txgeom.Region{X: 2, Y: 1, Width: 6, Height: 2}] = struct{}{}
	update, err = compositor4.RenderUpdate(false, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := update.(*ChopsUpdate); !ok {
		t.Errorf("RenderUpdate returned %T, want *ChopsUpdate", update)
	}

	// Render inline.
	compositor5, _, _, _ := ctDefaultScene(t)
	inline, err := compositor5.RenderInline(txgeom.Size{Width: 30, Height: 2}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(inline.Strips) != 2 {
		t.Fatalf("inline strips = %d, want 2", len(inline.Strips))
	}
	wantInlineLine := strings.Repeat("A", 10) + strings.Repeat(".", 70)
	if inline.Strips[0].Text() != wantInlineLine || inline.Strips[1].Text() != wantInlineLine {
		t.Errorf("inline strips text = %q", ctStripTexts(inline.Strips))
	}
	wantInlineSegments := wantInlineLine + "\n" + wantInlineLine + "\x1b[1A\r\x1b[6n"
	if got := inline.RenderSegments(nil); got != wantInlineSegments {
		t.Errorf("inline RenderSegments = %q, want %q", got, wantInlineSegments)
	}
	inlineClear, err := compositor5.RenderInline(txgeom.Size{Width: 30, Height: 2}, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	wantClearSegments := wantInlineLine + "\n" + wantInlineLine + "\n\x1b[J\x1b[2A\r\x1b[6n"
	if got := inlineClear.RenderSegments(nil); got != wantClearSegments {
		t.Errorf("inline clear RenderSegments = %q, want %q", got, wantClearSegments)
	}
	// InlineUpdate rich rendering.
	inlineSegments := inline.Render(nil, richgeometry.ConsoleOptions{})
	inlineTexts := make([]string, 0, len(inlineSegments))
	for _, segment := range inlineSegments {
		inlineTexts = append(inlineTexts, segment.Text)
	}
	ctAssertStrings(t, inlineTexts, []string{
		strings.Repeat("A", 10), strings.Repeat(".", 70),
		"\n",
		strings.Repeat("A", 10), strings.Repeat(".", 70),
	})

	// Single-line inline update has a carriage return only.
	single, err := compositor5.RenderInline(txgeom.Size{Width: 30, Height: 1}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := single.RenderSegments(nil); got != wantInlineLine+"\r\x1b[6n" {
		t.Errorf("single line inline RenderSegments = %q", got)
	}

	// Compositor as a rich renderable.
	rendered := compositor5.Render(nil, richgeometry.ConsoleOptions{})
	if len(rendered) == 0 {
		t.Errorf("Compositor.Render returned no segments")
	}
	var compositorText strings.Builder
	for _, segment := range rendered {
		compositorText.WriteString(segment.Text)
	}
	if !strings.HasPrefix(compositorText.String(), wantInlineLine+"\n") {
		t.Errorf("Compositor.Render text prefix = %q", compositorText.String()[:40])
	}
	_ = a
	_ = b
}

func TestCtCompositorReflowLifecycle(t *testing.T) {
	app, screen := ctSetup()
	a := ltStyled("a", func(s *txcss.Styles) {
		_ = s.SetWidth(10)
		_ = s.SetHeight(5)
	})
	b := ltStyled("b", func(s *txcss.Styles) {
		_ = s.SetWidth(20)
		_ = s.SetHeight(3)
	})
	root := ctNewRoot(app, screen, func(s *txcss.Styles) {
		_ = s.SetLayout("vertical")
		_ = s.SetOverflowY("scroll")
		_ = s.SetOverflowX("hidden")
	}, []any{a, b})
	compositor := NewCompositor()

	result, err := compositor.Reflow(root, txgeom.Size{Width: 80, Height: 24})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Hidden) != 0 || len(result.Resized) != 0 || len(result.Shown) != 3 {
		t.Errorf("r1 = %+v", result)
	}
	if _, ok := result.Shown[a]; !ok {
		t.Errorf("r1 shown missing a")
	}
	if len(compositor.DirtyRegions()) != 3 {
		t.Errorf("dirty1 = %v", compositor.DirtyRegions())
	}

	compositor.ClearDirtyRegions()
	result, err = compositor.Reflow(root, txgeom.Size{Width: 80, Height: 24})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Hidden) != 0 || len(result.Shown) != 0 || len(result.Resized) != 0 {
		t.Errorf("r2 = %+v", result)
	}
	if len(compositor.DirtyRegions()) != 0 {
		t.Errorf("dirty2 = %v", compositor.DirtyRegions())
	}

	// Grow a.
	if heightErr := a.StylesField.SetHeight(6); heightErr != nil {
		t.Fatal(heightErr)
	}
	result, err = compositor.Reflow(root, txgeom.Size{Width: 80, Height: 24})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Hidden) != 0 || len(result.Shown) != 0 || len(result.Resized) != 1 {
		t.Errorf("r3 = %+v", result)
	}
	if _, ok := result.Resized[a]; !ok {
		t.Errorf("r3 resized missing a")
	}
	wantDirty3 := []txgeom.Region{
		{X: 0, Y: 0, Width: 10, Height: 5},
		{X: 0, Y: 0, Width: 10, Height: 6},
		{X: 0, Y: 5, Width: 20, Height: 3},
		{X: 0, Y: 6, Width: 20, Height: 3},
	}
	if len(compositor.DirtyRegions()) != len(wantDirty3) {
		t.Errorf("dirty3 = %v, want %v", compositor.DirtyRegions(), wantDirty3)
	}
	for _, region := range wantDirty3 {
		if _, ok := compositor.DirtyRegions()[region]; !ok {
			t.Errorf("dirty3 missing %s", region)
		}
	}

	// Hide b.
	compositor.ClearDirtyRegions()
	b.DisplayValue = false
	result, err = compositor.Reflow(root, txgeom.Size{Width: 80, Height: 24})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Hidden) != 1 || len(result.Shown) != 0 || len(result.Resized) != 0 {
		t.Errorf("r4 = %+v", result)
	}
	if _, ok := result.Hidden[b]; !ok {
		t.Errorf("r4 hidden missing b")
	}
	if compositor.fullMap.Has(b) || len(compositor.Widgets) != 2 {
		t.Errorf("r4 map/widgets wrong: keys=%d widgets=%d", compositor.fullMap.Len(), len(compositor.Widgets))
	}

	// Show b again.
	compositor.ClearDirtyRegions()
	b.DisplayValue = true
	result, err = compositor.Reflow(root, txgeom.Size{Width: 80, Height: 24})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Hidden) != 0 || len(result.Shown) != 1 || len(result.Resized) != 0 {
		t.Errorf("r5 = %+v", result)
	}
	if _, ok := result.Shown[b]; !ok {
		t.Errorf("r5 shown missing b")
	}
}

// ---------------------------------------------------------------------------
// Compositor scrolling
// ---------------------------------------------------------------------------

func ctScrollScene(t *testing.T) (*Compositor, *ltWidget, []*ltWidget) {
	t.Helper()
	app, screen := ctSetup()
	kids := make([]*ltWidget, 3)
	children := make([]any, 3)
	for index := range kids {
		kid := ltStyled("k", func(s *txcss.Styles) {
			_ = s.SetWidth(10)
			_ = s.SetHeight(4)
		})
		ctPatch(kid, string(rune('0'+index)))
		kids[index] = kid
		children[index] = kid
	}
	root := ctNewRoot(app, screen, func(s *txcss.Styles) {
		_ = s.SetLayout("vertical")
		_ = s.SetOverflowY("scroll")
		_ = s.SetOverflowX("hidden")
	}, children)
	ctPatch(root, ".")
	root.ContainerSizeValue = txgeom.Size{Width: 20, Height: 5}
	root.VirtualSizeValue = txgeom.Size{Width: 20, Height: 12}
	root.ScrollOffsetValue = txgeom.Offset{X: 0, Y: 3}
	compositor := NewCompositor()
	if _, err := compositor.Reflow(root, txgeom.Size{Width: 20, Height: 5}); err != nil {
		t.Fatalf("Reflow: %v", err)
	}
	return compositor, root, kids
}

func TestCtCompositorScroll(t *testing.T) {
	compositor, root, kids := ctScrollScene(t)
	k0, k1, k2 := kids[0], kids[1], kids[2]

	// Full map regions are scrolled by scroll_offset (0, 3).
	wantRegions := []txgeom.Region{
		{X: 0, Y: -3, Width: 10, Height: 4},
		{X: 0, Y: 1, Width: 10, Height: 4},
		{X: 0, Y: 5, Width: 10, Height: 4},
	}
	for index, kid := range kids {
		geometry := mustGeometry(t, compositor.fullMap, kid)
		if geometry.Region != wantRegions[index] {
			t.Errorf("k%d region = %s, want %s", index, geometry.Region, wantRegions[index])
		}
		if geometry.Clip != (txgeom.Region{X: 0, Y: 0, Width: 20, Height: 5}) {
			t.Errorf("k%d clip = %s", index, geometry.Clip)
		}
	}
	rootGeometry := mustGeometry(t, compositor.fullMap, root)
	if rootGeometry.Region != (txgeom.Region{X: 0, Y: 0, Width: 20, Height: 5}) ||
		rootGeometry.VirtualSize != (txgeom.Size{Width: 20, Height: 12}) ||
		rootGeometry.ContainerSize != (txgeom.Size{Width: 20, Height: 5}) {
		t.Errorf("root geometry = %+v", rootGeometry)
	}
	// Order of children: k2 has layer_order 0, k1 -1, k0 -2.
	for index, wantOrder := range [][]txgeom.PaintOrder{
		{{0, 0, 0}, {0, 0, -2}},
		{{0, 0, 0}, {0, 0, -1}},
		{{0, 0, 0}, {0, 0, 0}},
	} {
		geometry := mustGeometry(t, compositor.fullMap, kids[index])
		if len(geometry.Order) != 2 || geometry.Order[0] != wantOrder[0] || geometry.Order[1] != wantOrder[1] {
			t.Errorf("k%d order = %v, want %v", index, geometry.Order, wantOrder)
		}
	}

	// Visible widgets: k1, k0, root (k2 is off screen).
	visible := compositor.VisibleWidgets()
	ctAssertStrings(t, widgetNames(visible.Widgets(), map[any]string{root: "root", k0: "k0", k1: "k1", k2: "k2"}), []string{"k1", "k0", "root"})

	// Offsets.
	for index, want := range []txgeom.Offset{{X: 0, Y: -3}, {X: 0, Y: 1}, {X: 0, Y: 5}} {
		offset, err := compositor.GetOffset(kids[index])
		if err != nil || offset != want {
			t.Errorf("GetOffset(k%d) = %s, %v; want %s", index, offset, err, want)
		}
	}

	// get_widget_at.
	if widget, _, err := compositor.GetWidgetAt(1, 0); err != nil || widget != k0 {
		t.Errorf("GetWidgetAt(1,0) = %v, %v; want k0", widget, err)
	}
	if widget, _, err := compositor.GetWidgetAt(1, 3); err != nil || widget != k1 {
		t.Errorf("GetWidgetAt(1,3) = %v, %v; want k1", widget, err)
	}
	if widget, _, err := compositor.GetWidgetAt(1, 4); err != nil || widget != k1 {
		t.Errorf("GetWidgetAt(1,4) = %v, %v; want k1", widget, err)
	}

	// Render strips.
	strips, err := compositor.RenderStrips(nil)
	if err != nil {
		t.Fatal(err)
	}
	ctAssertStrings(t, ctStripTexts(strips), []string{
		"0000000000..........",
		"1111111111..........",
		"1111111111..........",
		"1111111111..........",
		"1111111111..........",
	})

	// reflow_visible at the same scroll offset exposes all visible widgets
	// (the old visible map is nil).
	compositor.ClearDirtyRegions()
	exposed, err := compositor.ReflowVisible(root, txgeom.Size{Width: 20, Height: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(exposed) != 3 {
		t.Errorf("exposed = %v, want 3 widgets", exposed)
	}
	if _, ok := exposed[k2]; ok {
		t.Errorf("k2 should be culled from visible placements")
	}
	visibleMapKeys := compositor.visibleMap.Keys()
	ctAssertStrings(t, widgetNames(visibleMapKeys, map[any]string{root: "root", k0: "k0", k1: "k1", k2: "k2"}), []string{"k1", "k0", "root"})

	// Scroll further and reflow visible again: only k2 is newly exposed.
	root.ScrollOffsetValue = txgeom.Offset{X: 0, Y: 6}
	compositor.ClearDirtyRegions()
	exposed, err = compositor.ReflowVisible(root, txgeom.Size{Width: 20, Height: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(exposed) != 1 {
		t.Fatalf("exposed after scroll = %v, want [k2]", exposed)
	}
	if _, ok := exposed[k2]; !ok {
		t.Errorf("exposed missing k2")
	}
	visibleMapKeys = compositor.visibleMap.Keys()
	ctAssertStrings(t, widgetNames(visibleMapKeys, map[any]string{root: "root", k0: "k0", k1: "k1", k2: "k2"}), []string{"k2", "k1", "root"})
	if region, _ := mustGeometry(t, compositor.visibleMap, k2).Region, 0; region != (txgeom.Region{X: 0, Y: 2, Width: 10, Height: 4}) {
		t.Errorf("k2 visible_map region = %s", region)
	}
	visible = compositor.VisibleWidgets()
	ctAssertStrings(t, widgetNames(visible.Widgets(), map[any]string{root: "root", k0: "k0", k1: "k1", k2: "k2"}), []string{"k2", "k1", "root"})

	// Strips after scrolling to 6.
	strips, err = compositor.RenderStrips(nil)
	if err != nil {
		t.Fatal(err)
	}
	ctAssertStrings(t, ctStripTexts(strips), []string{
		"1111111111..........",
		"1111111111..........",
		"2222222222..........",
		"2222222222..........",
		"2222222222..........",
	})

	// full_map lazily rebuilds using the current scroll offset.
	fullMap, err := compositor.FullMap()
	if err != nil {
		t.Fatal(err)
	}
	ctAssertStrings(t, widgetNames(fullMap.Keys(), map[any]string{root: "root", k0: "k0", k1: "k1", k2: "k2"}), []string{"k2", "k1", "k0", "root"})
	if region := mustGeometry(t, fullMap, k0).Region; region != (txgeom.Region{X: 0, Y: -6, Width: 10, Height: 4}) {
		t.Errorf("rebuilt full_map k0 region = %s, want y=-6", region)
	}
	if region := mustGeometry(t, fullMap, k2).Region; region != (txgeom.Region{X: 0, Y: 2, Width: 10, Height: 4}) {
		t.Errorf("rebuilt full_map k2 region = %s, want y=2", region)
	}
}

func TestCtCompositorVerticalScrollbar(t *testing.T) {
	app, screen := ctSetup()
	kids := make([]*ltWidget, 3)
	children := make([]any, 3)
	for index := range kids {
		kid := ltStyled("k", func(s *txcss.Styles) {
			_ = s.SetWidth(10)
			_ = s.SetHeight(4)
		})
		ctPatch(kid, string(rune('0'+index)))
		kids[index] = kid
		children[index] = kid
	}
	root := ctNewRoot(app, screen, func(s *txcss.Styles) {
		_ = s.SetLayout("vertical")
		_ = s.SetOverflowY("scroll")
		_ = s.SetOverflowX("hidden")
	}, children)
	ctPatch(root, ".")
	root.ShowV = true
	vbar := ltNewWidget("vbar", nil, nil)
	root.VScrollbar = vbar
	compositor := NewCompositor()
	if _, err := compositor.Reflow(root, txgeom.Size{Width: 20, Height: 5}); err != nil {
		t.Fatal(err)
	}

	fullMap := compositor.fullMap
	names := map[any]string{root: "root", kids[0]: "k0", kids[1]: "k1", kids[2]: "k2", vbar: "vbar"}
	ctAssertStrings(t, widgetNames(fullMap.Keys(), names), []string{"k2", "k1", "k0", "vbar", "root"})

	// Children are clipped to the scrollable region (20 - 2 scrollbar cells).
	for _, kid := range kids {
		geometry := mustGeometry(t, fullMap, kid)
		if geometry.Clip != (txgeom.Region{X: 0, Y: 0, Width: 18, Height: 5}) {
			t.Errorf("child clip = %s, want (0,0,18,5)", geometry.Clip)
		}
	}
	ctAssertGeometry(t, "vbar", mustGeometry(t, fullMap, vbar), txgeom.MapGeometry{
		Region:        txgeom.Region{X: 18, Y: 0, Width: 2, Height: 5},
		Order:         []txgeom.PaintOrder{{0, 0, 0}},
		Clip:          txgeom.Region{X: 0, Y: 0, Width: 20, Height: 5},
		VirtualSize:   txgeom.Size{Width: 20, Height: 5},
		ContainerSize: txgeom.Size{Width: 20, Height: 5},
		VirtualRegion: txgeom.Region{X: 18, Y: 0, Width: 2, Height: 5},
	})
	rootGeometry := mustGeometry(t, fullMap, root)
	if rootGeometry.VirtualSize != (txgeom.Size{Width: 18, Height: 12}) {
		t.Errorf("root virtual size = %s, want (18,12)", rootGeometry.VirtualSize)
	}
	if rootGeometry.ContainerSize != (txgeom.Size{Width: 20, Height: 5}) {
		t.Errorf("root container size = %s, want (20,5)", rootGeometry.ContainerSize)
	}

	strips, err := compositor.RenderStrips(nil)
	if err != nil {
		t.Fatal(err)
	}
	ctAssertStrings(t, ctStripTexts(strips), []string{
		"0000000000..........",
		"0000000000..........",
		"0000000000..........",
		"0000000000..........",
		"1111111111..........",
	})
}

func TestCtCompositorOverlayAndVisibility(t *testing.T) {
	t.Run("overlay", func(t *testing.T) {
		app, screen := ctSetup()
		a := ltStyled("a", func(s *txcss.Styles) {
			_ = s.SetWidth(10)
			_ = s.SetHeight(2)
		})
		b := ltStyled("b", func(s *txcss.Styles) {
			_ = s.SetWidth(12)
			_ = s.SetHeight(2)
			_ = s.SetOverlay(txcsstypes.OverlayScreen)
		})
		root := ctNewRoot(app, screen, func(s *txcss.Styles) {
			_ = s.SetLayout("vertical")
			_ = s.SetOverflowY("hidden")
			_ = s.SetOverflowX("hidden")
		}, []any{a, b})
		ctPatch(root, ".")
		ctPatch(a, "A")
		ctPatch(b, "B")
		compositor := NewCompositor()
		if _, err := compositor.Reflow(root, txgeom.Size{Width: 20, Height: 5}); err != nil {
			t.Fatal(err)
		}
		names := map[any]string{root: "root", a: "a", b: "b"}
		ctAssertStrings(t, widgetNames(compositor.fullMap.Keys(), names), []string{"b", "a", "root"})
		ctAssertGeometry(t, "b", mustGeometry(t, compositor.fullMap, b), txgeom.MapGeometry{
			Region:        txgeom.Region{X: 0, Y: 2, Width: 12, Height: 2},
			Order:         []txgeom.PaintOrder{{1, 0, 0}},
			Clip:          txgeom.Region{X: 0, Y: 0, Width: 20, Height: 5},
			VirtualSize:   txgeom.Size{Width: 12, Height: 2},
			ContainerSize: txgeom.Size{Width: 12, Height: 2},
			VirtualRegion: txgeom.Region{X: 0, Y: 2, Width: 12, Height: 2},
		})
		ctAssertGeometry(t, "a", mustGeometry(t, compositor.fullMap, a), txgeom.MapGeometry{
			Region:        txgeom.Region{X: 0, Y: 0, Width: 10, Height: 2},
			Order:         []txgeom.PaintOrder{{0, 0, 0}, {0, 0, -1}},
			Clip:          txgeom.Region{X: 0, Y: 0, Width: 20, Height: 5},
			VirtualSize:   txgeom.Size{Width: 10, Height: 2},
			ContainerSize: txgeom.Size{Width: 10, Height: 2},
			VirtualRegion: txgeom.Region{X: 0, Y: 0, Width: 10, Height: 2},
		})
		rootGeometry := mustGeometry(t, compositor.fullMap, root)
		if rootGeometry.VirtualSize != (txgeom.Size{Width: 20, Height: 5}) {
			t.Errorf("root virtual size = %s", rootGeometry.VirtualSize)
		}
		visible := compositor.VisibleWidgets()
		ctAssertStrings(t, widgetNames(visible.Widgets(), names), []string{"b", "a", "root"})
		strips, err := compositor.RenderStrips(nil)
		if err != nil {
			t.Fatal(err)
		}
		ctAssertStrings(t, ctStripTexts(strips), []string{
			"AAAAAAAAAA..........",
			"AAAAAAAAAA..........",
			"BBBBBBBBBBBB........",
			"BBBBBBBBBBBB........",
			"....................",
		})
	})

	t.Run("visibility hidden", func(t *testing.T) {
		app, screen := ctSetup()
		a := ltStyled("a", func(s *txcss.Styles) {
			_ = s.SetWidth(10)
			_ = s.SetHeight(2)
		})
		b := ltStyled("b", func(s *txcss.Styles) {
			_ = s.SetWidth(12)
			_ = s.SetHeight(2)
			_ = s.SetVisibility(txcsstypes.VisibilityHidden)
		})
		root := ctNewRoot(app, screen, func(s *txcss.Styles) {
			_ = s.SetLayout("vertical")
		}, []any{a, b})
		ctPatch(root, ".")
		ctPatch(a, "A")
		ctPatch(b, "B")
		compositor := NewCompositor()
		if _, err := compositor.Reflow(root, txgeom.Size{Width: 20, Height: 5}); err != nil {
			t.Fatal(err)
		}
		names := map[any]string{root: "root", a: "a", b: "b"}
		ctAssertStrings(t, widgetNames(compositor.fullMap.Keys(), names), []string{"a", "root"})
		ctAssertStrings(t, widgetNames(compositor.VisibleWidgets().Widgets(), names), []string{"a", "root"})
		if len(compositor.Widgets) != 2 {
			t.Errorf("widgets = %d, want 2 (b hidden)", len(compositor.Widgets))
		}
		strips, err := compositor.RenderStrips(nil)
		if err != nil {
			t.Fatal(err)
		}
		ctAssertStrings(t, ctStripTexts(strips), []string{
			"AAAAAAAAAA..........",
			"AAAAAAAAAA..........",
			"....................",
			"....................",
			"....................",
		})
	})
}

func TestCtCompositorMetaOffsetsAndStyles(t *testing.T) {
	app, screen := ctSetup()
	redStyle := richstyle.NewStyle(richstyle.WithColor("red"), richstyle.WithMeta(map[string]any{"offset": [2]any{5, 0}}))
	blueStyle := richstyle.NewStyle(richstyle.WithColor("blue"), richstyle.WithMeta(map[string]any{"offset": [2]any{5, 1}}))
	line := txrender.NewStrip([]richcore.Segment{
		{Text: "HELLO", Style: &redStyle},
		{Text: "WORLD", Style: &blueStyle},
	})
	a := ltStyled("a", func(s *txcss.Styles) {
		_ = s.SetWidth(10)
		_ = s.SetHeight(3)
	})
	a.RenderLineFn = func(y int) *txrender.Strip { return line }
	a.RenderLinesFn = func(crop txgeom.Region) []*txrender.Strip {
		strips := make([]*txrender.Strip, max(0, crop.Height))
		for index := range strips {
			strips[index] = line
		}
		return strips
	}
	contentRegion := txgeom.Region{X: 0, Y: 0, Width: 10, Height: 3}
	a.ContentRegionValue = &contentRegion
	root := ctNewRoot(app, screen, func(s *txcss.Styles) {
		_ = s.SetLayout("vertical")
	}, []any{a})
	ctPatch(root, ".")
	compositor := NewCompositor()
	if _, err := compositor.Reflow(root, txgeom.Size{Width: 20, Height: 5}); err != nil {
		t.Fatal(err)
	}

	// get_widget_and_offset_at within the first segment.
	for _, testCase := range []struct {
		x    int
		want txgeom.Offset
	}{
		{0, txgeom.Offset{X: 5, Y: 0}},
		{3, txgeom.Offset{X: 8, Y: 0}},
		{5, txgeom.Offset{X: 5, Y: 1}},
		{7, txgeom.Offset{X: 7, Y: 1}},
		{9, txgeom.Offset{X: 9, Y: 1}},
	} {
		widget, offset := compositor.GetWidgetAndOffsetAt(testCase.x, 0)
		if widget != a {
			t.Errorf("GetWidgetAndOffsetAt(%d, 0) widget = %v, want a", testCase.x, widget)
		}
		if offset == nil || *offset != testCase.want {
			t.Errorf("GetWidgetAndOffsetAt(%d, 0) offset = %v, want %s", testCase.x, offset, testCase.want)
		}
	}
	// On the second line the segment offsets are reused (meta offsets are the
	// same for every rendered line).
	if _, offset := compositor.GetWidgetAndOffsetAt(2, 1); offset == nil || *offset != (txgeom.Offset{X: 7, Y: 0}) {
		t.Errorf("GetWidgetAndOffsetAt(2, 1) = %v, want (7,0)", offset)
	}

	// get_style_at.
	redWant := richstyle.NewStyle(richstyle.WithColor("red"), richstyle.WithMeta(map[string]any{"offset": [2]any{5, 0}}))
	blueWant := richstyle.NewStyle(richstyle.WithColor("blue"), richstyle.WithMeta(map[string]any{"offset": [2]any{5, 1}}))
	if got := compositor.GetStyleAt(0, 0); !got.Equal(redWant) {
		t.Errorf("GetStyleAt(0,0) = %v, want red", got)
	}
	if got := compositor.GetStyleAt(5, 0); !got.Equal(blueWant) {
		t.Errorf("GetStyleAt(5,0) = %v, want blue", got)
	}
	if got := compositor.GetStyleAt(6, 0); !got.Equal(blueWant) {
		t.Errorf("GetStyleAt(6,0) = %v, want blue", got)
	}
	// The root has no styled segments.
	if got := compositor.GetStyleAt(15, 4); !got.IsNull() {
		t.Errorf("GetStyleAt(15,4) = %v, want null", got)
	}

	// get_widgets_at.
	var widgetsAt []WidgetRegion
	for item := range compositor.GetWidgetsAt(2, 0) {
		widgetsAt = append(widgetsAt, item)
	}
	if len(widgetsAt) != 2 || widgetsAt[0].Widget != a || widgetsAt[0].Region != (txgeom.Region{X: 0, Y: 0, Width: 10, Height: 3}) || widgetsAt[1].Widget != root {
		t.Errorf("GetWidgetsAt(2,0) = %v", widgetsAt)
	}

	// When y is past the content region bottom, the bottom-right cell is used.
	shortContent := txgeom.Region{X: 0, Y: 0, Width: 10, Height: 1}
	a.ContentRegionValue = &shortContent
	widget, offset := compositor.GetWidgetAndOffsetAt(2, 2)
	if widget != a {
		t.Errorf("GetWidgetAndOffsetAt(2,2) widget = %v, want a", widget)
	}
	if offset == nil {
		t.Fatalf("GetWidgetAndOffsetAt(2,2) offset is nil")
	}
	// bottom-right inclusive is (9, 0); x=9 falls in the second segment at
	// segment offset 4 -> (5+4, 1) = (9, 1).
	if *offset != (txgeom.Offset{X: 9, Y: 1}) {
		t.Errorf("GetWidgetAndOffsetAt(2,2) offset = %s, want (9,1)", *offset)
	}
}

func TestCtCompositorUpdateWidgets(t *testing.T) {
	compositor, _, a, b := ctDefaultScene(t)
	// Build the full map so it is no longer marked invalidated.
	if _, err := compositor.FullMap(); err != nil {
		t.Fatal(err)
	}
	if compositor.fullMapInvalidated {
		t.Fatalf("FullMap should clear the invalidated flag")
	}
	compositor.ClearDirtyRegions()

	// Repaint regions are translated by the widget region offset and clipped.
	a.RepaintRegions = []txgeom.Region{{X: 1, Y: 1, Width: 2, Height: 2}}
	compositor.UpdateWidgets(map[any]struct{}{a: {}})
	dirty := compositor.DirtyRegions()
	if len(dirty) != 1 {
		t.Fatalf("dirty regions = %v, want 1", dirty)
	}
	if _, ok := dirty[txgeom.Region{X: 1, Y: 1, Width: 2, Height: 2}]; !ok {
		t.Errorf("dirty regions = %v, want (1,1,2,2)", dirty)
	}
	if compositor.fullMapInvalidated {
		t.Errorf("full map should not be invalidated for visible widgets")
	}

	// Regions outside the clip are ignored (clipped to zero).
	compositor.ClearDirtyRegions()
	b.RepaintRegions = []txgeom.Region{{X: 50, Y: 50, Width: 2, Height: 2}}
	compositor.UpdateWidgets(map[any]struct{}{b: {}})
	if len(compositor.DirtyRegions()) != 0 {
		t.Errorf("out-of-clip repaint region should not dirty anything: %v", compositor.DirtyRegions())
	}

	// A widget that is not visible invalidates the full map.
	unknown := ltNewWidget("unknown", nil, nil)
	compositor.UpdateWidgets(map[any]struct{}{unknown: {}})
	if !compositor.fullMapInvalidated {
		t.Errorf("full map should be invalidated when updating an invisible widget")
	}
}

// ---------------------------------------------------------------------------
// Arrange (package function)
// ---------------------------------------------------------------------------

func ctArrangeParent(app *ltApp, screen *ltScreen, setup func(*txcss.Styles), children []any) *ltWidget {
	parent := ltStyled("parent", setup)
	parent.AppField = app
	parent.ScreenField = screen
	parent.ParentField = screen
	parent.Container = true
	parent.Scrollable = true
	parent.ChildrenField = children
	for _, child := range children {
		if w, ok := child.(*ltWidget); ok {
			w.AppField = app
			w.ScreenField = screen
			w.ParentField = parent
		}
	}
	parent.ArrangeFn = func(size txgeom.Size, optimal bool) (DockArrangeResult, error) {
		return Arrange(parent, parent.DisplayedChildren(), size, app.ViewportSize, optimal)
	}
	return parent
}

func TestCtArrange(t *testing.T) {
	app, screen := ctSetup()
	names := func(widgets ...*ltWidget) map[any]string {
		m := make(map[any]string, len(widgets))
		for _, widget := range widgets {
			m[widget] = widget.Name
		}
		return m
	}
	setNames := func(widgets ...*ltWidget) {
		for _, widget := range widgets {
			// Name is already set via ltStyled / ltNewWidget.
			_ = widget
		}
	}
	_ = setNames

	t.Run("docks", func(t *testing.T) {
		top := ltStyled("top", func(s *txcss.Styles) {
			_ = s.SetDock(txcsstypes.DockEdgeTop)
			_ = s.SetHeight(3)
		})
		left := ltStyled("left", func(s *txcss.Styles) {
			_ = s.SetDock(txcsstypes.DockEdgeLeft)
			_ = s.SetWidth(10)
		})
		bottom := ltStyled("bottom", func(s *txcss.Styles) {
			_ = s.SetDock(txcsstypes.DockEdgeBottom)
			_ = s.SetHeight(2)
		})
		right := ltStyled("right", func(s *txcss.Styles) {
			_ = s.SetDock(txcsstypes.DockEdgeRight)
			_ = s.SetWidth(8)
		})
		c1 := ltStyled("c1", func(s *txcss.Styles) { _ = s.SetHeight(4) })
		c2 := ltStyled("c2", func(s *txcss.Styles) { _ = s.SetHeight(2) })
		children := []any{top, left, bottom, right, c1, c2}
		parent := ctArrangeParent(app, screen, func(s *txcss.Styles) { _ = s.SetLayout("vertical") }, children)

		result, err := Arrange(parent, children, txgeom.Size{Width: 80, Height: 24}, txgeom.Size{Width: 80, Height: 24}, false)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, result.Placements, []ltWantPlacement{
			{Region: txgeom.Region{X: 0, Y: 0, Width: 80, Height: 3}, Order: TopZ, Fixed: true},
			{Region: txgeom.Region{X: 0, Y: 0, Width: 10, Height: 24}, Order: TopZ, Fixed: true},
			{Region: txgeom.Region{X: 0, Y: 22, Width: 80, Height: 2}, Order: TopZ, Fixed: true},
			{Region: txgeom.Region{X: 72, Y: 0, Width: 8, Height: 24}, Order: TopZ, Fixed: true},
			{Region: txgeom.Region{X: 10, Y: 3, Width: 62, Height: 4}},
			{Region: txgeom.Region{X: 10, Y: 7, Width: 62, Height: 2}},
		})
		if result.ScrollSpacing != (txgeom.Spacing{Top: 3, Right: 8, Bottom: 2, Left: 10}) {
			t.Errorf("scroll spacing = %v", result.ScrollSpacing)
		}
		if len(result.Widgets) != 6 {
			t.Errorf("widgets = %d, want 6", len(result.Widgets))
		}
		all := names(top, left, bottom, right, c1, c2)
		for _, widget := range children {
			if _, ok := result.Widgets[widget]; !ok {
				t.Errorf("widgets missing %s", all[widget])
			}
		}
	})

	t.Run("split", func(t *testing.T) {
		splitTop := ltStyled("split_top", func(s *txcss.Styles) {
			_ = s.SetSplit(txcsstypes.DockEdgeTop)
			_ = s.SetHeight(2)
		})
		splitRight := ltStyled("split_right", func(s *txcss.Styles) {
			_ = s.SetSplit(txcsstypes.DockEdgeRight)
			_ = s.SetWidth(12)
		})
		c1 := ltStyled("c1", func(s *txcss.Styles) { _ = s.SetHeight(3) })
		children := []any{splitTop, splitRight, c1}
		parent := ctArrangeParent(app, screen, func(s *txcss.Styles) { _ = s.SetLayout("vertical") }, children)

		result, err := Arrange(parent, children, txgeom.Size{Width: 80, Height: 24}, txgeom.Size{Width: 80, Height: 24}, false)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, result.Placements, []ltWantPlacement{
			{Region: txgeom.Region{X: 0, Y: 0, Width: 80, Height: 2}, Order: 1, Fixed: true},
			{Region: txgeom.Region{X: 68, Y: 2, Width: 12, Height: 22}, Order: 1, Fixed: true},
			{Region: txgeom.Region{X: 0, Y: 2, Width: 68, Height: 3}},
		})
		if result.ScrollSpacing != (txgeom.Spacing{Top: 2, Right: 12}) {
			t.Errorf("scroll spacing = %v, want (2,12,0,0)", result.ScrollSpacing)
		}
	})

	t.Run("alignment center middle", func(t *testing.T) {
		c1 := ltStyled("c1", func(s *txcss.Styles) {
			_ = s.SetWidth(10)
			_ = s.SetHeight(4)
		})
		c2 := ltStyled("c2", func(s *txcss.Styles) {
			_ = s.SetWidth(20)
			_ = s.SetHeight(6)
		})
		children := []any{c1, c2}
		parent := ctArrangeParent(app, screen, func(s *txcss.Styles) {
			_ = s.SetLayout("vertical")
			_ = s.SetAlignHorizontal(txcsstypes.AlignHorizontalCenter)
			_ = s.SetAlignVertical(txcsstypes.AlignVerticalMiddle)
		}, children)

		result, err := Arrange(parent, children, txgeom.Size{Width: 80, Height: 24}, txgeom.Size{Width: 80, Height: 24}, false)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, result.Placements, []ltWantPlacement{
			{Region: txgeom.Region{X: 30, Y: 7, Width: 10, Height: 4}},
			{Region: txgeom.Region{X: 30, Y: 11, Width: 20, Height: 6}},
		})
	})

	t.Run("alignment right bottom", func(t *testing.T) {
		c1 := ltStyled("c1", func(s *txcss.Styles) {
			_ = s.SetWidth(10)
			_ = s.SetHeight(4)
		})
		c2 := ltStyled("c2", func(s *txcss.Styles) {
			_ = s.SetWidth(20)
			_ = s.SetHeight(6)
		})
		children := []any{c1, c2}
		parent := ctArrangeParent(app, screen, func(s *txcss.Styles) {
			_ = s.SetLayout("horizontal")
			_ = s.SetAlignHorizontal(txcsstypes.AlignHorizontalRight)
			_ = s.SetAlignVertical(txcsstypes.AlignVerticalBottom)
		}, children)

		result, err := Arrange(parent, children, txgeom.Size{Width: 80, Height: 24}, txgeom.Size{Width: 80, Height: 24}, false)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, result.Placements, []ltWantPlacement{
			{Region: txgeom.Region{X: 50, Y: 18, Width: 10, Height: 4}},
			{Region: txgeom.Region{X: 60, Y: 18, Width: 20, Height: 6}},
		})
	})

	t.Run("layers", func(t *testing.T) {
		c1 := ltStyled("c1", func(s *txcss.Styles) { _ = s.SetHeight(2) })
		c2 := ltStyled("c2", func(s *txcss.Styles) {
			_ = s.SetHeight(2)
			_ = s.SetLayer("above")
		})
		c2.LayerValue = "above"
		c3 := ltStyled("c3", func(s *txcss.Styles) { _ = s.SetHeight(2) })
		children := []any{c1, c2, c3}
		parent := ctArrangeParent(app, screen, func(s *txcss.Styles) { _ = s.SetLayout("vertical") }, children)

		result, err := Arrange(parent, children, txgeom.Size{Width: 80, Height: 24}, txgeom.Size{Width: 80, Height: 24}, false)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, result.Placements, []ltWantPlacement{
			{Region: txgeom.Region{X: 0, Y: 0, Width: 80, Height: 2}},
			{Region: txgeom.Region{X: 0, Y: 2, Width: 80, Height: 2}},
			{Region: txgeom.Region{X: 0, Y: 0, Width: 80, Height: 2}},
		})
		if result.Placements[0].Widget != c1 || result.Placements[1].Widget != c3 || result.Placements[2].Widget != c2 {
			t.Errorf("layer placement order wrong")
		}
	})

	t.Run("display none", func(t *testing.T) {
		c1 := ltStyled("c1", func(s *txcss.Styles) { _ = s.SetHeight(2) })
		c2 := ltStyled("c2", func(s *txcss.Styles) { _ = s.SetHeight(2) })
		c2.DisplayValue = false
		c3 := ltStyled("c3", func(s *txcss.Styles) { _ = s.SetHeight(2) })
		children := []any{c1, c2, c3}
		parent := ctArrangeParent(app, screen, func(s *txcss.Styles) { _ = s.SetLayout("vertical") }, children)

		result, err := Arrange(parent, children, txgeom.Size{Width: 80, Height: 24}, txgeom.Size{Width: 80, Height: 24}, false)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, result.Placements, []ltWantPlacement{
			{Region: txgeom.Region{X: 0, Y: 0, Width: 80, Height: 2}},
			{Region: txgeom.Region{X: 0, Y: 2, Width: 80, Height: 2}},
		})
		if len(result.Widgets) != 2 {
			t.Errorf("widgets = %d, want 2", len(result.Widgets))
		}
		if _, ok := result.Widgets[c2]; ok {
			t.Errorf("hidden widget should not be in widgets")
		}
	})

	t.Run("optimal", func(t *testing.T) {
		c1 := ltStyled("c1", func(s *txcss.Styles) {
			_ = s.SetHeight("1fr")
			_ = s.SetMargin(1)
		})
		c2 := ltStyled("c2", func(s *txcss.Styles) { _ = s.SetHeight("1fr") })
		children := []any{c1, c2}
		parent := ctArrangeParent(app, screen, func(s *txcss.Styles) { _ = s.SetLayout("vertical") }, children)
		result, err := Arrange(parent, children, txgeom.Size{Width: 80, Height: 24}, txgeom.Size{Width: 80, Height: 24}, true)
		if err != nil {
			t.Fatal(err)
		}
		ltAssertPlacements(t, result.Placements, []ltWantPlacement{
			{Region: txgeom.Region{X: 1, Y: 1, Width: 78, Height: 11}, Margin: txgeom.Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}},
			{Region: txgeom.Region{X: 0, Y: 13, Width: 80, Height: 11}},
		})
	})
}

// ---------------------------------------------------------------------------
// StylesCache
// ---------------------------------------------------------------------------

func TestCtStylesCacheSetDirty(t *testing.T) {
	cache := NewStylesCache()
	cache.SetDirty(txgeom.Region{X: 3, Y: 4, Width: 10, Height: 2})
	if cache.IsDirty(3) {
		t.Errorf("line 3 should not be dirty")
	}
	if !cache.IsDirty(4) || !cache.IsDirty(5) {
		t.Errorf("lines 4 and 5 should be dirty")
	}
	if cache.IsDirty(6) {
		t.Errorf("line 6 should not be dirty")
	}
	// No arguments clears dirty lines.
	cache.SetDirty()
	if cache.IsDirty(4) || cache.IsDirty(5) {
		t.Errorf("SetDirty() should clear dirty lines")
	}
	// Clear resets cache and dirty state.
	cache.SetDirty(txgeom.Region{X: 0, Y: 1, Width: 1, Height: 1})
	cache.cache[1] = txrender.NewStrip(nil)
	cache.Clear()
	if cache.IsDirty(1) || len(cache.cache) != 0 {
		t.Errorf("Clear should reset dirty lines and cache")
	}
}

func TestCtStylesCacheRender(t *testing.T) {
	blue, err := txcolor.ParseColor("blue")
	if err != nil {
		t.Fatal(err)
	}
	green, err := txcolor.ParseColor("green")
	if err != nil {
		t.Fatal(err)
	}
	white := txcolor.NewColor(255, 255, 255)
	makeContent := func() ([]*txrender.Strip, func(int) *txrender.Strip) {
		content := []*txrender.Strip{
			txrender.NewStrip([]richcore.Segment{{Text: "foo"}}),
			txrender.NewStrip([]richcore.Segment{{Text: "bar"}}),
			txrender.NewStrip([]richcore.Segment{{Text: "baz"}}),
		}
		return content, func(y int) *txrender.Strip { return content[y] }
	}

	render := func(t *testing.T, cache *StylesCache, styles *txcss.Styles, size txgeom.Size, renderContentLine func(int) *txrender.Strip, opts ...StylesCacheRenderOption) []string {
		t.Helper()
		renderStyles := txcss.NewRenderStyles(nil, styles, txcss.NewStyles())
		lines, err := cache.Render(renderStyles, size, blue, green, renderContentLine, nil, nil, nil, opts...)
		if err != nil {
			t.Fatalf("Render: %v", err)
		}
		return ctStripTexts(lines)
	}

	t.Run("border", func(t *testing.T) {
		styles := txcss.NewStyles()
		if err := styles.SetBorder(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: white}); err != nil {
			t.Fatal(err)
		}
		_, content := makeContent()
		got := render(t, NewStylesCache(), styles, txgeom.Size{Width: 5, Height: 5}, content, WithStylesCacheContentSize(txgeom.Size{Width: 3, Height: 3}))
		ctAssertStrings(t, got, []string{"┏━━━┓", "┃foo┃", "┃bar┃", "┃baz┃", "┗━━━┛"})
	})

	t.Run("padding", func(t *testing.T) {
		styles := txcss.NewStyles()
		if err := styles.SetPadding(1); err != nil {
			t.Fatal(err)
		}
		_, content := makeContent()
		got := render(t, NewStylesCache(), styles, txgeom.Size{Width: 5, Height: 5}, content, WithStylesCacheContentSize(txgeom.Size{Width: 3, Height: 3}))
		ctAssertStrings(t, got, []string{"     ", " foo ", " bar ", " baz ", "     "})
	})

	t.Run("padding border", func(t *testing.T) {
		styles := txcss.NewStyles()
		if err := styles.SetPadding(1); err != nil {
			t.Fatal(err)
		}
		if err := styles.SetBorder(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: white}); err != nil {
			t.Fatal(err)
		}
		_, content := makeContent()
		got := render(t, NewStylesCache(), styles, txgeom.Size{Width: 7, Height: 7}, content, WithStylesCacheContentSize(txgeom.Size{Width: 3, Height: 3}))
		ctAssertStrings(t, got, []string{
			"┏━━━━━┓",
			"┃     ┃",
			"┃ foo ┃",
			"┃ bar ┃",
			"┃ baz ┃",
			"┃     ┃",
			"┗━━━━━┛",
		})
	})

	t.Run("outline", func(t *testing.T) {
		styles := txcss.NewStyles()
		if err := styles.SetOutline(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: white}); err != nil {
			t.Fatal(err)
		}
		_, content := makeContent()
		got := render(t, NewStylesCache(), styles, txgeom.Size{Width: 3, Height: 3}, content, WithStylesCacheContentSize(txgeom.Size{Width: 3, Height: 3}))
		ctAssertStrings(t, got, []string{"┏━┓", "┃a┃", "┗━┛"})
	})

	t.Run("crop", func(t *testing.T) {
		styles := txcss.NewStyles()
		if err := styles.SetPadding(1); err != nil {
			t.Fatal(err)
		}
		if err := styles.SetBorder(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: white}); err != nil {
			t.Fatal(err)
		}
		_, content := makeContent()
		got := render(t, NewStylesCache(), styles, txgeom.Size{Width: 7, Height: 7}, content,
			WithStylesCacheContentSize(txgeom.Size{Width: 3, Height: 3}),
			WithStylesCacheCrop(txgeom.Region{X: 2, Y: 2, Width: 3, Height: 3}),
		)
		ctAssertStrings(t, got, []string{"foo", "bar", "baz"})
	})

	t.Run("dirty cache", func(t *testing.T) {
		content, _ := makeContent()
		var renderedLines []int
		contentLine := func(y int) *txrender.Strip {
			renderedLines = append(renderedLines, y)
			return content[y]
		}
		styles := txcss.NewStyles()
		if err := styles.SetPadding(1); err != nil {
			t.Fatal(err)
		}
		if err := styles.SetBorder(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: white}); err != nil {
			t.Fatal(err)
		}
		cache := NewStylesCache()
		want := []string{
			"┏━━━━━┓",
			"┃     ┃",
			"┃ foo ┃",
			"┃ bar ┃",
			"┃ baz ┃",
			"┃     ┃",
			"┗━━━━━┛",
		}
		got := render(t, cache, styles, txgeom.Size{Width: 7, Height: 7}, contentLine, WithStylesCacheContentSize(txgeom.Size{Width: 3, Height: 3}))
		ctAssertStrings(t, got, want)
		ctAssertInts(t, renderedLines, []int{0, 1, 2})

		// Re-render: cached, content is not requested.
		renderedLines = nil
		got = render(t, cache, styles, txgeom.Size{Width: 7, Height: 7}, contentLine, WithStylesCacheContentSize(txgeom.Size{Width: 3, Height: 3}))
		ctAssertStrings(t, got, want)
		ctAssertInts(t, renderedLines, nil)

		// Mark two lines dirty.
		cache.SetDirty(txgeom.Region{X: 0, Y: 2, Width: 7, Height: 2})
		renderedLines = nil
		got = render(t, cache, styles, txgeom.Size{Width: 7, Height: 7}, contentLine, WithStylesCacheContentSize(txgeom.Size{Width: 3, Height: 3}))
		ctAssertStrings(t, got, want)
		ctAssertInts(t, renderedLines, []int{0, 1})
	})
}

func ctAssertInts(t *testing.T, got, want []int) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestCtStylesCacheRenderWidget(t *testing.T) {
	app, _ := ctSetup()
	white := txcolor.NewColor(255, 255, 255)
	black := txcolor.NewColor(0, 0, 0)

	newWidget := func(region, contentRegion txgeom.Region, setup func(*txcss.Styles)) *ltWidget {
		w := ltStyled("w", func(s *txcss.Styles) {
			_ = s.SetBackground(black)
			if setup != nil {
				setup(s)
			}
		})
		w.AppField = app
		w.RegionValue = region
		cr := contentRegion
		w.ContentRegionValue = &cr
		w.BackgroundValue = [2]txcolor.Color{txcolor.Transparent, black}
		w.Lines = []*txrender.Strip{
			txrender.NewStrip([]richcore.Segment{{Text: "foo"}}),
			txrender.NewStrip([]richcore.Segment{{Text: "bar"}}),
			txrender.NewStrip([]richcore.Segment{{Text: "baz"}}),
			txrender.NewStrip([]richcore.Segment{{Text: "qux"}}),
		}
		return w
	}

	t.Run("border title", func(t *testing.T) {
		w := newWidget(txgeom.Region{X: 0, Y: 0, Width: 12, Height: 6}, txgeom.Region{X: 1, Y: 1, Width: 10, Height: 4}, func(s *txcss.Styles) {
			_ = s.SetBorder(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: white})
			_ = s.SetWidth(12)
			_ = s.SetHeight(6)
		})
		w.TitleValue = NewContent("Hi")
		cache := NewStylesCache()
		strips, err := cache.RenderWidget(w, txgeom.Region{X: 0, Y: 0, Width: 12, Height: 6})
		if err != nil {
			t.Fatalf("RenderWidget: %v", err)
		}
		ctAssertStrings(t, ctStripTexts(strips), []string{
			"┏━ Hi ━━━━━┓",
			"┃foo       ┃",
			"┃bar       ┃",
			"┃baz       ┃",
			"┃qux       ┃",
			"┗━━━━━━━━━━┛",
		})
		// The title segment is present and styled white on black.
		var titleSegment *richcore.Segment
		for index := range strips[0].Segments {
			if strips[0].Segments[index].Text == " Hi " {
				titleSegment = &strips[0].Segments[index]
				break
			}
		}
		if titleSegment == nil {
			t.Fatalf("title segment not found in %v", strips[0].Segments)
		}
		if titleSegment.Style == nil || titleSegment.Style.Color == nil || titleSegment.Style.Bgcolor == nil {
			t.Errorf("title segment style = %+v", titleSegment.Style)
		} else {
			if titleSegment.Style.Color.Triplet.Red != 255 || titleSegment.Style.Color.Triplet.Green != 255 || titleSegment.Style.Color.Triplet.Blue != 255 {
				t.Errorf("title segment color = %v, want white", titleSegment.Style.Color)
			}
			if titleSegment.Style.Bgcolor.Triplet.Red != 0 || titleSegment.Style.Bgcolor.Triplet.Green != 0 || titleSegment.Style.Bgcolor.Triplet.Blue != 0 {
				t.Errorf("title segment bgcolor = %v, want black", titleSegment.Style.Bgcolor)
			}
		}
	})

	t.Run("crop", func(t *testing.T) {
		w := newWidget(txgeom.Region{X: 0, Y: 0, Width: 12, Height: 6}, txgeom.Region{X: 1, Y: 1, Width: 10, Height: 4}, func(s *txcss.Styles) {
			_ = s.SetBorder(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: white})
		})
		cache := NewStylesCache()
		strips, err := cache.RenderWidget(w, txgeom.Region{X: 2, Y: 2, Width: 5, Height: 2})
		if err != nil {
			t.Fatal(err)
		}
		ctAssertStrings(t, ctStripTexts(strips), []string{"ar   ", "az   "})
	})

	t.Run("subtitle", func(t *testing.T) {
		w := newWidget(txgeom.Region{X: 0, Y: 0, Width: 12, Height: 6}, txgeom.Region{X: 1, Y: 1, Width: 10, Height: 4}, func(s *txcss.Styles) {
			_ = s.SetBorder(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: white})
		})
		w.SubtitleValue = NewContent("sub")
		cache := NewStylesCache()
		strips, err := cache.RenderWidget(w, txgeom.Region{X: 0, Y: 0, Width: 12, Height: 6})
		if err != nil {
			t.Fatal(err)
		}
		ctAssertStrings(t, ctStripTexts(strips), []string{
			"┏━━━━━━━━━━┓",
			"┃foo       ┃",
			"┃bar       ┃",
			"┃baz       ┃",
			"┃qux       ┃",
			"┗━━━━ sub ━┛",
		})
	})

	t.Run("auto links", func(t *testing.T) {
		link := "https://example.com"
		meta := map[string]any{"@click": "open"}
		segStyle := richstyle.NewStyle(richstyle.WithLink(link), richstyle.WithMeta(meta))
		line0 := txrender.NewStrip([]richcore.Segment{{Text: "hello", Style: &segStyle}})
		line1 := txrender.NewStrip([]richcore.Segment{{Text: "world"}})
		w := ltStyled("w", func(s *txcss.Styles) {
			_ = s.SetWidth(10)
			_ = s.SetHeight(2)
		})
		w.AppField = app
		w.RegionValue = txgeom.Region{X: 0, Y: 0, Width: 10, Height: 2}
		cr := txgeom.Region{X: 0, Y: 0, Width: 10, Height: 2}
		w.ContentRegionValue = &cr
		w.BackgroundValue = [2]txcolor.Color{txcolor.Transparent, black}
		w.Lines = []*txrender.Strip{line0, line1}
		linkValue := link
		w.HoverStyleValue = Style{Link: &linkValue, Meta: meta}
		hoverStyle := richstyle.NewStyle(richstyle.WithUnderline(true))
		w.LinkStyleHoverValue = &hoverStyle

		cache := NewStylesCache()
		strips, err := cache.RenderWidget(w, txgeom.Region{X: 0, Y: 0, Width: 10, Height: 2})
		if err != nil {
			t.Fatal(err)
		}
		ctAssertStrings(t, ctStripTexts(strips), []string{"hello     ", "world     "})
		first := strips[0].Segments[0]
		if first.Style == nil || first.Style.Underline == nil || !*first.Style.Underline {
			t.Errorf("link style hover was not applied to segment style: %+v", first.Style)
		}
		// The padded blank segment is unaffected.
		if len(strips[0].Segments) < 2 {
			t.Fatalf("expected padded segment")
		}
		if padded := strips[0].Segments[1].Style; padded != nil && padded.Underline != nil && *padded.Underline {
			t.Errorf("blank segment should not receive link style")
		}

		// With auto_links disabled, the hover style is not applied.
		disabled := false
		w.AutoLinksValue = &disabled
		cache2 := NewStylesCache()
		strips, err = cache2.RenderWidget(w, txgeom.Region{X: 0, Y: 0, Width: 10, Height: 2})
		if err != nil {
			t.Fatal(err)
		}
		first = strips[0].Segments[0]
		if first.Style != nil && first.Style.Underline != nil && *first.Style.Underline {
			t.Errorf("auto_links=false should not apply link style hover")
		}
	})
}

// ---------------------------------------------------------------------------
// Additional compositor edge cases
// ---------------------------------------------------------------------------

// ctFakeScrollbar is a minimal scrollbar stand-in exposing a Position field.
type ctFakeScrollbar struct {
	Name     string
	Position float64
}

func (s *ctFakeScrollbar) SetPosition(value float64) error {
	s.Position = value
	return nil
}

// ctAnchoredWidget adds scroll state to ltWidget so that the anchored scroll
// logic can set scroll_y / scroll_target_y and read them back via scroll_offset.
type ctAnchoredWidget struct {
	*ltWidget
	ScrollX       float64
	ScrollY       float64
	ScrollTargetY float64
}

func (w *ctAnchoredWidget) SetScrollY(value float64) error {
	w.ScrollY = value
	return nil
}

func (w *ctAnchoredWidget) SetScrollTargetY(value float64) error {
	w.ScrollTargetY = value
	return nil
}

func (w *ctAnchoredWidget) ScrollOffset() txgeom.Offset {
	return txgeom.Offset{X: int(w.ScrollX), Y: int(w.ScrollY)}
}

// ctNewAnchoredRoot creates an arranged root wired to scroll state.
func ctNewAnchoredRoot(app *ltApp, screen *ltScreen, setup func(*txcss.Styles), children []any) *ctAnchoredWidget {
	base := ltStyled("root", setup)
	root := &ctAnchoredWidget{ltWidget: base}
	base.AppField = app
	base.ScreenField = screen
	base.ParentField = screen
	base.Container = true
	base.Scrollable = true
	base.ChildrenField = children
	for _, child := range children {
		if w, ok := child.(*ltWidget); ok {
			w.AppField = app
			w.ScreenField = screen
			w.ParentField = root
		}
	}
	root.ArrangeFn = func(size txgeom.Size, optimal bool) (DockArrangeResult, error) {
		return Arrange(root, root.DisplayedChildren(), size, app.ViewportSize, optimal)
	}
	return root
}

// ctErrorWidget is a widget whose render calls fail.
type ctErrorWidget struct {
	*ltWidget
	renderLinesErr error
	renderLineErr  error
}

func (w *ctErrorWidget) RenderLines(crop txgeom.Region) ([]*txrender.Strip, error) {
	return nil, w.renderLinesErr
}

func (w *ctErrorWidget) RenderLine(y int) (*txrender.Strip, error) {
	return nil, w.renderLineErr
}

func ctSegmentTexts(segments []richcore.Segment) []string {
	texts := make([]string, len(segments))
	for index, segment := range segments {
		texts[index] = segment.Text
	}
	return texts
}

func ctSegmentControls(segments []richcore.Segment) []bool {
	controls := make([]bool, len(segments))
	for index, segment := range segments {
		controls[index] = len(segment.Control) > 0
	}
	return controls
}

func ctAssertBools(t *testing.T, got, want []bool) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d bools, want %d: %v vs %v", len(got), len(want), got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("bool %d = %v, want %v", index, got[index], want[index])
		}
	}
}

func TestCtCompositorPartialUpdateEdges(t *testing.T) {
	tenA := strings.Repeat("A", 10)
	seventyDots := strings.Repeat(".", 70)
	testCases := []struct {
		name       string
		dirty      txgeom.Region
		wantSpans  []CompositorSpan
		wantTexts  []string
		wantCtrls  []bool
		wantRender string
	}{
		{
			name:       "partial chop is cropped in render_segments",
			dirty:      txgeom.Region{X: 5, Y: 0, Width: 3, Height: 1},
			wantSpans:  []CompositorSpan{{Y: 0, X1: 5, X2: 8}},
			wantTexts:  []string{"\x1b[1;1H", tenA},
			wantCtrls:  []bool{true, false},
			wantRender: "\x1b[1;1H" + strings.Repeat("A", 8),
		},
		{
			name:       "span crosses chop boundary",
			dirty:      txgeom.Region{X: 8, Y: 0, Width: 5, Height: 1},
			wantSpans:  []CompositorSpan{{Y: 0, X1: 8, X2: 13}},
			wantTexts:  []string{"\x1b[1;1H", tenA, "\x1b[1;11H", seventyDots},
			wantCtrls:  []bool{true, false, true, false},
			wantRender: "\x1b[1;1H" + tenA + "\x1b[1;11H...",
		},
		{
			name:       "span within right chop",
			dirty:      txgeom.Region{X: 25, Y: 5, Width: 10, Height: 1},
			wantSpans:  []CompositorSpan{{Y: 5, X1: 25, X2: 35}},
			wantTexts:  []string{"\x1b[6;21H", strings.Repeat(".", 60)},
			wantCtrls:  []bool{true, false},
			wantRender: "\x1b[6;21H" + strings.Repeat(".", 15),
		},
		{
			name:       "full line span",
			dirty:      txgeom.Region{X: 0, Y: 0, Width: 80, Height: 1},
			wantSpans:  []CompositorSpan{{Y: 0, X1: 0, X2: 80}},
			wantTexts:  []string{"\x1b[1;1H", tenA, "\x1b[1;11H", seventyDots},
			wantCtrls:  []bool{true, false, true, false},
			wantRender: "\x1b[1;1H" + tenA + "\x1b[1;11H" + seventyDots,
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			compositor, _, _, _ := ctDefaultScene(t)
			compositor.ClearDirtyRegions()
			compositor.DirtyRegions()[testCase.dirty] = struct{}{}
			partial, err := compositor.RenderPartialUpdate()
			if err != nil {
				t.Fatalf("RenderPartialUpdate: %v", err)
			}
			if partial == nil {
				t.Fatal("RenderPartialUpdate returned nil")
			}
			if len(partial.Spans) != len(testCase.wantSpans) {
				t.Fatalf("spans = %v, want %v", partial.Spans, testCase.wantSpans)
			}
			for index := range testCase.wantSpans {
				if partial.Spans[index] != testCase.wantSpans[index] {
					t.Errorf("span %d = %v, want %v", index, partial.Spans[index], testCase.wantSpans[index])
				}
			}
			segments := partial.Render(nil, richgeometry.ConsoleOptions{})
			ctAssertStrings(t, ctSegmentTexts(segments), testCase.wantTexts)
			ctAssertBools(t, ctSegmentControls(segments), testCase.wantCtrls)
			if got := partial.RenderSegments(nil); got != testCase.wantRender {
				t.Errorf("RenderSegments = %q, want %q", got, testCase.wantRender)
			}
		})
	}
}

func TestCtCompositorUpdateNilAndMapEdgeCases(t *testing.T) {
	// Nil LayoutUpdate.
	var layoutUpdate *LayoutUpdate
	if layoutUpdate.Render(nil, richgeometry.ConsoleOptions{}) != nil {
		t.Errorf("nil LayoutUpdate.Render should return nil")
	}
	if layoutUpdate.RenderSegments(nil) != "" {
		t.Errorf("nil LayoutUpdate.RenderSegments should return empty")
	}
	if layoutUpdate.Repr() != "LayoutUpdate()" {
		t.Errorf("nil LayoutUpdate.Repr() = %q", layoutUpdate.Repr())
	}

	// LayoutUpdate skips nil strips.
	layoutUpdate = &LayoutUpdate{
		Strips: [][]*txrender.Strip{
			{nil, txrender.NewStrip([]richcore.Segment{{Text: "x"}})},
			{nil},
		},
		Region: txgeom.Region{X: 1, Y: 2, Width: 5, Height: 2},
	}
	segments := layoutUpdate.Render(nil, richgeometry.ConsoleOptions{})
	ctAssertStrings(t, ctSegmentTexts(segments), []string{"\x1b[3;2H", "x", "\n", "\x1b[4;2H"})
	if got := layoutUpdate.RenderSegments(nil); got != "\x1b[3;2Hx\n\x1b[4;2H" {
		t.Errorf("LayoutUpdate.RenderSegments = %q", got)
	}

	// Nil InlineUpdate.
	var inlineUpdate *InlineUpdate
	if inlineUpdate.Render(nil, richgeometry.ConsoleOptions{}) != nil {
		t.Errorf("nil InlineUpdate.Render should return nil")
	}
	if inlineUpdate.RenderSegments(nil) != "" {
		t.Errorf("nil InlineUpdate.RenderSegments should return empty")
	}
	// InlineUpdate skips nil strips but keeps the line break.
	inlineUpdate = &InlineUpdate{Strips: []*txrender.Strip{nil, txrender.NewStrip([]richcore.Segment{{Text: "x"}})}}
	segments = inlineUpdate.Render(nil, richgeometry.ConsoleOptions{})
	ctAssertStrings(t, ctSegmentTexts(segments), []string{"\n", "x"})
	if got := inlineUpdate.RenderSegments(nil); got != "\nx\x1b[1A\r\x1b[6n" {
		t.Errorf("InlineUpdate.RenderSegments = %q", got)
	}

	// Nil and empty ChopsUpdate.
	var chopsUpdate *ChopsUpdate
	if chopsUpdate.Render(nil, richgeometry.ConsoleOptions{}) != nil {
		t.Errorf("nil ChopsUpdate.Render should return nil")
	}
	if chopsUpdate.RenderSegments(nil) != "" {
		t.Errorf("nil ChopsUpdate.RenderSegments should return empty")
	}
	emptyChops := &ChopsUpdate{}
	if emptyChops.Render(nil, richgeometry.ConsoleOptions{}) != nil {
		t.Errorf("empty ChopsUpdate.Render should return nil")
	}
	if emptyChops.RenderSegments(nil) != "" {
		t.Errorf("empty ChopsUpdate.RenderSegments should return empty")
	}

	// Handcrafted ChopsUpdate cases verified against the Python oracle.
	stripTwo := txrender.NewStrip([]richcore.Segment{{Text: "aa"}, {Text: "cc"}})
	stripB := txrender.NewStrip([]richcore.Segment{{Text: "bbbb"}})
	stripC := txrender.NewStrip([]richcore.Segment{{Text: "abcdefgh"}})
	stripD := txrender.NewStrip([]richcore.Segment{{Text: "AAAA"}})
	makeLine := func(items ...Chop) *ChopLine {
		line := &ChopLine{}
		for _, item := range items {
			line.Set(item.Cut, item.Strip)
		}
		return line
	}
	chopsTestCases := []struct {
		name       string
		update     *ChopsUpdate
		wantTexts  []string
		wantCtrls  []bool
		wantRender string
	}{
		{
			name: "nil strip and partial segments",
			update: &ChopsUpdate{
				Chops: []*ChopLine{makeLine(
					Chop{Cut: 0, Strip: stripTwo},
					Chop{Cut: 4},
					Chop{Cut: 6, Strip: stripB},
				)},
				Spans:    []CompositorSpan{{Y: 0, X1: 2, X2: 8}},
				ChopEnds: [][]int{{4, 8, 10}},
			},
			wantTexts:  []string{"\x1b[1;3H", "cc", "\x1b[1;7H", "bbbb"},
			wantCtrls:  []bool{true, false, true, false},
			wantRender: "\x1b[1;1Haacc\x1b[1;7Hbb",
		},
		{
			name: "whole chop inside span",
			update: &ChopsUpdate{
				Chops:    []*ChopLine{makeLine(Chop{Cut: 0, Strip: stripC})},
				Spans:    []CompositorSpan{{Y: 0, X1: 0, X2: 8}},
				ChopEnds: [][]int{{8}},
			},
			wantTexts:  []string{"\x1b[1;1H", "abcdefgh"},
			wantCtrls:  []bool{true, false},
			wantRender: "\x1b[1;1Habcdefgh",
		},
		{
			name: "multi line",
			update: &ChopsUpdate{
				Chops: []*ChopLine{
					makeLine(Chop{Cut: 0, Strip: stripD}),
					makeLine(Chop{Cut: 0, Strip: stripD}),
				},
				Spans:    []CompositorSpan{{Y: 0, X1: 0, X2: 4}, {Y: 1, X1: 0, X2: 4}},
				ChopEnds: [][]int{{4}, {4}},
			},
			wantTexts:  []string{"\x1b[1;1H", "AAAA", "\n", "\x1b[2;1H", "AAAA"},
			wantCtrls:  []bool{true, false, false, true, false},
			wantRender: "\x1b[1;1HAAAA\n\x1b[2;1HAAAA",
		},
		{
			name: "chop after span is skipped",
			update: &ChopsUpdate{
				Chops: []*ChopLine{makeLine(
					Chop{Cut: 10, Strip: stripD},
					Chop{Cut: 0, Strip: stripD},
				)},
				Spans:    []CompositorSpan{{Y: 0, X1: 0, X2: 8}},
				ChopEnds: [][]int{{14, 4}},
			},
			wantTexts:  []string{"\x1b[1;1H", "AAAA"},
			wantCtrls:  []bool{true, false},
			wantRender: "\x1b[1;1HAAAA",
		},
		{
			name: "missing chop ends are ignored",
			update: &ChopsUpdate{
				Chops: []*ChopLine{makeLine(
					Chop{Cut: 0, Strip: stripD},
					Chop{Cut: 4, Strip: stripC},
				)},
				Spans:    []CompositorSpan{{Y: 0, X1: 0, X2: 8}},
				ChopEnds: [][]int{{4}},
			},
			wantTexts:  []string{"\x1b[1;1H", "AAAA"},
			wantCtrls:  []bool{true, false},
			wantRender: "\x1b[1;1HAAAA",
		},
	}
	for _, testCase := range chopsTestCases {
		t.Run(testCase.name, func(t *testing.T) {
			segments := testCase.update.Render(nil, richgeometry.ConsoleOptions{})
			ctAssertStrings(t, ctSegmentTexts(segments), testCase.wantTexts)
			ctAssertBools(t, ctSegmentControls(segments), testCase.wantCtrls)
			if got := testCase.update.RenderSegments(nil); got != testCase.wantRender {
				t.Errorf("RenderSegments = %q, want %q", got, testCase.wantRender)
			}
		})
	}

	// Defensive handling of out-of-range spans (Python would raise
	// IndexError; the Go port skips them).
	outOfRange := &ChopsUpdate{
		Chops:    []*ChopLine{makeLine(Chop{Cut: 0, Strip: stripD})},
		Spans:    []CompositorSpan{{Y: -1, X1: 0, X2: 4}, {Y: 3, X1: 0, X2: 4}},
		ChopEnds: [][]int{{4}},
	}
	if segments := outOfRange.Render(nil, richgeometry.ConsoleOptions{}); len(segments) != 0 {
		t.Errorf("out-of-range spans should render nothing, got %v", ctSegmentTexts(segments))
	}
	if got := outOfRange.RenderSegments(nil); got != "" {
		t.Errorf("out-of-range spans RenderSegments = %q, want empty", got)
	}

	// ChopLine helpers.
	var nilLine *ChopLine
	if nilLine.Get(0) != nil || nilLine.Len() != 0 || nilLine.Values() != nil {
		t.Errorf("nil ChopLine accessors mismatch")
	}
}

func TestCtCompositorMapHelpers(t *testing.T) {
	var nilMap *CompositorMap
	if _, ok := nilMap.Get("x"); ok {
		t.Errorf("nil CompositorMap.Get should return false")
	}
	if nilMap.Has("x") {
		t.Errorf("nil CompositorMap.Has should return false")
	}
	if nilMap.Len() != 0 {
		t.Errorf("nil CompositorMap.Len should be 0")
	}
	if nilMap.Entries() != nil || nilMap.Keys() != nil {
		t.Errorf("nil CompositorMap should return nil entries/keys")
	}

	g1 := txgeom.MapGeometry{Region: txgeom.Region{X: 0, Y: 0, Width: 2, Height: 1}, Order: []txgeom.PaintOrder{{0, 0, 0}}}
	g2 := txgeom.MapGeometry{Region: txgeom.Region{X: 1, Y: 0, Width: 2, Height: 1}, Order: []txgeom.PaintOrder{{0, 0, 0}}}
	m := newCompositorMap()
	m.Set("a", g1)
	m.Set("b", g2)
	m.Set("a", g2) // update in place, insertion order preserved
	if m.Len() != 2 {
		t.Fatalf("map len = %d, want 2", m.Len())
	}
	if got, ok := m.Get("a"); !ok || !mapGeometryEqual(got, g2) {
		t.Errorf("map Get(a) = %+v, %v", got, ok)
	}
	if _, ok := m.Get("missing"); ok {
		t.Errorf("map Get(missing) should fail")
	}
	entries := m.Entries()
	if len(entries) != 2 || entries[0].Widget != "a" || entries[1].Widget != "b" {
		t.Errorf("map entries order = %v", entries)
	}
	if keys := m.Keys(); len(keys) != 2 || keys[0] != "a" || keys[1] != "b" {
		t.Errorf("map keys = %v", keys)
	}
	if !m.Has("a") || m.Has("missing") {
		t.Errorf("map Has mismatch")
	}
	m.Clear()
	if m.Len() != 0 || m.Has("a") {
		t.Errorf("map Clear did not empty the map")
	}

	// mapGeometryEqual branches.
	if mapGeometryEqual(g1, g2) {
		t.Errorf("different regions should not be equal")
	}
	if !mapGeometryEqual(g1, g1) {
		t.Errorf("identical geometries should be equal")
	}
	differentOrder := g1
	differentOrder.Order = []txgeom.PaintOrder{{0, 0, 1}}
	if mapGeometryEqual(g1, differentOrder) {
		t.Errorf("different order should not be equal")
	}
	differentClip := g1
	differentClip.Clip = txgeom.Region{X: 0, Y: 0, Width: 5, Height: 5}
	if mapGeometryEqual(g1, differentClip) {
		t.Errorf("different clip should not be equal")
	}
	differentVirtualSize := g1
	differentVirtualSize.VirtualSize = txgeom.Size{Width: 9, Height: 9}
	if mapGeometryEqual(g1, differentVirtualSize) {
		t.Errorf("different virtual size should not be equal")
	}
	differentContainerSize := g1
	differentContainerSize.ContainerSize = txgeom.Size{Width: 9, Height: 9}
	if mapGeometryEqual(g1, differentContainerSize) {
		t.Errorf("different container size should not be equal")
	}
	differentVirtualRegion := g1
	differentVirtualRegion.VirtualRegion = txgeom.Region{X: 1, Y: 1, Width: 1, Height: 1}
	if mapGeometryEqual(g1, differentVirtualRegion) {
		t.Errorf("different virtual region should not be equal")
	}
	differentDockGutter := g1
	differentDockGutter.DockGutter = txgeom.Spacing{Top: 1}
	if mapGeometryEqual(g1, differentDockGutter) {
		t.Errorf("different dock gutter should not be equal")
	}

	// compositorMapChanges returns the symmetric difference of (widget,
	// geometry) pairs: new and changed entries first, then old and changed.
	oldMap := newCompositorMap()
	oldMap.Set("a", g1)
	oldMap.Set("c", g2)
	oldMap.Set("d", g1)
	newMap := newCompositorMap()
	newMap.Set("a", g2)
	newMap.Set("b", g1)
	newMap.Set("d", g1)
	changes := compositorMapChanges(newMap, oldMap)
	if len(changes) != 4 {
		t.Fatalf("changes = %+v, want 4 entries", changes)
	}
	if changes[0].Widget != "a" || !mapGeometryEqual(changes[0].Geometry, g2) {
		t.Errorf("change 0 = %+v", changes[0])
	}
	if changes[1].Widget != "b" || !mapGeometryEqual(changes[1].Geometry, g1) {
		t.Errorf("change 1 = %+v", changes[1])
	}
	if changes[2].Widget != "a" || !mapGeometryEqual(changes[2].Geometry, g1) {
		t.Errorf("change 2 = %+v", changes[2])
	}
	if changes[3].Widget != "c" || !mapGeometryEqual(changes[3].Geometry, g2) {
		t.Errorf("change 3 = %+v", changes[3])
	}

	// Nil CompositorVisibleWidgets.
	var nilVisible *CompositorVisibleWidgets
	if _, _, ok := nilVisible.Get("x"); ok {
		t.Errorf("nil visible.Get should fail")
	}
	if nilVisible.Has("x") {
		t.Errorf("nil visible.Has should fail")
	}
	if nilVisible.Len() != 0 {
		t.Errorf("nil visible.Len should be 0")
	}
	if nilVisible.Widgets() != nil {
		t.Errorf("nil visible.Widgets should be nil")
	}
	visible := newCompositorVisibleWidgets()
	visible.set("a", txgeom.Region{X: 0, Y: 0, Width: 2, Height: 1}, txgeom.Region{X: 0, Y: 0, Width: 5, Height: 5}, []txgeom.PaintOrder{{0, 0, 0}})
	// A duplicate set is ignored (first region wins).
	visible.set("a", txgeom.Region{X: 9, Y: 9, Width: 1, Height: 1}, txgeom.Region{X: 9, Y: 9, Width: 1, Height: 1}, []txgeom.PaintOrder{{1, 0, 0}})
	visible.set("b", txgeom.Region{X: 3, Y: 0, Width: 1, Height: 1}, txgeom.Region{X: 0, Y: 0, Width: 5, Height: 5}, []txgeom.PaintOrder{{0, 0, 0}})
	if visible.Len() != 2 {
		t.Errorf("visible.Len = %d, want 2", visible.Len())
	}
	if region, clip, ok := visible.Get("a"); !ok || region != (txgeom.Region{X: 0, Y: 0, Width: 2, Height: 1}) || clip != (txgeom.Region{X: 0, Y: 0, Width: 5, Height: 5}) {
		t.Errorf("visible.Get(a) = %s, %s, %v", region, clip, ok)
	}
	if _, _, ok := visible.Get("missing"); ok {
		t.Errorf("visible.Get(missing) should fail")
	}
	if !visible.Has("b") || visible.Has("missing") {
		t.Errorf("visible.Has mismatch")
	}
	if widgets := visible.Widgets(); len(widgets) != 2 || widgets[0] != "a" || widgets[1] != "b" {
		t.Errorf("visible.Widgets = %v", widgets)
	}
}

func TestCtCompositorCoverWidget(t *testing.T) {
	app, screen := ctSetup()
	a := ltStyled("a", func(s *txcss.Styles) {
		_ = s.SetWidth(10)
		_ = s.SetHeight(5)
	})
	b := ltStyled("b", func(s *txcss.Styles) {
		_ = s.SetWidth(20)
		_ = s.SetHeight(3)
	})
	root := ctNewRoot(app, screen, func(s *txcss.Styles) {
		_ = s.SetLayout("vertical")
		_ = s.SetOverflowY("scroll")
		_ = s.SetOverflowX("hidden")
	}, []any{a, b})
	ctPatch(root, ".")
	ctPatch(a, "A")
	ctPatch(b, "B")
	cover := ltStyled("cover", func(s *txcss.Styles) {
		_ = s.SetWidth(30)
		_ = s.SetHeight(10)
	})
	root.CoverWidgetValue = cover

	compositor := NewCompositor()
	if _, err := compositor.Reflow(root, txgeom.Size{Width: 80, Height: 24}); err != nil {
		t.Fatalf("Reflow: %v", err)
	}

	// Only the cover widget is mapped; children are still in the widgets set.
	names := map[any]string{root: "root", a: "a", b: "b", cover: "cover"}
	ctAssertStrings(t, widgetNames(compositor.fullMap.Keys(), names), []string{"cover"})
	ctAssertGeometry(t, "cover", mustGeometry(t, compositor.fullMap, cover), txgeom.MapGeometry{
		Region:        txgeom.Region{X: 0, Y: 0, Width: 80, Height: 24},
		Order:         []txgeom.PaintOrder{{0, 0, 0}},
		Clip:          txgeom.Region{X: 0, Y: 0, Width: 80, Height: 24},
		VirtualSize:   txgeom.Size{Width: 80, Height: 24},
		ContainerSize: txgeom.Size{Width: 80, Height: 24},
		VirtualRegion: txgeom.Region{X: 0, Y: 0, Width: 80, Height: 24},
	})
	if len(compositor.Widgets) != 3 {
		t.Errorf("widgets = %d, want 3 (a, b, root)", len(compositor.Widgets))
	}
	for _, widget := range []any{root, a, b} {
		if _, ok := compositor.Widgets[widget]; !ok {
			t.Errorf("widgets missing %v", names[widget])
		}
	}
	if _, ok := compositor.Widgets[cover]; ok {
		t.Errorf("cover widget should not be in widgets")
	}
	if !compositor.Contains(cover) || compositor.Contains("missing") {
		t.Errorf("Contains mismatch for cover")
	}

	// The cover widget is the only visible widget and receives all input.
	visible := compositor.VisibleWidgets()
	ctAssertStrings(t, widgetNames(visible.Widgets(), names), []string{"cover"})
	widget, region, err := compositor.GetWidgetAt(10, 5)
	if err != nil || widget != cover || region != (txgeom.Region{X: 0, Y: 0, Width: 80, Height: 24}) {
		t.Errorf("GetWidgetAt = %v, %s, %v", names[widget], region, err)
	}
	offset, err := compositor.GetOffset(cover)
	if err != nil || offset != (txgeom.Offset{X: 0, Y: 0}) {
		t.Errorf("GetOffset(cover) = %s, %v", offset, err)
	}
}

func TestCtCompositorLoadingRoot(t *testing.T) {
	app, screen := ctSetup()
	kids := make([]*ltWidget, 3)
	children := make([]any, 3)
	for index := range kids {
		kid := ltStyled("k", func(s *txcss.Styles) {
			_ = s.SetWidth(10)
			_ = s.SetHeight(4)
		})
		ctPatch(kid, string(rune('0'+index)))
		kids[index] = kid
		children[index] = kid
	}
	root := ctNewRoot(app, screen, func(s *txcss.Styles) {
		_ = s.SetLayout("vertical")
		_ = s.SetOverflowY("scroll")
		_ = s.SetOverflowX("hidden")
	}, children)
	ctPatch(root, ".")
	root.LoadingValue = true
	root.ShowV = true
	vbar := ltNewWidget("vbar", nil, nil)
	root.VScrollbar = vbar

	compositor := NewCompositor()
	if _, err := compositor.Reflow(root, txgeom.Size{Width: 20, Height: 5}); err != nil {
		t.Fatalf("Reflow: %v", err)
	}

	names := map[any]string{root: "root", kids[0]: "k0", kids[1]: "k1", kids[2]: "k2", vbar: "vbar"}
	ctAssertStrings(t, widgetNames(compositor.fullMap.Keys(), names), []string{"k2", "k1", "k0", "vbar", "root"})

	// While loading, children use the full container region (no scrollbar
	// subtraction), so they are clipped to the 20x5 container.
	wantChildren := []struct {
		region txgeom.Region
		order  txgeom.PaintOrder
	}{
		{txgeom.Region{X: 0, Y: 0, Width: 10, Height: 4}, txgeom.PaintOrder{0, 0, -2}},
		{txgeom.Region{X: 0, Y: 4, Width: 10, Height: 4}, txgeom.PaintOrder{0, 0, -1}},
		{txgeom.Region{X: 0, Y: 8, Width: 10, Height: 4}, txgeom.PaintOrder{0, 0, 0}},
	}
	for index, kid := range kids {
		geometry := mustGeometry(t, compositor.fullMap, kid)
		ctAssertGeometry(t, names[kid], geometry, txgeom.MapGeometry{
			Region:        wantChildren[index].region,
			Order:         []txgeom.PaintOrder{{0, 0, 0}, wantChildren[index].order},
			Clip:          txgeom.Region{X: 0, Y: 0, Width: 20, Height: 5},
			VirtualSize:   txgeom.Size{Width: 10, Height: 4},
			ContainerSize: txgeom.Size{Width: 10, Height: 4},
			VirtualRegion: wantChildren[index].region,
		})
	}
	ctAssertGeometry(t, "vbar", mustGeometry(t, compositor.fullMap, vbar), txgeom.MapGeometry{
		Region:        txgeom.Region{X: 18, Y: 0, Width: 2, Height: 5},
		Order:         []txgeom.PaintOrder{{0, 0, 0}},
		Clip:          txgeom.Region{X: 0, Y: 0, Width: 20, Height: 5},
		VirtualSize:   txgeom.Size{Width: 20, Height: 5},
		ContainerSize: txgeom.Size{Width: 20, Height: 5},
		VirtualRegion: txgeom.Region{X: 18, Y: 0, Width: 2, Height: 5},
	})
	rootGeometry := mustGeometry(t, compositor.fullMap, root)
	if rootGeometry.Region != (txgeom.Region{X: 0, Y: 0, Width: 20, Height: 5}) ||
		rootGeometry.VirtualSize != (txgeom.Size{Width: 20, Height: 12}) ||
		rootGeometry.ContainerSize != (txgeom.Size{Width: 20, Height: 5}) {
		t.Errorf("root geometry = %+v", rootGeometry)
	}
}

func TestCtCompositorAnchoredScroll(t *testing.T) {
	newKids := func() ([]*ltWidget, []any) {
		kids := make([]*ltWidget, 3)
		children := make([]any, 3)
		for index := range kids {
			kid := ltStyled("k", func(s *txcss.Styles) {
				_ = s.SetWidth(10)
				_ = s.SetHeight(4)
			})
			ctPatch(kid, string(rune('0'+index)))
			kids[index] = kid
			children[index] = kid
		}
		return kids, children
	}

	t.Run("anchored container", func(t *testing.T) {
		app, screen := ctSetup()
		kids, children := newKids()
		root := ctNewAnchoredRoot(app, screen, func(s *txcss.Styles) {
			_ = s.SetLayout("vertical")
			_ = s.SetOverflowY("scroll")
			_ = s.SetOverflowX("hidden")
		}, children)
		ctPatch(root.ltWidget, ".")
		root.ContainerSizeValue = txgeom.Size{Width: 20, Height: 5}
		root.ShowH = true
		root.AnchoredValue = true
		root.AnchorReleasedValue = false
		vbar := &ctFakeScrollbar{Name: "vbar"}
		root.VScrollbar = vbar
		hbar := &ctFakeScrollbar{Name: "hbar"}
		root.HScrollbar = hbar

		compositor := NewCompositor()
		if _, err := compositor.Reflow(root, txgeom.Size{Width: 20, Height: 5}); err != nil {
			t.Fatalf("Reflow: %v", err)
		}

		// Anchored widgets scroll to the bottom: 12 - (5 - 1) = 8.
		if root.ScrollY != 8 || root.ScrollTargetY != 8 {
			t.Errorf("scroll_y = %v, scroll_target_y = %v; want 8, 8", root.ScrollY, root.ScrollTargetY)
		}
		if vbar.Position != 8 {
			t.Errorf("vertical scrollbar position = %v, want 8", vbar.Position)
		}
		if hbar.Position != 0 {
			t.Errorf("horizontal scrollbar position = %v, want 0", hbar.Position)
		}

		names := map[any]string{root: "root", kids[0]: "k0", kids[1]: "k1", kids[2]: "k2", vbar: "vbar", hbar: "hbar"}
		ctAssertStrings(t, widgetNames(compositor.fullMap.Keys(), names), []string{"k2", "k1", "k0", "hbar", "root"})

		wantRegions := []txgeom.Region{
			{X: 0, Y: -8, Width: 10, Height: 4},
			{X: 0, Y: -4, Width: 10, Height: 4},
			{X: 0, Y: 0, Width: 10, Height: 4},
		}
		wantOrders := []txgeom.PaintOrder{{0, 0, -2}, {0, 0, -1}, {0, 0, 0}}
		for index, kid := range kids {
			geometry := mustGeometry(t, compositor.fullMap, kid)
			ctAssertGeometry(t, names[kid], geometry, txgeom.MapGeometry{
				Region:        wantRegions[index],
				Order:         []txgeom.PaintOrder{{0, 0, 0}, wantOrders[index]},
				Clip:          txgeom.Region{X: 0, Y: 0, Width: 20, Height: 4},
				VirtualSize:   txgeom.Size{Width: 10, Height: 4},
				ContainerSize: txgeom.Size{Width: 10, Height: 4},
				VirtualRegion: txgeom.Region{X: 0, Y: wantRegions[index].Y + 8, Width: 10, Height: 4},
			})
		}
		ctAssertGeometry(t, "hbar", mustGeometry(t, compositor.fullMap, hbar), txgeom.MapGeometry{
			Region:        txgeom.Region{X: 0, Y: 4, Width: 20, Height: 1},
			Order:         []txgeom.PaintOrder{{0, 0, 0}},
			Clip:          txgeom.Region{X: 0, Y: 0, Width: 20, Height: 5},
			VirtualSize:   txgeom.Size{Width: 20, Height: 5},
			ContainerSize: txgeom.Size{Width: 20, Height: 5},
			VirtualRegion: txgeom.Region{X: 0, Y: 4, Width: 20, Height: 1},
		})
		rootGeometry := mustGeometry(t, compositor.fullMap, root)
		if rootGeometry.Region != (txgeom.Region{X: 0, Y: 0, Width: 20, Height: 5}) ||
			rootGeometry.VirtualSize != (txgeom.Size{Width: 20, Height: 12}) ||
			rootGeometry.ContainerSize != (txgeom.Size{Width: 20, Height: 5}) {
			t.Errorf("root geometry = %+v", rootGeometry)
		}
		if _, ok := compositor.fullMap.Get(vbar); ok {
			t.Errorf("hidden vertical scrollbar should not be in the full map")
		}
	})

	t.Run("anchored non-container scrollable", func(t *testing.T) {
		app, screen := ctSetup()
		root := &ctAnchoredWidget{ltWidget: ltStyled("root", func(s *txcss.Styles) {
			_ = s.SetLayout("vertical")
			_ = s.SetOverflowY("scroll")
			_ = s.SetOverflowX("hidden")
		})}
		root.AppField = app
		root.ScreenField = screen
		root.ParentField = screen
		root.Container = false
		root.Scrollable = true
		root.VirtualSizeValue = txgeom.Size{Width: 20, Height: 12}
		root.ContainerSizeValue = txgeom.Size{Width: 20, Height: 5}
		root.ShowH = true
		root.AnchoredValue = true
		root.AnchorReleasedValue = false
		vbar := &ctFakeScrollbar{Name: "vbar"}
		root.VScrollbar = vbar
		hbar := &ctFakeScrollbar{Name: "hbar"}
		root.HScrollbar = hbar
		ctPatch(root.ltWidget, ".")

		compositor := NewCompositor()
		if _, err := compositor.Reflow(root, txgeom.Size{Width: 20, Height: 5}); err != nil {
			t.Fatalf("Reflow: %v", err)
		}

		// Non-container scrollables use virtual_size: 12 - (5 - 1) = 8.
		if root.ScrollY != 8 || root.ScrollTargetY != 8 || vbar.Position != 8 {
			t.Errorf("scroll = %v/%v, vbar = %v; want 8/8/8", root.ScrollY, root.ScrollTargetY, vbar.Position)
		}
		if hbar.Position != 0 {
			t.Errorf("hbar position = %v, want 0", hbar.Position)
		}
		names := map[any]string{root: "root", vbar: "vbar", hbar: "hbar"}
		ctAssertStrings(t, widgetNames(compositor.fullMap.Keys(), names), []string{"hbar", "root"})
		ctAssertGeometry(t, "hbar", mustGeometry(t, compositor.fullMap, hbar), txgeom.MapGeometry{
			Region:        txgeom.Region{X: 0, Y: 4, Width: 20, Height: 1},
			Order:         []txgeom.PaintOrder{{0, 0, 0}},
			Clip:          txgeom.Region{X: 0, Y: 0, Width: 20, Height: 5},
			VirtualSize:   txgeom.Size{Width: 20, Height: 5},
			ContainerSize: txgeom.Size{Width: 20, Height: 5},
			VirtualRegion: txgeom.Region{X: 0, Y: 4, Width: 20, Height: 1},
		})
		ctAssertGeometry(t, "root", mustGeometry(t, compositor.fullMap, root), txgeom.MapGeometry{
			Region:        txgeom.Region{X: 0, Y: 0, Width: 20, Height: 5},
			Order:         []txgeom.PaintOrder{{0, 0, 0}},
			Clip:          txgeom.Region{X: 0, Y: 0, Width: 20, Height: 5},
			VirtualSize:   txgeom.Size{Width: 20, Height: 4},
			ContainerSize: txgeom.Size{Width: 20, Height: 5},
			VirtualRegion: txgeom.Region{X: 0, Y: 0, Width: 20, Height: 5},
		})
		if len(compositor.Widgets) != 1 {
			t.Errorf("widgets = %d, want 1 (root)", len(compositor.Widgets))
		}
	})
}

func TestCtCompositorMetaOffsetForms(t *testing.T) {
	type offsetStruct struct {
		X int
		Y int
	}
	type offsetAnyStruct struct {
		X int
		Y any
	}
	if value, ok := compositorIntValue(nil); ok || value != 0 {
		t.Errorf("compositorIntValue(nil) = %d, %v; want 0, false", value, ok)
	}
	testCases := []struct {
		name     string
		value    any
		wantX    int
		wantY    int
		wantHasY bool
		wantOK   bool
	}{
		{"offset", txgeom.Offset{X: 5, Y: 2}, 5, 2, true, true},
		{"offset pointer", &txgeom.Offset{X: 5, Y: 2}, 5, 2, true, true},
		{"nil offset pointer", (*txgeom.Offset)(nil), 0, 0, false, false},
		{"int array", [2]int{1, 2}, 1, 2, true, true},
		{"any array", [2]any{3, 4}, 3, 4, true, true},
		{"any array nil y", [2]any{3, nil}, 3, 0, false, true},
		{"any array bad x", [2]any{nil, 4}, 0, 0, false, false},
		{"any array bad y", [2]any{3, "y"}, 3, 0, false, true},
		{"any slice", []any{7, 8}, 7, 8, true, true},
		{"any slice short", []any{7}, 7, 0, false, true},
		{"any slice nil y", []any{7, nil}, 7, 0, false, true},
		{"any slice empty", []any{}, 0, 0, false, false},
		{"any slice bad x", []any{"x", 8}, 0, 0, false, false},
		{"any slice bad y", []any{7, "y"}, 7, 0, false, true},
		{"int slice", []int{9, 10}, 9, 10, true, true},
		{"int slice short", []int{9}, 9, 0, false, true},
		{"int slice empty", []int{}, 0, 0, false, false},
		{"struct", offsetStruct{X: 11, Y: 12}, 11, 12, true, true},
		{"struct pointer", &offsetStruct{X: 13, Y: 14}, 13, 14, true, true},
		{"nil struct pointer", (*offsetStruct)(nil), 0, 0, false, false},
		{"struct nil y", offsetAnyStruct{X: 15, Y: nil}, 15, 0, false, true},
		{"struct int y", offsetAnyStruct{X: 15, Y: 16}, 15, 16, true, true},
		{"struct float x", struct{ X, Y float64 }{1.5, 2.5}, 1, 2, true, true},
		{"string", "nope", 0, 0, false, false},
		{"nil", nil, 0, 0, false, false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			x, y, hasY, ok := compositorMetaOffset(testCase.value)
			if x != testCase.wantX || y != testCase.wantY || hasY != testCase.wantHasY || ok != testCase.wantOK {
				t.Errorf("compositorMetaOffset(%#v) = (%d, %d, %v, %v); want (%d, %d, %v, %v)",
					testCase.value, x, y, hasY, ok, testCase.wantX, testCase.wantY, testCase.wantHasY, testCase.wantOK)
			}
		})
	}
}

func TestCtCompositorGetWidgetAndOffsetAtForms(t *testing.T) {
	offsetStyle := func(offset any) *richstyle.Style {
		style := richstyle.NewStyle(richstyle.WithMeta(map[string]any{"offset": offset}))
		return &style
	}
	makeScene := func(line *txrender.Strip, setup func(*txcss.Styles)) (*Compositor, *ltWidget) {
		app, screen := ctSetup()
		a := ltStyled("a", func(s *txcss.Styles) {
			_ = s.SetWidth(10)
			_ = s.SetHeight(3)
			if setup != nil {
				setup(s)
			}
		})
		a.RenderLineFn = func(y int) *txrender.Strip { return line }
		contentRegion := txgeom.Region{X: 0, Y: 0, Width: 10, Height: 3}
		a.ContentRegionValue = &contentRegion
		root := ctNewRoot(app, screen, func(s *txcss.Styles) {
			_ = s.SetLayout("vertical")
		}, []any{a})
		ctPatch(root, ".")
		compositor := NewCompositor()
		if _, err := compositor.Reflow(root, txgeom.Size{Width: 20, Height: 5}); err != nil {
			t.Fatalf("Reflow: %v", err)
		}
		return compositor, a
	}

	assertOffset := func(t *testing.T, compositor *Compositor, widget any, x, y int, want *txgeom.Offset) {
		t.Helper()
		gotWidget, gotOffset := compositor.GetWidgetAndOffsetAt(x, y)
		if gotWidget != widget {
			t.Errorf("GetWidgetAndOffsetAt(%d, %d) widget = %v", x, y, gotWidget)
		}
		if want == nil {
			if gotOffset != nil {
				t.Errorf("GetWidgetAndOffsetAt(%d, %d) offset = %s, want nil", x, y, gotOffset)
			}
			return
		}
		if gotOffset == nil || *gotOffset != *want {
			t.Errorf("GetWidgetAndOffsetAt(%d, %d) offset = %v, want %s", x, y, gotOffset, *want)
		}
	}

	t.Run("Offset meta values and fallback", func(t *testing.T) {
		line := txrender.NewStrip([]richcore.Segment{
			{Text: "AAAA", Style: offsetStyle(txgeom.Offset{X: 3, Y: 2})},
			{Text: "BB", Style: offsetStyle(txgeom.Offset{X: 10, Y: 4})},
		})
		compositor, a := makeScene(line, nil)
		assertOffset(t, compositor, a, 2, 0, &txgeom.Offset{X: 5, Y: 2})
		assertOffset(t, compositor, a, 5, 0, &txgeom.Offset{X: 11, Y: 4})
		// Past the end of the line: fall back to the end of the last segment.
		assertOffset(t, compositor, a, 8, 0, &txgeom.Offset{X: 12, Y: 4})
	})

	t.Run("pointer offset", func(t *testing.T) {
		line := txrender.NewStrip([]richcore.Segment{
			{Text: "XYZ", Style: offsetStyle(&txgeom.Offset{X: 1, Y: 7})},
		})
		compositor, a := makeScene(line, nil)
		assertOffset(t, compositor, a, 0, 0, &txgeom.Offset{X: 1, Y: 7})
		assertOffset(t, compositor, a, 2, 0, &txgeom.Offset{X: 3, Y: 7})
		assertOffset(t, compositor, a, 6, 0, &txgeom.Offset{X: 4, Y: 7})
	})

	t.Run("nil offset y continues", func(t *testing.T) {
		line := txrender.NewStrip([]richcore.Segment{
			{Text: "HELLO", Style: offsetStyle([2]any{5, nil})},
			{Text: "WORLD", Style: offsetStyle([2]any{5, 1})},
		})
		compositor, a := makeScene(line, nil)
		// The nil-y segment leaves `start` unchanged (Python's `continue`
		// skips `start = end`), so the second segment accepts every x.
		assertOffset(t, compositor, a, 7, 0, &txgeom.Offset{X: 10, Y: 1})
		assertOffset(t, compositor, a, 1, 0, &txgeom.Offset{X: 6, Y: 1})
		assertOffset(t, compositor, a, 0, 0, &txgeom.Offset{X: 5, Y: 1})
		assertOffset(t, compositor, a, 4, 0, &txgeom.Offset{X: 9, Y: 1})
		assertOffset(t, compositor, a, 5, 0, &txgeom.Offset{X: 10, Y: 1})
		assertOffset(t, compositor, a, 9, 0, &txgeom.Offset{X: 10, Y: 1})
	})

	t.Run("only nil offset y", func(t *testing.T) {
		line := txrender.NewStrip([]richcore.Segment{
			{Text: "HELLO", Style: offsetStyle([2]any{5, nil})},
		})
		compositor, a := makeScene(line, nil)
		assertOffset(t, compositor, a, 1, 0, nil)
	})

	t.Run("negative content offsets are clamped", func(t *testing.T) {
		line := txrender.NewStrip([]richcore.Segment{{Text: "hello"}})
		compositor, a := makeScene(line, func(s *txcss.Styles) {
			_ = s.SetPadding(txgeom.Spacing{Top: 1, Left: 2})
		})
		assertOffset(t, compositor, a, 0, 0, &txgeom.Offset{X: 0, Y: 0})
		assertOffset(t, compositor, a, 1, 0, &txgeom.Offset{X: 0, Y: 0})
	})

	t.Run("gutter offsets are subtracted", func(t *testing.T) {
		line := txrender.NewStrip([]richcore.Segment{
			{Text: "hello", Style: offsetStyle(txgeom.Offset{X: 0, Y: 0})},
		})
		compositor, a := makeScene(line, func(s *txcss.Styles) {
			_ = s.SetPadding(txgeom.Spacing{Top: 1, Left: 2})
		})
		// x=3,y=2: content coordinates (1,1) once padding is subtracted.
		assertOffset(t, compositor, a, 3, 2, &txgeom.Offset{X: 1, Y: 0})
	})
}

func TestCtCompositorErrorPropagation(t *testing.T) {
	t.Run("arrange error", func(t *testing.T) {
		app, screen := ctSetup()
		root := ctNewRoot(app, screen, func(s *txcss.Styles) {
			_ = s.SetLayout("vertical")
			_ = s.SetOverflowY("scroll")
			_ = s.SetOverflowX("hidden")
		}, []any{ltNewWidget("a", nil, nil)})
		root.ArrangeFn = func(size txgeom.Size, optimal bool) (DockArrangeResult, error) {
			return DockArrangeResult{}, errors.New("arrange boom")
		}
		compositor := NewCompositor()
		if _, err := compositor.Reflow(root, txgeom.Size{Width: 20, Height: 5}); err == nil || err.Error() != "arrange boom" {
			t.Errorf("Reflow error = %v, want arrange boom", err)
		}
		if _, err := compositor.ReflowVisible(root, txgeom.Size{Width: 20, Height: 5}); err == nil || err.Error() != "arrange boom" {
			t.Errorf("ReflowVisible error = %v, want arrange boom", err)
		}
		if _, err := compositor.FullMap(); err == nil || err.Error() != "arrange boom" {
			t.Errorf("FullMap error = %v, want arrange boom", err)
		}
	})

	t.Run("scrollable region error", func(t *testing.T) {
		app, screen := ctSetup()
		outer := &ctScrollErrorWidget{
			ltWidget: ltStyled("root", func(s *txcss.Styles) {
				_ = s.SetLayout("vertical")
				_ = s.SetOverflowY("scroll")
				_ = s.SetOverflowX("hidden")
			}),
			regionErr: errors.New("region boom"),
		}
		outer.AppField = app
		outer.ScreenField = screen
		outer.ParentField = screen
		outer.Container = true
		outer.Scrollable = true
		outer.ArrangeFn = func(size txgeom.Size, optimal bool) (DockArrangeResult, error) {
			return DockArrangeResult{}, nil
		}
		compositor := NewCompositor()
		if _, err := compositor.Reflow(outer, txgeom.Size{Width: 20, Height: 5}); err == nil || err.Error() != "region boom" {
			t.Errorf("Reflow error = %v, want region boom", err)
		}
	})

	t.Run("arrange scrollbars error", func(t *testing.T) {
		app, screen := ctSetup()
		outer := &ctScrollErrorWidget{ltWidget: ltStyled("root", func(s *txcss.Styles) {
			_ = s.SetLayout("vertical")
			_ = s.SetOverflowY("scroll")
			_ = s.SetOverflowX("hidden")
		}), scrollbarErr: errors.New("scrollbars boom")}
		outer.AppField = app
		outer.ScreenField = screen
		outer.ParentField = screen
		outer.Container = true
		outer.Scrollable = true
		outer.ShowV = true
		outer.VScrollbar = &ctFakeScrollbar{Name: "vbar"}
		outer.ArrangeFn = func(size txgeom.Size, optimal bool) (DockArrangeResult, error) {
			return DockArrangeResult{}, nil
		}
		compositor := NewCompositor()
		if _, err := compositor.Reflow(outer, txgeom.Size{Width: 20, Height: 5}); err == nil || err.Error() != "scrollbars boom" {
			t.Errorf("Reflow error = %v, want scrollbars boom", err)
		}
	})

	t.Run("render error", func(t *testing.T) {
		app, screen := ctSetup()
		child := &ctErrorWidget{
			ltWidget:       ltStyled("e", func(s *txcss.Styles) { _ = s.SetWidth(10); _ = s.SetHeight(3) }),
			renderLinesErr: errors.New("render lines boom"),
			renderLineErr:  errors.New("render line boom"),
		}
		root := ctNewRoot(app, screen, func(s *txcss.Styles) {
			_ = s.SetLayout("vertical")
		}, nil)
		child.AppField = app
		child.ScreenField = screen
		child.ParentField = root
		contentRegion := txgeom.Region{X: 0, Y: 0, Width: 10, Height: 3}
		child.ContentRegionValue = &contentRegion
		root.ChildrenField = []any{child}
		root.ArrangeFn = func(size txgeom.Size, optimal bool) (DockArrangeResult, error) {
			return Arrange(root, root.DisplayedChildren(), size, app.ViewportSize, optimal)
		}
		ctPatch(root, ".")
		compositor := NewCompositor()
		if _, err := compositor.Reflow(root, txgeom.Size{Width: 20, Height: 5}); err != nil {
			t.Fatalf("Reflow: %v", err)
		}
		if _, err := compositor.RenderStrips(nil); err == nil || err.Error() != "render lines boom" {
			t.Errorf("RenderStrips error = %v, want render lines boom", err)
		}
		if _, err := compositor.RenderFullUpdate(false); err == nil || err.Error() != "render lines boom" {
			t.Errorf("RenderFullUpdate error = %v, want render lines boom", err)
		}
		if _, err := compositor.RenderInline(txgeom.Size{Width: 20, Height: 5}, nil, false); err == nil || err.Error() != "render lines boom" {
			t.Errorf("RenderInline error = %v, want render lines boom", err)
		}
		compositor.DirtyRegions()[txgeom.Region{X: 0, Y: 0, Width: 10, Height: 3}] = struct{}{}
		if _, err := compositor.RenderPartialUpdate(); err == nil || err.Error() != "render lines boom" {
			t.Errorf("RenderPartialUpdate error = %v, want render lines boom", err)
		}
		if rendered := compositor.Render(nil, richgeometry.ConsoleOptions{}); rendered != nil {
			t.Errorf("Compositor.Render should return nil on error, got %v", rendered)
		}
		// get_style_at returns null on render error.
		if style := compositor.GetStyleAt(1, 1); !style.IsNull() {
			t.Errorf("GetStyleAt on error = %v, want null", style)
		}
		// get_widget_and_offset_at returns the widget and nil offset on
		// render_line error.
		widget, offset := compositor.GetWidgetAndOffsetAt(1, 1)
		if widget != child {
			t.Errorf("GetWidgetAndOffsetAt widget = %v, want child", widget)
		}
		if offset != nil {
			t.Errorf("GetWidgetAndOffsetAt offset = %s, want nil", offset)
		}
	})
}

// ctScrollErrorWidget returns configurable errors from scrollable region and
// scrollbar arrangement.
type ctScrollErrorWidget struct {
	*ltWidget
	regionErr    error
	scrollbarErr error
}

func (w *ctScrollErrorWidget) GetScrollableRegion(region txgeom.Region) (txgeom.Region, error) {
	if w.regionErr != nil {
		return txgeom.Region{}, w.regionErr
	}
	return region, nil
}

func (w *ctScrollErrorWidget) ArrangeScrollbars(region txgeom.Region) ([]ScrollbarPlacement, error) {
	if w.scrollbarErr != nil {
		return nil, w.scrollbarErr
	}
	return nil, nil
}

func TestCtCompositorQueriesAndStripsEdges(t *testing.T) {
	app, screen := ctSetup()
	a := ltStyled("a", func(s *txcss.Styles) {
		_ = s.SetWidth(10)
		_ = s.SetHeight(3)
	})
	a.RenderLinesFn = func(crop txgeom.Region) []*txrender.Strip {
		strips := make([]*txrender.Strip, max(0, crop.Height))
		for index := range strips {
			strips[index] = txrender.NewStrip([]richcore.Segment{{Text: "AB"}})
		}
		return strips
	}
	contentRegion := txgeom.Region{X: 0, Y: 0, Width: 10, Height: 3}
	a.ContentRegionValue = &contentRegion
	root := ctNewRoot(app, screen, func(s *txcss.Styles) {
		_ = s.SetLayout("vertical")
	}, []any{a})
	ctPatch(root, ".")
	compositor := NewCompositor()
	if _, err := compositor.Reflow(root, txgeom.Size{Width: 20, Height: 5}); err != nil {
		t.Fatal(err)
	}

	// FindWidget after reflow (full map not built yet) rebuilds the map.
	if geometry, err := compositor.FindWidget(a); err != nil || geometry.Region != (txgeom.Region{X: 0, Y: 0, Width: 10, Height: 3}) {
		t.Errorf("FindWidget(a) = %+v, %v", geometry, err)
	}
	if _, err := compositor.FindWidget("missing"); err == nil {
		t.Errorf("FindWidget(missing) should return an error")
	}
	// GetStyleAt with a short line returns null past the end of the line.
	if style := compositor.GetStyleAt(5, 0); !style.IsNull() {
		t.Errorf("GetStyleAt(5,0) = %v, want null", style)
	}
	// GetWidgetsAt stops when the consumer breaks out of the loop.
	count := 0
	for range compositor.GetWidgetsAt(1, 1) {
		count++
		break
	}
	if count != 1 {
		t.Errorf("GetWidgetsAt break count = %d, want 1", count)
	}
	// GetWidgetsAt for a row outside the screen yields nothing.
	emptyCount := 0
	for range compositor.GetWidgetsAt(1, 100) {
		emptyCount++
	}
	if emptyCount != 0 {
		t.Errorf("GetWidgetsAt(1, 100) yielded %d widgets, want 0", emptyCount)
	}

	// RenderStrips with adjusted sizes mirrors Python's list slicing.
	strips, err := compositor.RenderStrips(&txgeom.Size{Width: 10, Height: -2})
	if err != nil || len(strips) != 3 {
		t.Errorf("RenderStrips(-2) = %d strips, %v; want 3", len(strips), err)
	}
	if strips, err = compositor.RenderStrips(&txgeom.Size{Width: 10, Height: -100}); err != nil || len(strips) != 0 {
		t.Errorf("RenderStrips(-100) = %d strips, %v; want 0", len(strips), err)
	}
	if strips, err = compositor.RenderStrips(&txgeom.Size{Width: 10, Height: 100}); err != nil || len(strips) != 5 {
		t.Errorf("RenderStrips(100) = %d strips, %v; want 5", len(strips), err)
	}

	// Scroll then use the visible map paths of GetOffset and FindWidget.
	scrollRoot := ctNewRoot(app, screen, func(s *txcss.Styles) {
		_ = s.SetLayout("vertical")
		_ = s.SetOverflowY("scroll")
		_ = s.SetOverflowX("hidden")
	}, nil)
	kids := make([]*ltWidget, 3)
	children := make([]any, 3)
	for index := range kids {
		kid := ltStyled("k", func(s *txcss.Styles) {
			_ = s.SetWidth(10)
			_ = s.SetHeight(4)
		})
		ctPatch(kid, string(rune('0'+index)))
		kids[index] = kid
		children[index] = kid
	}
	scrollRoot.ChildrenField = children
	scrollRoot.ArrangeFn = func(size txgeom.Size, optimal bool) (DockArrangeResult, error) {
		return Arrange(scrollRoot, scrollRoot.DisplayedChildren(), size, app.ViewportSize, optimal)
	}
	ctPatch(scrollRoot, ".")
	scrollRoot.ContainerSizeValue = txgeom.Size{Width: 20, Height: 5}
	scrollRoot.VirtualSizeValue = txgeom.Size{Width: 20, Height: 12}
	scrollRoot.ScrollOffsetValue = txgeom.Offset{X: 0, Y: 6}
	scrollCompositor := NewCompositor()
	if _, reflowErr := scrollCompositor.Reflow(scrollRoot, txgeom.Size{Width: 20, Height: 5}); reflowErr != nil {
		t.Fatal(reflowErr)
	}
	exposed, err := scrollCompositor.ReflowVisible(scrollRoot, txgeom.Size{Width: 20, Height: 5})
	if err != nil {
		t.Fatalf("ReflowVisible: %v", err)
	}
	if len(exposed) != 3 {
		t.Errorf("ReflowVisible exposed = %d widgets, want 3 (k2, k1, root)", len(exposed))
	}
	if _, ok := exposed[kids[2]]; !ok {
		t.Errorf("ReflowVisible should expose k2")
	}
	if _, ok := exposed[kids[0]]; ok {
		t.Errorf("ReflowVisible should not expose off-screen k0")
	}
	if offset, err := scrollCompositor.GetOffset(kids[2]); err != nil || offset != (txgeom.Offset{X: 0, Y: 2}) {
		t.Errorf("GetOffset(k2) after reflow_visible = %s, %v; want (0,2)", offset, err)
	}
	if geometry, err := scrollCompositor.FindWidget(kids[2]); err != nil || geometry.Region != (txgeom.Region{X: 0, Y: 2, Width: 10, Height: 4}) {
		t.Errorf("FindWidget(k2) after reflow_visible = %+v, %v", geometry, err)
	}
	// Contains finds visible-map widgets even when they are not in Widgets
	// (e.g. a scrollbar chrome widget).
	vbar := ltNewWidget("vbar", nil, nil)
	scrollRoot.ShowV = true
	scrollRoot.VScrollbar = vbar
	if _, err := scrollCompositor.ReflowVisible(scrollRoot, txgeom.Size{Width: 20, Height: 5}); err != nil {
		t.Fatal(err)
	}
	if _, ok := scrollCompositor.Widgets[vbar]; ok {
		t.Errorf("scrollbar widget should not be in Widgets")
	}
	if !scrollCompositor.Contains(vbar) {
		t.Errorf("Contains should find vbar in the visible map")
	}
}

func TestCtStylesCacheRenderLineAndContext(t *testing.T) {
	black := txcolor.NewColor(0, 0, 0)
	green := txcolor.NewColor(0, 255, 0)
	white := txcolor.NewColor(255, 255, 255)
	content := []*txrender.Strip{
		txrender.NewStrip([]richcore.Segment{{Text: "foo"}}),
		txrender.NewStrip([]richcore.Segment{{Text: "bar"}}),
		txrender.NewStrip([]richcore.Segment{{Text: "baz"}}),
	}
	contentLine := func(y int) *txrender.Strip { return content[y] }

	styles := txcss.NewStyles()
	if err := styles.SetPadding(1); err != nil {
		t.Fatal(err)
	}
	if err := styles.SetBorder(txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeHeavy, Color: white}); err != nil {
		t.Fatal(err)
	}
	renderStyles := txcss.NewRenderStyles(nil, styles, txcss.NewStyles())
	cache := NewStylesCache()

	// StylesCache.RenderLine public wrapper.
	padding := txgeom.Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}
	top := cache.RenderLine(renderStyles, 0, txgeom.Size{Width: 7, Height: 7}, txgeom.Size{Width: 3, Height: 3}, padding, txcolor.Transparent, black, contentLine, nil, nil, 1.0, nil, false)
	if top == nil || top.Text() != "┏━━━━━┓" {
		t.Errorf("RenderLine(0) = %v", top)
	}
	middle := cache.RenderLine(renderStyles, 2, txgeom.Size{Width: 7, Height: 7}, txgeom.Size{Width: 3, Height: 3}, padding, txcolor.Transparent, black, contentLine, nil, nil, 1.0, nil, false)
	if middle == nil || middle.Text() != "┃ foo ┃" {
		t.Errorf("RenderLine(2) = %v", middle)
	}
	bottom := cache.RenderLine(renderStyles, 6, txgeom.Size{Width: 7, Height: 7}, txgeom.Size{Width: 3, Height: 3}, padding, txcolor.Transparent, black, contentLine, nil, nil, 1.0, nil, false)
	if bottom == nil || bottom.Text() != "┗━━━━━┛" {
		t.Errorf("RenderLine(6) = %v", bottom)
	}

	// Context-based ANSI theme lookup with tint, hatch, opacity, filters and
	// native ANSI options.
	effectStyles := txcss.NewStyles()
	if err := effectStyles.SetPadding(1); err != nil {
		t.Fatal(err)
	}
	if err := effectStyles.SetTint(green); err != nil {
		t.Fatal(err)
	}
	if err := effectStyles.SetHatch(txcss.HatchStyle{Character: "x", Color: green}); err != nil {
		t.Fatal(err)
	}
	effectRenderStyles := txcss.NewRenderStyles(nil, effectStyles, txcss.NewStyles())
	themeApp := &struct{ ANSITheme *richcolor.TerminalTheme }{ANSITheme: txansi.Monokai}
	ctx := txappctx.WithActiveApp(context.Background(), themeApp)
	lines, err := NewStylesCache().Render(
		effectRenderStyles,
		txgeom.Size{Width: 5, Height: 5},
		txcolor.Transparent,
		black,
		contentLine,
		[]Filter{&ltFilterStub{enabled: true}, nil},
		nil,
		nil,
		WithStylesCacheContentSize(txgeom.Size{Width: 3, Height: 3}),
		WithStylesCacheOpacity(0.5),
		WithStylesCacheContext(ctx),
		WithStylesCacheNativeANSI(true),
		WithStylesCacheANSITheme(nil),
	)
	if err != nil {
		t.Fatalf("Render with options: %v", err)
	}
	if len(lines) != 5 {
		t.Errorf("Render returned %d lines, want 5", len(lines))
	}

	// Context without an active app keeps the provided theme.
	lines, err = NewStylesCache().Render(
		effectRenderStyles,
		txgeom.Size{Width: 5, Height: 5},
		txcolor.Transparent,
		black,
		contentLine,
		nil,
		nil,
		nil,
		WithStylesCacheContentSize(txgeom.Size{Width: 3, Height: 3}),
		WithStylesCacheContext(context.Background()),
	)
	if err != nil || len(lines) != 5 {
		t.Errorf("Render with plain context = %d lines, %v", len(lines), err)
	}

	// A nil styles pointer returns an error.
	if _, err := NewStylesCache().Render(nil, txgeom.Size{Width: 5, Height: 5}, txcolor.Transparent, black, contentLine, nil, nil, nil); err == nil {
		t.Errorf("Render(nil styles) should error")
	}
}

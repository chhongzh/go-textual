package textual

// coverage_css_widgets_b_test.go adds coverage tests for the style property
// descriptors in css_style_properties.go.

import (
	"errors"
	"strings"
	"testing"

	rich "github.com/chhongzh/go-rich"
)

type ccwStringerType struct{ label string }

func (s ccwStringerType) String() string { return s.label }

func TestCoverageStylePropertyTable(t *testing.T) {
	if len(styleRuleProperties) == 0 || len(stylePropertyByName) == 0 {
		t.Fatal("style property tables are empty")
	}
	for name, property := range styleRuleProperties {
		if property == nil {
			t.Errorf("nil style property for %q", name)
			continue
		}
		if got := property.PropertyName(); got != name {
			t.Errorf("PropertyName(%s) = %q", name, got)
		}
		_ = property.GetProperty(NewStyles())
	}
	for name, property := range stylePropertyByName {
		if property == nil {
			t.Errorf("nil style property by name for %q", name)
			continue
		}
		if property.PropertyName() == "" {
			t.Errorf("empty PropertyName(%s)", name)
		}
		_ = property.GetProperty(NewStyles())
		_ = property.GetProperty(NewStyles(WithStylesNode(newMockStyleNode())))
		// Setting an unset value's round-trip for scalar-like properties.
		value := property.GetProperty(NewStyles())
		if value != nil {
			_ = property.SetProperty(NewStyles(), value)
		}
	}
	// LookupStyleProperty exposes descriptors by name.
	if prop, ok := LookupStyleProperty("width"); !ok || prop.PropertyName() != "width" {
		t.Errorf("LookupStyleProperty(width) = %v, %v", prop, ok)
	}
	if _, ok := LookupStyleProperty("does_not_exist"); ok {
		t.Error("LookupStyleProperty(unknown) found")
	}
	// Unknown property names on SetStyleProperty error.
	if err := NewStyles().SetStyleProperty("does_not_exist", 1); err == nil {
		t.Error("SetStyleProperty(unknown) = nil")
	}
	// Property option helpers.
	config := applyPropertyOptions([]PropertyOption{
		nil,
		WithPropertyLayout(),
		WithPropertyRefreshChildren(),
		WithPropertyRefreshParent(),
		WithPropertyDisplay(),
		WithPropertyPointer(),
	})
	if !config.Layout || !config.RefreshChildren || !config.RefreshParent || !config.Display || !config.Pointer {
		t.Errorf("applyPropertyOptions = %+v", config)
	}
}

func TestCoverageGenericIntegerBooleanProperties(t *testing.T) {
	node := newMockStyleNode()
	styles := NewStyles(WithStylesNode(node))

	// GenericProperty.
	generic := NewGenericProperty("custom", 3, WithPropertyLayout(), WithPropertyRefreshChildren())
	if generic.PropertyName() != "custom" {
		t.Errorf("GenericProperty name = %q", generic.PropertyName())
	}
	if got := generic.Get(styles); got != 3 {
		t.Errorf("generic default = %v", got)
	}
	if got := generic.GetProperty(styles); got != 3 {
		t.Errorf("generic GetProperty = %v", got)
	}
	if err := generic.SetProperty(styles, 5); err != nil {
		t.Fatalf("generic SetProperty: %v", err)
	}
	if got := generic.Get(styles); got != 5 {
		t.Errorf("generic after set = %v", got)
	}
	// Validation error leaves the value unchanged.
	generic.ValidateValue = func(value any) (any, error) {
		if value == nil {
			return nil, errors.New("nil value")
		}
		return value, nil
	}
	if err := generic.Set(styles, "bad"); err != nil {
		t.Fatalf("generic validated set: %v", err)
	}
	generic.ValidateValue = func(value any) (any, error) { return nil, errors.New("invalid") }
	if err := generic.Set(styles, "bad"); err == nil {
		t.Error("expected validation error")
	}
	if err := generic.Set(styles, nil); err != nil {
		t.Fatalf("generic clear: %v", err)
	}
	if styles.HasRule("custom") {
		t.Error("generic rule not cleared")
	}
	// Nil ValidateValue accepts value as-is.
	generic.ValidateValue = nil
	if err := generic.Set(styles, "raw"); err != nil || generic.Get(styles) != "raw" {
		t.Errorf("generic raw set = %v", err)
	}

	// IntegerProperty.
	integer := NewIntegerProperty("lines", 2, WithPropertyLayout())
	if integer.PropertyName() != "lines" {
		t.Errorf("IntegerProperty name = %q", integer.PropertyName())
	}
	if got := integer.Get(styles); got != 2 {
		t.Errorf("integer default = %d", got)
	}
	if got := integer.GetProperty(styles); got != 2 {
		t.Errorf("integer GetProperty = %v", got)
	}
	if err := integer.SetProperty(styles, 4.9); err != nil {
		t.Fatalf("integer Set: %v", err)
	}
	if got := integer.Get(styles); got != 4 {
		t.Errorf("integer after set = %d, want 4", got)
	}
	if err := integer.Set(styles, "x"); err == nil {
		t.Error("expected integer validation error")
	}
	if err := integer.Set(styles, nil); err != nil {
		t.Fatalf("integer clear: %v", err)
	}
	// Invalid raw rule falls back to the default.
	styles.Rules["lines"] = "not-a-number"
	if got := integer.Get(styles); got != 2 {
		t.Errorf("integer invalid raw = %d, want 2", got)
	}
	// Invalid default falls back to zero.
	badDefault := &IntegerProperty{GenericProperty: GenericProperty{Name: "lines", Default: "bad"}}
	if got := badDefault.Get(styles); got != 0 {
		t.Errorf("integer bad default = %d, want 0", got)
	}
	styles.Rules["custom"] = 1
	if err := integer.Set(styles, true); err != nil || integer.Get(styles) != 1 {
		t.Errorf("integer bool set = %v, %d", err, integer.Get(styles))
	}

	// BooleanProperty.
	boolean := NewBooleanProperty("flag", false, WithPropertyLayout())
	if boolean.PropertyName() != "flag" {
		t.Errorf("BooleanProperty name = %q", boolean.PropertyName())
	}
	if boolean.Get(styles) {
		t.Error("boolean default = true")
	}
	if boolean.GetProperty(styles) != false {
		t.Error("boolean GetProperty = true")
	}
	if err := boolean.SetProperty(styles, "yes"); err != nil {
		t.Fatalf("boolean Set: %v", err)
	}
	if !boolean.Get(styles) {
		t.Error("boolean after set = false")
	}
	// Non-bool raw rules go through truthiness.
	styles.Rules["flag"] = "text"
	if !boolean.Get(styles) {
		t.Error("boolean string raw should be truthy")
	}
	styles.Rules["flag"] = ""
	if boolean.Get(styles) {
		t.Error("boolean empty string raw should be falsy")
	}
	styles.Rules["flag"] = true
	if !boolean.Get(styles) {
		t.Error("boolean bool raw = false")
	}
	if err := boolean.Set(styles, nil); err != nil || styles.HasRule("flag") {
		t.Errorf("boolean clear = %v", err)
	}
}

func TestCoverageScalarPropertyEdgeCases(t *testing.T) {
	styles := NewStyles()
	prop := NewScalarProperty("width", UnitWidth, WithScalarUnits(UnitCells, UnitPercent), WithScalarAllowAuto(false))
	if prop.PropertyName() != "width" {
		t.Errorf("ScalarProperty name = %q", prop.PropertyName())
	}
	if prop.Get(styles) != nil || prop.GetProperty(styles) != nil {
		t.Error("unset scalar should be nil")
	}
	if err := prop.SetProperty(styles, 5); err != nil {
		t.Fatalf("scalar number: %v", err)
	}
	if got := prop.Get(styles); got == nil || got.Value != 5 || got.Unit != UnitCells {
		t.Errorf("scalar after number = %+v", got)
	}
	if err := prop.Set(styles, "50%"); err != nil {
		t.Fatalf("scalar percent: %v", err)
	}
	if got := prop.GetProperty(styles); got == nil {
		t.Error("scalar percent GetProperty nil")
	}
	if err := prop.Set(styles, "10"); err != nil {
		t.Fatalf("scalar string cells: %v", err)
	}
	// Disallowed auto unit.
	if err := prop.Set(styles, Scalar{Value: 1, Unit: UnitAuto}); err == nil {
		t.Error("expected auto not allowed error")
	}
	// Disallowed unit.
	if err := prop.Set(styles, Scalar{Value: 1, Unit: UnitHeight}); err == nil {
		t.Error("expected unit error")
	}
	// Invalid value types.
	var nilScalar *Scalar
	if err := prop.Set(styles, nilScalar); err == nil {
		t.Error("expected nil *Scalar error")
	}
	if err := prop.Set(styles, struct{}{}); err == nil {
		t.Error("expected unsupported type error")
	}
	if err := prop.Set(styles, "not-a-scalar-!!"); err == nil {
		t.Error("expected parse error")
	}
	// Direct Scalar and *Scalar.
	direct := Scalar{Value: 3, Unit: UnitCells, PercentUnit: UnitWidth}
	if err := prop.Set(styles, direct); err != nil || *prop.Get(styles) != direct {
		t.Errorf("scalar direct = %v", err)
	}
	if err := prop.Set(styles, &direct); err != nil || *prop.Get(styles) != direct {
		t.Errorf("scalar ptr = %v", err)
	}
	// Clear.
	if err := prop.Set(styles, nil); err != nil || styles.HasRule("width") {
		t.Errorf("scalar clear = %v", err)
	}
	// Raw rule variations for scalarValue.
	styles.Rules["width"] = &Scalar{Value: 7, Unit: UnitCells}
	if got := prop.Get(styles); got == nil || got.Value != 7 {
		t.Errorf("raw ptr scalar = %+v", got)
	}
	styles.Rules["width"] = (*Scalar)(nil)
	if got := prop.Get(styles); got != nil {
		t.Errorf("raw nil scalar ptr = %+v", got)
	}
	styles.Rules["width"] = "bogus"
	if got := prop.Get(styles); got != nil {
		t.Errorf("raw invalid = %+v", got)
	}

	// Default units allow auto.
	plain := NewScalarProperty("height", UnitHeight)
	if !plain.AllowAuto {
		t.Error("default scalar should allow auto")
	}
	if err := plain.Set(NewStyles(), Scalar{Value: 1, Unit: UnitAuto}); err != nil {
		t.Errorf("auto set: %v", err)
	}
}

func TestCoverageScalarListPropertyEdgeCases(t *testing.T) {
	styles := NewStyles()
	prop := NewScalarListProperty("grid_rows", UnitHeight, WithPropertyRefreshChildren())
	if prop.PropertyName() != "grid_rows" {
		t.Errorf("ScalarListProperty name = %q", prop.PropertyName())
	}
	if prop.Get(styles) != nil || prop.GetProperty(styles) != nil {
		t.Error("unset scalar list should be nil")
	}
	if err := prop.SetProperty(styles, "1 2 50%"); err != nil {
		t.Fatalf("scalar list string: %v", err)
	}
	values := prop.Get(styles)
	if len(values) != 3 {
		t.Fatalf("scalar list len = %d, values=%v", len(values), values)
	}
	if err := prop.Set(styles, []any{1.0, "2", Scalar{Value: 3, Unit: UnitCells}, &Scalar{Value: 4, Unit: UnitCells}}); err != nil {
		t.Fatalf("scalar list slice: %v", err)
	}
	if got := len(prop.Get(styles)); got != 4 {
		t.Errorf("scalar list slice len = %d", got)
	}
	if err := prop.Set(styles, []Scalar{{Value: 1, Unit: UnitCells}}); err != nil {
		t.Fatalf("scalar list []Scalar: %v", err)
	}
	// Errors.
	if err := prop.Set(styles, 42); err == nil {
		t.Error("expected non-iterable error")
	}
	if err := prop.Set(styles, []any{Scalar{}, (*Scalar)(nil)}); err == nil {
		t.Error("expected nil scalar pointer error")
	}
	if err := prop.Set(styles, []any{nil}); err == nil {
		t.Error("expected unsupported element error")
	}
	if err := prop.Set(styles, "bad-token-!!"); err == nil {
		t.Error("expected scalar parse error")
	}
	if err := prop.Set(styles, []any{"bad-token-!!"}); err == nil {
		t.Error("expected scalar parse error in slice")
	}
	if err := prop.Set(styles, nil); err != nil || styles.HasRule("grid_rows") {
		t.Errorf("scalar list clear = %v", err)
	}

	// getValues raw representations.
	styles.Rules["grid_rows"] = []Scalar{{Value: 1, Unit: UnitCells}}
	if got := prop.GetProperty(styles); len(got.([]Scalar)) != 1 {
		t.Errorf("raw []Scalar = %v", got)
	}
	slice := []Scalar{{Value: 2, Unit: UnitCells}, {Value: 3, Unit: UnitCells}}
	styles.Rules["grid_rows"] = &slice
	if got := prop.Get(styles); len(got) != 2 {
		t.Errorf("raw *[]Scalar = %v", got)
	}
	styles.Rules["grid_rows"] = (*[]Scalar)(nil)
	if got := prop.Get(styles); got != nil {
		t.Errorf("raw nil *[]Scalar = %v", got)
	}
	styles.Rules["grid_rows"] = [1]Scalar{{Value: 9, Unit: UnitCells}}
	if got := prop.Get(styles); len(got) != 1 || got[0].Value != 9 {
		t.Errorf("raw [1]Scalar = %v", got)
	}
	styles.Rules["grid_rows"] = []any{Scalar{Value: 1}, (*Scalar)(nil), 5, &Scalar{Value: 2}}
	if got := prop.Get(styles); len(got) != 2 {
		t.Errorf("raw []any = %v", got)
	}
	styles.Rules["grid_rows"] = 5
	if got := prop.Get(styles); got != nil {
		t.Errorf("raw int = %v", got)
	}
}

func TestCoverageBorderValueHelpers(t *testing.T) {
	red := NewColor(255, 0, 0)
	var nilEdgeStyle *EdgeStyle
	var nilBorderSpec *BorderSpec
	var nilColor *Color

	borderPairs := []struct {
		name    string
		value   any
		wantErr bool
		edge    EdgeType
	}{
		{"edge style", EdgeStyle{Edge: EdgeTypeSolid, Color: red}, false, EdgeTypeSolid},
		{"edge style ptr", &EdgeStyle{Edge: EdgeTypeDouble, Color: red}, false, EdgeTypeDouble},
		{"nil edge style", nilEdgeStyle, true, ""},
		{"border spec", BorderSpec{Edge: EdgeTypeRound, Color: "red"}, false, EdgeTypeRound},
		{"border spec ptr", &BorderSpec{Edge: EdgeTypeHeavy, Color: "blue"}, false, EdgeTypeHeavy},
		{"nil border spec", nilBorderSpec, true, ""},
		{"two any", [2]any{"solid", "red"}, false, EdgeTypeSolid},
		{"two any non-string", [2]any{5, "red"}, true, ""},
		{"two string", [2]string{"solid", "blue"}, false, EdgeTypeSolid},
		{"string two", "sr", false, EdgeType("s")},
		{"string empty", "", true, ""},
		{"string one", "s", true, ""},
		{"string too many", "solid red", true, ""},
		{"slice empty", []any{}, true, ""},
		{"slice one", []any{"solid"}, true, ""},
		{"slice two", []any{"solid", "red"}, false, EdgeTypeSolid},
		{"slice two non-string", []any{5, "red"}, true, ""},
		{"slice too many", []any{"a", "b", "c"}, true, ""},
		{"number", 5, true, ""},
	}
	for _, tc := range borderPairs {
		edge, _, err := styleSplitBorderValue(tc.value)
		if (err != nil) != tc.wantErr {
			t.Errorf("styleSplitBorderValue(%s) err = %v, wantErr %v", tc.name, err, tc.wantErr)
			continue
		}
		if !tc.wantErr && edge != tc.edge {
			t.Errorf("styleSplitBorderValue(%s) edge = %q, want %q", tc.name, edge, tc.edge)
		}
	}

	colorCases := []struct {
		name    string
		value   any
		wantErr bool
	}{
		{"color", red, false},
		{"color ptr", &red, false},
		{"nil color ptr", nilColor, true},
		{"string red", "red", false},
		{"invalid string", "zzz", true},
		{"number", 5, true},
	}
	for _, tc := range colorCases {
		_, err := styleParseBorderColor(tc.value)
		if (err != nil) != tc.wantErr {
			t.Errorf("styleParseBorderColor(%s) err = %v, wantErr %v", tc.name, err, tc.wantErr)
		}
	}

	normalized, err := styleNormalizeBorderValue(BorderSpec{Edge: EdgeTypeHidden, Color: "red"})
	if err != nil || normalized.Edge != EdgeTypeEmpty {
		t.Errorf("normalize hidden = %+v, %v", normalized, err)
	}
	normalized, err = styleNormalizeBorderValue(BorderSpec{Edge: EdgeTypeNone, Color: "red"})
	if err != nil || normalized.Edge != EdgeTypeEmpty {
		t.Errorf("normalize none = %+v, %v", normalized, err)
	}

	asEdgeCases := []struct {
		name  string
		value any
		ok    bool
	}{
		{"edge style", EdgeStyle{Edge: EdgeTypeSolid, Color: red}, true},
		{"edge style ptr", &EdgeStyle{Edge: EdgeTypeSolid, Color: red}, true},
		{"nil edge style ptr", nilEdgeStyle, false},
		{"border spec color", BorderSpec{Edge: EdgeTypeSolid, Color: red}, true},
		{"border spec string", BorderSpec{Edge: EdgeTypeSolid, Color: "red"}, true},
		{"border spec invalid color", BorderSpec{Edge: EdgeTypeSolid, Color: "zzz"}, false},
		{"pair color", [2]any{"solid", red}, true},
		{"pair color ptr", [2]any{"solid", &red}, true},
		{"pair nil color ptr", [2]any{"solid", nilColor}, false},
		{"pair string", [2]string{"solid", "red"}, true},
		{"bad string", "garbage", false},
		{"number", 5, false},
	}
	for _, tc := range asEdgeCases {
		if _, ok := styleAsEdgeStyle(tc.value); ok != tc.ok {
			t.Errorf("styleAsEdgeStyle(%s) ok = %v, want %v", tc.name, ok, tc.ok)
		}
	}

	// Edges helpers.
	empty := Edges{}
	if empty.Bool() || !empty.IsZero() || empty.Spacing() != (Spacing{}) {
		t.Errorf("empty edges = bool %v zero %v spacing %+v", empty.Bool(), empty.IsZero(), empty.Spacing())
	}
	partial := Edges{Top: EdgeStyle{Edge: EdgeTypeSolid}, Left: EdgeStyle{Edge: EdgeTypeSolid}}
	if !partial.Bool() || partial.IsZero() || partial.Spacing() != (Spacing{Top: 1, Left: 1}) {
		t.Errorf("partial edges = %+v", partial.Spacing())
	}
}

func TestCoverageBoxAndBorderProperties(t *testing.T) {
	styles := NewStyles(WithStylesNode(newMockStyleNode()))
	red := NewColor(255, 0, 0)

	box := NewBoxProperty("border_top", defaultBoxColor)
	if box.PropertyName() != "border_top" || box.Kind != "border" || box.Edge != "top" {
		t.Errorf("BoxProperty fields = %+v", box)
	}
	if got := box.Get(styles); got.Edge != EdgeTypeEmpty || got.Color != defaultBoxColor {
		t.Errorf("box default = %+v", got)
	}
	if got := box.GetProperty(styles).(EdgeStyle); got.Edge != EdgeTypeEmpty {
		t.Errorf("box GetProperty = %+v", got)
	}
	if err := box.Set(styles, BorderSpec{Edge: EdgeTypeSolid, Color: "red"}); err != nil {
		t.Fatalf("box set: %v", err)
	}
	if got := box.Get(styles); got.Edge != EdgeTypeSolid || got.Color != red {
		t.Errorf("box after set = %+v", got)
	}
	// "none" keeps the current color but clears the edge.
	if err := box.Set(styles, "none"); err != nil {
		t.Fatalf("box set none: %v", err)
	}
	if got := box.Get(styles); got.Edge != EdgeTypeEmpty || got.Color != red {
		t.Errorf("box after none = %+v", got)
	}
	// "none" without a current rule errors.
	fresh := NewStyles()
	if err := box.Set(fresh, "none"); err == nil {
		t.Error("box none without rule should error")
	}
	// Raw rule that is not an EdgeStyle errors for "none".
	fresh.Rules["border_top"] = 5
	if err := box.Set(fresh, "none"); err == nil {
		t.Error("box none with invalid rule should error")
	}
	// Invalid border values.
	if err := box.Set(styles, BorderSpec{Edge: EdgeTypeSolid, Color: "notacolor"}); err == nil {
		t.Error("box invalid color should error")
	}
	if err := box.Set(styles, 5); err == nil {
		t.Error("box invalid value should error")
	}
	if err := box.Set(styles, nil); err != nil || styles.HasRule("border_top") {
		t.Errorf("box clear = %v", err)
	}
	// Raw invalid rule in Get falls back to default.
	styles.Rules["border_top"] = "bogus"
	if got := box.Get(styles); got.Edge != EdgeTypeEmpty {
		t.Errorf("box invalid raw = %+v", got)
	}
	styles.Rules["border_top"] = &EdgeStyle{Edge: EdgeTypeSolid, Color: red}
	if got := box.Get(styles); got.Edge != EdgeTypeSolid {
		t.Errorf("box raw ptr = %+v", got)
	}
	if err := box.SetProperty(styles, []any{"double", "blue"}); err != nil {
		t.Errorf("box SetProperty = %v", err)
	}

	// BorderProperty.
	border := NewBorderProperty("border", true)
	if border.PropertyName() != "border" {
		t.Errorf("BorderProperty name = %q", border.PropertyName())
	}
	fresh = NewStyles(WithStylesNode(newMockStyleNode()))
	if got := border.Get(fresh); !got.IsZero() {
		t.Errorf("border default = %+v", got)
	}
	if got := border.GetProperty(fresh).(Edges); !got.IsZero() {
		t.Errorf("border GetProperty = %+v", got)
	}
	if err := border.Set(fresh, BorderSpec{Edge: EdgeTypeSolid, Color: "red"}); err != nil {
		t.Fatalf("border single set: %v", err)
	}
	if got := border.Get(fresh); got.Top.Edge != EdgeTypeSolid || got.Left.Edge != EdgeTypeSolid {
		t.Errorf("border single after set = %+v", got)
	}
	// "none" clears edges, preserving color.
	if err := border.Set(fresh, "none"); err != nil {
		t.Fatalf("border none: %v", err)
	}
	if got := border.Get(fresh); got.Bool() {
		t.Errorf("border none = %+v", got)
	}
	// "none" on a fresh styles object errors (no edge rules yet).
	if err := border.Set(NewStyles(), "none"); err == nil {
		t.Error("border none without rules should error")
	}
	stylesErr := NewStyles()
	stylesErr.Rules["border_top"] = 5
	if err := border.Set(stylesErr, "none"); err == nil {
		t.Error("border none with invalid rule should error")
	}

	fresh = NewStyles()
	// Two-element slice of non-string values: top/bottom and right/left.
	if err := border.SetProperty(fresh, []any{
		BorderSpec{Edge: EdgeTypeSolid, Color: "red"},
		BorderSpec{Edge: EdgeTypeDouble, Color: "blue"},
	}); err != nil {
		t.Fatalf("border two values: %v", err)
	}
	edges := border.Get(fresh)
	if edges.Top.Edge != EdgeTypeSolid || edges.Bottom.Edge != EdgeTypeSolid || edges.Right.Edge != EdgeTypeDouble || edges.Left.Edge != EdgeTypeDouble {
		t.Errorf("border two values = %+v", edges)
	}
	// Four values.
	fresh = NewStyles()
	if err := border.Set(fresh, []any{
		BorderSpec{Edge: EdgeTypeSolid, Color: "red"},
		BorderSpec{Edge: EdgeTypeDouble, Color: "blue"},
		BorderSpec{Edge: EdgeTypeRound, Color: "green"},
		BorderSpec{Edge: EdgeTypeHeavy, Color: "yellow"},
	}); err != nil {
		t.Fatalf("border four values: %v", err)
	}
	edges = border.Get(fresh)
	if edges.Top.Edge != EdgeTypeSolid || edges.Right.Edge != EdgeTypeDouble || edges.Bottom.Edge != EdgeTypeRound || edges.Left.Edge != EdgeTypeHeavy {
		t.Errorf("border four values = %+v", edges)
	}
	// One value slice.
	if err := border.Set(fresh, []any{BorderSpec{Edge: EdgeTypeRound, Color: "green"}}); err != nil {
		t.Fatalf("border one value: %v", err)
	}
	// Two-element slice whose first element is a string is a single pair.
	if err := border.Set(fresh, []any{"solid", "red"}); err != nil {
		t.Fatalf("border pair slice: %v", err)
	}
	if got := border.Get(fresh); got.Top.Edge != EdgeTypeSolid || got.Bottom.Edge != EdgeTypeSolid {
		t.Errorf("border pair slice = %+v", got)
	}
	// [2]any non-string first element means two per-edge values.
	if err := border.Set(fresh, [2]any{
		BorderSpec{Edge: EdgeTypeSolid, Color: "red"},
		BorderSpec{Edge: EdgeTypeDouble, Color: "blue"},
	}); err != nil {
		t.Errorf("border [2]any pair: %v", err)
	}
	if err := border.Set(fresh, [2]string{"solid", "red"}); err != nil {
		t.Errorf("border [2]string: %v", err)
	}
	if err := border.Set(fresh, [2]any{"solid", "red"}); err != nil {
		t.Errorf("border [2]any pair: %v", err)
	}
	if err := border.Set(fresh, []any{
		BorderSpec{Edge: EdgeTypeSolid, Color: "red"},
		BorderSpec{Edge: EdgeTypeSolid, Color: "red"},
		BorderSpec{Edge: EdgeTypeSolid, Color: "red"},
	}); err == nil {
		t.Error("border three valid values should error")
	}
	if err := border.Set(fresh, EdgeStyle{Edge: EdgeTypeSolid, Color: red}); err != nil {
		t.Errorf("border EdgeStyle: %v", err)
	}
	if err := border.Set(fresh, 5); err == nil {
		t.Error("border integer should error")
	}
	if err := border.Set(fresh, "solid red"); err == nil {
		t.Error("border long string should error")
	}
	if err := border.Set(fresh, []any{"a", "b", "c"}); err == nil {
		t.Error("border three values should error")
	}
	if err := border.Set(fresh, []any{5}); err == nil {
		t.Error("border invalid normalized value should error")
	}
	if err := border.Set(fresh, nil); err != nil {
		t.Fatalf("border clear: %v", err)
	}
	if border.Get(fresh).Bool() {
		t.Error("border clear left edges")
	}
	// Outline variant (Layout false) refreshes without layout.
	outline := NewBorderProperty("outline", false)
	if err := outline.Set(NewStyles(), EdgeStyle{Edge: EdgeTypeSolid, Color: red}); err != nil {
		t.Fatalf("outline set: %v", err)
	}
}

func TestCoverageKeylineSpacingDockSplitLayout(t *testing.T) {
	styles := NewStyles(WithStylesNode(newMockStyleNode()))

	// KeylineProperty.
	keyline := NewKeylineProperty()
	if keyline.PropertyName() != "keyline" {
		t.Errorf("KeylineProperty name = %q", keyline.PropertyName())
	}
	if got := (&KeylineProperty{}).PropertyName(); got != "keyline" {
		t.Errorf("default KeylineProperty name = %q", got)
	}
	if got := keyline.Get(styles); got.Edge != EdgeTypeNone || got.Color != Transparent {
		t.Errorf("keyline default = %+v", got)
	}
	if got := keyline.GetProperty(styles).(EdgeStyle); got.Edge != EdgeTypeNone {
		t.Errorf("keyline GetProperty = %+v", got)
	}
	if err := keyline.Set(styles, BorderSpec{Edge: EdgeTypeSolid, Color: "red"}); err != nil {
		t.Fatalf("keyline set: %v", err)
	}
	if got := keyline.Get(styles); got.Edge != EdgeTypeSolid || got.Color != NewColor(255, 0, 0) {
		t.Errorf("keyline after set = %+v", got)
	}
	if err := keyline.Set(styles, "bad"); err == nil {
		t.Error("keyline invalid should error")
	}
	if err := keyline.Set(styles, BorderSpec{Edge: EdgeTypeSolid, Color: "nope"}); err == nil {
		t.Error("keyline bad color should error")
	}
	if err := keyline.Set(styles, nil); err != nil || styles.HasRule("keyline") {
		t.Errorf("keyline clear = %v", err)
	}
	styles.Rules["keyline"] = "bogus"
	if got := keyline.Get(styles); got.Edge != EdgeTypeNone {
		t.Errorf("keyline invalid raw = %+v", got)
	}
	if err := keyline.SetProperty(styles, []any{"solid", "red"}); err != nil {
		t.Errorf("keyline SetProperty = %v", err)
	}

	// SpacingProperty.
	spacing := NewSpacingProperty("padding")
	if spacing.PropertyName() != "padding" {
		t.Errorf("SpacingProperty name = %q", spacing.PropertyName())
	}
	if got := spacing.Get(styles); got != NullSpacing {
		t.Errorf("spacing default = %+v", got)
	}
	if err := spacing.SetProperty(styles, 1); err != nil {
		t.Fatalf("spacing int: %v", err)
	}
	if got := spacing.Get(styles); got != (Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}) {
		t.Errorf("spacing int = %+v", got)
	}
	if err := spacing.Set(styles, []int{1, 2}); err != nil {
		t.Fatalf("spacing 2: %v", err)
	}
	if err := spacing.Set(styles, []int{1, 2, 3, 4}); err != nil {
		t.Fatalf("spacing 4: %v", err)
	}
	if err := spacing.Set(styles, Spacing{Top: 5}); err != nil {
		t.Fatalf("spacing value: %v", err)
	}
	direct := Spacing{Left: 2}
	if err := spacing.Set(styles, &direct); err != nil {
		t.Fatalf("spacing ptr: %v", err)
	}
	if err := spacing.Set(styles, []string{"1", "2"}); err == nil {
		t.Error("spacing invalid strings should error")
	}
	if err := spacing.Set(styles, []int{1, 2, 3}); err == nil {
		t.Error("spacing 3 should error")
	}
	if err := spacing.Set(styles, (*Spacing)(nil)); err == nil {
		t.Error("spacing nil ptr should error")
	}
	if err := spacing.Set(styles, "bad"); err == nil {
		t.Error("spacing string should error")
	}
	if err := spacing.Set(styles, nil); err != nil || styles.HasRule("padding") {
		t.Errorf("spacing clear = %v", err)
	}
	// Raw spacing values.
	styles.Rules["padding"] = 2
	if got := spacing.Get(styles); got != (Spacing{Top: 2, Right: 2, Bottom: 2, Left: 2}) {
		t.Errorf("raw spacing int = %+v", got)
	}
	styles.Rules["padding"] = &direct
	if got := spacing.Get(styles); got != direct {
		t.Errorf("raw spacing ptr = %+v", got)
	}
	styles.Rules["padding"] = (*Spacing)(nil)
	if got := spacing.Get(styles); got != NullSpacing {
		t.Errorf("raw spacing nil ptr = %+v", got)
	}
	styles.Rules["padding"] = []int{1, 2, 3}
	if got := spacing.Get(styles); got != NullSpacing {
		t.Errorf("raw spacing invalid = %+v", got)
	}

	// DockProperty and SplitProperty.
	dock := NewDockProperty()
	if dock.PropertyName() != "dock" {
		t.Errorf("DockProperty name = %q", dock.PropertyName())
	}
	if got := dock.Get(NewStyles()); got != DockEdgeNone {
		t.Errorf("dock default = %q", got)
	}
	if got := dock.GetProperty(NewStyles()); got != string(DockEdgeNone) {
		t.Errorf("dock GetProperty = %v", got)
	}
	fresh := NewStyles()
	if err := dock.SetProperty(fresh, "top"); err != nil {
		t.Fatalf("dock set: %v", err)
	}
	if got := dock.Get(fresh); got != DockEdge("top") {
		t.Errorf("dock after set = %q", got)
	}
	if err := dock.Set(fresh, 5); err == nil {
		t.Error("dock non-string should error")
	}
	if err := dock.Set(fresh, nil); err != nil || fresh.HasRule("dock") {
		t.Errorf("dock clear = %v", err)
	}
	fresh.Rules["dock"] = 5
	if got := dock.Get(fresh); got != DockEdgeNone {
		t.Errorf("dock invalid raw = %q", got)
	}

	split := NewSplitProperty()
	if split.PropertyName() != "split" {
		t.Errorf("SplitProperty name = %q", split.PropertyName())
	}
	if got := split.Get(NewStyles()); got != DockEdgeNone {
		t.Errorf("split default = %q", got)
	}
	if got := split.GetProperty(NewStyles()); got != string(DockEdgeNone) {
		t.Errorf("split GetProperty = %v", got)
	}
	if err := split.SetProperty(fresh, "left"); err != nil {
		t.Fatalf("split set: %v", err)
	}
	if got := split.Get(fresh); got != DockEdge("left") {
		t.Errorf("split after set = %q", got)
	}
	if err := split.Set(fresh, 5); err == nil {
		t.Error("split non-string should error")
	}
	if err := split.Set(fresh, nil); err != nil || fresh.HasRule("split") {
		t.Errorf("split clear = %v", err)
	}
	fresh.Rules["split"] = 5
	if got := split.Get(fresh); got != DockEdgeNone {
		t.Errorf("split invalid raw = %q", got)
	}

	// styleLayoutName variants.
	type nameField struct{ Name string }
	type layoutNameMethod struct{}
	_ = layoutNameMethod{}
	if got := styleLayoutName(nil); got != "" {
		t.Errorf("styleLayoutName(nil) = %q", got)
	}
	if got := styleLayoutName("grid"); got != "grid" {
		t.Errorf("styleLayoutName(string) = %q", got)
	}
	if got := styleLayoutName(namedLayout{Name: "vertical"}); got != "vertical" {
		t.Errorf("styleLayoutName(namedLayout) = %q", got)
	}
	if got := (namedLayout{Name: "x"}).String(); got != "<x>" {
		t.Errorf("namedLayout.String = %q", got)
	}
	if got := styleLayoutName(nameField{Name: "custom"}); got != "custom" {
		t.Errorf("styleLayoutName(name field) = %q", got)
	}
	if got := styleLayoutName(&nameField{Name: "ptr"}); got != "ptr" {
		t.Errorf("styleLayoutName(name field ptr) = %q", got)
	}
	if got := styleLayoutName((*nameField)(nil)); got != "" {
		t.Errorf("styleLayoutName(nil ptr) = %q", got)
	}
	if got := styleLayoutName(ccwNameMethod{}); got != "method" {
		t.Errorf("styleLayoutName(Name method) = %q", got)
	}
	if got := styleLayoutName(ccwLayoutMethod{}); got != "lm" {
		t.Errorf("styleLayoutName(LayoutName method) = %q", got)
	}
	if got := styleLayoutName(5); got != "" {
		t.Errorf("styleLayoutName(int) = %q", got)
	}

	// LayoutProperty.
	layout := NewLayoutProperty()
	if layout.PropertyName() != "layout" {
		t.Errorf("LayoutProperty name = %q", layout.PropertyName())
	}
	if got := (&LayoutProperty{}).PropertyName(); got != "layout" {
		t.Errorf("default LayoutProperty name = %q", got)
	}
	if got := layout.Get(NewStyles()); got != nil {
		t.Errorf("layout default = %v", got)
	}
	if got := layout.GetProperty(NewStyles()); got != nil {
		t.Errorf("layout GetProperty = %v", got)
	}
	fresh = NewStyles()
	if err := layout.SetProperty(fresh, "grid"); err != nil {
		t.Fatalf("layout set: %v", err)
	}
	if got := layout.Get(fresh); got == nil {
		t.Error("layout after set nil")
	}
	// Setting the same layout is a no-op.
	if err := layout.Set(fresh, "grid"); err != nil {
		t.Errorf("layout same = %v", err)
	}
	// Layout object value.
	if err := layout.Set(fresh, namedLayout{Name: "vertical"}); err != nil {
		t.Errorf("layout object = %v", err)
	}
	if err := layout.Set(fresh, "unknown-layout"); err == nil {
		t.Error("unknown layout should error")
	}
	if err := layout.Set(fresh, 5); err == nil {
		t.Error("invalid layout type should error")
	}
	if err := layout.Set(fresh, nil); err != nil || fresh.HasRule("layout") {
		t.Errorf("layout clear = %v", err)
	}
	if _, err := GetStyleLayout("not-registered"); err == nil {
		t.Error("GetStyleLayout unknown = nil error")
	}
	for _, builtin := range []string{"horizontal", "grid", "vertical", "stream"} {
		got, err := GetStyleLayout(builtin)
		if err != nil || styleLayoutName(got) != builtin {
			t.Errorf("GetStyleLayout(%q) = %v, %v", builtin, got, err)
		}
	}
	RegisterLayoutFactory("ccw-temp", func() any { return namedLayout{Name: "ccw-temp"} })
	if got, err := GetStyleLayout("ccw-temp"); err != nil || styleLayoutName(got) != "ccw-temp" {
		t.Errorf("GetStyleLayout custom = %v, %v", got, err)
	}
	RegisterLayoutFactory("ccw-temp", nil)
	if _, err := GetStyleLayout("ccw-temp"); err == nil {
		t.Error("unregistered layout should error")
	}
}

type ccwNameMethod struct{}

func (ccwNameMethod) Name() string { return "method" }

type ccwLayoutMethod struct{}

func (ccwLayoutMethod) LayoutName() string { return "lm" }

func TestCoverageOffsetEnumNameProperties(t *testing.T) {
	styles := NewStyles(WithStylesNode(newMockStyleNode()))
	_ = styles

	// OffsetProperty.
	offset := NewOffsetProperty()
	if offset.PropertyName() != "offset" {
		t.Errorf("OffsetProperty name = %q", offset.PropertyName())
	}
	if got := (&OffsetProperty{}).PropertyName(); got != "offset" {
		t.Errorf("default OffsetProperty name = %q", got)
	}
	if got := offset.Get(styles); got != NullScalar {
		t.Errorf("offset default = %+v", got)
	}
	if got := offset.GetProperty(styles).(ScalarOffset); got != NullScalar {
		t.Errorf("offset GetProperty = %+v", got)
	}
	offsetCases := []struct {
		name    string
		value   any
		wantErr bool
	}{
		{"scalar offset", ScalarOffsetFromOffset(Offset{X: 1, Y: 2}), false},
		{"scalar offset ptr", &ScalarOffset{}, false},
		{"nil scalar offset ptr", (*ScalarOffset)(nil), true},
		{"offset", Offset{X: 3, Y: 4}, false},
		{"offset ptr", &Offset{X: 5, Y: 6}, false},
		{"two ints", [2]int{7, 8}, false},
		{"two any", [2]any{"9", "10"}, false},
		{"two string", [2]string{"11", "12"}, false},
		{"slice", []any{13.0, 14.0}, false},
		{"nil ptr offset", (*Offset)(nil), true},
		{"invalid", "bad", true},
		{"invalid x", []any{"bad-token-!!", 1}, true},
		{"invalid y", []any{1, "bad-token-!!"}, true},
		{"invalid x type", []any{struct{}{}, 1}, true},
	}
	for _, tc := range offsetCases {
		fresh := NewStyles()
		err := offset.Set(fresh, tc.value)
		if (err != nil) != tc.wantErr {
			t.Errorf("offset Set(%s) err = %v, wantErr %v", tc.name, err, tc.wantErr)
		}
	}
	if err := offset.SetProperty(styles, []any{"50%", "25%"}); err != nil {
		t.Errorf("offset SetProperty = %v", err)
	}
	if err := offset.Set(styles, nil); err != nil || styles.HasRule("offset") {
		t.Errorf("offset clear = %v", err)
	}
	// Raw offset values.
	styles.Rules["offset"] = 5
	if got := offset.Get(styles); got != NullScalar {
		t.Errorf("offset invalid raw = %+v", got)
	}
	styles.Rules["offset"] = &ScalarOffset{X: Scalar{Value: 1}}
	if got := offset.Get(styles); got.X.Value != 1 {
		t.Errorf("offset raw ptr = %+v", got)
	}
	styles.Rules["offset"] = (*ScalarOffset)(nil)
	if got := offset.Get(styles); got != NullScalar {
		t.Errorf("offset raw nil ptr = %+v", got)
	}

	// StringEnumProperty.
	enum := NewStringEnumProperty("display", ValidDisplay, "block",
		WithPropertyLayout(), WithPropertyRefreshChildren(), WithPropertyRefreshParent(),
		WithPropertyDisplay(), WithPropertyPointer())
	if enum.PropertyName() != "display" {
		t.Errorf("StringEnumProperty name = %q", enum.PropertyName())
	}
	if got := enum.Get(styles); got != "block" {
		t.Errorf("enum default = %q", got)
	}
	if got := enum.GetProperty(styles); got != "block" {
		t.Errorf("enum GetProperty = %v", got)
	}
	styles.Rules["display"] = 5
	if got := enum.Get(styles); got != "block" {
		t.Errorf("enum invalid raw = %q", got)
	}
	delete(styles.Rules, "display")
	if err := enum.Set(styles, "none"); err != nil {
		t.Errorf("enum set none: %v", err)
	}
	if got := enum.Get(styles); got != "none" {
		t.Errorf("enum after set = %q", got)
	}
	if err := enum.Set(styles, 5); err == nil {
		t.Error("enum non-string should error")
	}
	if err := enum.Set(styles, "bogus"); err == nil {
		t.Error("enum invalid value should error")
	}
	if err := enum.Set(styles, nil); err != nil || styles.HasRule("display") {
		t.Errorf("enum clear = %v", err)
	}
	// Nil rule clear path.
	if err := enum.Set(NewStyles(), nil); err != nil {
		t.Errorf("enum clear empty = %v", err)
	}
	if err := enum.SetProperty(styles, "block"); err != nil {
		t.Errorf("enum SetProperty = %v", err)
	}
	// Display nil node branch.
	if err := enum.Set(NewStyles(), "block"); err != nil {
		t.Errorf("enum set nil node = %v", err)
	}

	// OverflowProperty refreshes scrollbars via hooks.
	node := newMockStyleNode()
	node.showH = true
	node.showV = true
	overflow := NewOverflowProperty("overflow_x", ValidOverflow, "hidden", WithPropertyLayout())
	fresh := NewStyles(WithStylesNode(node))
	if err := overflow.SetProperty(fresh, "auto"); err != nil {
		t.Fatalf("overflow SetProperty: %v", err)
	}
	if node.scrollbars != 1 {
		t.Errorf("overflow scrollbar refreshes = %d, want 1", node.scrollbars)
	}

	// NameProperty.
	name := NewNameProperty("layer")
	if name.PropertyName() != "layer" {
		t.Errorf("NameProperty name = %q", name.PropertyName())
	}
	fresh = NewStyles()
	if got := name.Get(fresh); got != "" {
		t.Errorf("name default = %q", got)
	}
	if got := name.GetProperty(fresh); got != "" {
		t.Errorf("name GetProperty = %v", got)
	}
	if err := name.SetProperty(fresh, "overlay"); err != nil {
		t.Errorf("name set: %v", err)
	}
	if got := name.Get(fresh); got != "overlay" {
		t.Errorf("name after set = %q", got)
	}
	if err := name.Set(fresh, 5); err == nil {
		t.Error("name non-string should error")
	}
	fresh.Rules["layer"] = 5
	if got := name.Get(fresh); got != "" {
		t.Errorf("name invalid raw = %q", got)
	}
	if err := name.Set(fresh, nil); err != nil || fresh.HasRule("layer") {
		t.Errorf("name clear = %v", err)
	}

	// NameListProperty.
	names := NewNameListProperty("layers")
	if names.PropertyName() != "layers" {
		t.Errorf("NameListProperty name = %q", names.PropertyName())
	}
	fresh = NewStyles()
	if got := names.Get(fresh); len(got) != 0 {
		t.Errorf("names default = %v", got)
	}
	if got := names.GetProperty(fresh).([]string); len(got) != 0 {
		t.Errorf("names GetProperty = %v", got)
	}
	if err := names.SetProperty(fresh, "A B"); err != nil {
		t.Fatalf("names set string: %v", err)
	}
	if got := names.Get(fresh); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("names after string = %v", got)
	}
	if err := names.Set(fresh, []string{"x", "y"}); err != nil {
		t.Errorf("names set slice: %v", err)
	}
	if got := names.Get(fresh); len(got) != 2 || got[0] != "x" {
		t.Errorf("names after slice = %v", got)
	}
	// Invalid list values are ignored (no rule set).
	before := fresh.GetRules()
	if err := names.Set(fresh, []any{1, 2}); err != nil {
		t.Errorf("names invalid slice err: %v", err)
	}
	_ = before
	if err := names.Set(fresh, nil); err != nil || fresh.HasRule("layers") {
		t.Errorf("names clear = %v", err)
	}
	fresh.Rules["layers"] = 5
	if got := names.Get(fresh); len(got) != 0 {
		t.Errorf("names invalid raw = %v", got)
	}
	if err := names.Set(NewStyles(), nil); err != nil {
		t.Errorf("names clear empty = %v", err)
	}
}

func TestCoverageColorAndStyleFlagProperties(t *testing.T) {
	node := newMockStyleNode()
	node.showH = true
	node.showV = true
	red := NewColor(255, 0, 0)

	// NewColorProperty variants.
	cases := []struct {
		name    string
		value   any
		wantErr bool
	}{
		{"color", red, false},
		{"color ptr", &red, false},
		{"nil color ptr", (*Color)(nil), true},
		{"string", "red", false},
		{"invalid string", "zzz", true},
		{"number", 5, true},
		{"nil", nil, true},
	}
	for _, tc := range cases {
		prop, err := NewColorProperty("color", tc.value)
		if (err != nil) != tc.wantErr {
			t.Errorf("NewColorProperty(%s) err = %v, wantErr %v", tc.name, err, tc.wantErr)
			continue
		}
		if !tc.wantErr && prop == nil {
			t.Errorf("NewColorProperty(%s) returned nil", tc.name)
		}
	}
	// mustColorProperty panics on invalid defaults.
	func() {
		defer func() {
			if recover() == nil {
				t.Error("mustColorProperty should panic")
			}
		}()
		_ = mustColorProperty("color", "not-a-color")
	}()

	prop, _ := NewColorProperty("color", "red")
	if prop.PropertyName() != "color" {
		t.Errorf("ColorProperty name = %q", prop.PropertyName())
	}
	fresh := NewStyles()
	if got := prop.Get(fresh); got != red {
		t.Errorf("color default = %+v", got)
	}
	if got := prop.GetProperty(fresh); got != red {
		t.Errorf("color GetProperty = %+v", got)
	}
	if err := prop.SetProperty(fresh, "blue"); err != nil {
		t.Fatalf("color set string: %v", err)
	}
	if got := prop.Get(fresh); got != NewColor(0, 0, 255) {
		t.Errorf("color after blue = %+v", got)
	}
	if err := prop.Set(fresh, Color{G: 5, A: 1}); err != nil {
		t.Fatalf("color set direct: %v", err)
	}
	if err := prop.Set(fresh, &Color{B: 5, A: 1}); err != nil {
		t.Fatalf("color set ptr: %v", err)
	}
	if err := prop.Set(fresh, (*Color)(nil)); err == nil {
		t.Error("color nil ptr should error")
	}
	if err := prop.Set(fresh, 5); err == nil {
		t.Error("color number should error")
	}
	if err := prop.Set(fresh, "red 50%"); err != nil {
		t.Errorf("color alpha: %v", err)
	}
	if err := prop.Set(fresh, "bogus"); err == nil {
		t.Error("color invalid string should error")
	}
	if err := prop.Set(fresh, "red bogus%"); err == nil {
		t.Error("color invalid percentage should error")
	}
	// Raw color rule variants.
	fresh.Rules["color"] = red
	if got := prop.Get(fresh); got != red {
		t.Errorf("raw color = %+v", got)
	}
	fresh.Rules["color"] = &red
	if got := prop.Get(fresh); got != red {
		t.Errorf("raw color ptr = %+v", got)
	}
	fresh.Rules["color"] = (*Color)(nil)
	if got := prop.Get(fresh); got != red {
		t.Errorf("raw nil color ptr = %+v", got)
	}
	fresh.Rules["color"] = "blue"
	if got := prop.Get(fresh); got != NewColor(0, 0, 255) {
		t.Errorf("raw color string = %+v", got)
	}
	fresh.Rules["color"] = "bogus"
	if got := prop.Get(fresh); got != red {
		t.Errorf("raw invalid color = %+v", got)
	}
	fresh.Rules["color"] = 5
	if got := prop.Get(fresh); got != red {
		t.Errorf("raw color int = %+v", got)
	}
	if err := prop.Set(fresh, nil); err != nil || fresh.HasRule("color") {
		t.Errorf("color clear = %v", err)
	}
	if err := prop.Set(NewStyles(), nil); err != nil {
		t.Errorf("color clear empty = %v", err)
	}

	// ScrollbarColorProperty.
	if _, err := NewScrollbarColorProperty("scrollbar_color", "bogus"); err == nil {
		t.Error("ScrollbarColorProperty invalid default should error")
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("mustScrollbarColorProperty should panic")
			}
		}()
		_ = mustScrollbarColorProperty("scrollbar_color", "bogus")
	}()
	scrollbar, err := NewScrollbarColorProperty("scrollbar_color", "red")
	if err != nil {
		t.Fatalf("NewScrollbarColorProperty: %v", err)
	}
	scrollStyles := NewStyles(WithStylesNode(node))
	if err := scrollbar.SetProperty(scrollStyles, "blue"); err != nil {
		t.Fatalf("scrollbar SetProperty: %v", err)
	}
	if node.hRefreshes != 1 || node.vRefreshes != 1 {
		t.Errorf("scrollbar refreshes = h%d v%d", node.hRefreshes, node.vRefreshes)
	}
	if err := scrollbar.Set(scrollStyles, 5); err == nil {
		t.Error("scrollbar invalid value should error")
	}

	// StyleFlagsProperty.
	flags := NewStyleFlagsProperty("text_style")
	if flags.PropertyName() != "text_style" {
		t.Errorf("StyleFlagsProperty name = %q", flags.PropertyName())
	}
	fresh = NewStyles()
	if got := flags.Get(fresh); !got.IsNull() {
		t.Errorf("flags default = %v", got)
	}
	if got := flags.GetProperty(fresh).(rich.Style); !got.IsNull() {
		t.Errorf("flags GetProperty = %v", got)
	}
	direct := rich.MustParseStyle("bold underline")
	if err := flags.SetProperty(fresh, direct); err != nil {
		t.Fatalf("flags set style: %v", err)
	}
	if got := flags.Get(fresh); !got.Equal(direct) {
		t.Errorf("flags after style = %v", got)
	}
	otherStyle := rich.MustParseStyle("italic")
	if err := flags.Set(fresh, &otherStyle); err != nil {
		t.Fatalf("flags set style ptr: %v", err)
	}
	if err := flags.Set(fresh, &direct); err != nil {
		t.Fatalf("flags set style ptr: %v", err)
	}
	if err := flags.Set(fresh, (*rich.Style)(nil)); err == nil {
		t.Error("flags nil style ptr should error")
	}
	if err := flags.Set(fresh, 5); err == nil {
		t.Error("flags number should error")
	}
	if err := flags.Set(fresh, "bold italic"); err != nil {
		t.Errorf("flags string: %v", err)
	}
	if err := flags.Set(fresh, "none"); err != nil {
		t.Errorf("flags none: %v", err)
	}
	if err := flags.Set(fresh, "none bold"); err == nil {
		t.Error("flags none bold should error")
	}
	if err := flags.Set(fresh, "bogus"); err == nil {
		t.Error("flags bogus should error")
	}
	if err := flags.Set(fresh, "not"); err == nil {
		t.Error("flags 'not' should error")
	}
	if err := flags.Set(fresh, nil); err != nil || fresh.HasRule("text_style") {
		t.Errorf("flags clear = %v", err)
	}
	// Raw style variants.
	fresh.Rules["text_style"] = direct
	if got := flags.Get(fresh); !got.Equal(direct) {
		t.Errorf("raw style = %v", got)
	}
	fresh.Rules["text_style"] = &direct
	if got := flags.Get(fresh); !got.Equal(direct) {
		t.Errorf("raw style ptr = %v", got)
	}
	fresh.Rules["text_style"] = (*rich.Style)(nil)
	if got := flags.Get(fresh); !got.IsNull() {
		t.Errorf("raw nil style ptr = %v", got)
	}
	fresh.Rules["text_style"] = 5
	if got := flags.Get(fresh); !got.IsNull() {
		t.Errorf("raw invalid style = %v", got)
	}
	if err := flags.Set(NewStyles(), nil); err != nil {
		t.Errorf("flags clear empty = %v", err)
	}
}

func TestCoverageTransitionsFractionalAlignHatchProperties(t *testing.T) {
	styles := NewStyles(WithStylesNode(newMockStyleNode()))

	// TransitionsProperty.
	tprop := NewTransitionsProperty()
	if tprop.PropertyName() != "transitions" {
		t.Errorf("TransitionsProperty name = %q", tprop.PropertyName())
	}
	if got := tprop.Get(styles); got.Len() != 0 {
		t.Errorf("transitions default = %v", got)
	}
	if got := tprop.GetProperty(styles).(Transitions); got.Len() != 0 {
		t.Errorf("transitions GetProperty = %v", got)
	}
	trans := NewTransitions()
	trans.Set("width", NewTransition(1, "linear", 0))
	if err := tprop.SetProperty(styles, trans); err != nil {
		t.Fatalf("transitions set: %v", err)
	}
	if got := tprop.Get(styles); !got.Equal(trans) {
		t.Errorf("transitions after set = %v", got)
	}
	if err := tprop.Set(styles, &trans); err != nil {
		t.Fatalf("transitions set ptr: %v", err)
	}
	if err := tprop.Set(styles, map[string]Transition{"height": NewTransition(2, "linear", 0)}); err != nil {
		t.Fatalf("transitions set map: %v", err)
	}
	if err := tprop.Set(styles, (*Transitions)(nil)); err != nil {
		t.Errorf("transitions nil ptr: %v", err)
	}
	if err := tprop.Set(styles, 5); err == nil {
		t.Error("transitions invalid type should error")
	}
	if err := tprop.Set(styles, nil); err != nil || styles.HasRule("transitions") {
		t.Errorf("transitions clear = %v", err)
	}
	// Raw transition variants.
	styles.Rules["transitions"] = trans
	if got := tprop.Get(styles); !got.Equal(trans) {
		t.Errorf("raw transitions = %v", got)
	}
	styles.Rules["transitions"] = &trans
	if got := tprop.Get(styles); !got.Equal(trans) {
		t.Errorf("raw transitions ptr = %v", got)
	}
	styles.Rules["transitions"] = (*Transitions)(nil)
	if got := tprop.Get(styles); got.Len() != 0 {
		t.Errorf("raw nil transitions ptr = %v", got)
	}
	styles.Rules["transitions"] = map[string]Transition{"width": NewTransition(1, "linear", 0)}
	if got := tprop.Get(styles); got.Len() != 1 {
		t.Errorf("raw transitions map = %v", got)
	}
	styles.Rules["transitions"] = 5
	if got := tprop.Get(styles); got.Len() != 0 {
		t.Errorf("raw invalid transitions = %v", got)
	}

	// FractionalProperty.
	frac := NewFractionalProperty("opacity", 1.0, true)
	if frac.PropertyName() != "opacity" {
		t.Errorf("FractionalProperty name = %q", frac.PropertyName())
	}
	fresh := NewStyles()
	if got := frac.Get(fresh); got != 1.0 {
		t.Errorf("fractional default = %v", got)
	}
	if got := frac.GetProperty(fresh); got != 1.0 {
		t.Errorf("fractional GetProperty = %v", got)
	}
	if err := frac.SetProperty(fresh, 0.5); err != nil {
		t.Fatalf("fractional set: %v", err)
	}
	if got := frac.Get(fresh); got != 0.5 {
		t.Errorf("fractional after set = %v", got)
	}
	if err := frac.Set(fresh, "25%"); err != nil {
		t.Fatalf("fractional percent: %v", err)
	}
	if got := frac.Get(fresh); got != 0.25 {
		t.Errorf("fractional percent = %v", got)
	}
	if err := frac.Set(fresh, "abc%"); err == nil {
		t.Error("fractional bad percent should error")
	}
	if err := frac.Set(fresh, "abc"); err == nil {
		t.Error("fractional bad string should error")
	}
	if err := frac.Set(fresh, "150%"); err != nil || frac.Get(fresh) != 1.0 {
		t.Errorf("fractional clamp high = %v", err)
	}
	if err := frac.Set(fresh, -2.0); err != nil || frac.Get(fresh) != 0 {
		t.Errorf("fractional clamp low = %v", err)
	}
	if err := frac.Set(fresh, nil); err != nil || fresh.HasRule("opacity") {
		t.Errorf("fractional clear = %v", err)
	}
	fresh.Rules["opacity"] = "bad"
	if got := frac.Get(fresh); got != 1.0 {
		t.Errorf("fractional invalid raw = %v", got)
	}
	if err := frac.Set(NewStyles(), nil); err != nil {
		t.Errorf("fractional clear empty = %v", err)
	}

	// AlignProperty.
	align := NewAlignProperty("align")
	if align.PropertyName() != "align" {
		t.Errorf("AlignProperty name = %q", align.PropertyName())
	}
	fresh = NewStyles()
	horizontal, vertical := align.Get(fresh)
	if horizontal != "left" || vertical != "top" {
		t.Errorf("align default = %q, %q", horizontal, vertical)
	}
	if got := align.GetProperty(fresh).([2]string); got[0] != "left" || got[1] != "top" {
		t.Errorf("align GetProperty = %v", got)
	}
	if err := align.SetProperty(fresh, []string{"center", "middle"}); err != nil {
		t.Fatalf("align SetProperty: %v", err)
	}
	if horizontal, vertical = align.Get(fresh); horizontal != "center" || vertical != "middle" {
		t.Errorf("align after set = %q, %q", horizontal, vertical)
	}
	if err := align.Set(fresh, "bad", "middle"); err == nil {
		t.Error("align invalid horizontal should error")
	}
	if err := align.Set(fresh, "center", "bad"); err == nil {
		t.Error("align invalid vertical should error")
	}
	if err := align.SetProperty(fresh, "not-a-slice"); err == nil {
		t.Error("align non-slice should error")
	}
	if err := align.SetProperty(fresh, []string{"center"}); err == nil {
		t.Error("align one value should error")
	}
	// Alignment property whose descriptor is missing.
	missing := &AlignProperty{Name: "missing", Horizontal: "missing_h", Vertical: "missing_v"}
	if err := missing.Set(fresh, "left", "top"); err == nil {
		t.Error("missing horizontal should error")
	}
	missing.Horizontal = "align_horizontal"
	if err := missing.Set(fresh, "left", "top"); err == nil {
		t.Error("missing vertical should error")
	}
	if h, v := missing.Get(fresh); h != "center" || v != "" {
		t.Errorf("missing align Get = %q, %q", h, v)
	}

	// HatchProperty.
	hatch := NewHatchProperty()
	if hatch.PropertyName() != "hatch" {
		t.Errorf("HatchProperty name = %q", hatch.PropertyName())
	}
	fresh = NewStyles()
	if got := hatch.Get(fresh); got != nil {
		t.Errorf("hatch default = %v", got)
	}
	if got := hatch.GetProperty(fresh); got != nil {
		t.Errorf("hatch GetProperty = %v", got)
	}
	if err := hatch.SetProperty(fresh, HatchStyle{Character: "x", Color: NewColor(255, 0, 0)}); err != nil {
		t.Fatalf("hatch set: %v", err)
	}
	if got, ok := hatch.Get(fresh).(HatchStyle); !ok || got.Character != "x" {
		t.Errorf("hatch after set = %#v", hatch.Get(fresh))
	}
	hatchCases := []struct {
		name    string
		value   any
		wantErr bool
	}{
		{"string none", "none", false},
		{"hatch style", HatchStyle{Character: "x", Color: NewColor(255, 0, 0)}, false},
		{"hatch style ptr", &HatchStyle{Character: "x", Color: NewColor(0, 0, 255)}, false},
		{"nil hatch style ptr", (*HatchStyle)(nil), true},
		{"mapped hatch", HatchStyle{Character: "cross", Color: NewColor(255, 0, 0)}, false},
		{"unknown hatch", HatchStyle{Character: "unknown", Color: NewColor(255, 0, 0)}, true},
		{"wide char", HatchStyle{Character: "ab", Color: NewColor(255, 0, 0)}, true},
		{"wide rune", HatchStyle{Character: "中", Color: NewColor(255, 0, 0)}, true},
		{"string too short", "x", true},
		{"string too long", "x red", true},
		{"string bad color", "ab", true},
		{"slice valid", []any{"x", "red"}, false},
		{"slice ptr color", []any{"x", &Color{R: 1, A: 1}}, false},
		{"slice nil color ptr", []any{"x", (*Color)(nil)}, true},
		{"slice bad color type", []any{"x", 5}, true},
		{"slice bad color string", []any{"x", "zzz"}, true},
		{"slice too short", []any{"x"}, true},
		{"slice too long", []any{"x", "red", "y"}, true},
		{"slice bad character", []any{5, "red"}, true},
		{"number", 5, true},
	}
	for _, tc := range hatchCases {
		hatchStyles := NewStyles()
		err := hatch.Set(hatchStyles, tc.value)
		if (err != nil) != tc.wantErr {
			t.Errorf("hatch Set(%s) err = %v, wantErr %v", tc.name, err, tc.wantErr)
		}
	}
	// After "none", hatch returns the raw string.
	fresh = NewStyles()
	if err := hatch.Set(fresh, "none"); err != nil {
		t.Fatalf("hatch none: %v", err)
	}
	if got := hatch.Get(fresh); got != "none" {
		t.Errorf("hatch none value = %v", got)
	}
	// Mapped hatch character is stored.
	fresh = NewStyles()
	if err := hatch.Set(fresh, HatchStyle{Character: "cross", Color: NewColor(255, 0, 0)}); err != nil {
		t.Fatalf("mapped hatch: %v", err)
	}
	if got := hatch.Get(fresh).(HatchStyle); got.Character != "╳" {
		t.Errorf("mapped hatch character = %q", got.Character)
	}
	if err := hatch.Set(fresh, nil); err != nil || fresh.HasRule("hatch") {
		t.Errorf("hatch clear = %v", err)
	}
	if err := hatch.Set(NewStyles(), nil); err != nil {
		t.Errorf("hatch clear empty = %v", err)
	}
	// Strings utilities used by property errors.
	if got := styleSortedKeys(map[string]struct{}{"b": {}, "a": {}}); strings.Join(got, ",") != "a,b" {
		t.Errorf("styleSortedKeys = %v", got)
	}
	if got := stylePyStr(ccwStringerType{label: "s"}); got != "s" {
		t.Errorf("stylePyStr(Stringer) = %q", got)
	}
	if got := stylePyRepr(ccwStringerType{label: "s"}); got != "s" {
		t.Errorf("stylePyRepr(Stringer) = %q", got)
	}
	if text, ok := styleAsString(namedDisplay("block")); !ok || text != "block" {
		t.Errorf("styleAsString(named) = %q, %v", text, ok)
	}
	if _, ok := styleAsString(nil); ok {
		t.Error("styleAsString(nil) ok")
	}
	if _, ok := styleAsString(5); ok {
		t.Error("styleAsString(int) ok")
	}
}

type namedDisplay string

type ccwParentMethod struct{ parent any }

func (n ccwParentMethod) Parent() any { return n.parent }

type ccwNoHooks struct{}

type ccwWalkerMethod struct{ children []any }

func (n ccwWalkerMethod) WalkChildren(withSelf, reverse bool) []any { return n.children }

type ccwUpdater struct {
	parents any
	calls   *int
}

func (n ccwUpdater) ParentNode() any { return n.parents }
func (n ccwUpdater) NodesUpdated()   { *n.calls++ }

type ccwNilScreenNode struct {
	calls *int
}

func (n ccwNilScreenNode) Screen() any            { return nil }
func (n ccwNilScreenNode) NodesUpdated()          { *n.calls++ }
func (n ccwNilScreenNode) ParentNode() any        { return n }
func (n ccwNilScreenNode) RefreshNode(bool, bool) {}

type ccwPointerScreen struct{ updates int }

func (s *ccwPointerScreen) UpdatePointerShape() { s.updates++ }

type ccwScreenNode struct{ screen any }

func (n ccwScreenNode) Screen() any { return n.screen }

type ccwScrollbarRefresh struct {
	showH, showV       bool
	hRefresh, vRefresh int
}

func (n *ccwScrollbarRefresh) ShowHorizontalScrollbar() bool { return n.showH }
func (n *ccwScrollbarRefresh) RefreshHorizontalScrollbar()   { n.hRefresh++ }
func (n *ccwScrollbarRefresh) ShowVerticalScrollbar() bool   { return n.showV }
func (n *ccwScrollbarRefresh) RefreshVerticalScrollbar()     { n.vRefresh++ }

func TestCoverageStylePropertyNodeHelpers(t *testing.T) {
	if styleNodeParent(nil) != nil {
		t.Error("styleNodeParent(nil) != nil")
	}
	if got := styleNodeParent(ccwParentMethod{parent: "p"}); got != "p" {
		t.Errorf("styleNodeParent(Parent method) = %v", got)
	}
	if styleNodeParent(ccwNoHooks{}) != nil {
		t.Error("styleNodeParent(no parent) != nil")
	}
	if styleNodeIsMounted(nil) {
		t.Error("styleNodeIsMounted(nil) = true")
	}
	if !styleNodeIsMounted(ccwNoHooks{}) {
		t.Error("styleNodeIsMounted(no interface) = false")
	}
	styleRefreshNode(nil, true, true)
	styleRefreshNode(ccwNoHooks{}, true, true)
	if got := styleWalkChildren(ccwWalkerMethod{children: []any{"a"}}, false); len(got) != 1 {
		t.Errorf("styleWalkChildren(WalkChildren) = %v", got)
	}
	if got := styleWalkChildren(ccwNoHooks{}, false); got != nil {
		t.Errorf("styleWalkChildren(no interface) = %v", got)
	}
	styleNotifyNodesUpdated(nil)
	styleNotifyNodesUpdated(ccwNoHooks{})
	calls := 0
	styleNotifyNodesUpdated(ccwUpdater{parents: "p", calls: &calls})
	if calls != 1 {
		t.Errorf("NodesUpdated calls = %d, want 1", calls)
	}
	styleUpdatePointerShape(nil)
	// nil screen returns early.
	styleUpdatePointerShape(ccwScreenNode{screen: nil})
	// non-pointer screen interface.
	styleUpdatePointerShape(ccwScreenNode{screen: ccwNoHooks{}})
	screen := &ccwPointerScreen{}
	styleUpdatePointerShape(ccwScreenNode{screen: screen})
	if screen.updates != 1 {
		t.Errorf("UpdatePointerShape calls = %d, want 1", screen.updates)
	}
	styleRefreshWidgetScrollbars(nil)
	styleRefreshWidgetScrollbars(ccwNoHooks{})
	styleRefreshScrollbarColors(nil)
	styleRefreshScrollbarColors(ccwNoHooks{})
	refresh := &ccwScrollbarRefresh{}
	styleRefreshScrollbarColors(refresh)
	if refresh.hRefresh != 0 || refresh.vRefresh != 0 {
		t.Errorf("scrollbar refresh without show = %d/%d", refresh.hRefresh, refresh.vRefresh)
	}
	refresh.showH = true
	refresh.showV = true
	styleRefreshScrollbarColors(refresh)
	if refresh.hRefresh != 1 || refresh.vRefresh != 1 {
		t.Errorf("scrollbar refresh = %d/%d", refresh.hRefresh, refresh.vRefresh)
	}
	// styleRefreshNode calls RefreshNode on a node implementing StylesRefreshNode.
	styleRefreshNode(ccwNilScreenNode{calls: &calls}, true, false)
	// styleNodeParent ParentNode interface via ccwNilScreenNode.
	if got := styleNodeParent(ccwNilScreenNode{calls: &calls}); got == nil {
		t.Error("styleNodeParent(ParentNode) = nil")
	}
}

package textual

// coverage_css_widgets_b_test.go adds coverage tests for the style property
// descriptors in css_style_properties.go.

import (
	"errors"
	"strings"
	"testing"

	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txcssconstants "github.com/chhongzh/go-textualize/css/constants"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

type ccwStringerType struct{ label string }

func (s ccwStringerType) String() string { return s.label }

func TestCoverageStylePropertyTable(t *testing.T) {
	if len(txcss.StyleRuleProperties) == 0 || len(txcss.StylePropertyByName) == 0 {
		t.Fatal("style property tables are empty")
	}
	for name, property := range txcss.StyleRuleProperties {
		if property == nil {
			t.Errorf("nil style property for %q", name)
			continue
		}
		if got := property.PropertyName(); got != name {
			t.Errorf("PropertyName(%s) = %q", name, got)
		}
		_ = property.GetProperty(txcss.NewStyles())
	}
	for name, property := range txcss.StylePropertyByName {
		if property == nil {
			t.Errorf("nil style property by name for %q", name)
			continue
		}
		if property.PropertyName() == "" {
			t.Errorf("empty PropertyName(%s)", name)
		}
		_ = property.GetProperty(txcss.NewStyles())
		_ = property.GetProperty(txcss.NewStyles(txcss.WithStylesNode(newMockStyleNode())))
		// Setting an unset value's round-trip for scalar-like properties.
		value := property.GetProperty(txcss.NewStyles())
		if value != nil {
			_ = property.SetProperty(txcss.NewStyles(), value)
		}
	}
	// LookupStyleProperty exposes descriptors by name.
	if prop, ok := txcss.LookupStyleProperty("width"); !ok || prop.PropertyName() != "width" {
		t.Errorf("LookupStyleProperty(width) = %v, %v", prop, ok)
	}
	if _, ok := txcss.LookupStyleProperty("does_not_exist"); ok {
		t.Error("LookupStyleProperty(unknown) found")
	}
	// Unknown property names on SetStyleProperty error.
	if err := txcss.NewStyles().SetStyleProperty("does_not_exist", 1); err == nil {
		t.Error("SetStyleProperty(unknown) = nil")
	}
	// Property option helpers.
	config := txcss.ApplyPropertyOptions([]txcss.PropertyOption{
		nil,
		txcss.WithPropertyLayout(),
		txcss.WithPropertyRefreshChildren(),
		txcss.WithPropertyRefreshParent(),
		txcss.WithPropertyDisplay(),
		txcss.WithPropertyPointer(),
	})
	if !config.Layout || !config.RefreshChildren || !config.RefreshParent || !config.Display || !config.Pointer {
		t.Errorf("applyPropertyOptions = %+v", config)
	}
}

func TestCoverageGenericIntegerBooleanProperties(t *testing.T) {
	node := newMockStyleNode()
	styles := txcss.NewStyles(txcss.WithStylesNode(node))

	// GenericProperty.
	generic := txcss.NewGenericProperty("custom", 3, txcss.WithPropertyLayout(), txcss.WithPropertyRefreshChildren())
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
	integer := txcss.NewIntegerProperty("lines", 2, txcss.WithPropertyLayout())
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
	badDefault := &txcss.IntegerProperty{GenericProperty: txcss.GenericProperty{Name: "lines", Default: "bad"}}
	if got := badDefault.Get(styles); got != 0 {
		t.Errorf("integer bad default = %d, want 0", got)
	}
	styles.Rules["custom"] = 1
	if err := integer.Set(styles, true); err != nil || integer.Get(styles) != 1 {
		t.Errorf("integer bool set = %v, %d", err, integer.Get(styles))
	}

	// BooleanProperty.
	boolean := txcss.NewBooleanProperty("flag", false, txcss.WithPropertyLayout())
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
	styles := txcss.NewStyles()
	prop := txcss.NewScalarProperty("width", txcssscalar.UnitWidth, txcss.WithScalarUnits(txcssscalar.UnitCells, txcssscalar.UnitPercent), txcss.WithScalarAllowAuto(false))
	if prop.PropertyName() != "width" {
		t.Errorf("ScalarProperty name = %q", prop.PropertyName())
	}
	if prop.Get(styles) != nil || prop.GetProperty(styles) != nil {
		t.Error("unset scalar should be nil")
	}
	if err := prop.SetProperty(styles, 5); err != nil {
		t.Fatalf("scalar number: %v", err)
	}
	if got := prop.Get(styles); got == nil || got.Value != 5 || got.Unit != txcssscalar.UnitCells {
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
	if err := prop.Set(styles, txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto}); err == nil {
		t.Error("expected auto not allowed error")
	}
	// Disallowed unit.
	if err := prop.Set(styles, txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitHeight}); err == nil {
		t.Error("expected unit error")
	}
	// Invalid value types.
	var nilScalar *txcssscalar.Scalar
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
	direct := txcssscalar.Scalar{Value: 3, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}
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
	styles.Rules["width"] = &txcssscalar.Scalar{Value: 7, Unit: txcssscalar.UnitCells}
	if got := prop.Get(styles); got == nil || got.Value != 7 {
		t.Errorf("raw ptr scalar = %+v", got)
	}
	styles.Rules["width"] = (*txcssscalar.Scalar)(nil)
	if got := prop.Get(styles); got != nil {
		t.Errorf("raw nil scalar ptr = %+v", got)
	}
	styles.Rules["width"] = "bogus"
	if got := prop.Get(styles); got != nil {
		t.Errorf("raw invalid = %+v", got)
	}

	// Default units allow auto.
	plain := txcss.NewScalarProperty("height", txcssscalar.UnitHeight)
	if !plain.AllowAuto {
		t.Error("default scalar should allow auto")
	}
	if err := plain.Set(txcss.NewStyles(), txcssscalar.Scalar{Value: 1, Unit: txcssscalar.UnitAuto}); err != nil {
		t.Errorf("auto set: %v", err)
	}
}

func TestCoverageScalarListPropertyEdgeCases(t *testing.T) {
	styles := txcss.NewStyles()
	prop := txcss.NewScalarListProperty("grid_rows", txcssscalar.UnitHeight, txcss.WithPropertyRefreshChildren())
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
	if err := prop.Set(styles, []any{1.0, "2", txcssscalar.Scalar{Value: 3, Unit: txcssscalar.UnitCells}, &txcssscalar.Scalar{Value: 4, Unit: txcssscalar.UnitCells}}); err != nil {
		t.Fatalf("scalar list slice: %v", err)
	}
	if got := len(prop.Get(styles)); got != 4 {
		t.Errorf("scalar list slice len = %d", got)
	}
	if err := prop.Set(styles, []txcssscalar.Scalar{{Value: 1, Unit: txcssscalar.UnitCells}}); err != nil {
		t.Fatalf("scalar list []Scalar: %v", err)
	}
	// Errors.
	if err := prop.Set(styles, 42); err == nil {
		t.Error("expected non-iterable error")
	}
	if err := prop.Set(styles, []any{txcssscalar.Scalar{}, (*txcssscalar.Scalar)(nil)}); err == nil {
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
	styles.Rules["grid_rows"] = []txcssscalar.Scalar{{Value: 1, Unit: txcssscalar.UnitCells}}
	if got := prop.GetProperty(styles); len(got.([]txcssscalar.Scalar)) != 1 {
		t.Errorf("raw []Scalar = %v", got)
	}
	slice := []txcssscalar.Scalar{{Value: 2, Unit: txcssscalar.UnitCells}, {Value: 3, Unit: txcssscalar.UnitCells}}
	styles.Rules["grid_rows"] = &slice
	if got := prop.Get(styles); len(got) != 2 {
		t.Errorf("raw *[]Scalar = %v", got)
	}
	styles.Rules["grid_rows"] = (*[]txcssscalar.Scalar)(nil)
	if got := prop.Get(styles); got != nil {
		t.Errorf("raw nil *[]Scalar = %v", got)
	}
	styles.Rules["grid_rows"] = [1]txcssscalar.Scalar{{Value: 9, Unit: txcssscalar.UnitCells}}
	if got := prop.Get(styles); len(got) != 1 || got[0].Value != 9 {
		t.Errorf("raw [1]Scalar = %v", got)
	}
	styles.Rules["grid_rows"] = []any{txcssscalar.Scalar{Value: 1}, (*txcssscalar.Scalar)(nil), 5, &txcssscalar.Scalar{Value: 2}}
	if got := prop.Get(styles); len(got) != 2 {
		t.Errorf("raw []any = %v", got)
	}
	styles.Rules["grid_rows"] = 5
	if got := prop.Get(styles); got != nil {
		t.Errorf("raw int = %v", got)
	}
}

func TestCoverageBorderValueHelpers(t *testing.T) {
	red := txcolor.NewColor(255, 0, 0)
	var nilEdgeStyle *txcsstypes.EdgeStyle
	var nilBorderSpec *txcss.BorderSpec
	var nilColor *txcolor.Color

	borderPairs := []struct {
		name    string
		value   any
		wantErr bool
		edge    txcsstypes.EdgeType
	}{
		{"edge style", txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeSolid, Color: red}, false, txcsstypes.EdgeTypeSolid},
		{"edge style ptr", &txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeDouble, Color: red}, false, txcsstypes.EdgeTypeDouble},
		{"nil edge style", nilEdgeStyle, true, ""},
		{"border spec", txcss.BorderSpec{Edge: txcsstypes.EdgeTypeRound, Color: "red"}, false, txcsstypes.EdgeTypeRound},
		{"border spec ptr", &txcss.BorderSpec{Edge: txcsstypes.EdgeTypeHeavy, Color: "blue"}, false, txcsstypes.EdgeTypeHeavy},
		{"nil border spec", nilBorderSpec, true, ""},
		{"two any", [2]any{"solid", "red"}, false, txcsstypes.EdgeTypeSolid},
		{"two any non-string", [2]any{5, "red"}, true, ""},
		{"two string", [2]string{"solid", "blue"}, false, txcsstypes.EdgeTypeSolid},
		{"string two", "sr", false, txcsstypes.EdgeType("s")},
		{"string empty", "", true, ""},
		{"string one", "s", true, ""},
		{"string too many", "solid red", true, ""},
		{"slice empty", []any{}, true, ""},
		{"slice one", []any{"solid"}, true, ""},
		{"slice two", []any{"solid", "red"}, false, txcsstypes.EdgeTypeSolid},
		{"slice two non-string", []any{5, "red"}, true, ""},
		{"slice too many", []any{"a", "b", "c"}, true, ""},
		{"number", 5, true, ""},
	}
	for _, tc := range borderPairs {
		edge, _, err := txcss.StyleSplitBorderValue(tc.value)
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
		_, err := txcss.StyleParseBorderColor(tc.value)
		if (err != nil) != tc.wantErr {
			t.Errorf("styleParseBorderColor(%s) err = %v, wantErr %v", tc.name, err, tc.wantErr)
		}
	}

	normalized, err := txcss.StyleNormalizeBorderValue(txcss.BorderSpec{Edge: txcsstypes.EdgeTypeHidden, Color: "red"})
	if err != nil || normalized.Edge != txcsstypes.EdgeTypeEmpty {
		t.Errorf("normalize hidden = %+v, %v", normalized, err)
	}
	normalized, err = txcss.StyleNormalizeBorderValue(txcss.BorderSpec{Edge: txcsstypes.EdgeTypeNone, Color: "red"})
	if err != nil || normalized.Edge != txcsstypes.EdgeTypeEmpty {
		t.Errorf("normalize none = %+v, %v", normalized, err)
	}

	asEdgeCases := []struct {
		name  string
		value any
		ok    bool
	}{
		{"edge style", txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeSolid, Color: red}, true},
		{"edge style ptr", &txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeSolid, Color: red}, true},
		{"nil edge style ptr", nilEdgeStyle, false},
		{"border spec color", txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: red}, true},
		{"border spec string", txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "red"}, true},
		{"border spec invalid color", txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "zzz"}, false},
		{"pair color", [2]any{"solid", red}, true},
		{"pair color ptr", [2]any{"solid", &red}, true},
		{"pair nil color ptr", [2]any{"solid", nilColor}, false},
		{"pair string", [2]string{"solid", "red"}, true},
		{"bad string", "garbage", false},
		{"number", 5, false},
	}
	for _, tc := range asEdgeCases {
		if _, ok := txcss.StyleAsEdgeStyle(tc.value); ok != tc.ok {
			t.Errorf("styleAsEdgeStyle(%s) ok = %v, want %v", tc.name, ok, tc.ok)
		}
	}

	// Edges helpers.
	empty := txcss.Edges{}
	if empty.Bool() || !empty.IsZero() || empty.Spacing() != (txgeom.Spacing{}) {
		t.Errorf("empty edges = bool %v zero %v spacing %+v", empty.Bool(), empty.IsZero(), empty.Spacing())
	}
	partial := txcss.Edges{Top: txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeSolid}, Left: txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeSolid}}
	if !partial.Bool() || partial.IsZero() || partial.Spacing() != (txgeom.Spacing{Top: 1, Left: 1}) {
		t.Errorf("partial edges = %+v", partial.Spacing())
	}
}

func TestCoverageBoxAndBorderProperties(t *testing.T) {
	styles := txcss.NewStyles(txcss.WithStylesNode(newMockStyleNode()))
	red := txcolor.NewColor(255, 0, 0)

	box := txcss.NewBoxProperty("border_top", txcss.DefaultBoxColor)
	if box.PropertyName() != "border_top" || box.Kind != "border" || box.Edge != "top" {
		t.Errorf("BoxProperty fields = %+v", box)
	}
	if got := box.Get(styles); got.Edge != txcsstypes.EdgeTypeEmpty || got.Color != txcss.DefaultBoxColor {
		t.Errorf("box default = %+v", got)
	}
	if got := box.GetProperty(styles).(txcsstypes.EdgeStyle); got.Edge != txcsstypes.EdgeTypeEmpty {
		t.Errorf("box GetProperty = %+v", got)
	}
	if err := box.Set(styles, txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "red"}); err != nil {
		t.Fatalf("box set: %v", err)
	}
	if got := box.Get(styles); got.Edge != txcsstypes.EdgeTypeSolid || got.Color != red {
		t.Errorf("box after set = %+v", got)
	}
	// "none" keeps the current color but clears the edge.
	if err := box.Set(styles, "none"); err != nil {
		t.Fatalf("box set none: %v", err)
	}
	if got := box.Get(styles); got.Edge != txcsstypes.EdgeTypeEmpty || got.Color != red {
		t.Errorf("box after none = %+v", got)
	}
	// "none" without a current rule errors.
	fresh := txcss.NewStyles()
	if err := box.Set(fresh, "none"); err == nil {
		t.Error("box none without rule should error")
	}
	// Raw rule that is not an EdgeStyle errors for "none".
	fresh.Rules["border_top"] = 5
	if err := box.Set(fresh, "none"); err == nil {
		t.Error("box none with invalid rule should error")
	}
	// Invalid border values.
	if err := box.Set(styles, txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "notacolor"}); err == nil {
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
	if got := box.Get(styles); got.Edge != txcsstypes.EdgeTypeEmpty {
		t.Errorf("box invalid raw = %+v", got)
	}
	styles.Rules["border_top"] = &txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeSolid, Color: red}
	if got := box.Get(styles); got.Edge != txcsstypes.EdgeTypeSolid {
		t.Errorf("box raw ptr = %+v", got)
	}
	if err := box.SetProperty(styles, []any{"double", "blue"}); err != nil {
		t.Errorf("box SetProperty = %v", err)
	}

	// BorderProperty.
	border := txcss.NewBorderProperty("border", true)
	if border.PropertyName() != "border" {
		t.Errorf("BorderProperty name = %q", border.PropertyName())
	}
	fresh = txcss.NewStyles(txcss.WithStylesNode(newMockStyleNode()))
	if got := border.Get(fresh); !got.IsZero() {
		t.Errorf("border default = %+v", got)
	}
	if got := border.GetProperty(fresh).(txcss.Edges); !got.IsZero() {
		t.Errorf("border GetProperty = %+v", got)
	}
	if err := border.Set(fresh, txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "red"}); err != nil {
		t.Fatalf("border single set: %v", err)
	}
	if got := border.Get(fresh); got.Top.Edge != txcsstypes.EdgeTypeSolid || got.Left.Edge != txcsstypes.EdgeTypeSolid {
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
	if err := border.Set(txcss.NewStyles(), "none"); err == nil {
		t.Error("border none without rules should error")
	}
	stylesErr := txcss.NewStyles()
	stylesErr.Rules["border_top"] = 5
	if err := border.Set(stylesErr, "none"); err == nil {
		t.Error("border none with invalid rule should error")
	}

	fresh = txcss.NewStyles()
	// Two-element slice of non-string values: top/bottom and right/left.
	if err := border.SetProperty(fresh, []any{
		txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "red"},
		txcss.BorderSpec{Edge: txcsstypes.EdgeTypeDouble, Color: "blue"},
	}); err != nil {
		t.Fatalf("border two values: %v", err)
	}
	edges := border.Get(fresh)
	if edges.Top.Edge != txcsstypes.EdgeTypeSolid || edges.Bottom.Edge != txcsstypes.EdgeTypeSolid || edges.Right.Edge != txcsstypes.EdgeTypeDouble || edges.Left.Edge != txcsstypes.EdgeTypeDouble {
		t.Errorf("border two values = %+v", edges)
	}
	// Four values.
	fresh = txcss.NewStyles()
	if err := border.Set(fresh, []any{
		txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "red"},
		txcss.BorderSpec{Edge: txcsstypes.EdgeTypeDouble, Color: "blue"},
		txcss.BorderSpec{Edge: txcsstypes.EdgeTypeRound, Color: "green"},
		txcss.BorderSpec{Edge: txcsstypes.EdgeTypeHeavy, Color: "yellow"},
	}); err != nil {
		t.Fatalf("border four values: %v", err)
	}
	edges = border.Get(fresh)
	if edges.Top.Edge != txcsstypes.EdgeTypeSolid || edges.Right.Edge != txcsstypes.EdgeTypeDouble || edges.Bottom.Edge != txcsstypes.EdgeTypeRound || edges.Left.Edge != txcsstypes.EdgeTypeHeavy {
		t.Errorf("border four values = %+v", edges)
	}
	// One value slice.
	if err := border.Set(fresh, []any{txcss.BorderSpec{Edge: txcsstypes.EdgeTypeRound, Color: "green"}}); err != nil {
		t.Fatalf("border one value: %v", err)
	}
	// Two-element slice whose first element is a string is a single pair.
	if err := border.Set(fresh, []any{"solid", "red"}); err != nil {
		t.Fatalf("border pair slice: %v", err)
	}
	if got := border.Get(fresh); got.Top.Edge != txcsstypes.EdgeTypeSolid || got.Bottom.Edge != txcsstypes.EdgeTypeSolid {
		t.Errorf("border pair slice = %+v", got)
	}
	// [2]any non-string first element means two per-edge values.
	if err := border.Set(fresh, [2]any{
		txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "red"},
		txcss.BorderSpec{Edge: txcsstypes.EdgeTypeDouble, Color: "blue"},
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
		txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "red"},
		txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "red"},
		txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "red"},
	}); err == nil {
		t.Error("border three valid values should error")
	}
	if err := border.Set(fresh, txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeSolid, Color: red}); err != nil {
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
	outline := txcss.NewBorderProperty("outline", false)
	if err := outline.Set(txcss.NewStyles(), txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeSolid, Color: red}); err != nil {
		t.Fatalf("outline set: %v", err)
	}
}

func TestCoverageKeylineSpacingDockSplitLayout(t *testing.T) {
	styles := txcss.NewStyles(txcss.WithStylesNode(newMockStyleNode()))

	// KeylineProperty.
	keyline := txcss.NewKeylineProperty()
	if keyline.PropertyName() != "keyline" {
		t.Errorf("KeylineProperty name = %q", keyline.PropertyName())
	}
	if got := (&txcss.KeylineProperty{}).PropertyName(); got != "keyline" {
		t.Errorf("default KeylineProperty name = %q", got)
	}
	if got := keyline.Get(styles); got.Edge != txcsstypes.EdgeTypeNone || got.Color != txcolor.Transparent {
		t.Errorf("keyline default = %+v", got)
	}
	if got := keyline.GetProperty(styles).(txcsstypes.EdgeStyle); got.Edge != txcsstypes.EdgeTypeNone {
		t.Errorf("keyline GetProperty = %+v", got)
	}
	if err := keyline.Set(styles, txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "red"}); err != nil {
		t.Fatalf("keyline set: %v", err)
	}
	if got := keyline.Get(styles); got.Edge != txcsstypes.EdgeTypeSolid || got.Color != txcolor.NewColor(255, 0, 0) {
		t.Errorf("keyline after set = %+v", got)
	}
	if err := keyline.Set(styles, "bad"); err == nil {
		t.Error("keyline invalid should error")
	}
	if err := keyline.Set(styles, txcss.BorderSpec{Edge: txcsstypes.EdgeTypeSolid, Color: "nope"}); err == nil {
		t.Error("keyline bad color should error")
	}
	if err := keyline.Set(styles, nil); err != nil || styles.HasRule("keyline") {
		t.Errorf("keyline clear = %v", err)
	}
	styles.Rules["keyline"] = "bogus"
	if got := keyline.Get(styles); got.Edge != txcsstypes.EdgeTypeNone {
		t.Errorf("keyline invalid raw = %+v", got)
	}
	if err := keyline.SetProperty(styles, []any{"solid", "red"}); err != nil {
		t.Errorf("keyline SetProperty = %v", err)
	}

	// SpacingProperty.
	spacing := txcss.NewSpacingProperty("padding")
	if spacing.PropertyName() != "padding" {
		t.Errorf("SpacingProperty name = %q", spacing.PropertyName())
	}
	if got := spacing.Get(styles); got != txgeom.NullSpacing {
		t.Errorf("spacing default = %+v", got)
	}
	if err := spacing.SetProperty(styles, 1); err != nil {
		t.Fatalf("spacing int: %v", err)
	}
	if got := spacing.Get(styles); got != (txgeom.Spacing{Top: 1, Right: 1, Bottom: 1, Left: 1}) {
		t.Errorf("spacing int = %+v", got)
	}
	if err := spacing.Set(styles, []int{1, 2}); err != nil {
		t.Fatalf("spacing 2: %v", err)
	}
	if err := spacing.Set(styles, []int{1, 2, 3, 4}); err != nil {
		t.Fatalf("spacing 4: %v", err)
	}
	if err := spacing.Set(styles, txgeom.Spacing{Top: 5}); err != nil {
		t.Fatalf("spacing value: %v", err)
	}
	direct := txgeom.Spacing{Left: 2}
	if err := spacing.Set(styles, &direct); err != nil {
		t.Fatalf("spacing ptr: %v", err)
	}
	if err := spacing.Set(styles, []string{"1", "2"}); err == nil {
		t.Error("spacing invalid strings should error")
	}
	if err := spacing.Set(styles, []int{1, 2, 3}); err == nil {
		t.Error("spacing 3 should error")
	}
	if err := spacing.Set(styles, (*txgeom.Spacing)(nil)); err == nil {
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
	if got := spacing.Get(styles); got != (txgeom.Spacing{Top: 2, Right: 2, Bottom: 2, Left: 2}) {
		t.Errorf("raw spacing int = %+v", got)
	}
	styles.Rules["padding"] = &direct
	if got := spacing.Get(styles); got != direct {
		t.Errorf("raw spacing ptr = %+v", got)
	}
	styles.Rules["padding"] = (*txgeom.Spacing)(nil)
	if got := spacing.Get(styles); got != txgeom.NullSpacing {
		t.Errorf("raw spacing nil ptr = %+v", got)
	}
	styles.Rules["padding"] = []int{1, 2, 3}
	if got := spacing.Get(styles); got != txgeom.NullSpacing {
		t.Errorf("raw spacing invalid = %+v", got)
	}

	// DockProperty and SplitProperty.
	dock := txcss.NewDockProperty()
	if dock.PropertyName() != "dock" {
		t.Errorf("DockProperty name = %q", dock.PropertyName())
	}
	if got := dock.Get(txcss.NewStyles()); got != txcsstypes.DockEdgeNone {
		t.Errorf("dock default = %q", got)
	}
	if got := dock.GetProperty(txcss.NewStyles()); got != string(txcsstypes.DockEdgeNone) {
		t.Errorf("dock GetProperty = %v", got)
	}
	fresh := txcss.NewStyles()
	if err := dock.SetProperty(fresh, "top"); err != nil {
		t.Fatalf("dock set: %v", err)
	}
	if got := dock.Get(fresh); got != txcsstypes.DockEdge("top") {
		t.Errorf("dock after set = %q", got)
	}
	if err := dock.Set(fresh, 5); err == nil {
		t.Error("dock non-string should error")
	}
	if err := dock.Set(fresh, nil); err != nil || fresh.HasRule("dock") {
		t.Errorf("dock clear = %v", err)
	}
	fresh.Rules["dock"] = 5
	if got := dock.Get(fresh); got != txcsstypes.DockEdgeNone {
		t.Errorf("dock invalid raw = %q", got)
	}

	split := txcss.NewSplitProperty()
	if split.PropertyName() != "split" {
		t.Errorf("SplitProperty name = %q", split.PropertyName())
	}
	if got := split.Get(txcss.NewStyles()); got != txcsstypes.DockEdgeNone {
		t.Errorf("split default = %q", got)
	}
	if got := split.GetProperty(txcss.NewStyles()); got != string(txcsstypes.DockEdgeNone) {
		t.Errorf("split GetProperty = %v", got)
	}
	if err := split.SetProperty(fresh, "left"); err != nil {
		t.Fatalf("split set: %v", err)
	}
	if got := split.Get(fresh); got != txcsstypes.DockEdge("left") {
		t.Errorf("split after set = %q", got)
	}
	if err := split.Set(fresh, 5); err == nil {
		t.Error("split non-string should error")
	}
	if err := split.Set(fresh, nil); err != nil || fresh.HasRule("split") {
		t.Errorf("split clear = %v", err)
	}
	fresh.Rules["split"] = 5
	if got := split.Get(fresh); got != txcsstypes.DockEdgeNone {
		t.Errorf("split invalid raw = %q", got)
	}

	// styleLayoutName variants.
	type nameField struct{ Name string }
	type layoutNameMethod struct{}
	_ = layoutNameMethod{}
	if got := txcss.StyleLayoutName(nil); got != "" {
		t.Errorf("styleLayoutName(nil) = %q", got)
	}
	if got := txcss.StyleLayoutName("grid"); got != "grid" {
		t.Errorf("styleLayoutName(string) = %q", got)
	}
	if got := txcss.StyleLayoutName(txcss.NamedLayout{Name: "vertical"}); got != "vertical" {
		t.Errorf("styleLayoutName(namedLayout) = %q", got)
	}
	if got := (txcss.NamedLayout{Name: "x"}).String(); got != "<x>" {
		t.Errorf("namedLayout.String = %q", got)
	}
	if got := txcss.StyleLayoutName(nameField{Name: "custom"}); got != "custom" {
		t.Errorf("styleLayoutName(name field) = %q", got)
	}
	if got := txcss.StyleLayoutName(&nameField{Name: "ptr"}); got != "ptr" {
		t.Errorf("styleLayoutName(name field ptr) = %q", got)
	}
	if got := txcss.StyleLayoutName((*nameField)(nil)); got != "" {
		t.Errorf("styleLayoutName(nil ptr) = %q", got)
	}
	if got := txcss.StyleLayoutName(ccwNameMethod{}); got != "method" {
		t.Errorf("styleLayoutName(Name method) = %q", got)
	}
	if got := txcss.StyleLayoutName(ccwLayoutMethod{}); got != "lm" {
		t.Errorf("styleLayoutName(LayoutName method) = %q", got)
	}
	if got := txcss.StyleLayoutName(5); got != "" {
		t.Errorf("styleLayoutName(int) = %q", got)
	}

	// LayoutProperty.
	layout := txcss.NewLayoutProperty()
	if layout.PropertyName() != "layout" {
		t.Errorf("LayoutProperty name = %q", layout.PropertyName())
	}
	if got := (&txcss.LayoutProperty{}).PropertyName(); got != "layout" {
		t.Errorf("default LayoutProperty name = %q", got)
	}
	if got := layout.Get(txcss.NewStyles()); got != nil {
		t.Errorf("layout default = %v", got)
	}
	if got := layout.GetProperty(txcss.NewStyles()); got != nil {
		t.Errorf("layout GetProperty = %v", got)
	}
	fresh = txcss.NewStyles()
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
	if err := layout.Set(fresh, txcss.NamedLayout{Name: "vertical"}); err != nil {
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
	if _, err := txcss.GetStyleLayout("not-registered"); err == nil {
		t.Error("GetStyleLayout unknown = nil error")
	}
	for _, builtin := range []string{"horizontal", "grid", "vertical", "stream"} {
		got, err := txcss.GetStyleLayout(builtin)
		if err != nil || txcss.StyleLayoutName(got) != builtin {
			t.Errorf("GetStyleLayout(%q) = %v, %v", builtin, got, err)
		}
	}
	txcss.RegisterLayoutFactory("ccw-temp", func() any { return txcss.NamedLayout{Name: "ccw-temp"} })
	if got, err := txcss.GetStyleLayout("ccw-temp"); err != nil || txcss.StyleLayoutName(got) != "ccw-temp" {
		t.Errorf("GetStyleLayout custom = %v, %v", got, err)
	}
	txcss.RegisterLayoutFactory("ccw-temp", nil)
	if _, err := txcss.GetStyleLayout("ccw-temp"); err == nil {
		t.Error("unregistered layout should error")
	}
}

type ccwNameMethod struct{}

func (ccwNameMethod) Name() string { return "method" }

type ccwLayoutMethod struct{}

func (ccwLayoutMethod) LayoutName() string { return "lm" }

func TestCoverageOffsetEnumNameProperties(t *testing.T) {
	styles := txcss.NewStyles(txcss.WithStylesNode(newMockStyleNode()))
	_ = styles

	// OffsetProperty.
	offset := txcss.NewOffsetProperty()
	if offset.PropertyName() != "offset" {
		t.Errorf("OffsetProperty name = %q", offset.PropertyName())
	}
	if got := (&txcss.OffsetProperty{}).PropertyName(); got != "offset" {
		t.Errorf("default OffsetProperty name = %q", got)
	}
	if got := offset.Get(styles); got != txcssscalar.NullScalar {
		t.Errorf("offset default = %+v", got)
	}
	if got := offset.GetProperty(styles).(txcssscalar.ScalarOffset); got != txcssscalar.NullScalar {
		t.Errorf("offset GetProperty = %+v", got)
	}
	offsetCases := []struct {
		name    string
		value   any
		wantErr bool
	}{
		{"scalar offset", txcssscalar.ScalarOffsetFromOffset(txgeom.Offset{X: 1, Y: 2}), false},
		{"scalar offset ptr", &txcssscalar.ScalarOffset{}, false},
		{"nil scalar offset ptr", (*txcssscalar.ScalarOffset)(nil), true},
		{"offset", txgeom.Offset{X: 3, Y: 4}, false},
		{"offset ptr", &txgeom.Offset{X: 5, Y: 6}, false},
		{"two ints", [2]int{7, 8}, false},
		{"two any", [2]any{"9", "10"}, false},
		{"two string", [2]string{"11", "12"}, false},
		{"slice", []any{13.0, 14.0}, false},
		{"nil ptr offset", (*txgeom.Offset)(nil), true},
		{"invalid", "bad", true},
		{"invalid x", []any{"bad-token-!!", 1}, true},
		{"invalid y", []any{1, "bad-token-!!"}, true},
		{"invalid x type", []any{struct{}{}, 1}, true},
	}
	for _, tc := range offsetCases {
		fresh := txcss.NewStyles()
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
	if got := offset.Get(styles); got != txcssscalar.NullScalar {
		t.Errorf("offset invalid raw = %+v", got)
	}
	styles.Rules["offset"] = &txcssscalar.ScalarOffset{X: txcssscalar.Scalar{Value: 1}}
	if got := offset.Get(styles); got.X.Value != 1 {
		t.Errorf("offset raw ptr = %+v", got)
	}
	styles.Rules["offset"] = (*txcssscalar.ScalarOffset)(nil)
	if got := offset.Get(styles); got != txcssscalar.NullScalar {
		t.Errorf("offset raw nil ptr = %+v", got)
	}

	// StringEnumProperty.
	enum := txcss.NewStringEnumProperty("display", txcssconstants.ValidDisplay, "block",
		txcss.WithPropertyLayout(), txcss.WithPropertyRefreshChildren(), txcss.WithPropertyRefreshParent(),
		txcss.WithPropertyDisplay(), txcss.WithPropertyPointer())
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
	if err := enum.Set(txcss.NewStyles(), nil); err != nil {
		t.Errorf("enum clear empty = %v", err)
	}
	if err := enum.SetProperty(styles, "block"); err != nil {
		t.Errorf("enum SetProperty = %v", err)
	}
	// Display nil node branch.
	if err := enum.Set(txcss.NewStyles(), "block"); err != nil {
		t.Errorf("enum set nil node = %v", err)
	}

	// OverflowProperty refreshes scrollbars via hooks.
	node := newMockStyleNode()
	node.showH = true
	node.showV = true
	overflow := txcss.NewOverflowProperty("overflow_x", txcssconstants.ValidOverflow, "hidden", txcss.WithPropertyLayout())
	fresh := txcss.NewStyles(txcss.WithStylesNode(node))
	if err := overflow.SetProperty(fresh, "auto"); err != nil {
		t.Fatalf("overflow SetProperty: %v", err)
	}
	if node.scrollbars != 1 {
		t.Errorf("overflow scrollbar refreshes = %d, want 1", node.scrollbars)
	}

	// NameProperty.
	name := txcss.NewNameProperty("layer")
	if name.PropertyName() != "layer" {
		t.Errorf("NameProperty name = %q", name.PropertyName())
	}
	fresh = txcss.NewStyles()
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
	names := txcss.NewNameListProperty("layers")
	if names.PropertyName() != "layers" {
		t.Errorf("NameListProperty name = %q", names.PropertyName())
	}
	fresh = txcss.NewStyles()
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
	if err := names.Set(txcss.NewStyles(), nil); err != nil {
		t.Errorf("names clear empty = %v", err)
	}
}

func TestCoverageColorAndStyleFlagProperties(t *testing.T) {
	node := newMockStyleNode()
	node.showH = true
	node.showV = true
	red := txcolor.NewColor(255, 0, 0)

	// NewColorProperty variants.
	cases := []struct {
		name    string
		value   any
		wantErr bool
	}{
		{"color", red, false},
		{"color ptr", &red, false},
		{"nil color ptr", (*txcolor.Color)(nil), true},
		{"string", "red", false},
		{"invalid string", "zzz", true},
		{"number", 5, true},
		{"nil", nil, true},
	}
	for _, tc := range cases {
		prop, err := txcss.NewColorProperty("color", tc.value)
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
		_ = txcss.MustColorProperty("color", "not-a-color")
	}()

	prop, _ := txcss.NewColorProperty("color", "red")
	if prop.PropertyName() != "color" {
		t.Errorf("ColorProperty name = %q", prop.PropertyName())
	}
	fresh := txcss.NewStyles()
	if got := prop.Get(fresh); got != red {
		t.Errorf("color default = %+v", got)
	}
	if got := prop.GetProperty(fresh); got != red {
		t.Errorf("color GetProperty = %+v", got)
	}
	if err := prop.SetProperty(fresh, "blue"); err != nil {
		t.Fatalf("color set string: %v", err)
	}
	if got := prop.Get(fresh); got != txcolor.NewColor(0, 0, 255) {
		t.Errorf("color after blue = %+v", got)
	}
	if err := prop.Set(fresh, txcolor.Color{G: 5, A: 1}); err != nil {
		t.Fatalf("color set direct: %v", err)
	}
	if err := prop.Set(fresh, &txcolor.Color{B: 5, A: 1}); err != nil {
		t.Fatalf("color set ptr: %v", err)
	}
	if err := prop.Set(fresh, (*txcolor.Color)(nil)); err == nil {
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
	fresh.Rules["color"] = (*txcolor.Color)(nil)
	if got := prop.Get(fresh); got != red {
		t.Errorf("raw nil color ptr = %+v", got)
	}
	fresh.Rules["color"] = "blue"
	if got := prop.Get(fresh); got != txcolor.NewColor(0, 0, 255) {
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
	if err := prop.Set(txcss.NewStyles(), nil); err != nil {
		t.Errorf("color clear empty = %v", err)
	}

	// ScrollbarColorProperty.
	if _, err := txcss.NewScrollbarColorProperty("scrollbar_color", "bogus"); err == nil {
		t.Error("ScrollbarColorProperty invalid default should error")
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("mustScrollbarColorProperty should panic")
			}
		}()
		_ = txcss.MustScrollbarColorProperty("scrollbar_color", "bogus")
	}()
	scrollbar, err := txcss.NewScrollbarColorProperty("scrollbar_color", "red")
	if err != nil {
		t.Fatalf("NewScrollbarColorProperty: %v", err)
	}
	scrollStyles := txcss.NewStyles(txcss.WithStylesNode(node))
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
	flags := txcss.NewStyleFlagsProperty("text_style")
	if flags.PropertyName() != "text_style" {
		t.Errorf("StyleFlagsProperty name = %q", flags.PropertyName())
	}
	fresh = txcss.NewStyles()
	if got := flags.Get(fresh); !got.IsNull() {
		t.Errorf("flags default = %v", got)
	}
	if got := flags.GetProperty(fresh).(richstyle.Style); !got.IsNull() {
		t.Errorf("flags GetProperty = %v", got)
	}
	direct := richstyle.MustParseStyle("bold underline")
	if err := flags.SetProperty(fresh, direct); err != nil {
		t.Fatalf("flags set style: %v", err)
	}
	if got := flags.Get(fresh); !got.Equal(direct) {
		t.Errorf("flags after style = %v", got)
	}
	otherStyle := richstyle.MustParseStyle("italic")
	if err := flags.Set(fresh, &otherStyle); err != nil {
		t.Fatalf("flags set style ptr: %v", err)
	}
	if err := flags.Set(fresh, &direct); err != nil {
		t.Fatalf("flags set style ptr: %v", err)
	}
	if err := flags.Set(fresh, (*richstyle.Style)(nil)); err == nil {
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
	fresh.Rules["text_style"] = (*richstyle.Style)(nil)
	if got := flags.Get(fresh); !got.IsNull() {
		t.Errorf("raw nil style ptr = %v", got)
	}
	fresh.Rules["text_style"] = 5
	if got := flags.Get(fresh); !got.IsNull() {
		t.Errorf("raw invalid style = %v", got)
	}
	if err := flags.Set(txcss.NewStyles(), nil); err != nil {
		t.Errorf("flags clear empty = %v", err)
	}
}

func TestCoverageTransitionsFractionalAlignHatchProperties(t *testing.T) {
	styles := txcss.NewStyles(txcss.WithStylesNode(newMockStyleNode()))

	// TransitionsProperty.
	tprop := txcss.NewTransitionsProperty()
	if tprop.PropertyName() != "transitions" {
		t.Errorf("TransitionsProperty name = %q", tprop.PropertyName())
	}
	if got := tprop.Get(styles); got.Len() != 0 {
		t.Errorf("transitions default = %v", got)
	}
	if got := tprop.GetProperty(styles).(txcss.Transitions); got.Len() != 0 {
		t.Errorf("transitions GetProperty = %v", got)
	}
	trans := txcss.NewTransitions()
	trans.Set("width", txcss.NewTransition(1, "linear", 0))
	if err := tprop.SetProperty(styles, trans); err != nil {
		t.Fatalf("transitions set: %v", err)
	}
	if got := tprop.Get(styles); !got.Equal(trans) {
		t.Errorf("transitions after set = %v", got)
	}
	if err := tprop.Set(styles, &trans); err != nil {
		t.Fatalf("transitions set ptr: %v", err)
	}
	if err := tprop.Set(styles, map[string]txcss.Transition{"height": txcss.NewTransition(2, "linear", 0)}); err != nil {
		t.Fatalf("transitions set map: %v", err)
	}
	if err := tprop.Set(styles, (*txcss.Transitions)(nil)); err != nil {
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
	styles.Rules["transitions"] = (*txcss.Transitions)(nil)
	if got := tprop.Get(styles); got.Len() != 0 {
		t.Errorf("raw nil transitions ptr = %v", got)
	}
	styles.Rules["transitions"] = map[string]txcss.Transition{"width": txcss.NewTransition(1, "linear", 0)}
	if got := tprop.Get(styles); got.Len() != 1 {
		t.Errorf("raw transitions map = %v", got)
	}
	styles.Rules["transitions"] = 5
	if got := tprop.Get(styles); got.Len() != 0 {
		t.Errorf("raw invalid transitions = %v", got)
	}

	// FractionalProperty.
	frac := txcss.NewFractionalProperty("opacity", 1.0, true)
	if frac.PropertyName() != "opacity" {
		t.Errorf("FractionalProperty name = %q", frac.PropertyName())
	}
	fresh := txcss.NewStyles()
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
	if err := frac.Set(txcss.NewStyles(), nil); err != nil {
		t.Errorf("fractional clear empty = %v", err)
	}

	// AlignProperty.
	align := txcss.NewAlignProperty("align")
	if align.PropertyName() != "align" {
		t.Errorf("AlignProperty name = %q", align.PropertyName())
	}
	fresh = txcss.NewStyles()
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
	missing := &txcss.AlignProperty{Name: "missing", Horizontal: "missing_h", Vertical: "missing_v"}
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
	hatch := txcss.NewHatchProperty()
	if hatch.PropertyName() != "hatch" {
		t.Errorf("HatchProperty name = %q", hatch.PropertyName())
	}
	fresh = txcss.NewStyles()
	if got := hatch.Get(fresh); got != nil {
		t.Errorf("hatch default = %v", got)
	}
	if got := hatch.GetProperty(fresh); got != nil {
		t.Errorf("hatch GetProperty = %v", got)
	}
	if err := hatch.SetProperty(fresh, txcss.HatchStyle{Character: "x", Color: txcolor.NewColor(255, 0, 0)}); err != nil {
		t.Fatalf("hatch set: %v", err)
	}
	if got, ok := hatch.Get(fresh).(txcss.HatchStyle); !ok || got.Character != "x" {
		t.Errorf("hatch after set = %#v", hatch.Get(fresh))
	}
	hatchCases := []struct {
		name    string
		value   any
		wantErr bool
	}{
		{"string none", "none", false},
		{"hatch style", txcss.HatchStyle{Character: "x", Color: txcolor.NewColor(255, 0, 0)}, false},
		{"hatch style ptr", &txcss.HatchStyle{Character: "x", Color: txcolor.NewColor(0, 0, 255)}, false},
		{"nil hatch style ptr", (*txcss.HatchStyle)(nil), true},
		{"mapped hatch", txcss.HatchStyle{Character: "cross", Color: txcolor.NewColor(255, 0, 0)}, false},
		{"unknown hatch", txcss.HatchStyle{Character: "unknown", Color: txcolor.NewColor(255, 0, 0)}, true},
		{"wide char", txcss.HatchStyle{Character: "ab", Color: txcolor.NewColor(255, 0, 0)}, true},
		{"wide rune", txcss.HatchStyle{Character: "中", Color: txcolor.NewColor(255, 0, 0)}, true},
		{"string too short", "x", true},
		{"string too long", "x red", true},
		{"string bad color", "ab", true},
		{"slice valid", []any{"x", "red"}, false},
		{"slice ptr color", []any{"x", &txcolor.Color{R: 1, A: 1}}, false},
		{"slice nil color ptr", []any{"x", (*txcolor.Color)(nil)}, true},
		{"slice bad color type", []any{"x", 5}, true},
		{"slice bad color string", []any{"x", "zzz"}, true},
		{"slice too short", []any{"x"}, true},
		{"slice too long", []any{"x", "red", "y"}, true},
		{"slice bad character", []any{5, "red"}, true},
		{"number", 5, true},
	}
	for _, tc := range hatchCases {
		hatchStyles := txcss.NewStyles()
		err := hatch.Set(hatchStyles, tc.value)
		if (err != nil) != tc.wantErr {
			t.Errorf("hatch Set(%s) err = %v, wantErr %v", tc.name, err, tc.wantErr)
		}
	}
	// After "none", hatch returns the raw string.
	fresh = txcss.NewStyles()
	if err := hatch.Set(fresh, "none"); err != nil {
		t.Fatalf("hatch none: %v", err)
	}
	if got := hatch.Get(fresh); got != "none" {
		t.Errorf("hatch none value = %v", got)
	}
	// Mapped hatch character is stored.
	fresh = txcss.NewStyles()
	if err := hatch.Set(fresh, txcss.HatchStyle{Character: "cross", Color: txcolor.NewColor(255, 0, 0)}); err != nil {
		t.Fatalf("mapped hatch: %v", err)
	}
	if got := hatch.Get(fresh).(txcss.HatchStyle); got.Character != "╳" {
		t.Errorf("mapped hatch character = %q", got.Character)
	}
	if err := hatch.Set(fresh, nil); err != nil || fresh.HasRule("hatch") {
		t.Errorf("hatch clear = %v", err)
	}
	if err := hatch.Set(txcss.NewStyles(), nil); err != nil {
		t.Errorf("hatch clear empty = %v", err)
	}
	// Strings utilities used by property errors.
	if got := txcss.StyleSortedKeys(map[string]struct{}{"b": {}, "a": {}}); strings.Join(got, ",") != "a,b" {
		t.Errorf("styleSortedKeys = %v", got)
	}
	if got := txcss.StylePyStr(ccwStringerType{label: "s"}); got != "s" {
		t.Errorf("stylePyStr(Stringer) = %q", got)
	}
	if got := txcss.StylePyRepr(ccwStringerType{label: "s"}); got != "s" {
		t.Errorf("stylePyRepr(Stringer) = %q", got)
	}
	if text, ok := txcss.StyleAsString(namedDisplay("block")); !ok || text != "block" {
		t.Errorf("styleAsString(named) = %q, %v", text, ok)
	}
	if _, ok := txcss.StyleAsString(nil); ok {
		t.Error("styleAsString(nil) ok")
	}
	if _, ok := txcss.StyleAsString(5); ok {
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
	if txcss.StyleNodeParent(nil) != nil {
		t.Error("styleNodeParent(nil) != nil")
	}
	if got := txcss.StyleNodeParent(ccwParentMethod{parent: "p"}); got != "p" {
		t.Errorf("styleNodeParent(Parent method) = %v", got)
	}
	if txcss.StyleNodeParent(ccwNoHooks{}) != nil {
		t.Error("styleNodeParent(no parent) != nil")
	}
	if txcss.StyleNodeIsMounted(nil) {
		t.Error("styleNodeIsMounted(nil) = true")
	}
	if !txcss.StyleNodeIsMounted(ccwNoHooks{}) {
		t.Error("styleNodeIsMounted(no interface) = false")
	}
	txcss.StyleRefreshNode(nil, true, true)
	txcss.StyleRefreshNode(ccwNoHooks{}, true, true)
	if got := txcss.StyleWalkChildren(ccwWalkerMethod{children: []any{"a"}}, false); len(got) != 1 {
		t.Errorf("styleWalkChildren(WalkChildren) = %v", got)
	}
	if got := txcss.StyleWalkChildren(ccwNoHooks{}, false); got != nil {
		t.Errorf("styleWalkChildren(no interface) = %v", got)
	}
	txcss.StyleNotifyNodesUpdated(nil)
	txcss.StyleNotifyNodesUpdated(ccwNoHooks{})
	calls := 0
	txcss.StyleNotifyNodesUpdated(ccwUpdater{parents: "p", calls: &calls})
	if calls != 1 {
		t.Errorf("NodesUpdated calls = %d, want 1", calls)
	}
	txcss.StyleUpdatePointerShape(nil)
	// nil screen returns early.
	txcss.StyleUpdatePointerShape(ccwScreenNode{screen: nil})
	// non-pointer screen interface.
	txcss.StyleUpdatePointerShape(ccwScreenNode{screen: ccwNoHooks{}})
	screen := &ccwPointerScreen{}
	txcss.StyleUpdatePointerShape(ccwScreenNode{screen: screen})
	if screen.updates != 1 {
		t.Errorf("UpdatePointerShape calls = %d, want 1", screen.updates)
	}
	txcss.StyleRefreshWidgetScrollbars(nil)
	txcss.StyleRefreshWidgetScrollbars(ccwNoHooks{})
	txcss.StyleRefreshScrollbarColors(nil)
	txcss.StyleRefreshScrollbarColors(ccwNoHooks{})
	refresh := &ccwScrollbarRefresh{}
	txcss.StyleRefreshScrollbarColors(refresh)
	if refresh.hRefresh != 0 || refresh.vRefresh != 0 {
		t.Errorf("scrollbar refresh without show = %d/%d", refresh.hRefresh, refresh.vRefresh)
	}
	refresh.showH = true
	refresh.showV = true
	txcss.StyleRefreshScrollbarColors(refresh)
	if refresh.hRefresh != 1 || refresh.vRefresh != 1 {
		t.Errorf("scrollbar refresh = %d/%d", refresh.hRefresh, refresh.vRefresh)
	}
	// styleRefreshNode calls RefreshNode on a node implementing StylesRefreshNode.
	txcss.StyleRefreshNode(ccwNilScreenNode{calls: &calls}, true, false)
	// styleNodeParent ParentNode interface via ccwNilScreenNode.
	if got := txcss.StyleNodeParent(ccwNilScreenNode{calls: &calls}); got == nil {
		t.Error("styleNodeParent(ParentNode) = nil")
	}
}

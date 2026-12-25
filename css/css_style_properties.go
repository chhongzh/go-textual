package css

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	richcells "github.com/chhongzh/go-rich/cells"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcssconstants "github.com/chhongzh/go-textualize/css/constants"
	txcsserrors "github.com/chhongzh/go-textualize/css/errors"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// ---------------------------------------------------------------------------
// Value helpers
// ---------------------------------------------------------------------------

// stylePyRepr formats a Go value like Python's repr(), for error messages.
func StylePyRepr(value any) string {
	switch v := value.(type) {
	case nil:
		return cssPyNone
	case string:
		return txcssscalar.ScalarPyReprString(v)
	case bool:
		if v {
			return "True"
		}
		return "False"
	case float64:
		return txcolor.ColorPyFloatStr(v)
	case float32:
		return txcolor.ColorPyFloatStr(float64(v))
	case fmt.Stringer:
		if rv := reflect.ValueOf(v); rv.Kind() == reflect.Pointer && rv.IsNil() {
			return cssPyNone
		}
		return v.String()
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.String:
		return txcssscalar.ScalarPyReprString(rv.String())
	case reflect.Bool:
		if rv.Bool() {
			return "True"
		}
		return "False"
	case reflect.Float32, reflect.Float64:
		return txcolor.ColorPyFloatStr(rv.Float())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return fmt.Sprintf("%d", rv.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return fmt.Sprintf("%d", rv.Uint())
	}
	return fmt.Sprintf("%v", value)
}

// stylePyStr formats a Go value like Python's str(), for error messages.
func StylePyStr(value any) string {
	switch v := value.(type) {
	case nil:
		return cssPyNone
	case string:
		return v
	case bool:
		if v {
			return "True"
		}
		return "False"
	case float64:
		return txcolor.ColorPyFloatStr(v)
	case float32:
		return txcolor.ColorPyFloatStr(float64(v))
	case fmt.Stringer:
		if rv := reflect.ValueOf(v); rv.Kind() == reflect.Pointer && rv.IsNil() {
			return cssPyNone
		}
		return v.String()
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.String:
		return rv.String()
	case reflect.Bool:
		if rv.Bool() {
			return "True"
		}
		return "False"
	case reflect.Float32, reflect.Float64:
		return txcolor.ColorPyFloatStr(rv.Float())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return fmt.Sprintf("%d", rv.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return fmt.Sprintf("%d", rv.Uint())
	}
	return fmt.Sprintf("%v", value)
}

// styleAsString converts a value to a string if it is a string or a named
// string type (such as Display or EdgeType).
func StyleAsString(value any) (string, bool) {
	if value == nil {
		return "", false
	}
	if text, ok := value.(string); ok {
		return text, true
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() == reflect.String {
		return rv.String(), true
	}
	return "", false
}

// styleAsNumber converts an int, float or bool (or named numeric type) to a
// float64, mirroring Python's isinstance(value, (int, float)).
func StyleAsNumber(value any) (float64, bool) {
	switch v := value.(type) {
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	case int:
		return float64(v), true
	case float64:
		return v, true
	case float32:
		return float64(v), true
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Bool:
		if rv.Bool() {
			return 1, true
		}
		return 0, true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(rv.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(rv.Uint()), true
	case reflect.Float32, reflect.Float64:
		return rv.Float(), true
	}
	return 0, false
}

// styleAsIntValue converts an int, float or bool to an int like Python's
// int(value) (truncating floats toward zero).
func StyleAsIntValue(value any) (int, bool) {
	switch v := value.(type) {
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	case int:
		return v, true
	case float64:
		return txcssscalar.ScalarIntValue(v), true
	case float32:
		return txcssscalar.ScalarIntValue(float64(v)), true
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Bool:
		if rv.Bool() {
			return 1, true
		}
		return 0, true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int(rv.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		unsigned := rv.Uint()
		if unsigned > math.MaxInt {
			return math.MaxInt, true
		}
		return int(unsigned), true //nolint:gosec // guarded by the math.MaxInt check above
	case reflect.Float32, reflect.Float64:
		return txcssscalar.ScalarIntValue(rv.Float()), true
	}
	return 0, false
}

// styleTruthy implements Python truthiness for bool(value).
func StyleTruthy(value any) bool {
	if value == nil {
		return false
	}
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return v != ""
	}
	if number, ok := StyleAsNumber(value); ok {
		return number != 0
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.String:
		return rv.Len() > 0
	case reflect.Slice, reflect.Map, reflect.Array, reflect.Chan:
		return rv.Len() > 0
	case reflect.Pointer, reflect.Interface, reflect.Func:
		return !rv.IsNil()
	}
	return true
}

// styleSliceValues returns the elements of a slice or array as []any.
func styleSliceValues(value any) ([]any, bool) {
	if value == nil {
		return nil, false
	}
	if items, ok := value.([]any); ok {
		return items, true
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		items := make([]any, rv.Len())
		for index := range items {
			items[index] = rv.Index(index).Interface()
		}
		return items, true
	}
	return nil, false
}

// styleStringListValue converts a slice/array of string-like values to
// []string.
func styleStringListValue(value any) ([]string, bool) {
	items, ok := styleSliceValues(value)
	if !ok {
		return nil, false
	}
	result := make([]string, len(items))
	for index, item := range items {
		text, ok := StyleAsString(item)
		if !ok {
			return nil, false
		}
		result[index] = text
	}
	return result, true
}

// styleSortedKeys returns the keys of a string set in sorted order.
func StyleSortedKeys(values map[string]struct{}) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// ---------------------------------------------------------------------------
// Property options and interface
// ---------------------------------------------------------------------------

// PropertyOption configures a style property descriptor (the Go equivalent of
// keyword arguments such as layout=True on Python's descriptors).
type PropertyOption func(*PropertyOptions)

// PropertyOptions holds the refresh flags configured by PropertyOption values.
type PropertyOptions struct {
	Layout          bool
	RefreshChildren bool
	RefreshParent   bool
	Display         bool
	Pointer         bool
}

// WithPropertyLayout marks the property as requiring a layout refresh.
func WithPropertyLayout() PropertyOption { return func(o *PropertyOptions) { o.Layout = true } }

// WithPropertyRefreshChildren marks the property as refreshing children.
func WithPropertyRefreshChildren() PropertyOption {
	return func(o *PropertyOptions) { o.RefreshChildren = true }
}

// WithPropertyRefreshParent marks the property as refreshing the parent.
func WithPropertyRefreshParent() PropertyOption {
	return func(o *PropertyOptions) { o.RefreshParent = true }
}

// WithPropertyDisplay marks the property as changing display.
func WithPropertyDisplay() PropertyOption { return func(o *PropertyOptions) { o.Display = true } }

// WithPropertyPointer marks the property as changing the pointer shape.
func WithPropertyPointer() PropertyOption { return func(o *PropertyOptions) { o.Pointer = true } }

// ApplyPropertyOptions applies the given options and returns the resulting
// configuration.
func ApplyPropertyOptions(options []PropertyOption) PropertyOptions {
	var config PropertyOptions
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	return config
}

// StyleProperty is the common interface of style property descriptors.
type StyleProperty interface {
	// PropertyName returns the property (attribute) name.
	PropertyName() string
	// GetProperty returns the property value for the styles object (Python
	// descriptor __get__).
	GetProperty(base *StylesBase) any
	// SetProperty validates and sets the property value (Python descriptor
	// __set__). Passing nil clears the rule.
	SetProperty(base *StylesBase, value any) error
}

// Node hooks optionally implemented by DOM nodes. They let Styles call the
// node methods used by textual/dom.py and textual/widget.py without coupling
// to a concrete DOMNode implementation.

// StylesMountedNode is implemented by nodes exposing Python's `_is_mounted`.
type StylesMountedNode interface {
	IsMounted() bool
}

// StylesRefreshNode is implemented by nodes supporting refresh(layout=...,
// repaint=...).
type StylesRefreshNode interface {
	RefreshNode(layout bool, repaint bool)
}

// StylesParentNode is implemented by nodes exposing their parent.
type StylesParentNode interface {
	ParentNode() any
}

// StylesChildWalker is implemented by nodes that can walk their children.
// reverse corresponds to Python's reverse=True and with_self is always false.
type StylesChildWalker interface {
	StyleChildren(reverse bool) []any
}

// StylesNodesUpdater is implemented by nodes whose node manager can be
// notified of display changes (Python's node._nodes.updated()).
type StylesNodesUpdater interface {
	NodesUpdated()
}

// StylesScreenProvider is implemented by nodes exposing their screen.
type StylesScreenProvider interface {
	Screen() any
}

// StylesPointerScreen is implemented by screens that can update the pointer
// shape (Python's screen.update_pointer_shape()).
type StylesPointerScreen interface {
	UpdatePointerShape()
}

// StylesScrollbarRefresher is implemented by widgets that can refresh their
// scrollbars (Python's Widget._refresh_scrollbars()).
type StylesScrollbarRefresher interface {
	RefreshScrollbars()
}

// StylesScrollbarRefreshNode is implemented by widgets whose scrollbars can be
// refreshed individually (used by ScrollbarColorProperty).
type StylesScrollbarRefreshNode interface {
	ShowHorizontalScrollbar() bool
	RefreshHorizontalScrollbar()
	ShowVerticalScrollbar() bool
	RefreshVerticalScrollbar()
}

// StylesRichNode is implemented by nodes exposing their rich style.
type StylesRichNode interface {
	RichStyle() richstyle.Style
}

func StyleNodeParent(node any) any {
	if node == nil {
		return nil
	}
	if parentNode, ok := node.(StylesParentNode); ok {
		return parentNode.ParentNode()
	}
	if parentNode, ok := node.(interface{ Parent() any }); ok {
		return parentNode.Parent()
	}
	return nil
}

func StyleNodeIsMounted(node any) bool {
	if node == nil {
		return false
	}
	if mounted, ok := node.(StylesMountedNode); ok {
		return mounted.IsMounted()
	}
	// Nodes without the optional interface are assumed to be mounted so that
	// lightweight test doubles still receive refresh calls.
	return true
}

func StyleRefreshNode(node any, layout, repaint bool) {
	if node == nil {
		return
	}
	if refreshNode, ok := node.(StylesRefreshNode); ok {
		refreshNode.RefreshNode(layout, repaint)
	}
}

func StyleWalkChildren(node any, reverse bool) []any {
	if walker, ok := node.(StylesChildWalker); ok {
		return walker.StyleChildren(reverse)
	}
	if walker, ok := node.(interface {
		WalkChildren(withSelf, reverse bool) []any
	}); ok {
		return walker.WalkChildren(false, reverse)
	}
	return nil
}

func StyleNotifyNodesUpdated(node any) {
	if node == nil || StyleNodeParent(node) == nil {
		return
	}
	if updater, ok := node.(StylesNodesUpdater); ok {
		updater.NodesUpdated()
	}
}

func StyleUpdatePointerShape(node any) {
	if node == nil {
		return
	}
	screen := node
	if provider, ok := node.(StylesScreenProvider); ok {
		screen = provider.Screen()
	}
	if screen == nil {
		return
	}
	if updater, ok := screen.(StylesPointerScreen); ok {
		updater.UpdatePointerShape()
	}
}

func StyleRefreshWidgetScrollbars(node any) {
	if refresher, ok := node.(StylesScrollbarRefresher); ok {
		refresher.RefreshScrollbars()
	}
}

func StyleRefreshScrollbarColors(node any) {
	if node == nil {
		return
	}
	widget, ok := node.(StylesScrollbarRefreshNode)
	if !ok {
		return
	}
	if widget.ShowHorizontalScrollbar() {
		widget.RefreshHorizontalScrollbar()
	}
	if widget.ShowVerticalScrollbar() {
		widget.RefreshVerticalScrollbar()
	}
}

// ---------------------------------------------------------------------------
// GenericProperty, IntegerProperty, BooleanProperty
// ---------------------------------------------------------------------------

// GenericProperty is a descriptor that abstracts away common machinery for
// style descriptors (Python's GenericProperty).
type GenericProperty struct {
	Name            string
	Default         any
	Layout          bool
	RefreshChildren bool
	// ValidateValue validates and normalizes a non-nil value. When nil the
	// value is used as-is.
	ValidateValue func(value any) (any, error)
}

// NewGenericProperty creates a GenericProperty.
func NewGenericProperty(name string, defaultValue any, options ...PropertyOption) *GenericProperty {
	config := ApplyPropertyOptions(options)
	return &GenericProperty{
		Name:            name,
		Default:         defaultValue,
		Layout:          config.Layout,
		RefreshChildren: config.RefreshChildren,
		ValidateValue: func(value any) (any, error) {
			return value, nil
		},
	}
}

// PropertyName returns the property name.
func (p *GenericProperty) PropertyName() string { return p.Name }

// Get returns the property value (Python's GenericProperty.__get__).
func (p *GenericProperty) Get(base *StylesBase) any {
	return base.getRuleOrDefault(p.Name, p.Default)
}

// GetProperty returns the property value.
func (p *GenericProperty) GetProperty(base *StylesBase) any { return p.Get(base) }

// Set validates and sets the property value (Python's GenericProperty.__set__).
func (p *GenericProperty) Set(base *StylesBase, value any) error {
	if value == nil {
		base.ClearRule(p.Name)
		base.Refresh(
			WithRefreshLayout(p.Layout),
			WithRefreshChildren(p.RefreshChildren),
		)
		return nil
	}
	newValue := value
	if p.ValidateValue != nil {
		validated, err := p.ValidateValue(value)
		if err != nil {
			return err
		}
		newValue = validated
	}
	if base.SetRule(p.Name, newValue) {
		base.Refresh(
			WithRefreshLayout(p.Layout),
			WithRefreshChildren(p.RefreshChildren),
		)
	}
	return nil
}

// SetProperty sets the property value.
func (p *GenericProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// IntegerProperty is a property that requires an int value (Python's
// IntegerProperty).
type IntegerProperty struct {
	GenericProperty
}

// NewIntegerProperty creates an IntegerProperty.
func NewIntegerProperty(name string, defaultValue int, options ...PropertyOption) *IntegerProperty {
	property := NewGenericProperty(name, defaultValue, options...)
	property.ValidateValue = func(value any) (any, error) {
		if number, ok := StyleAsIntValue(value); ok {
			return number, nil
		}
		return nil, txcsserrors.NewStyleValueError("Expected a number here, got " + StylePyRepr(value))
	}
	return &IntegerProperty{GenericProperty: *property}
}

// Get returns the integer value.
func (p *IntegerProperty) Get(base *StylesBase) int {
	value := p.GenericProperty.Get(base)
	if number, ok := StyleAsIntValue(value); ok {
		return number
	}
	if number, ok := StyleAsIntValue(p.Default); ok {
		return number
	}
	return 0
}

// GetProperty returns the integer value as any.
func (p *IntegerProperty) GetProperty(base *StylesBase) any { return p.Get(base) }

// Set sets the integer property.
func (p *IntegerProperty) Set(base *StylesBase, value any) error {
	return p.GenericProperty.Set(base, value)
}

// SetProperty sets the integer property.
func (p *IntegerProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// BooleanProperty is a property that requires a bool value (Python's
// BooleanProperty).
type BooleanProperty struct {
	GenericProperty
}

// NewBooleanProperty creates a BooleanProperty.
func NewBooleanProperty(name string, defaultValue bool, options ...PropertyOption) *BooleanProperty {
	property := NewGenericProperty(name, defaultValue, options...)
	property.ValidateValue = func(value any) (any, error) {
		return StyleTruthy(value), nil
	}
	return &BooleanProperty{GenericProperty: *property}
}

// Get returns the boolean value.
func (p *BooleanProperty) Get(base *StylesBase) bool {
	value := p.GenericProperty.Get(base)
	if boolean, ok := value.(bool); ok {
		return boolean
	}
	return StyleTruthy(value)
}

// GetProperty returns the boolean value as any.
func (p *BooleanProperty) GetProperty(base *StylesBase) any { return p.Get(base) }

// Set sets the boolean property.
func (p *BooleanProperty) Set(base *StylesBase, value any) error {
	return p.GenericProperty.Set(base, value)
}

// SetProperty sets the boolean property.
func (p *BooleanProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// ---------------------------------------------------------------------------
// ScalarProperty and ScalarListProperty
// ---------------------------------------------------------------------------

// defaultScalarUnits returns the default allowed scalar units (all units with
// CSS symbols, matching Python's {*UNIT_SYMBOL}).
func defaultScalarUnits() []txcssscalar.Unit {
	return []txcssscalar.Unit{
		txcssscalar.UnitCells,
		txcssscalar.UnitFraction,
		txcssscalar.UnitPercent,
		txcssscalar.UnitWidth,
		txcssscalar.UnitHeight,
		txcssscalar.UnitViewWidth,
		txcssscalar.UnitViewHeight,
	}
}

// ScalarPropertyOption configures a ScalarProperty.
type ScalarPropertyOption func(*ScalarProperty)

// WithScalarUnits sets the units accepted by a ScalarProperty. Passing no
// units restores the default (all symbol units).
func WithScalarUnits(units ...txcssscalar.Unit) ScalarPropertyOption {
	return func(p *ScalarProperty) { p.Units = append([]txcssscalar.Unit(nil), units...) }
}

// WithScalarAllowAuto sets whether the "auto" unit is permitted.
func WithScalarAllowAuto(allow bool) ScalarPropertyOption {
	return func(p *ScalarProperty) { p.AllowAuto = allow }
}

// ScalarProperty is a descriptor for scalar properties (Python's
// ScalarProperty).
type ScalarProperty struct {
	Name        string
	Units       []txcssscalar.Unit
	PercentUnit txcssscalar.Unit
	AllowAuto   bool
}

// NewScalarProperty creates a ScalarProperty.
func NewScalarProperty(name string, percentUnit txcssscalar.Unit, options ...ScalarPropertyOption) *ScalarProperty {
	property := &ScalarProperty{
		Name:        name,
		PercentUnit: percentUnit,
		AllowAuto:   true,
	}
	for _, option := range options {
		if option != nil {
			option(property)
		}
	}
	return property
}

func (p *ScalarProperty) allowedUnits() []txcssscalar.Unit {
	if len(p.Units) == 0 {
		return defaultScalarUnits()
	}
	return p.Units
}

func (p *ScalarProperty) allows(unit txcssscalar.Unit) bool {
	for _, allowed := range p.allowedUnits() {
		if allowed == unit {
			return true
		}
	}
	return false
}

// PropertyName returns the property name.
func (p *ScalarProperty) PropertyName() string { return p.Name }

func (p *ScalarProperty) scalarValue(base *StylesBase) (txcssscalar.Scalar, bool) {
	raw, ok := base.RawRule(p.Name)
	if !ok || raw == nil {
		return txcssscalar.Scalar{}, false
	}
	switch value := raw.(type) {
	case txcssscalar.Scalar:
		return value, true
	case *txcssscalar.Scalar:
		if value != nil {
			return *value, true
		}
	}
	return txcssscalar.Scalar{}, false
}

// Get returns the scalar value, or nil when unset (Python's
// ScalarProperty.__get__ returns None when unset).
func (p *ScalarProperty) Get(base *StylesBase) *txcssscalar.Scalar {
	value, ok := p.scalarValue(base)
	if !ok {
		return nil
	}
	return &value
}

// GetProperty returns the raw Scalar value or nil.
func (p *ScalarProperty) GetProperty(base *StylesBase) any {
	value, ok := p.scalarValue(base)
	if !ok {
		return nil
	}
	return value
}

// Set sets the scalar property (Python's ScalarProperty.__set__).
func (p *ScalarProperty) Set(base *StylesBase, value any) error {
	if value == nil {
		base.ClearRule(p.Name)
		base.Refresh(WithRefreshLayout(true))
		return nil
	}

	var newValue txcssscalar.Scalar
	switch typed := value.(type) {
	case txcssscalar.Scalar:
		newValue = typed
	case *txcssscalar.Scalar:
		if typed == nil {
			return txcsserrors.NewStyleValueError("expected float, int, Scalar, or None")
		}
		newValue = *typed
	default:
		if number, ok := StyleAsNumber(value); ok {
			newValue = txcssscalar.Scalar{Value: number, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitWidth}
		} else if text, ok := StyleAsString(value); ok {
			parsed, err := txcssscalar.ParseScalar(text)
			if err != nil {
				return txcsserrors.NewStyleValueError("unable to parse scalar from " + StylePyRepr(text))
			}
			newValue = parsed
		} else {
			return txcsserrors.NewStyleValueError("expected float, int, Scalar, or None")
		}
	}

	if newValue.Unit == txcssscalar.UnitAuto && !p.AllowAuto {
		return txcsserrors.NewStyleValueError("'auto' not allowed here")
	}

	if newValue.Unit != txcssscalar.UnitAuto {
		if !p.allows(newValue.Unit) {
			symbols := make([]string, 0, len(p.allowedUnits()))
			for _, unit := range p.allowedUnits() {
				symbols = append(symbols, unit.Symbol())
			}
			return txcsserrors.NewStyleValueError(
				p.Name + " units must be one of " + txcsstokenizer.CssFriendlyList(symbols, "or"),
			)
		}
		if newValue.IsPercent() {
			newValue = txcssscalar.Scalar{Value: float64(newValue.Value), Unit: p.PercentUnit, PercentUnit: txcssscalar.UnitWidth}
		}
	}

	if base.SetRule(p.Name, newValue) {
		base.Refresh(WithRefreshLayout(true))
	}
	return nil
}

// SetProperty sets the scalar property.
func (p *ScalarProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// ScalarListProperty is a descriptor for lists of scalars (Python's
// ScalarListProperty).
type ScalarListProperty struct {
	Name            string
	PercentUnit     txcssscalar.Unit
	RefreshChildren bool
}

// NewScalarListProperty creates a ScalarListProperty.
func NewScalarListProperty(name string, percentUnit txcssscalar.Unit, options ...PropertyOption) *ScalarListProperty {
	config := ApplyPropertyOptions(options)
	return &ScalarListProperty{
		Name:            name,
		PercentUnit:     percentUnit,
		RefreshChildren: config.RefreshChildren,
	}
}

// PropertyName returns the property name.
func (p *ScalarListProperty) PropertyName() string { return p.Name }

func (p *ScalarListProperty) getValues(base *StylesBase) ([]txcssscalar.Scalar, bool) {
	raw, ok := base.RawRule(p.Name)
	if !ok || raw == nil {
		return nil, false
	}
	switch values := raw.(type) {
	case []txcssscalar.Scalar:
		return append([]txcssscalar.Scalar{}, values...), true
	case *[]txcssscalar.Scalar:
		if values != nil {
			return append([]txcssscalar.Scalar{}, (*values)...), true
		}
	case [1]txcssscalar.Scalar:
		return []txcssscalar.Scalar{values[0]}, true
	}
	if items, ok := styleSliceValues(raw); ok {
		result := make([]txcssscalar.Scalar, 0, len(items))
		for _, item := range items {
			switch scalar := item.(type) {
			case txcssscalar.Scalar:
				result = append(result, scalar)
			case *txcssscalar.Scalar:
				if scalar != nil {
					result = append(result, *scalar)
				}
			}
		}
		return result, true
	}
	return nil, false
}

// Get returns the scalars, or nil when unset.
func (p *ScalarListProperty) Get(base *StylesBase) []txcssscalar.Scalar {
	values, ok := p.getValues(base)
	if !ok {
		return nil
	}
	return values
}

// GetProperty returns the scalars as []Scalar, or nil.
func (p *ScalarListProperty) GetProperty(base *StylesBase) any {
	values, ok := p.getValues(base)
	if !ok {
		return nil
	}
	return values
}

// Set sets the list of scalars (Python's ScalarListProperty.__set__).
func (p *ScalarListProperty) Set(base *StylesBase, value any) error {
	if value == nil {
		base.ClearRule(p.Name)
		base.Refresh(WithRefreshLayout(true), WithRefreshChildren(p.RefreshChildren))
		return nil
	}

	var rawValues []any
	if text, ok := StyleAsString(value); ok {
		fields := strings.Fields(text)
		rawValues = make([]any, len(fields))
		for index, field := range fields {
			rawValues[index] = field
		}
	} else if items, ok := styleSliceValues(value); ok {
		rawValues = items
	} else {
		// A single Scalar or number is not iterable in Python either; treat as
		// an error.
		return txcsserrors.NewStyleValueError("expected a string or iterable of scalars")
	}

	scalars := make([]txcssscalar.Scalar, 0, len(rawValues))
	for _, rawValue := range rawValues {
		switch typed := rawValue.(type) {
		case txcssscalar.Scalar:
			scalars = append(scalars, typed)
		case *txcssscalar.Scalar:
			if typed == nil {
				return txcsserrors.NewStyleValueError("expected float, int, Scalar, or str")
			}
			scalars = append(scalars, *typed)
		default:
			if number, ok := StyleAsNumber(rawValue); ok {
				scalars = append(scalars, txcssscalar.ScalarFromNumber(number))
			} else if text, ok := StyleAsString(rawValue); ok {
				parsed, err := txcssscalar.ParseScalar(text, p.PercentUnit)
				if err != nil {
					return err
				}
				scalars = append(scalars, parsed)
			} else {
				return txcsserrors.NewStyleValueError("expected float, int, Scalar, or str")
			}
		}
	}

	if base.SetRule(p.Name, scalars) {
		base.Refresh(WithRefreshLayout(true), WithRefreshChildren(p.RefreshChildren))
	}
	return nil
}

// SetProperty sets the list of scalars.
func (p *ScalarListProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// ---------------------------------------------------------------------------
// Borders and outlines
// ---------------------------------------------------------------------------

// BorderSpec is a border or outline edge definition whose color may be a
// Color or a color string (Python's tuple[EdgeType, str | Color]).
type BorderSpec struct {
	Edge  txcsstypes.EdgeType
	Color any
}

// styleNormalizeEdgeType maps "none" and "hidden" to the empty edge type
// (Python's _border.normalize_border_value).
func styleNormalizeEdgeType(edge txcsstypes.EdgeType) txcsstypes.EdgeType {
	if edge == txcsstypes.EdgeTypeNone || edge == txcsstypes.EdgeTypeHidden {
		return txcsstypes.EdgeTypeEmpty
	}
	return edge
}

// styleSplitBorderValue unpacks a single border definition (EdgeStyle,
// BorderSpec, or a 2-element pair) into an edge and raw color.
func StyleSplitBorderValue(value any) (txcsstypes.EdgeType, any, error) {
	switch typed := value.(type) {
	case txcsstypes.EdgeStyle:
		return typed.Edge, typed.Color, nil
	case *txcsstypes.EdgeStyle:
		if typed == nil {
			return "", nil, txcsserrors.NewStyleTypeError("'NoneType' object is not subscriptable")
		}
		return typed.Edge, typed.Color, nil
	case BorderSpec:
		return typed.Edge, typed.Color, nil
	case *BorderSpec:
		if typed == nil {
			return "", nil, txcsserrors.NewStyleTypeError("'NoneType' object is not subscriptable")
		}
		return typed.Edge, typed.Color, nil
	case [2]any:
		edge, ok := StyleAsString(typed[0])
		if !ok {
			return "", nil, txcsserrors.NewStyleValueError("edge type must be a string")
		}
		return txcsstypes.EdgeType(edge), typed[1], nil
	case [2]string:
		return txcsstypes.EdgeType(typed[0]), typed[1], nil
	}
	if text, ok := StyleAsString(value); ok {
		runes := []rune(text)
		switch len(runes) {
		case 0, 1:
			return "", nil, fmt.Errorf("not enough values to unpack (expected 2, got %d)", len(runes))
		case 2:
			return txcsstypes.EdgeType(runes[0]), string(runes[1]), nil
		default:
			return "", nil, fmt.Errorf("too many values to unpack (expected 2)")
		}
	}
	if items, ok := styleSliceValues(value); ok {
		switch len(items) {
		case 0, 1:
			return "", nil, fmt.Errorf("not enough values to unpack (expected 2, got %d)", len(items))
		case 2:
			edge, ok := StyleAsString(items[0])
			if !ok {
				return "", nil, txcsserrors.NewStyleValueError("edge type must be a string")
			}
			return txcsstypes.EdgeType(edge), items[1], nil
		default:
			return "", nil, fmt.Errorf("too many values to unpack (expected 2)")
		}
	}
	return "", nil, fmt.Errorf("cannot unpack %s object", StylePyStr(value))
}

// styleParseBorderColor converts the raw color component of a border
// definition to a Color, wrapping color parse errors in StyleValueError.
func StyleParseBorderColor(color any) (txcolor.Color, error) {
	switch typed := color.(type) {
	case txcolor.Color:
		return typed, nil
	case *txcolor.Color:
		if typed == nil {
			return txcolor.Color{}, txcsserrors.NewStyleValueError("Invalid color value None")
		}
		return *typed, nil
	default:
		if text, ok := StyleAsString(color); ok {
			parsed, err := txcolor.ParseColor(text)
			if err != nil {
				return txcolor.Color{}, txcsserrors.NewStyleValueError(err.Error())
			}
			return parsed, nil
		}
		return txcolor.Color{}, txcsserrors.NewStyleValueError("Invalid color value " + StylePyStr(color))
	}
}

// styleNormalizeBorderValue normalizes a single border definition: it unpacks
// the edge and color, normalizes the edge type and parses the color.
func StyleNormalizeBorderValue(value any) (txcsstypes.EdgeStyle, error) {
	edge, color, err := StyleSplitBorderValue(value)
	if err != nil {
		return txcsstypes.EdgeStyle{}, err
	}
	parsedColor, err := StyleParseBorderColor(color)
	if err != nil {
		return txcsstypes.EdgeStyle{}, err
	}
	return txcsstypes.EdgeStyle{Edge: styleNormalizeEdgeType(edge), Color: parsedColor}, nil
}

// styleAsEdgeStyle converts a stored rule value to an EdgeStyle without
// normalizing (used by getters and CSS rendering).
func StyleAsEdgeStyle(value any) (txcsstypes.EdgeStyle, bool) {
	switch typed := value.(type) {
	case txcsstypes.EdgeStyle:
		return typed, true
	case *txcsstypes.EdgeStyle:
		if typed != nil {
			return *typed, true
		}
	case BorderSpec:
		if color, ok := typed.Color.(txcolor.Color); ok {
			return txcsstypes.EdgeStyle{Edge: typed.Edge, Color: color}, true
		}
		if text, ok := StyleAsString(typed.Color); ok {
			if color, err := txcolor.ParseColor(text); err == nil {
				return txcsstypes.EdgeStyle{Edge: typed.Edge, Color: color}, true
			}
		}
	}
	if text, ok := StyleAsString(value); ok {
		_ = text
	}
	if edge, color, err := StyleSplitBorderValue(value); err == nil {
		switch typedColor := color.(type) {
		case txcolor.Color:
			return txcsstypes.EdgeStyle{Edge: edge, Color: typedColor}, true
		case *txcolor.Color:
			if typedColor != nil {
				return txcsstypes.EdgeStyle{Edge: edge, Color: *typedColor}, true
			}
		default:
			if text, ok := StyleAsString(color); ok {
				if parsed, err := txcolor.ParseColor(text); err == nil {
					return txcsstypes.EdgeStyle{Edge: edge, Color: parsed}, true
				}
			}
		}
	}
	return txcsstypes.EdgeStyle{}, false
}

// Edges stores the edges for a border or outline (Python's Edges NamedTuple).
type Edges struct {
	Top    txcsstypes.EdgeStyle
	Right  txcsstypes.EdgeStyle
	Bottom txcsstypes.EdgeStyle
	Left   txcsstypes.EdgeStyle
}

// Bool returns the truth value of the edges: true when any edge type is set
// (Python's Edges.__bool__).
func (e Edges) Bool() bool {
	return e.Top.Edge != "" || e.Right.Edge != "" || e.Bottom.Edge != "" || e.Left.Edge != ""
}

// IsZero is the negation of Bool.
func (e Edges) IsZero() bool { return !e.Bool() }

// Spacing returns the spacing created by the edges (Python's Edges.spacing).
func (e Edges) Spacing() txgeom.Spacing {
	spacing := txgeom.Spacing{}
	if e.Top.Edge != "" {
		spacing.Top = 1
	}
	if e.Right.Edge != "" {
		spacing.Right = 1
	}
	if e.Bottom.Edge != "" {
		spacing.Bottom = 1
	}
	if e.Left.Edge != "" {
		spacing.Left = 1
	}
	return spacing
}

// defaultBoxColor is the default color for border and outline edges
// (Color(0, 255, 0)).
var DefaultBoxColor = txcolor.NewColor(0, 255, 0)

// BoxProperty is a descriptor for a single border or outline edge (Python's
// BoxProperty).
type BoxProperty struct {
	Name         string
	DefaultColor txcolor.Color
	Kind         string
	Edge         string
}

// NewBoxProperty creates a BoxProperty for a rule name such as "border_top".
func NewBoxProperty(name string, defaultColor txcolor.Color) *BoxProperty {
	kind, edge, _ := strings.Cut(name, "_")
	return &BoxProperty{Name: name, DefaultColor: defaultColor, Kind: kind, Edge: edge}
}

// PropertyName returns the property name (e.g. "border_top").
func (p *BoxProperty) PropertyName() string { return p.Name }

// Get returns the edge type and color (Python's BoxProperty.__get__).
func (p *BoxProperty) Get(base *StylesBase) txcsstypes.EdgeStyle {
	raw, ok := base.RawRule(p.Name)
	if !ok || raw == nil {
		return txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: p.DefaultColor}
	}
	if value, ok := StyleAsEdgeStyle(raw); ok {
		return value
	}
	return txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: p.DefaultColor}
}

// GetProperty returns the EdgeStyle value.
func (p *BoxProperty) GetProperty(base *StylesBase) any { return p.Get(base) }

// Set sets the box property (Python's BoxProperty.__set__).
func (p *BoxProperty) Set(base *StylesBase, border any) error {
	if border == nil {
		if base.ClearRule(p.Name) {
			base.Refresh(WithRefreshLayout(true))
		}
		return nil
	}
	if text, ok := StyleAsString(border); ok && text == cssNone {
		raw, ok := base.RawRule(p.Name)
		if !ok || raw == nil {
			return txcsserrors.NewStyleTypeError("'NoneType' object is not subscriptable")
		}
		current, ok := StyleAsEdgeStyle(raw)
		if !ok {
			return txcsserrors.NewStyleTypeError("'NoneType' object is not subscriptable")
		}
		base.SetRule(p.Name, txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: current.Color})
		return nil
	}

	newValue, err := StyleNormalizeBorderValue(border)
	if err != nil {
		return err
	}

	currentRaw, _ := base.RawRule(p.Name)
	hasEdge := false
	if currentRaw != nil {
		if current, ok := StyleAsEdgeStyle(currentRaw); ok {
			hasEdge = current.Edge != ""
		}
	}
	newEdge := newValue.Edge != ""
	if base.SetRule(p.Name, newValue) {
		base.Refresh(WithRefreshLayout(hasEdge != newEdge))
	}
	return nil
}

// SetProperty sets the box property.
func (p *BoxProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// BorderProperty is a descriptor for full borders and outlines (Python's
// BorderProperty).
type BorderProperty struct {
	Name   string
	Layout bool
}

// NewBorderProperty creates a BorderProperty for "border" or "outline".
func NewBorderProperty(name string, layout bool) *BorderProperty {
	return &BorderProperty{Name: name, Layout: layout}
}

// PropertyName returns the property name.
func (p *BorderProperty) PropertyName() string { return p.Name }

func (p *BorderProperty) boxPropertyName(edge string) string {
	return p.Name + "_" + edge
}

func (p *BorderProperty) boxGet(base *StylesBase, edge string) txcsstypes.EdgeStyle {
	raw, ok := base.RawRule(p.boxPropertyName(edge))
	if !ok || raw == nil {
		return txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: DefaultBoxColor}
	}
	if value, ok := StyleAsEdgeStyle(raw); ok {
		return value
	}
	return txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: DefaultBoxColor}
}

// Get returns the Edges for this border/outline (Python's BorderProperty.__get__).
func (p *BorderProperty) Get(base *StylesBase) Edges {
	return Edges{
		Top:    p.boxGet(base, "top"),
		Right:  p.boxGet(base, cssRight),
		Bottom: p.boxGet(base, cssBottom),
		Left:   p.boxGet(base, cssLeft),
	}
}

// GetProperty returns the Edges value.
func (p *BorderProperty) GetProperty(base *StylesBase) any { return p.Get(base) }

func (p *BorderProperty) setEdge(base *StylesBase, edge string, spec txcsstypes.EdgeStyle) error {
	box := NewBoxProperty(p.boxPropertyName(edge), DefaultBoxColor)
	return box.Set(base, spec)
}

// Set sets the border or outline (Python's BorderProperty.__set__).
func (p *BorderProperty) Set(base *StylesBase, border any) error {
	oldSpacing := p.Get(base).Spacing()
	checkRefresh := func() {
		if !p.Layout {
			base.Refresh()
			return
		}
		layout := p.Get(base).Spacing() != oldSpacing
		base.Refresh(WithRefreshLayout(layout))
	}

	if border == nil {
		p.clearBorderEdges(base)
		checkRefresh()
		return nil
	}

	if text, ok := StyleAsString(border); ok && text == cssNone {
		if err := p.clearBorderEdgeColors(base); err != nil {
			return err
		}
		checkRefresh()
		return nil
	}

	// A single border pair can be passed as EdgeStyle, BorderSpec, or a
	// 2-element pair whose first element is an edge type string.
	isSingle, items, parseErr := parseBorderValue(border)
	if parseErr != nil {
		return parseErr
	}
	if isSingle {
		normalized, err := StyleNormalizeBorderValue(items[0])
		if err != nil {
			return err
		}
		if err := p.applyBorderEdges(base, []txcsstypes.EdgeStyle{normalized}); err != nil {
			return err
		}
		checkRefresh()
		return nil
	}

	normalized := make([]txcsstypes.EdgeStyle, len(items))
	for index, item := range items {
		value, err := StyleNormalizeBorderValue(item)
		if err != nil {
			return err
		}
		normalized[index] = value
	}
	if err := p.applyBorderEdges(base, normalized); err != nil {
		return err
	}
	checkRefresh()
	return nil
}

// clearBorderEdges removes the border/outline rules for every edge.
func (p *BorderProperty) clearBorderEdges(base *StylesBase) {
	for _, edge := range []string{"top", cssRight, cssBottom, cssLeft} {
		base.ClearRule(p.boxPropertyName(edge))
	}
}

// clearBorderEdgeColors sets the edge type of every border/outline edge to the
// empty edge type while keeping its colour.
func (p *BorderProperty) clearBorderEdgeColors(base *StylesBase) error {
	for _, edge := range []string{"top", cssRight, cssBottom, cssLeft} {
		name := p.boxPropertyName(edge)
		raw, ok := base.RawRule(name)
		if !ok || raw == nil {
			return txcsserrors.NewStyleTypeError("'NoneType' object is not subscriptable")
		}
		current, ok := StyleAsEdgeStyle(raw)
		if !ok {
			return txcsserrors.NewStyleTypeError("'NoneType' object is not subscriptable")
		}
		base.SetRule(name, txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeEmpty, Color: current.Color})
	}
	return nil
}

// applyBorderEdges sets the normalized edge styles on the border or outline
// edges according to the number of values supplied.
func (p *BorderProperty) applyBorderEdges(base *StylesBase, normalized []txcsstypes.EdgeStyle) error {
	switch len(normalized) {
	case 1:
		for _, edge := range []string{"top", cssRight, cssBottom, cssLeft} {
			if err := p.setEdge(base, edge, normalized[0]); err != nil {
				return err
			}
		}
	case 2:
		top, right := normalized[0], normalized[len(normalized)-1]
		if err := p.setEdge(base, "top", top); err != nil {
			return err
		}
		if err := p.setEdge(base, cssBottom, top); err != nil {
			return err
		}
		if err := p.setEdge(base, cssRight, right); err != nil {
			return err
		}
		if err := p.setEdge(base, cssLeft, right); err != nil {
			return err
		}
	case 4:
		edges := []string{"top", cssRight, cssBottom, cssLeft}
		for index, edge := range edges {
			if err := p.setEdge(base, edge, normalized[index]); err != nil {
				return err
			}
		}
	default:
		return txcsserrors.NewStyleValueError("expected 1, 2, or 4 values")
	}
	return nil
}

// parseBorderValue interprets the border argument as either a single border
// specification (isSingle true) or a list of 1, 2, or 4 per-edge values.
func parseBorderValue(border any) (bool, []any, error) {
	switch typed := border.(type) {
	case txcsstypes.EdgeStyle, *txcsstypes.EdgeStyle, BorderSpec, *BorderSpec:
		return true, []any{border}, nil
	case [2]any:
		if _, ok := StyleAsString(typed[0]); ok {
			return true, []any{border}, nil
		}
		return false, []any{typed[0], typed[1]}, nil
	case [2]string:
		return true, []any{border}, nil
	default:
		if _, ok := StyleAsString(border); ok {
			return false, nil, txcsserrors.NewStyleValueError("expected 1, 2, or 4 values")
		}
		items, ok := styleSliceValues(border)
		if !ok {
			return false, nil, txcsserrors.NewStyleValueError("expected 1, 2, or 4 values")
		}
		// A two-element slice whose first element is an edge type string
		// represents a single (edge, color) border pair (the Go equivalent of
		// Python's tuple), rather than two per-edge border specifications.
		if len(items) == 2 {
			if _, firstString := StyleAsString(items[0]); firstString {
				return true, []any{border}, nil
			}
			return false, items, nil
		}
		return false, items, nil
	}
}

// SetProperty sets the border or outline.
func (p *BorderProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// ---------------------------------------------------------------------------
// KeylineProperty
// ---------------------------------------------------------------------------

// KeylineProperty is a descriptor for the keyline property (Python's
// KeylineProperty).
type KeylineProperty struct {
	Name string
}

// NewKeylineProperty creates a KeylineProperty (bound to "keyline").
func NewKeylineProperty() *KeylineProperty {
	return &KeylineProperty{Name: cssKeyline}
}

// PropertyName returns the property name.
func (p *KeylineProperty) PropertyName() string {
	if p.Name == "" {
		return cssKeyline
	}
	return p.Name
}

// Get returns the keyline edge and color (Python's KeylineProperty.__get__).
func (p *KeylineProperty) Get(base *StylesBase) txcsstypes.EdgeStyle {
	raw, ok := base.RawRule(p.PropertyName())
	if !ok || raw == nil {
		return txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeNone, Color: txcolor.Transparent}
	}
	if value, ok := StyleAsEdgeStyle(raw); ok {
		return value
	}
	return txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeTypeNone, Color: txcolor.Transparent}
}

// GetProperty returns the keyline EdgeStyle.
func (p *KeylineProperty) GetProperty(base *StylesBase) any { return p.Get(base) }

// Set sets the keyline property (Python's KeylineProperty.__set__).
func (p *KeylineProperty) Set(base *StylesBase, keyline any) error {
	if keyline == nil {
		if base.ClearRule(p.PropertyName()) {
			base.Refresh(WithRefreshLayout(true))
		}
		return nil
	}
	edge, color, err := StyleSplitBorderValue(keyline)
	if err != nil {
		return err
	}
	parsedColor, err := StyleParseBorderColor(color)
	if err != nil {
		return err
	}
	if base.SetRule(p.PropertyName(), txcsstypes.EdgeStyle{Edge: edge, Color: parsedColor}) {
		base.Refresh(WithRefreshLayout(true))
	}
	return nil
}

// SetProperty sets the keyline property.
func (p *KeylineProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// ---------------------------------------------------------------------------
// SpacingProperty
// ---------------------------------------------------------------------------

// SpacingProperty is a descriptor for spacing properties such as padding and
// margin (Python's SpacingProperty).
type SpacingProperty struct {
	Name string
}

// NewSpacingProperty creates a SpacingProperty.
func NewSpacingProperty(name string) *SpacingProperty {
	return &SpacingProperty{Name: name}
}

// PropertyName returns the property name.
func (p *SpacingProperty) PropertyName() string { return p.Name }

func (p *SpacingProperty) spacingValue(base *StylesBase) (txgeom.Spacing, bool) {
	raw, ok := base.RawRule(p.Name)
	if !ok || raw == nil {
		return txgeom.NullSpacing, false
	}
	switch value := raw.(type) {
	case txgeom.Spacing:
		return value, true
	case *txgeom.Spacing:
		if value != nil {
			return *value, true
		}
	}
	if numbers, ok := styleSpacingNumbers(raw); ok {
		spacing, err := txgeom.SpacingUnpack(numbers...)
		if err == nil {
			return spacing, true
		}
	}
	return txgeom.NullSpacing, false
}

// Get returns the Spacing (NullSpacing when unset).
func (p *SpacingProperty) Get(base *StylesBase) txgeom.Spacing {
	value, ok := p.spacingValue(base)
	if !ok {
		return txgeom.NullSpacing
	}
	return value
}

// GetProperty returns the Spacing value.
func (p *SpacingProperty) GetProperty(base *StylesBase) any { return p.Get(base) }

// styleSpacingNumbers extracts the integer dimensions from a spacing-like
// value (int, slice or array of ints).
func styleSpacingNumbers(value any) ([]int, bool) {
	if number, ok := StyleAsIntValue(value); ok {
		return []int{number}, true
	}
	items, ok := styleSliceValues(value)
	if !ok {
		return nil, false
	}
	numbers := make([]int, len(items))
	for index, item := range items {
		number, ok := StyleAsIntValue(item)
		if !ok {
			return nil, false
		}
		numbers[index] = number
	}
	return numbers, true
}

// Set sets the spacing property (Python's SpacingProperty.__set__).
func (p *SpacingProperty) Set(base *StylesBase, value any) error {
	if value == nil {
		if base.ClearRule(p.Name) {
			base.Refresh(WithRefreshLayout(true))
		}
		return nil
	}
	var spacing txgeom.Spacing
	switch typed := value.(type) {
	case txgeom.Spacing:
		spacing = typed
	case *txgeom.Spacing:
		if typed == nil {
			return txcsserrors.NewStyleValueError("1, 2 or 4 integers required for spacing properties; 0 given")
		}
		spacing = *typed
	default:
		numbers, ok := styleSpacingNumbers(value)
		if !ok {
			return txcsserrors.NewStyleValueError("1, 2 or 4 integers required for spacing properties; 0 given")
		}
		unpacked, err := txgeom.SpacingUnpack(numbers...)
		if err != nil {
			return txcsserrors.NewStyleValueError(err.Error())
		}
		spacing = unpacked
	}
	if base.SetRule(p.Name, spacing) {
		base.Refresh(WithRefreshLayout(true))
	}
	return nil
}

// SetProperty sets the spacing property.
func (p *SpacingProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// ---------------------------------------------------------------------------
// DockProperty and SplitProperty
// ---------------------------------------------------------------------------

// DockProperty is a descriptor for the dock property (Python's DockProperty).
type DockProperty struct{}

// NewDockProperty creates a DockProperty.
func NewDockProperty() *DockProperty { return &DockProperty{} }

// PropertyName returns the property name.
func (p *DockProperty) PropertyName() string { return "dock" }

// Get returns the dock edge, or "none" when unset.
func (p *DockProperty) Get(base *StylesBase) txcsstypes.DockEdge {
	value := base.getRuleOrDefault("dock", cssNone)
	if text, ok := StyleAsString(value); ok {
		return txcsstypes.DockEdge(text)
	}
	return txcsstypes.DockEdgeNone
}

// GetProperty returns the dock edge as a string.
func (p *DockProperty) GetProperty(base *StylesBase) any { return string(p.Get(base)) }

// Set sets the dock property.
func (p *DockProperty) Set(base *StylesBase, value any) error {
	return styleSetDockLike(base, "dock", value)
}

// SetProperty sets the dock property.
func (p *DockProperty) SetProperty(base *StylesBase, value any) error { return p.Set(base, value) }

// SplitProperty is a descriptor for the split property (Python's
// SplitProperty).
type SplitProperty struct{}

// NewSplitProperty creates a SplitProperty.
func NewSplitProperty() *SplitProperty { return &SplitProperty{} }

// PropertyName returns the property name.
func (p *SplitProperty) PropertyName() string { return "split" }

// Get returns the split edge, or "none" when unset.
func (p *SplitProperty) Get(base *StylesBase) txcsstypes.DockEdge {
	value := base.getRuleOrDefault("split", cssNone)
	if text, ok := StyleAsString(value); ok {
		return txcsstypes.DockEdge(text)
	}
	return txcsstypes.DockEdgeNone
}

// GetProperty returns the split edge as a string.
func (p *SplitProperty) GetProperty(base *StylesBase) any { return string(p.Get(base)) }

// Set sets the split property.
func (p *SplitProperty) Set(base *StylesBase, value any) error {
	return styleSetDockLike(base, "split", value)
}

// SetProperty sets the split property.
func (p *SplitProperty) SetProperty(base *StylesBase, value any) error { return p.Set(base, value) }

func styleSetDockLike(base *StylesBase, name string, value any) error {
	if value == nil {
		if base.SetRule(name, nil) {
			base.Refresh(WithRefreshLayout(true))
		}
		return nil
	}
	text, ok := StyleAsString(value)
	if !ok {
		return txcsserrors.NewStyleTypeError(name + " must be a str")
	}
	if base.SetRule(name, text) {
		base.Refresh(WithRefreshLayout(true))
	}
	return nil
}

// ---------------------------------------------------------------------------
// LayoutProperty
// ---------------------------------------------------------------------------

// StyleLayout is the subset of a layout object used by the layout style
// property: its name (Python's Layout.name).
type StyleLayout interface {
	LayoutName() string
}

// namedLayout is a lightweight layout placeholder used until the layouts port
// registers real layout factories.
type NamedLayout struct {
	Name string
}

func (l NamedLayout) LayoutName() string { return l.Name }
func (l NamedLayout) String() string     { return "<" + l.Name + ">" }

var (
	layoutFactoriesMu sync.RWMutex
	layoutFactories   = map[string]func() any{
		"horizontal": func() any { return NamedLayout{Name: "horizontal"} },
		"grid":       func() any { return NamedLayout{Name: "grid"} },
		"vertical":   func() any { return NamedLayout{Name: "vertical"} },
		"stream":     func() any { return NamedLayout{Name: "stream"} },
	}
)

// RegisterLayoutFactory registers a factory used by GetStyleLayout to create a
// layout object (the port of textual.layouts.factory.LAYOUT_MAP).
func RegisterLayoutFactory(name string, factory func() any) {
	layoutFactoriesMu.Lock()
	defer layoutFactoriesMu.Unlock()
	if factory == nil {
		delete(layoutFactories, name)
		return
	}
	layoutFactories[name] = factory
}

// GetStyleLayout returns a layout object for the given name (Python's
// get_layout). It returns an error when the layout is not registered.
func GetStyleLayout(name string) (any, error) {
	layoutFactoriesMu.RLock()
	factory := layoutFactories[name]
	layoutFactoriesMu.RUnlock()
	if factory == nil {
		return nil, fmt.Errorf("no layout called %s, valid layouts", txcssscalar.ScalarPyReprString(name))
	}
	return factory(), nil
}

// styleLayoutName extracts the layout name from a layout object.
func StyleLayoutName(layout any) string {
	if layout == nil {
		return ""
	}
	if text, ok := StyleAsString(layout); ok {
		return text
	}
	if named, ok := layout.(StyleLayout); ok {
		return named.LayoutName()
	}
	if named, ok := layout.(interface{ Name() string }); ok {
		return named.Name()
	}
	value := reflect.ValueOf(layout)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return ""
		}
		value = value.Elem()
	}
	if value.Kind() == reflect.Struct {
		if field := value.FieldByName("Name"); field.IsValid() && field.Kind() == reflect.String {
			return field.String()
		}
		if method := value.MethodByName("LayoutName"); method.IsValid() {
			if results := method.Call(nil); len(results) == 1 && results[0].Kind() == reflect.String {
				return results[0].String()
			}
		}
	}
	return ""
}

// LayoutProperty is a descriptor for the layout property (Python's
// LayoutProperty).
type LayoutProperty struct {
	Name string
}

// NewLayoutProperty creates a LayoutProperty bound to "layout".
func NewLayoutProperty() *LayoutProperty { return &LayoutProperty{Name: cssLayout} }

// PropertyName returns the property name.
func (p *LayoutProperty) PropertyName() string {
	if p.Name == "" {
		return cssLayout
	}
	return p.Name
}

// Get returns the layout object, or nil when unset.
func (p *LayoutProperty) Get(base *StylesBase) any {
	value := base.getRuleOrDefault(p.PropertyName(), nil)
	return value
}

// GetProperty returns the layout object.
func (p *LayoutProperty) GetProperty(base *StylesBase) any { return p.Get(base) }

// Set sets the layout property (Python's LayoutProperty.__set__).
func (p *LayoutProperty) Set(base *StylesBase, value any) error {
	if value == nil {
		if base.ClearRule(p.PropertyName()) {
			base.Refresh(WithRefreshLayout(true), WithRefreshChildren(true))
		}
		return nil
	}

	var name string
	if text, ok := StyleAsString(value); ok {
		name = text
	} else {
		name = StyleLayoutName(value)
		if name == "" {
			return txcsserrors.NewStyleValueError(fmt.Sprintf("no layout called %s, valid layouts", StylePyRepr(value)))
		}
	}

	current := base.GetRule(p.PropertyName())
	if current != nil && StyleLayoutName(current) == name {
		return nil
	}

	layout, err := GetStyleLayout(name)
	if err != nil {
		return txcsserrors.NewStyleValueError(err.Error())
	}
	if base.SetRule(p.PropertyName(), layout) {
		base.Refresh(WithRefreshLayout(true), WithRefreshChildren(true))
	}
	return nil
}

// SetProperty sets the layout property.
func (p *LayoutProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// ---------------------------------------------------------------------------
// OffsetProperty
// ---------------------------------------------------------------------------

// OffsetProperty is a descriptor for the offset property (Python's
// OffsetProperty).
type OffsetProperty struct {
	Name string
}

// NewOffsetProperty creates an OffsetProperty bound to "offset".
func NewOffsetProperty() *OffsetProperty { return &OffsetProperty{Name: cssOffset} }

// PropertyName returns the property name.
func (p *OffsetProperty) PropertyName() string {
	if p.Name == "" {
		return cssOffset
	}
	return p.Name
}

func (p *OffsetProperty) offsetValue(base *StylesBase) (txcssscalar.ScalarOffset, bool) {
	raw, ok := base.RawRule(p.PropertyName())
	if !ok || raw == nil {
		return txcssscalar.NullScalar, false
	}
	switch value := raw.(type) {
	case txcssscalar.ScalarOffset:
		return value, true
	case *txcssscalar.ScalarOffset:
		if value != nil {
			return *value, true
		}
	}
	return txcssscalar.NullScalar, false
}

// Get returns the ScalarOffset (NullScalar when unset).
func (p *OffsetProperty) Get(base *StylesBase) txcssscalar.ScalarOffset {
	value, ok := p.offsetValue(base)
	if !ok {
		return txcssscalar.NullScalar
	}
	return value
}

// GetProperty returns the ScalarOffset value.
func (p *OffsetProperty) GetProperty(base *StylesBase) any { return p.Get(base) }

// styleOffsetComponents extracts the x and y components from an offset-like
// value.
func styleOffsetComponents(value any) (any, any, bool) {
	switch typed := value.(type) {
	case txgeom.Offset:
		return typed.X, typed.Y, true
	case *txgeom.Offset:
		if typed != nil {
			return typed.X, typed.Y, true
		}
	case [2]int:
		return typed[0], typed[1], true
	case [2]any:
		return typed[0], typed[1], true
	case [2]string:
		return typed[0], typed[1], true
	}
	items, ok := styleSliceValues(value)
	if ok && len(items) == 2 {
		return items[0], items[1], true
	}
	return nil, nil, false
}

func styleOffsetScalar(value any, percentUnit txcssscalar.Unit) (txcssscalar.Scalar, error) {
	if text, ok := StyleAsString(value); ok {
		parsed, err := txcssscalar.ParseScalar(text, percentUnit)
		if err != nil {
			return txcssscalar.Scalar{}, err
		}
		return parsed, nil
	}
	if number, ok := StyleAsNumber(value); ok {
		return txcssscalar.Scalar{Value: number, Unit: txcssscalar.UnitCells, PercentUnit: percentUnit}, nil
	}
	return txcssscalar.Scalar{}, fmt.Errorf("float() argument must be a string or a real number, not %s", StylePyRepr(value))
}

// Set sets the offset property (Python's OffsetProperty.__set__).
func (p *OffsetProperty) Set(base *StylesBase, value any) error {
	if value == nil {
		if base.ClearRule(p.PropertyName()) {
			base.Refresh(WithRefreshLayout(true), WithRefreshRepaint(false))
		}
		return nil
	}

	var offset txcssscalar.ScalarOffset
	switch typed := value.(type) {
	case txcssscalar.ScalarOffset:
		offset = typed
	case *txcssscalar.ScalarOffset:
		if typed == nil {
			return txcsserrors.NewStyleTypeError("cannot unpack non-iterable NoneType object")
		}
		offset = *typed
	default:
		x, y, ok := styleOffsetComponents(value)
		if !ok {
			return txcsserrors.NewStyleTypeError("cannot unpack " + StylePyRepr(value) + " object")
		}
		scalarX, err := styleOffsetScalar(x, txcssscalar.UnitWidth)
		if err != nil {
			return txcsserrors.NewStyleValueError(err.Error())
		}
		scalarY, err := styleOffsetScalar(y, txcssscalar.UnitHeight)
		if err != nil {
			return txcsserrors.NewStyleValueError(err.Error())
		}
		offset = txcssscalar.ScalarOffset{X: scalarX, Y: scalarY}
	}

	if base.SetRule(p.PropertyName(), offset) {
		base.Refresh(WithRefreshLayout(true), WithRefreshRepaint(false))
	}
	return nil
}

// SetProperty sets the offset property.
func (p *OffsetProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// ---------------------------------------------------------------------------
// StringEnumProperty and OverflowProperty
// ---------------------------------------------------------------------------

// StringEnumProperty is a descriptor for string properties restricted to a set
// of valid values (Python's StringEnumProperty).
type StringEnumProperty struct {
	Name            string
	ValidValues     map[string]struct{}
	Default         string
	Layout          bool
	RefreshChildren bool
	RefreshParent   bool
	Display         bool
	Pointer         bool
	beforeRefresh   func(base *StylesBase, value any)
}

// NewStringEnumProperty creates a StringEnumProperty.
func NewStringEnumProperty(name string, validValues map[string]struct{}, defaultValue string, options ...PropertyOption) *StringEnumProperty {
	config := ApplyPropertyOptions(options)
	return &StringEnumProperty{
		Name:            name,
		ValidValues:     validValues,
		Default:         defaultValue,
		Layout:          config.Layout,
		RefreshChildren: config.RefreshChildren,
		RefreshParent:   config.RefreshParent,
		Display:         config.Display,
		Pointer:         config.Pointer,
	}
}

// PropertyName returns the property name.
func (p *StringEnumProperty) PropertyName() string { return p.Name }

// Get returns the property value, or the default if unset (Python's
// StringEnumProperty.__get__).
func (p *StringEnumProperty) Get(base *StylesBase) string {
	value := base.getRuleOrDefault(p.Name, p.Default)
	if text, ok := StyleAsString(value); ok {
		return text
	}
	return p.Default
}

// GetProperty returns the string value.
func (p *StringEnumProperty) GetProperty(base *StylesBase) any { return p.Get(base) }

func (p *StringEnumProperty) invalidValueError(value any) error {
	return txcsserrors.NewStyleValueError(fmt.Sprintf(
		"%s must be one of %s (received %s)",
		p.Name,
		txcsstokenizer.CssFriendlyList(StyleSortedKeys(p.ValidValues), "or"),
		StylePyRepr(value),
	))
}

func (p *StringEnumProperty) refresh(base *StylesBase) {
	base.Refresh(
		WithRefreshLayout(p.Layout),
		WithRefreshChildren(p.RefreshChildren),
		WithRefreshParent(p.RefreshParent),
	)
}

func (p *StringEnumProperty) callBeforeRefresh(base *StylesBase, value any) {
	if p.beforeRefresh != nil {
		p.beforeRefresh(base, value)
	}
}

// Set sets the string enum property (Python's StringEnumProperty.__set__).
func (p *StringEnumProperty) Set(base *StylesBase, value any) error {
	if value == nil {
		if base.ClearRule(p.Name) {
			p.callBeforeRefresh(base, nil)
			p.refresh(base)
			if p.Display {
				StyleNotifyNodesUpdated(base.Node)
			}
		}
		return nil
	}

	text, ok := StyleAsString(value)
	if !ok {
		return p.invalidValueError(value)
	}
	if _, valid := p.ValidValues[text]; !valid {
		return p.invalidValueError(value)
	}

	if base.SetRule(p.Name, text) {
		if p.Display && base.Node != nil {
			StyleNotifyNodesUpdated(base.Node)
		}
		p.callBeforeRefresh(base, text)
		p.refresh(base)
		if p.Pointer && base.Node != nil {
			StyleUpdatePointerShape(base.Node)
		}
	}
	return nil
}

// SetProperty sets the string enum property.
func (p *StringEnumProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// OverflowProperty is a StringEnumProperty that refreshes widget scrollbars
// when changed (Python's OverflowProperty).
type OverflowProperty struct {
	*StringEnumProperty
}

// NewOverflowProperty creates an OverflowProperty.
func NewOverflowProperty(name string, validValues map[string]struct{}, defaultValue string, options ...PropertyOption) *OverflowProperty {
	property := NewStringEnumProperty(name, validValues, defaultValue, options...)
	property.beforeRefresh = func(base *StylesBase, _ any) {
		StyleRefreshWidgetScrollbars(base.Node)
	}
	return &OverflowProperty{StringEnumProperty: property}
}

// SetProperty sets the overflow property.
func (p *OverflowProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// ---------------------------------------------------------------------------
// NameProperty and NameListProperty
// ---------------------------------------------------------------------------

// NameProperty is a descriptor for name properties (Python's NameProperty).
type NameProperty struct {
	Name string
}

// NewNameProperty creates a NameProperty.
func NewNameProperty(name string) *NameProperty { return &NameProperty{Name: name} }

// PropertyName returns the property name.
func (p *NameProperty) PropertyName() string { return p.Name }

// Get returns the name, or "" when unset.
func (p *NameProperty) Get(base *StylesBase) string {
	value := base.getRuleOrDefault(p.Name, "")
	if text, ok := StyleAsString(value); ok {
		return text
	}
	return ""
}

// GetProperty returns the name.
func (p *NameProperty) GetProperty(base *StylesBase) any { return p.Get(base) }

// Set sets the name property (Python's NameProperty.__set__).
func (p *NameProperty) Set(base *StylesBase, value any) error {
	if value == nil {
		if base.ClearRule(p.Name) {
			base.Refresh(WithRefreshLayout(true))
		}
		return nil
	}
	text, ok := StyleAsString(value)
	if !ok {
		return txcsserrors.NewStyleTypeError(p.Name + " must be a str")
	}
	if base.SetRule(p.Name, text) {
		base.Refresh(WithRefreshLayout(true))
	}
	return nil
}

// SetProperty sets the name property.
func (p *NameProperty) SetProperty(base *StylesBase, value any) error { return p.Set(base, value) }

// NameListProperty is a descriptor for lists of names (Python's
// NameListProperty).
type NameListProperty struct {
	Name string
}

// NewNameListProperty creates a NameListProperty.
func NewNameListProperty(name string) *NameListProperty { return &NameListProperty{Name: name} }

// PropertyName returns the property name.
func (p *NameListProperty) PropertyName() string { return p.Name }

// Get returns the names, or an empty slice when unset.
func (p *NameListProperty) Get(base *StylesBase) []string {
	raw, ok := base.RawRule(p.Name)
	if !ok || raw == nil {
		return []string{}
	}
	if names, ok := styleStringListValue(raw); ok {
		return names
	}
	return []string{}
}

// GetProperty returns the names as []string.
func (p *NameListProperty) GetProperty(base *StylesBase) any { return p.Get(base) }

// Set sets the names property (Python's NameListProperty.__set__).
func (p *NameListProperty) Set(base *StylesBase, value any) error {
	if value == nil {
		if base.ClearRule(p.Name) {
			base.Refresh(WithRefreshLayout(true))
		}
		return nil
	}
	if text, ok := StyleAsString(value); ok {
		parts := strings.Split(text, " ")
		for index, part := range parts {
			parts[index] = strings.ToLower(strings.TrimSpace(part))
		}
		if base.SetRule(p.Name, parts) {
			base.Refresh(WithRefreshLayout(true))
		}
		return nil
	}
	if names, ok := styleStringListValue(value); ok {
		if base.SetRule(p.Name, names) {
			base.Refresh(WithRefreshLayout(true))
		}
	}
	return nil
}

// SetProperty sets the names property.
func (p *NameListProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// ---------------------------------------------------------------------------
// ColorProperty and ScrollbarColorProperty
// ---------------------------------------------------------------------------

// ColorProperty is a descriptor for color properties (Python's ColorProperty).
type ColorProperty struct {
	Name         string
	DefaultColor txcolor.Color
}

// NewColorProperty creates a ColorProperty. defaultColor may be a Color or a
// color string (as in Python's ColorProperty(default_color)).
func NewColorProperty(name string, defaultColor any) (*ColorProperty, error) {
	var color txcolor.Color
	switch typed := defaultColor.(type) {
	case txcolor.Color:
		color = typed
	case *txcolor.Color:
		if typed == nil {
			return nil, txcsserrors.NewStyleValueError("Invalid color value None")
		}
		color = *typed
	default:
		text, ok := StyleAsString(defaultColor)
		if !ok {
			return nil, txcsserrors.NewStyleValueError("Invalid color value " + StylePyStr(defaultColor))
		}
		parsed, err := txcolor.ParseColor(text)
		if err != nil {
			return nil, err
		}
		color = parsed
	}
	return &ColorProperty{Name: name, DefaultColor: color}, nil
}

func MustColorProperty(name string, defaultColor any) *ColorProperty {
	property, err := NewColorProperty(name, defaultColor)
	if err != nil {
		panic(err)
	}
	return property
}

// PropertyName returns the property name.
func (p *ColorProperty) PropertyName() string { return p.Name }

// Get returns the Color, or the default when unset.
func (p *ColorProperty) Get(base *StylesBase) txcolor.Color {
	raw, ok := base.RawRule(p.Name)
	if !ok || raw == nil {
		return p.DefaultColor
	}
	switch value := raw.(type) {
	case txcolor.Color:
		return value
	case *txcolor.Color:
		if value != nil {
			return *value
		}
	default:
		if text, ok := StyleAsString(raw); ok {
			if parsed, err := txcolor.ParseColor(text); err == nil {
				return parsed
			}
		}
	}
	return p.DefaultColor
}

// GetProperty returns the Color value.
func (p *ColorProperty) GetProperty(base *StylesBase) any { return p.Get(base) }

// Set sets the color property (Python's ColorProperty.__set__).
func (p *ColorProperty) Set(base *StylesBase, value any) error {
	if value == nil {
		if base.ClearRule(p.Name) {
			base.Refresh(WithRefreshChildren(true))
		}
		return nil
	}

	switch typed := value.(type) {
	case txcolor.Color:
		if base.SetRule(p.Name, typed) {
			base.Refresh(WithRefreshChildren(true))
		}
		return nil
	case *txcolor.Color:
		if typed == nil {
			return txcsserrors.NewStyleValueError("Invalid color value None")
		}
		if base.SetRule(p.Name, *typed) {
			base.Refresh(WithRefreshChildren(true))
		}
		return nil
	}

	text, ok := StyleAsString(value)
	if !ok {
		return txcsserrors.NewStyleValueError("Invalid color value " + StylePyStr(value))
	}

	alpha := 1.0
	parsedColor := txcolor.NewColor(255, 255, 255)
	for _, token := range strings.Fields(text) {
		if strings.HasSuffix(token, "%") {
			parsedAlpha, err := txcssscalar.PercentageStringToFloat(token)
			if err != nil {
				return txcsserrors.NewStyleValueError("invalid percentage value '" + token + "'")
			}
			alpha = parsedAlpha
			continue
		}
		parsed, err := txcolor.ParseColor(token)
		if err != nil {
			return txcsserrors.NewStyleValueError("Invalid color value '" + token + "'")
		}
		parsedColor = parsed
	}
	parsedColor = parsedColor.MultiplyAlpha(alpha)

	if base.SetRule(p.Name, parsedColor) {
		base.Refresh(WithRefreshChildren(true))
	}
	return nil
}

// SetProperty sets the color property.
func (p *ColorProperty) SetProperty(base *StylesBase, value any) error { return p.Set(base, value) }

// ScrollbarColorProperty is a ColorProperty that refreshes visible scrollbars
// after a change (Python's ScrollbarColorProperty).
type ScrollbarColorProperty struct {
	*ColorProperty
}

// NewScrollbarColorProperty creates a ScrollbarColorProperty.
func NewScrollbarColorProperty(name string, defaultColor any) (*ScrollbarColorProperty, error) {
	property, err := NewColorProperty(name, defaultColor)
	if err != nil {
		return nil, err
	}
	return &ScrollbarColorProperty{ColorProperty: property}, nil
}

func MustScrollbarColorProperty(name string, defaultColor any) *ScrollbarColorProperty {
	property, err := NewScrollbarColorProperty(name, defaultColor)
	if err != nil {
		panic(err)
	}
	return property
}

// Set sets the scrollbar color and refreshes visible scrollbars (Python's
// ScrollbarColorProperty.__set__).
func (p *ScrollbarColorProperty) Set(base *StylesBase, value any) error {
	if err := p.ColorProperty.Set(base, value); err != nil {
		return err
	}
	StyleRefreshScrollbarColors(base.Node)
	return nil
}

// SetProperty sets the scrollbar color.
func (p *ScrollbarColorProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// ---------------------------------------------------------------------------
// StyleFlagsProperty
// ---------------------------------------------------------------------------

// StyleFlagsProperty is a descriptor for Rich style flags such as "bold
// italic" (Python's StyleFlagsProperty).
type StyleFlagsProperty struct {
	Name string
}

// NewStyleFlagsProperty creates a StyleFlagsProperty.
func NewStyleFlagsProperty(name string) *StyleFlagsProperty {
	return &StyleFlagsProperty{Name: name}
}

// PropertyName returns the property name.
func (p *StyleFlagsProperty) PropertyName() string { return p.Name }

// Get returns the richstyle.Style, or the null style when unset.
func (p *StyleFlagsProperty) Get(base *StylesBase) richstyle.Style {
	raw, ok := base.RawRule(p.Name)
	if !ok || raw == nil {
		return richstyle.NullStyle()
	}
	switch value := raw.(type) {
	case richstyle.Style:
		return value
	case *richstyle.Style:
		if value != nil {
			return *value
		}
	}
	return richstyle.NullStyle()
}

// GetProperty returns the richstyle.Style value.
func (p *StyleFlagsProperty) GetProperty(base *StylesBase) any { return p.Get(base) }

// Set sets the style flags (Python's StyleFlagsProperty.__set__).
func (p *StyleFlagsProperty) Set(base *StylesBase, value any) error {
	if value == nil {
		if base.ClearRule(p.Name) {
			base.Refresh(WithRefreshChildren(true))
		}
		return nil
	}

	switch typed := value.(type) {
	case richstyle.Style:
		if base.SetRule(p.Name, typed) {
			base.Refresh(WithRefreshChildren(true))
		}
		return nil
	case *richstyle.Style:
		if typed != nil {
			if base.SetRule(p.Name, *typed) {
				base.Refresh(WithRefreshChildren(true))
			}
			return nil
		}
	}

	text, ok := StyleAsString(value)
	if !ok {
		return txcsserrors.NewStyleTypeError(p.Name + " must be a str or rich.Style")
	}

	words := strings.Split(text, " ")
	for index, word := range words {
		words[index] = strings.TrimSpace(word)
		if _, valid := txcssconstants.ValidStyleFlags[words[index]]; !valid {
			return txcsserrors.NewStyleValueError("unknown word " + txcssscalar.ScalarPyReprString(words[index]) + " in style flags")
		}
	}
	style, err := richstyle.ParseStyle(text)
	if err != nil {
		hasNone := false
		for _, word := range words {
			if word == cssNone {
				hasNone = true
				break
			}
		}
		if hasNone && len(words) > 1 {
			return txcsserrors.NewStyleValueError("cannot mix 'none' with other style flags")
		}
		return err
	}
	if base.SetRule(p.Name, style) {
		base.Refresh(WithRefreshChildren(true))
	}
	return nil
}

// SetProperty sets the style flags.
func (p *StyleFlagsProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// ---------------------------------------------------------------------------
// TransitionsProperty
// ---------------------------------------------------------------------------

// TransitionsProperty is a descriptor for the transitions property (Python's
// TransitionsProperty).
type TransitionsProperty struct{}

// NewTransitionsProperty creates a TransitionsProperty.
func NewTransitionsProperty() *TransitionsProperty { return &TransitionsProperty{} }

// PropertyName returns the property name.
func (p *TransitionsProperty) PropertyName() string { return "transitions" }

// Get returns the transitions, or an empty mapping when unset.
func (p *TransitionsProperty) Get(base *StylesBase) Transitions {
	raw, ok := base.RawRule("transitions")
	if !ok || raw == nil {
		return NewTransitions()
	}
	switch value := raw.(type) {
	case Transitions:
		return value
	case *Transitions:
		if value != nil {
			return *value
		}
	case map[string]Transition:
		return TransitionsFromMap(value)
	}
	return NewTransitions()
}

// GetProperty returns the Transitions value.
func (p *TransitionsProperty) GetProperty(base *StylesBase) any { return p.Get(base) }

// Set sets the transitions (Python's TransitionsProperty.__set__).
func (p *TransitionsProperty) Set(base *StylesBase, value any) error {
	if value == nil {
		base.ClearRule("transitions")
		return nil
	}
	switch typed := value.(type) {
	case Transitions:
		base.SetRule("transitions", typed.Copy())
	case *Transitions:
		if typed != nil {
			base.SetRule("transitions", typed.Copy())
		}
	case map[string]Transition:
		base.SetRule("transitions", TransitionsFromMap(typed))
	default:
		return txcsserrors.NewStyleTypeError("transitions must be a mapping of property names to Transition")
	}
	return nil
}

// SetProperty sets the transitions.
func (p *TransitionsProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// ---------------------------------------------------------------------------
// FractionalProperty
// ---------------------------------------------------------------------------

// FractionalProperty is a property set as a float or percentage string and
// clamped to the range 0 to 1 (Python's FractionalProperty).
type FractionalProperty struct {
	Name     string
	Default  float64
	Children bool
}

// NewFractionalProperty creates a FractionalProperty. Python's defaults are
// default=1.0 and children=False.
func NewFractionalProperty(name string, defaultValue float64, children bool) *FractionalProperty {
	return &FractionalProperty{Name: name, Default: defaultValue, Children: children}
}

// PropertyName returns the property name.
func (p *FractionalProperty) PropertyName() string { return p.Name }

// Get returns the float value (between 0 and 1).
func (p *FractionalProperty) Get(base *StylesBase) float64 {
	value := base.getRuleOrDefault(p.Name, p.Default)
	if number, ok := StyleAsNumber(value); ok {
		return number
	}
	return p.Default
}

// GetProperty returns the float value.
func (p *FractionalProperty) GetProperty(base *StylesBase) any { return p.Get(base) }

// Set sets the fractional property, clamping it between 0 and 1 (Python's
// FractionalProperty.__set__).
func (p *FractionalProperty) Set(base *StylesBase, value any) error {
	if value == nil {
		if base.ClearRule(p.Name) {
			base.Refresh(WithRefreshChildren(p.Children))
		}
		return nil
	}

	var floatValue float64
	if number, ok := StyleAsNumber(value); ok {
		floatValue = number
	} else if text, ok := StyleAsString(value); ok && strings.HasSuffix(text, "%") {
		scalar, err := txcssscalar.ParseScalar(text)
		if err != nil {
			return err
		}
		floatValue = scalar.Value / 100
	} else {
		return txcsserrors.NewStyleValueError(fmt.Sprintf(
			"%s must be a str (e.g. '10%%') or a float (e.g. 0.1)",
			p.Name,
		))
	}

	if base.SetRule(p.Name, txgeom.Clamp(floatValue, 0.0, 1.0)) {
		base.Refresh(WithRefreshChildren(p.Children))
	}
	return nil
}

// SetProperty sets the fractional property.
func (p *FractionalProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// ---------------------------------------------------------------------------
// AlignProperty
// ---------------------------------------------------------------------------

// AlignProperty combines horizontal and vertical alignment properties into a
// single property (Python's AlignProperty).
type AlignProperty struct {
	Name       string
	Horizontal string
	Vertical   string
}

// NewAlignProperty creates an AlignProperty for name, combining
// name+"_horizontal" and name+"_vertical".
func NewAlignProperty(name string) *AlignProperty {
	return &AlignProperty{
		Name:       name,
		Horizontal: name + "_horizontal",
		Vertical:   name + "_vertical",
	}
}

// PropertyName returns the property name.
func (p *AlignProperty) PropertyName() string { return p.Name }

// Get returns the horizontal and vertical alignment values (Python's
// AlignProperty.__get__).
func (p *AlignProperty) Get(base *StylesBase) (string, string) {
	horizontal := ""
	if property, ok := StylePropertyByName[p.Horizontal].(*StringEnumProperty); ok {
		horizontal = property.Get(base)
	}
	vertical := ""
	if property, ok := StylePropertyByName[p.Vertical].(*StringEnumProperty); ok {
		vertical = property.Get(base)
	}
	return horizontal, vertical
}

// GetProperty returns the pair as [2]string.
func (p *AlignProperty) GetProperty(base *StylesBase) any {
	horizontal, vertical := p.Get(base)
	return [2]string{horizontal, vertical}
}

// Set sets both alignment properties (Python's AlignProperty.__set__).
func (p *AlignProperty) Set(base *StylesBase, horizontal, vertical any) error {
	horizontalProperty, ok := StylePropertyByName[p.Horizontal].(*StringEnumProperty)
	if !ok {
		return fmt.Errorf("align property %q is not a string enum property", p.Horizontal)
	}
	verticalProperty, ok := StylePropertyByName[p.Vertical].(*StringEnumProperty)
	if !ok {
		return fmt.Errorf("align property %q is not a string enum property", p.Vertical)
	}
	if err := horizontalProperty.Set(base, horizontal); err != nil {
		return err
	}
	return verticalProperty.Set(base, vertical)
}

// SetProperty sets both alignment properties from a 2-element value.
func (p *AlignProperty) SetProperty(base *StylesBase, value any) error {
	items, ok := styleSliceValues(value)
	if !ok || len(items) != 2 {
		return txcsserrors.NewStyleValueError("expected 2 alignment values")
	}
	return p.Set(base, items[0], items[1])
}

// ---------------------------------------------------------------------------
// HatchProperty
// ---------------------------------------------------------------------------

// HatchStyle is a hatch character paired with its color (Python's
// tuple[str, Color]).
type HatchStyle struct {
	Character string
	Color     txcolor.Color
}

// HatchProperty is a descriptor for the hatch property (Python's
// HatchProperty).
type HatchProperty struct{}

// NewHatchProperty creates a HatchProperty.
func NewHatchProperty() *HatchProperty { return &HatchProperty{} }

// PropertyName returns the property name.
func (p *HatchProperty) PropertyName() string { return "hatch" }

// Get returns the hatch rule value: nil if unset, the string "none", or a
// HatchStyle (Python's HatchProperty.__get__).
func (p *HatchProperty) Get(base *StylesBase) any {
	raw, ok := base.RawRule("hatch")
	if !ok {
		return nil
	}
	return raw
}

// GetProperty returns the hatch value.
func (p *HatchProperty) GetProperty(base *StylesBase) any { return p.Get(base) }

// Set sets the hatch property (Python's HatchProperty.__set__).
func (p *HatchProperty) Set(base *StylesBase, value any) error {
	if value == nil {
		if base.ClearRule("hatch") {
			base.Refresh(WithRefreshChildren(true))
		}
		return nil
	}

	if text, ok := StyleAsString(value); ok && text == cssNone {
		base.SetRule("hatch", cssNone)
		return nil
	}

	var characterValue any
	var colorValue any
	switch typed := value.(type) {
	case HatchStyle:
		characterValue, colorValue = typed.Character, typed.Color
	case *HatchStyle:
		if typed == nil {
			return txcsserrors.NewStyleTypeError("cannot unpack non-iterable NoneType object")
		}
		characterValue, colorValue = typed.Character, typed.Color
	default:
		if text, ok := StyleAsString(value); ok {
			// Python unpacks a non-"none" string into its first two characters.
			runes := []rune(text)
			if len(runes) < 2 {
				return fmt.Errorf("not enough values to unpack (expected 2, got %d)", len(runes))
			}
			if len(runes) > 2 {
				return fmt.Errorf("too many values to unpack (expected 2)")
			}
			characterValue, colorValue = string(runes[0]), string(runes[1])
			break
		}
		items, ok := styleSliceValues(value)
		if !ok {
			// Python unpacks the value; HatchStyle is a struct here.
			return txcsserrors.NewStyleTypeError("cannot unpack " + StylePyRepr(value) + " object")
		}
		if len(items) < 2 {
			return fmt.Errorf("not enough values to unpack (expected 2, got %d)", len(items))
		}
		if len(items) > 2 {
			return fmt.Errorf("too many values to unpack (expected 2)")
		}
		characterValue, colorValue = items[0], items[1]
	}

	character, ok := StyleAsString(characterValue)
	if !ok {
		return txcsserrors.NewStyleTypeError("hatch character must be a str")
	}
	if utf8.RuneCountInString(character) != 1 {
		mapped, found := txcssconstants.Hatches[character]
		if !found {
			return fmt.Errorf("Expected a character or hatch value here; found %s", StylePyRepr(character)) //nolint:staticcheck,revive // mirrors Python error message
		}
		character = mapped
	}
	if richcells.CellLen(character) != 1 {
		return fmt.Errorf("Hatch character must have a cell length of 1") //nolint:staticcheck,revive // mirrors Python error message
	}

	var color txcolor.Color
	switch typedColor := colorValue.(type) {
	case txcolor.Color:
		color = typedColor
	case *txcolor.Color:
		if typedColor == nil {
			return txcsserrors.NewStyleTypeError("hatch color must be a Color or str")
		}
		color = *typedColor
	default:
		if text, ok := StyleAsString(colorValue); ok {
			parsed, err := txcolor.ParseColor(text)
			if err != nil {
				return err
			}
			color = parsed
		} else {
			return txcsserrors.NewStyleTypeError("hatch color must be a Color or str")
		}
	}

	base.SetRule("hatch", HatchStyle{Character: character, Color: color})
	return nil
}

// SetProperty sets the hatch property.
func (p *HatchProperty) SetProperty(base *StylesBase, value any) error {
	return p.Set(base, value)
}

// ---------------------------------------------------------------------------
// Property table
// ---------------------------------------------------------------------------

// stylePropertyByName maps every StylesBase property name to its descriptor.
var StylePropertyByName map[string]StyleProperty

// styleRuleProperties maps every rule name (RULE_NAMES) to its descriptor.
var StyleRuleProperties map[string]StyleProperty

var (
	propDisplay = NewStringEnumProperty(
		"display", txcssconstants.ValidDisplay, "block",
		WithPropertyLayout(), WithPropertyDisplay(),
	)
	propVisibility = NewStringEnumProperty(
		"visibility", txcssconstants.ValidVisibility, "visible",
		WithPropertyLayout(),
	)
	propLayout         = NewLayoutProperty()
	propAutoColor      = NewBooleanProperty("auto_color", false)
	propColor          = MustColorProperty(cssColor, txcolor.NewColor(255, 255, 255))
	propBackground     = MustColorProperty("background", txcolor.NewColorAlpha(0, 0, 0, 0))
	propBackgroundTint = MustColorProperty("background_tint", txcolor.NewColorAlpha(0, 0, 0, 0))
	propTextStyle      = NewStyleFlagsProperty("text_style")
	propOpacity        = NewFractionalProperty("opacity", 1.0, true)
	propTextOpacity    = NewFractionalProperty("text_opacity", 1.0, false)
	propPadding        = NewSpacingProperty("padding")
	propMargin         = NewSpacingProperty("margin")
	propOffset         = NewOffsetProperty()
	propPosition       = NewStringEnumProperty("position", txcssconstants.ValidPosition, "relative")

	propBorder       = NewBorderProperty("border", true)
	propBorderTop    = NewBoxProperty("border_top", DefaultBoxColor)
	propBorderRight  = NewBoxProperty("border_right", DefaultBoxColor)
	propBorderBottom = NewBoxProperty("border_bottom", DefaultBoxColor)
	propBorderLeft   = NewBoxProperty("border_left", DefaultBoxColor)

	propBorderTitleAlign    = NewStringEnumProperty("border_title_align", txcssconstants.ValidAlignHorizontal, cssLeft)
	propBorderSubtitleAlign = NewStringEnumProperty("border_subtitle_align", txcssconstants.ValidAlignHorizontal, cssRight)

	propOutline       = NewBorderProperty("outline", false)
	propOutlineTop    = NewBoxProperty("outline_top", DefaultBoxColor)
	propOutlineRight  = NewBoxProperty("outline_right", DefaultBoxColor)
	propOutlineBottom = NewBoxProperty("outline_bottom", DefaultBoxColor)
	propOutlineLeft   = NewBoxProperty("outline_left", DefaultBoxColor)

	propKeyline   = NewKeylineProperty()
	propBoxSizing = NewStringEnumProperty("box_sizing", txcssconstants.ValidBoxSizing, "border-box", WithPropertyLayout())
	propWidth     = NewScalarProperty(cssWidth, txcssscalar.UnitWidth)
	propHeight    = NewScalarProperty("height", txcssscalar.UnitHeight)
	propMinWidth  = NewScalarProperty("min_width", txcssscalar.UnitWidth, WithScalarAllowAuto(false))
	propMinHeight = NewScalarProperty("min_height", txcssscalar.UnitHeight, WithScalarAllowAuto(false))
	propMaxWidth  = NewScalarProperty("max_width", txcssscalar.UnitWidth, WithScalarAllowAuto(false))
	propMaxHeight = NewScalarProperty("max_height", txcssscalar.UnitHeight, WithScalarAllowAuto(false))
	propDock      = NewDockProperty()
	propSplit     = NewSplitProperty()

	propOverflowX = NewOverflowProperty("overflow_x", txcssconstants.ValidOverflow, "hidden")
	propOverflowY = NewOverflowProperty("overflow_y", txcssconstants.ValidOverflow, "hidden")

	propLayer       = NewNameProperty("layer")
	propLayers      = NewNameListProperty("layers")
	propTransitions = NewTransitionsProperty()

	propTint                      = MustColorProperty("tint", "transparent")
	propScrollbarColor            = MustScrollbarColorProperty("scrollbar_color", "ansi_bright_magenta")
	propScrollbarColorHover       = MustScrollbarColorProperty("scrollbar_color_hover", "ansi_yellow")
	propScrollbarColorActive      = MustScrollbarColorProperty("scrollbar_color_active", "ansi_bright_yellow")
	propScrollbarCornerColor      = MustScrollbarColorProperty("scrollbar_corner_color", "#666666")
	propScrollbarBackground       = MustScrollbarColorProperty("scrollbar_background", "#555555")
	propScrollbarBackgroundHover  = MustScrollbarColorProperty("scrollbar_background_hover", "#444444")
	propScrollbarBackgroundActive = MustScrollbarColorProperty("scrollbar_background_active", "black")

	propScrollbarGutter = NewStringEnumProperty(
		"scrollbar_gutter", txcssconstants.ValidScrollbarGutter, "auto",
		WithPropertyLayout(), WithPropertyRefreshChildren(),
	)
	propScrollbarSizeVertical   = NewIntegerProperty("scrollbar_size_vertical", 2, WithPropertyLayout())
	propScrollbarSizeHorizontal = NewIntegerProperty("scrollbar_size_horizontal", 1, WithPropertyLayout())
	propScrollbarVisibility     = NewStringEnumProperty(
		"scrollbar_visibility", txcssconstants.ValidScrollbarVisibility, "visible",
		WithPropertyLayout(),
	)

	propAlignHorizontal = NewStringEnumProperty(
		"align_horizontal", txcssconstants.ValidAlignHorizontal, cssLeft,
		WithPropertyLayout(), WithPropertyRefreshChildren(),
	)
	propAlignVertical = NewStringEnumProperty(
		"align_vertical", txcssconstants.ValidAlignVertical, "top",
		WithPropertyLayout(), WithPropertyRefreshChildren(),
	)
	propAlign = NewAlignProperty("align")

	propContentAlignHorizontal = NewStringEnumProperty(
		"content_align_horizontal", txcssconstants.ValidAlignHorizontal, cssLeft,
	)
	propContentAlignVertical = NewStringEnumProperty(
		"content_align_vertical", txcssconstants.ValidAlignVertical, "top",
	)
	propContentAlign = NewAlignProperty("content_align")

	propGridRows    = NewScalarListProperty("grid_rows", txcssscalar.UnitHeight, WithPropertyRefreshChildren())
	propGridColumns = NewScalarListProperty("grid_columns", txcssscalar.UnitWidth, WithPropertyRefreshChildren())

	propGridSizeColumns = NewIntegerProperty(
		"grid_size_columns", 1,
		WithPropertyLayout(), WithPropertyRefreshChildren(),
	)
	propGridSizeRows = NewIntegerProperty(
		"grid_size_rows", 0,
		WithPropertyLayout(), WithPropertyRefreshChildren(),
	)
	propGridGutterHorizontal = NewIntegerProperty(
		"grid_gutter_horizontal", 0,
		WithPropertyLayout(), WithPropertyRefreshChildren(),
	)
	propGridGutterVertical = NewIntegerProperty(
		"grid_gutter_vertical", 0,
		WithPropertyLayout(), WithPropertyRefreshChildren(),
	)

	propRowSpan    = NewIntegerProperty("row_span", 1, WithPropertyLayout())
	propColumnSpan = NewIntegerProperty("column_span", 1, WithPropertyLayout())

	propTextAlign = NewStringEnumProperty("text_align", txcssconstants.ValidTextAlign, "start")

	propLinkColor      = MustColorProperty("link_color", "transparent")
	propAutoLinkColor  = NewBooleanProperty("auto_link_color", false)
	propLinkBackground = MustColorProperty("link_background", "transparent")
	propLinkStyle      = NewStyleFlagsProperty("link_style")

	propLinkColorHover      = MustColorProperty("link_color_hover", "transparent")
	propAutoLinkColorHover  = NewBooleanProperty("auto_link_color_hover", false)
	propLinkBackgroundHover = MustColorProperty("link_background_hover", "transparent")
	propLinkStyleHover      = NewStyleFlagsProperty("link_style_hover")

	propAutoBorderTitleColor  = NewBooleanProperty("auto_border_title_color", false)
	propBorderTitleColor      = MustColorProperty("border_title_color", txcolor.NewColorAlpha(255, 255, 255, 0))
	propBorderTitleBackground = MustColorProperty("border_title_background", txcolor.NewColorAlpha(0, 0, 0, 0))
	propBorderTitleStyle      = NewStyleFlagsProperty("border_title_style")

	propAutoBorderSubtitleColor  = NewBooleanProperty("auto_border_subtitle_color", false)
	propBorderSubtitleColor      = MustColorProperty("border_subtitle_color", txcolor.NewColorAlpha(255, 255, 255, 0))
	propBorderSubtitleBackground = MustColorProperty("border_subtitle_background", txcolor.NewColorAlpha(0, 0, 0, 0))
	propBorderSubtitleStyle      = NewStyleFlagsProperty("border_subtitle_style")

	propHatch = NewHatchProperty()

	propOverlay = NewStringEnumProperty(
		"overlay", txcssconstants.ValidOverlay, cssNone,
		WithPropertyLayout(), WithPropertyRefreshParent(),
	)
	propConstrainX   = NewStringEnumProperty("constrain_x", txcssconstants.ValidConstrain, cssNone)
	propConstrainY   = NewStringEnumProperty("constrain_y", txcssconstants.ValidConstrain, cssNone)
	propTextWrap     = NewStringEnumProperty("text_wrap", txcssconstants.ValidTextWrap, "wrap")
	propTextOverflow = NewStringEnumProperty("text_overflow", txcssconstants.ValidTextOverflow, "fold")
	propExpand       = NewStringEnumProperty("expand", txcssconstants.ValidExpand, "greedy")
	propLinePad      = NewIntegerProperty("line_pad", 0, WithPropertyLayout())
	propPointer      = NewStringEnumProperty("pointer", txcssconstants.ValidPointer, "default", WithPropertyPointer())
)

func init() {
	StyleRuleProperties = map[string]StyleProperty{
		"display":                     propDisplay,
		"visibility":                  propVisibility,
		cssLayout:                     propLayout,
		"auto_color":                  propAutoColor,
		cssColor:                      propColor,
		"background":                  propBackground,
		"text_style":                  propTextStyle,
		"background_tint":             propBackgroundTint,
		"opacity":                     propOpacity,
		"text_opacity":                propTextOpacity,
		"padding":                     propPadding,
		"margin":                      propMargin,
		cssOffset:                     propOffset,
		"position":                    propPosition,
		"border_top":                  propBorderTop,
		"border_right":                propBorderRight,
		"border_bottom":               propBorderBottom,
		"border_left":                 propBorderLeft,
		"border_title_align":          propBorderTitleAlign,
		"border_subtitle_align":       propBorderSubtitleAlign,
		"outline_top":                 propOutlineTop,
		"outline_right":               propOutlineRight,
		"outline_bottom":              propOutlineBottom,
		"outline_left":                propOutlineLeft,
		cssKeyline:                    propKeyline,
		"box_sizing":                  propBoxSizing,
		cssWidth:                      propWidth,
		"height":                      propHeight,
		"min_width":                   propMinWidth,
		"min_height":                  propMinHeight,
		"max_width":                   propMaxWidth,
		"max_height":                  propMaxHeight,
		"dock":                        propDock,
		"split":                       propSplit,
		"overflow_x":                  propOverflowX,
		"overflow_y":                  propOverflowY,
		"layers":                      propLayers,
		"layer":                       propLayer,
		"transitions":                 propTransitions,
		"tint":                        propTint,
		"scrollbar_color":             propScrollbarColor,
		"scrollbar_color_hover":       propScrollbarColorHover,
		"scrollbar_color_active":      propScrollbarColorActive,
		"scrollbar_corner_color":      propScrollbarCornerColor,
		"scrollbar_background":        propScrollbarBackground,
		"scrollbar_background_hover":  propScrollbarBackgroundHover,
		"scrollbar_background_active": propScrollbarBackgroundActive,
		"scrollbar_gutter":            propScrollbarGutter,
		"scrollbar_size_vertical":     propScrollbarSizeVertical,
		"scrollbar_size_horizontal":   propScrollbarSizeHorizontal,
		"scrollbar_visibility":        propScrollbarVisibility,
		"align_horizontal":            propAlignHorizontal,
		"align_vertical":              propAlignVertical,
		"content_align_horizontal":    propContentAlignHorizontal,
		"content_align_vertical":      propContentAlignVertical,
		"grid_size_rows":              propGridSizeRows,
		"grid_size_columns":           propGridSizeColumns,
		"grid_gutter_horizontal":      propGridGutterHorizontal,
		"grid_gutter_vertical":        propGridGutterVertical,
		"grid_rows":                   propGridRows,
		"grid_columns":                propGridColumns,
		"row_span":                    propRowSpan,
		"column_span":                 propColumnSpan,
		"text_align":                  propTextAlign,
		"link_color":                  propLinkColor,
		"auto_link_color":             propAutoLinkColor,
		"link_background":             propLinkBackground,
		"link_style":                  propLinkStyle,
		"link_color_hover":            propLinkColorHover,
		"auto_link_color_hover":       propAutoLinkColorHover,
		"link_background_hover":       propLinkBackgroundHover,
		"link_style_hover":            propLinkStyleHover,
		"auto_border_title_color":     propAutoBorderTitleColor,
		"border_title_color":          propBorderTitleColor,
		"border_title_background":     propBorderTitleBackground,
		"border_title_style":          propBorderTitleStyle,
		"auto_border_subtitle_color":  propAutoBorderSubtitleColor,
		"border_subtitle_color":       propBorderSubtitleColor,
		"border_subtitle_background":  propBorderSubtitleBackground,
		"border_subtitle_style":       propBorderSubtitleStyle,
		"hatch":                       propHatch,
		"overlay":                     propOverlay,
		"constrain_x":                 propConstrainX,
		"constrain_y":                 propConstrainY,
		"text_wrap":                   propTextWrap,
		"text_overflow":               propTextOverflow,
		"expand":                      propExpand,
		"line_pad":                    propLinePad,
		"pointer":                     propPointer,
	}
	StylePropertyByName = make(map[string]StyleProperty, len(StyleRuleProperties)+4)
	for name, property := range StyleRuleProperties {
		StylePropertyByName[name] = property
	}
	StylePropertyByName["border"] = propBorder
	StylePropertyByName["outline"] = propOutline
	StylePropertyByName["align"] = propAlign
	StylePropertyByName["content_align"] = propContentAlign
}

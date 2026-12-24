package textual

import (
	"context"
	"fmt"
	"reflect"

	txappctx "github.com/chhongzh/go-textualize/internal/appctx"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// getters.go is a Go port of textual/getters.py.
//
// Python defines descriptors that can be used as class attributes on widgets,
// screens and apps (app, query_one, child_by_id). Go has no descriptors, so
// these are small getter objects with a Get method. Where Python reads the
// active app from a contextvar, the Go getter takes a context.Context, or
// falls back to walking the parent chain.

// AppGetter returns the active app (Python's getters.app).
//
// The zero value returns the active app without a type check.
type AppGetter struct {
	// AppType is the expected app type, or nil for no check.
	AppType reflect.Type
}

// NewApp creates an AppGetter for the given app type.
//
// appType may be nil, a reflect.Type, an exemplar value, or a func()
// reflect.Type (evaluated lazily when the getter is created, mirroring
// Python's callable app_type).
func NewApp(appType ...any) *AppGetter {
	getter := &AppGetter{}
	if len(appType) == 0 || appType[0] == nil {
		return getter
	}
	switch value := appType[0].(type) {
	case reflect.Type:
		getter.AppType = value
	case func() reflect.Type:
		if value != nil {
			getter.AppType = value()
		}
	default:
		getter.AppType = reflect.TypeOf(appType[0])
	}
	return getter
}

// Get returns the active app, looked up from ctx first and then from the
// parent chain of obj (Python's app.__get__).
func (g *AppGetter) Get(ctx context.Context, obj any) (any, error) {
	var app any
	if ctx != nil {
		if active, ok := txappctx.ActiveApp.Get(ctx); ok {
			app = active
		}
	}
	if app == nil {
		app = resolveAppFromNode(obj)
	}
	if app == nil {
		return nil, txappctx.NewNoActiveAppError()
	}
	if g != nil && g.AppType != nil && !getterIsInstance(app, g.AppType) {
		return nil, fmt.Errorf("active app %T is not an instance of %s", app, domTypeName(g.AppType))
	}
	return app, nil
}

// QueryOneGetter calls DOMNode.query_one when accessed (Python's
// getters.query_one).
type QueryOneGetter struct {
	// Selector is a TCSS selector, e.g. "#mywidget", or a widget type name.
	Selector string
	// ExpectType is the expected widget type, or nil for any.
	ExpectType reflect.Type
}

// NewQueryOne creates a QueryOneGetter.
//
// selector may be a string selector or a reflect.Type / exemplar widget value
// (in which case the type name is used as the selector and the type is used
// as the expected type). expectType optionally specifies the expected widget
// type when selector is a string.
func NewQueryOne(selector any, expectType ...any) *QueryOneGetter {
	getter := &QueryOneGetter{}
	if len(expectType) > 0 && expectType[0] != nil {
		getter.ExpectType = getterTypeOf(expectType[0])
	}
	switch value := selector.(type) {
	case string:
		getter.Selector = value
	case reflect.Type:
		getter.Selector = domTypeName(value)
		getter.ExpectType = value
	default:
		selectorType := reflect.TypeOf(selector)
		if selectorType != nil {
			getter.Selector = domTypeName(selectorType)
			getter.ExpectType = selectorType
		}
	}
	return getter
}

// Get queries node for the matching widget (Python's query_one.__get__).
func (g *QueryOneGetter) Get(node any) (any, error) {
	if g == nil {
		return nil, fmt.Errorf("nil QueryOneGetter")
	}
	dom := domNodeOf(node)
	if dom == nil {
		return nil, NewNoMatches(fmt.Sprintf("No nodes match %s", txpycompat.StrRepr(g.Selector)))
	}
	if g.ExpectType != nil {
		return dom.QueryOne(g.Selector, g.ExpectType)
	}
	return dom.QueryOne(g.Selector)
}

// ChildByIDGetter returns the immediate child with a given id (Python's
// getters.child_by_id).
type ChildByIDGetter struct {
	// ChildID is the id of the child widget (not a selector).
	ChildID string
	// ExpectType is the expected widget type, or nil for any.
	ExpectType reflect.Type
}

// NewChildByID creates a ChildByIDGetter.
func NewChildByID(childID string, expectType ...any) *ChildByIDGetter {
	getter := &ChildByIDGetter{ChildID: childID}
	if len(expectType) > 0 && expectType[0] != nil {
		getter.ExpectType = getterTypeOf(expectType[0])
	}
	return getter
}

// Get returns the immediate child of node with the configured id (Python's
// child_by_id.__get__).
func (g *ChildByIDGetter) Get(node any) (any, error) {
	if g == nil {
		return nil, NewNoMatches(fmt.Sprintf("No child found with id=%s", txpycompat.StrRepr("")))
	}
	dom := domNodeOf(node)
	if dom == nil {
		return nil, NewNoMatches(fmt.Sprintf("No child found with id=%s", txpycompat.StrRepr(g.ChildID)))
	}
	base := dom.GetDOMBase()
	if g.ExpectType != nil {
		return base.GetChildByID(g.ChildID, g.ExpectType)
	}
	return base.GetChildByID(g.ChildID)
}

// getterTypeOf resolves an expect_type argument to a reflect.Type.
func getterTypeOf(value any) reflect.Type {
	if value == nil {
		return nil
	}
	if typ, ok := value.(reflect.Type); ok {
		return typ
	}
	return reflect.TypeOf(value)
}

// getterIsInstance reports whether value is an instance of target.
func getterIsInstance(value any, target reflect.Type) bool {
	if target == nil {
		return true
	}
	if domNodeOf(value) != nil {
		return domNodeIsInstance(value, target)
	}
	if value == nil {
		return false
	}
	valueType := reflect.TypeOf(value)
	if target.Kind() == reflect.Interface {
		return valueType.Implements(target)
	}
	return valueType.AssignableTo(target) || domDerefType(valueType) == domNormalizeType(target)
}

// resolveAppFromNode finds the app by walking the parent chain of node,
// mirroring Python's loop over node._parent until an App is found.
func resolveAppFromNode(node any) any {
	const maxDepth = 10000
	for depth := 0; depth < maxDepth && node != nil; depth++ {
		app, next := resolveAppStep(node)
		if app != nil {
			return app
		}
		if next == nil || next == node {
			return nil
		}
		node = next
	}
	return nil
}

// resolveAppStep inspects one node of the parent chain, returning either the
// app found on it or the next node to visit.
func resolveAppStep(node any) (app any, next any) {
	// Try a MessagePump App() lookup first (checks owner and parents).
	if pump, ok := node.(*MessagePump); ok {
		if pump == nil {
			return nil, nil
		}
		if found := pump.App(); found != nil {
			return found, nil
		}
		if parent := pump.Parent(); parent != nil {
			return nil, parent
		}
		return nil, nil
	}
	if dom := domNodeOf(node); dom != nil {
		if found := dom.App(); found != nil {
			return found, nil
		}
		return nil, dom.ParentNode()
	}
	if found := appFromProvider(node); found != nil {
		return found, nil
	}
	return nil, genericParent(node)
}

// appFromProvider checks node for an App() method returning an AppHost or any.
func appFromProvider(node any) any {
	if provider, ok := node.(interface{ App() AppHost }); ok {
		return provider.App()
	}
	if provider, ok := node.(interface{ App() any }); ok {
		return provider.App()
	}
	return nil
}

// genericParent looks up the parent of an arbitrary node via an interface
// method or an exported Parent field (Python's node._parent attribute lookup).
func genericParent(node any) any {
	// Fall back to a generic Parent() or ParentNode() method.
	var next any
	switch parented := node.(type) {
	case interface{ Parent() any }:
		next = parented.Parent()
	case interface{ ParentNode() *DOMNode }:
		if parent := parented.ParentNode(); parent != nil {
			next = parent
		}
	}
	if next != nil {
		return next
	}
	// Fall back to an exported Parent field.
	value := reflect.ValueOf(node)
	if value.Kind() == reflect.Pointer && !value.IsNil() {
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return nil
	}
	field := value.FieldByName("Parent")
	if !field.IsValid() || !field.CanInterface() {
		return nil
	}
	next = field.Interface()
	if parentValue := reflect.ValueOf(next); parentValue.Kind() == reflect.Pointer && parentValue.IsNil() {
		return nil
	}
	return next
}

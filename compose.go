package textual

// compose.go is a Go port of textual/compose.py.
//
// Python's compose() flattens a widget's compose() result (which may use
// `with Container():` blocks) into a list of widgets to mount. In Go the
// `with` block is represented by ComposeWith:
//
//	func (a *MyApp) Compose() textual.ComposeResult {
//	    return textual.ComposeResult{
//	        textual.ComposeWith(NewVertical(),
//	            NewLabel("One"),
//	            NewLabel("Two"),
//	        ),
//	    }
//	}
//
// ComposeWidgets validates and flattens the result, attaching children to the
// widget supplied to ComposeWith (via Widget.ComposeAddChild, mirroring
// Python's Widget.compose_add_child which appends to _pending_children).
//
// Note: the Python function is named `compose`, but Go's package already has
// the events.Compose type (Python's events.Compose), so the function is
// exported as ComposeWidgets.

import (
	"fmt"
	"reflect"
)

// ComposeBlock is a container with composed children. It is the Go
// equivalent of Python's `with Container():` compose block.
type ComposeBlock struct {
	// Widget is the container widget.
	Widget any
	// Children are the widgets composed inside Widget.
	Children []any
}

// ComposeWith builds a ComposeBlock attaching children to widget. It mirrors
// Python's:
//
//	with widget:
//	    yield child1
//	    yield child2
func ComposeWith(widget any, children ...any) *ComposeBlock {
	return &ComposeBlock{Widget: widget, Children: children}
}

// NewComposeBlock is an alias of ComposeWith.
func NewComposeBlock(widget any, children ...any) *ComposeBlock {
	return ComposeWith(widget, children...)
}

// composeValidateWidget checks that child is an initialized Widget, returning
// Python's MountError messages when it is not.
func composeValidateWidget(child any) error {
	if child == nil {
		return NewMountError("Can't mount <nil>; expected a Widget instance.")
	}
	if widgetOf(child) == nil {
		return NewMountError(fmt.Sprintf(
			"Can't mount %v; expected a Widget instance.", reflect.TypeOf(child),
		))
	}
	dn := domNodeOf(child)
	if dn == nil || !dn.initialized {
		return NewMountError(
			"Widget is missing an 'id' attribute; did you forget to call super().__init__()?",
		)
	}
	return nil
}

// composeAttachChild adds child to parent using Widget.compose_add_child
// semantics (appending to the parent's pending children).
func composeAttachChild(parent any, child any) error {
	if parentWidget := widgetOf(parent); parentWidget != nil {
		parentWidget.ComposeAddChild(child)
		return nil
	}
	if dn := domNodeOf(parent); dn != nil {
		return dn.ComposeAddChild(child)
	}
	return NewMountError(fmt.Sprintf("Can't add child to %v; expected a Widget instance.", reflect.TypeOf(parent)))
}

// composeFlatten flattens a compose result into widgets, validating each
// child and attaching nested children to their ComposeBlock widget.
func composeFlatten(items []any) ([]any, error) {
	nodes := make([]any, 0, len(items))
	for _, item := range items {
		switch value := item.(type) {
		case *ComposeBlock:
			if value == nil {
				return nil, NewMountError("Can't mount <nil>; expected a Widget instance.")
			}
			if err := composeValidateWidget(value.Widget); err != nil {
				return nil, err
			}
			children, err := composeFlatten(value.Children)
			if err != nil {
				return nil, err
			}
			for _, child := range children {
				if err := composeAttachChild(value.Widget, child); err != nil {
					return nil, err
				}
			}
			nodes = append(nodes, value.Widget)
		case ComposeBlock:
			if err := composeValidateWidget(value.Widget); err != nil {
				return nil, err
			}
			children, err := composeFlatten(value.Children)
			if err != nil {
				return nil, err
			}
			for _, child := range children {
				if err := composeAttachChild(value.Widget, child); err != nil {
					return nil, err
				}
			}
			nodes = append(nodes, value.Widget)
		case []any:
			children, err := composeFlatten(value)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, children...)
		case []*Widget:
			children := make([]any, len(value))
			for index, child := range value {
				children[index] = child
			}
			flattened, err := composeFlatten(children)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, flattened...)
		default:
			if err := composeValidateWidget(item); err != nil {
				return nil, err
			}
			nodes = append(nodes, item)
		}
	}
	return nodes, nil
}

// composeCallCompose invokes node.compose() using typed interface assertions
// for widgets/screens and a narrow reflection fallback for plain composers.
func composeCallCompose(node any) ([]any, error) {
	if node == nil {
		return nil, nil
	}
	if w := widgetOf(node); w != nil {
		return composeWidget(node, w)
	}
	value := reflect.ValueOf(node)
	method := value.MethodByName("Compose")
	if !method.IsValid() {
		return nil, nil
	}
	results, err := appReflectCall(method, nil)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, nil
	}
	if len(results) > 1 {
		if errValue, ok := results[len(results)-1].Interface().(error); ok && errValue != nil {
			return nil, errValue
		}
	}
	return composeResultFromValue(results[0]), nil
}

// composeWidget calls the Compose override declared on a widget or screen
// node, falling back to the widget's default Compose.
func composeWidget(node any, w *Widget) ([]any, error) {
	if hook, ok := domOverride[interface{ Compose() []any }](node); ok {
		return hook.Compose(), nil
	}
	if hook, ok := domOverride[interface{ Compose() ([]any, error) }](node); ok {
		return hook.Compose()
	}
	if hook, ok := domOverride[interface{ Compose() error }](node); ok {
		return nil, hook.Compose()
	}
	if hook, ok := domOverride[interface{ Compose() }](node); ok {
		hook.Compose()
		return nil, nil
	}
	return w.Compose(), nil
}

// composeResultFromValue converts a reflected Compose result to []any.
func composeResultFromValue(value reflect.Value) []any {
	if !value.IsValid() {
		return nil
	}
	if value.Kind() == reflect.Interface {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if value.Kind() == reflect.Slice || value.Kind() == reflect.Array {
		result := make([]any, value.Len())
		for index := 0; index < value.Len(); index++ {
			result[index] = value.Index(index).Interface()
		}
		return result
	}
	if value.CanInterface() {
		if result, ok := value.Interface().([]any); ok {
			return result
		}
	}
	return nil
}

// ComposeWidgets composes child widgets from a node's Compose method, or from
// a supplied ComposeResult (Python's compose(node, compose_result=None)). It
// validates each child and flattens ComposeBlock values.
func ComposeWidgets(node any, composeResults ...ComposeResult) ([]any, error) {
	var result []any
	if len(composeResults) > 0 && composeResults[0] != nil {
		result = composeResults[0]
	} else {
		var err error
		result, err = composeCallCompose(node)
		if err != nil {
			return nil, err
		}
	}
	return composeFlatten(result)
}

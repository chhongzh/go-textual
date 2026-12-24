package textual

import (
	txcss "github.com/chhongzh/go-textualize/css"
)

import (
	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
)

import (
	txcsserrors "github.com/chhongzh/go-textualize/css/errors"
)

import (
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

import (
	txcssconstants "github.com/chhongzh/go-textualize/css/constants"
)

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

import (
	txcolor "github.com/chhongzh/go-textualize/color"
)

// dom.go is a faithful Go port of textual/dom.py.
//
// DOMNode is the base class for every object in the Textual DOM (App, Screen
// and Widget). In Go it embeds MessagePump by value, mirroring Python's
// `class DOMNode(MessagePump)`:
//
//	type Widget struct {
//	    textual.DOMNode
//	    ...
//	}
//
// Derived types initialise their embedded DOMNode with
//
//	w.DOMNode.Init(w, parentPump, textual.WithDOMID("foo"), ...)
//
// The owner passed to Init is the outer object (the Widget); DOMNode uses it to
// discover declared method overrides (Refresh, RefreshBindings, GetDOMBase,
// IsOnScreen, IsModal, CheckAction, ...) and to compute its CSS type names.
//
// Class-level metadata that Python keeps in class variables (DEFAULT_CSS,
// SCOPED_CSS, COMPONENT_CLASSES, BINDINGS, _PSEUDO_CLASSES, inherit_css, ...) is
// resolved from the dynamic type in one of two ways:
//
//   - declared methods on the derived type (checked first):
//     DOMDefaultCSS() string, DOMScopedCSS() bool, DOMComponentClasses() []string,
//     DOMBindings() []BindingType, DOMPseudoClasses() map[string]func(*DOMNode) bool,
//     DOMInheritCSS() bool, DOMInheritBindings() bool,
//     DOMInheritComponentClasses() bool, DOMCSSTypeName() string,
//     DOMHelp() string, DOMBindingGroupTitle() string. The non-prefixed names
//     DefaultCSS, ScopedCSS, CSSTypeName, Help, BindingGroupTitle, InheritCSS,
//     InheritBindings, InheritComponentClasses and ComponentClasses are also
//     recognised when declared on the derived type.
//   - a registry populated with RegisterDOMNodeClass(prototype, config).
//
// DOMNode implements the SelectorNode, CSSPathProvider, ReactiveHost and the
// style/stylesheet hook interfaces used by css_model.go, css_match.go,
// css_styles.go, css_stylesheet.go and css_query.go.

import (
	"fmt"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"sync"
	"unicode"

	rich "github.com/chhongzh/go-rich"
)

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

// BadIdentifier is raised if an id attribute or class name is in the wrong
// format (Python's BadIdentifier).
type BadIdentifier struct {
	// Name is the invalid identifier.
	Name string
	// Description is where the identifier is used ("id" or "class name").
	Description string
	// Message is the formatted error message.
	Message string
}

// NewBadIdentifier creates a BadIdentifier for name.
func NewBadIdentifier(name, description string) *BadIdentifier {
	return &BadIdentifier{
		Name:        name,
		Description: description,
		Message: fmt.Sprintf(
			"%s is an invalid %s; identifiers must contain only letters, numbers, underscores, or hyphens, and must not begin with a number.",
			txpycompat.StrRepr(name), description,
		),
	}
}

// Error implements the error interface.
func (e *BadIdentifier) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// domIdentifierPattern matches CSS identifiers (textual/css/tokenize.py
// IDENTIFIER), full-matched.
func domValidIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for index, char := range name {
		isLetter := (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z')
		isDigit := char >= '0' && char <= '9'
		if index == 0 {
			if !isLetter && char != '_' && char != '-' {
				return false
			}
			continue
		}
		if !isLetter && !isDigit && char != '_' && char != '-' {
			return false
		}
	}
	return true
}

// CheckIdentifiers validates identifiers and returns a *BadIdentifier error if
// any fails (Python's check_identifiers).
func CheckIdentifiers(description string, names ...string) error {
	for _, name := range names {
		if !domValidIdentifier(name) {
			return NewBadIdentifier(name, description)
		}
	}
	return nil
}

// DOMError is the base error class for errors relating to the DOM (Python's
// DOMError).
type DOMError struct {
	Message string
}

// NewDOMError creates a DOMError.
func NewDOMError(message string) *DOMError { return &DOMError{Message: message} }

// Error implements the error interface.
func (e *DOMError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// NoScreen is raised when a node has no associated screen (Python's
// NoScreen).
type NoScreen struct {
	DOMError
}

// NewNoScreen creates a NoScreen error.
func NewNoScreen(message ...string) *NoScreen {
	text := "node has no screen"
	if len(message) > 0 {
		text = message[0]
	}
	return &NoScreen{DOMError: DOMError{Message: text}}
}

// Unwrap exposes the embedded DOMError.
func (e *NoScreen) Unwrap() error {
	if e == nil {
		return nil
	}
	return &e.DOMError
}

// DOMValueError represents Python's ValueError raised by DOM methods.
type DOMValueError struct {
	Message string
}

// NewDOMValueError creates a DOMValueError.
func NewDOMValueError(message string) *DOMValueError { return &DOMValueError{Message: message} }

// Error implements the error interface.
func (e *DOMValueError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// DOMAttributeError represents Python's AttributeError raised by DOM methods.
type DOMAttributeError struct {
	Message string
}

// NewDOMAttributeError creates a DOMAttributeError.
func NewDOMAttributeError(message string) *DOMAttributeError {
	return &DOMAttributeError{Message: message}
}

// Error implements the error interface.
func (e *DOMAttributeError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// DOMTypeError represents Python's TypeError raised by DOM methods.
type DOMTypeError struct {
	Message string
}

// NewDOMTypeError creates a DOMTypeError.
func NewDOMTypeError(message string) *DOMTypeError { return &DOMTypeError{Message: message} }

// Error implements the error interface.
func (e *DOMTypeError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// DOMKeyError represents Python's KeyError raised by DOM methods.
type DOMKeyError struct {
	Message string
}

// NewDOMKeyError creates a DOMKeyError.
func NewDOMKeyError(message string) *DOMKeyError { return &DOMKeyError{Message: message} }

// Error implements the error interface.
func (e *DOMKeyError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// ---------------------------------------------------------------------------
// Class-level metadata registry
// ---------------------------------------------------------------------------

// DOMNodeClassConfig holds the class-level configuration of a DOM node type
// (the Go equivalent of Python's class variables DEFAULT_CSS, COMPONENT_CLASSES,
// BINDINGS, _PSEUDO_CLASSES and the __init_subclass__ keyword arguments).
//
// Nil pointer fields (and nil slices/maps) mean "not set" so that defaults and
// inheritance rules apply.
type DOMNodeClassConfig struct {
	// InheritCSS corresponds to inherit_css (default true).
	InheritCSS *bool
	// InheritBindings corresponds to inherit_bindings (default true).
	InheritBindings *bool
	// InheritComponentClasses corresponds to inherit_component_classes
	// (default true).
	InheritComponentClasses *bool
	// DefaultCSS is the DEFAULT_CSS class variable.
	DefaultCSS *string
	// ScopedCSS is the SCOPED_CSS class variable (default true).
	ScopedCSS *bool
	// ComponentClasses is the COMPONENT_CLASSES class variable.
	ComponentClasses []string
	// Bindings is the BINDINGS class variable.
	Bindings []BindingType
	// PseudoClasses is the _PSEUDO_CLASSES class variable.
	PseudoClasses map[string]func(*DOMNode) bool
	// CSSTypeName overrides the CSS type name (_css_type_name).
	CSSTypeName *string
	// Help is the HELP class variable.
	Help *string
	// BindingGroupTitle is the BINDING_GROUP_TITLE class variable.
	BindingGroupTitle *string
	// LocationPath is the source file reported for DEFAULT_CSS (Python uses
	// inspect.getfile).
	LocationPath string
}

var (
	domNodeClassRegistryMu sync.RWMutex
	domNodeClassRegistry   = map[reflect.Type]DOMNodeClassConfig{}
)

// RegisterDOMNodeClass registers class-level configuration for a node type.
//
// prototype may be a pointer to (or value of) a struct embedding DOMNode, or a
// reflect.Type. Registering a type replaces any previous configuration.
func RegisterDOMNodeClass(prototype any, config DOMNodeClassConfig) {
	var nodeType reflect.Type
	switch value := prototype.(type) {
	case reflect.Type:
		nodeType = value
	case nil:
		return
	default:
		nodeType = reflect.TypeOf(prototype)
	}
	nodeType = domDerefType(nodeType)
	if nodeType == nil {
		return
	}
	domNodeClassRegistryMu.Lock()
	domNodeClassRegistry[nodeType] = config
	domNodeClassRegistryMu.Unlock()
}

// LookupDOMNodeClass returns the registered configuration for a node type.
func LookupDOMNodeClass(prototype any) (DOMNodeClassConfig, bool) {
	var nodeType reflect.Type
	switch value := prototype.(type) {
	case reflect.Type:
		nodeType = value
	case nil:
		return DOMNodeClassConfig{}, false
	default:
		nodeType = reflect.TypeOf(prototype)
	}
	nodeType = domDerefType(nodeType)
	domNodeClassRegistryMu.RLock()
	config, ok := domNodeClassRegistry[nodeType]
	domNodeClassRegistryMu.RUnlock()
	return config, ok
}

func domLookupClassConfig(nodeType reflect.Type) (DOMNodeClassConfig, bool) {
	nodeType = domDerefType(nodeType)
	if nodeType == nil {
		return DOMNodeClassConfig{}, false
	}
	domNodeClassRegistryMu.RLock()
	config, ok := domNodeClassRegistry[nodeType]
	domNodeClassRegistryMu.RUnlock()
	return config, ok
}

// ---------------------------------------------------------------------------
// Type helpers
// ---------------------------------------------------------------------------

var domNodeStructType = reflect.TypeOf(DOMNode{})

func domDerefType(nodeType reflect.Type) reflect.Type {
	for nodeType != nil && nodeType.Kind() == reflect.Pointer {
		nodeType = nodeType.Elem()
	}
	return nodeType
}

func domNormalizeType(nodeType reflect.Type) reflect.Type { return domDerefType(nodeType) }

func domIsBaseDOMNodeType(nodeType reflect.Type) bool {
	return domDerefType(nodeType) == domNodeStructType
}

// domTypeContainsDOMNode reports whether nodeType is DOMNode or embeds DOMNode.
func domTypeContainsDOMNode(nodeType reflect.Type) bool {
	return domTypeContainsDOMNodeSeen(nodeType, map[reflect.Type]bool{})
}

func domTypeContainsDOMNodeSeen(nodeType reflect.Type, seen map[reflect.Type]bool) bool {
	nodeType = domDerefType(nodeType)
	if nodeType == nil || nodeType.Kind() != reflect.Struct {
		return false
	}
	if nodeType == domNodeStructType {
		return true
	}
	if seen[nodeType] {
		return false
	}
	seen[nodeType] = true
	for index := 0; index < nodeType.NumField(); index++ {
		field := nodeType.Field(index)
		if !field.Anonymous {
			continue
		}
		fieldType := domDerefType(field.Type)
		if fieldType == domNodeStructType || domTypeContainsDOMNodeSeen(fieldType, seen) {
			return true
		}
	}
	return false
}

// domClassName returns the Python class name for a Go type.
func domClassName(nodeType reflect.Type) string {
	nodeType = domDerefType(nodeType)
	if nodeType == nil {
		return "DOMNode"
	}
	if name := nodeType.Name(); name != "" {
		return name
	}
	return nodeType.String()
}

// domTypeName returns the class name of a reflect.Type (pointer types are
// dereferenced).
func domTypeName(nodeType reflect.Type) string {
	nodeType = domDerefType(nodeType)
	if nodeType == nil {
		return ""
	}
	if name := nodeType.Name(); name != "" {
		return name
	}
	return nodeType.String()
}

// domClassChain returns the DOMNode base types of owner, most derived first,
// stopping after the first type that does not inherit CSS (Python's
// _css_bases). Types that do not embed DOMNode are omitted.
func domClassChain(owner any) []typeNode {
	full := domFullClassChain(owner)
	result := make([]typeNode, 0, len(full))
	for _, node := range full {
		result = append(result, node)
		if inherit, present := domTypeInheritCSS(node); present && !inherit {
			break
		}
	}
	return result
}

// domFullClassChain returns every DOMNode-containing type of owner, most
// derived first, regardless of inherit_css (Python's DOMNode bases in MRO
// order, most derived first).
func domFullClassChain(owner any) []typeNode {
	chain := buildTypeChain(owner)
	result := make([]typeNode, 0, len(chain))
	for _, node := range chain {
		if isMessagePumpType(node.typ) || !domTypeContainsDOMNode(node.typ) {
			continue
		}
		result = append(result, node)
	}
	return result
}

// ---------------------------------------------------------------------------
// Typed class-metadata providers
// ---------------------------------------------------------------------------
//
// Python resolves class variables (DEFAULT_CSS, COMPONENT_CLASSES, BINDINGS,
// ...) with attribute lookup on each class in the MRO. In Go a derived type
// declares a typed method (DOMDefaultCSS, DOMBindings, ...) or registers a
// DOMNodeClassConfig. The interfaces below give each option a compile-time
// shape; domNodeProvider checks that the concrete chain entry itself declares
// the method (rather than promoting it from an embedded base), then calls it
// through the interface.

type domDefaultCSSProvider interface{ DOMDefaultCSS() string }
type domScopedCSSProvider interface{ DOMScopedCSS() bool }
type domInheritCSSProvider interface{ DOMInheritCSS() bool }
type domInheritBindingsProvider interface{ DOMInheritBindings() bool }
type domInheritComponentClassesProvider interface{ DOMInheritComponentClasses() bool }
type domHelpProvider interface{ DOMHelp() string }
type domBindingGroupTitleProvider interface{ DOMBindingGroupTitle() string }
type domCSSTypeNameProvider interface{ DOMCSSTypeName() string }
type domComponentClassesProvider interface{ DOMComponentClasses() []string }
type domBindingsProvider interface{ DOMBindings() []BindingType }
type domPseudoClassesProvider interface {
	DOMPseudoClasses() map[string]func(*DOMNode) bool
}

// domMethodIsDeclared reports whether type t declares the named method itself
// instead of promoting it from an embedded field. Go's compiler marks
// promotion wrappers with the "<autogenerated>" source file, which reliably
// distinguishes them from real declarations.
func domMethodIsDeclared(t reflect.Type, name string) bool {
	if t == nil {
		return false
	}
	candidates := make([]reflect.Type, 0, 2)
	if t.Kind() == reflect.Ptr {
		candidates = append(candidates, t)
		if t.Elem().Kind() != reflect.Interface {
			candidates = append(candidates, t.Elem())
		}
	} else if t.Kind() == reflect.Interface {
		candidates = append(candidates, t)
	} else {
		candidates = append(candidates, t, reflect.PointerTo(t))
	}
	for _, candidate := range candidates {
		method, ok := candidate.MethodByName(name)
		if !ok {
			continue
		}
		fn := runtime.FuncForPC(method.Func.Pointer())
		if fn == nil {
			return true
		}
		if file, _ := fn.FileLine(method.Func.Pointer()); file != "<autogenerated>" {
			return true
		}
	}
	return false
}

// domTypeDeclaresInterface reports whether t declares every method of iface.
// iface must have at least one method.
func domTypeDeclaresInterface(t reflect.Type, iface reflect.Type) bool {
	if t == nil || iface == nil || iface.Kind() != reflect.Interface || iface.NumMethod() == 0 {
		return false
	}
	for index := 0; index < iface.NumMethod(); index++ {
		if !domMethodIsDeclared(t, iface.Method(index).Name) {
			return false
		}
	}
	return true
}

// domDeclaredMethod returns the reflect.Method for the first method of iface
// declared directly on t (not promoted).
func domDeclaredMethod(t reflect.Type, iface reflect.Type) (reflect.Method, bool) {
	if t == nil || iface == nil || iface.Kind() != reflect.Interface {
		return reflect.Method{}, false
	}
	candidates := make([]reflect.Type, 0, 2)
	if t.Kind() == reflect.Ptr {
		candidates = append(candidates, t)
		if t.Elem().Kind() != reflect.Interface {
			candidates = append(candidates, t.Elem())
		}
	} else {
		candidates = append(candidates, t, reflect.PointerTo(t))
	}
	for index := 0; index < iface.NumMethod(); index++ {
		name := iface.Method(index).Name
		if !domMethodIsDeclared(t, name) {
			continue
		}
		for _, candidate := range candidates {
			if method, ok := candidate.MethodByName(name); ok {
				return method, true
			}
		}
	}
	return reflect.Method{}, false
}

// domNodeProvider returns node.val as T when the concrete type of node declares
// the methods of T. Promoted methods inherited from embedded bases are ignored.
func domNodeProvider[T any](node typeNode) (T, bool) {
	var zero T
	iface := reflect.TypeFor[T]()
	if !domTypeDeclaresInterface(node.typ, iface) {
		return zero, false
	}
	if !node.val.IsValid() || !node.val.CanInterface() {
		return zero, false
	}
	value, ok := node.val.Interface().(T)
	if !ok {
		return zero, false
	}
	return value, true
}

// domTypeProvider returns a zero value of type t as T when t declares the
// methods of T. It is used for type selectors (QueryTypeOf) where no instance
// is available.
func domTypeProvider[T any](t reflect.Type) (T, bool) {
	var zero T
	iface := reflect.TypeFor[T]()
	if !domTypeDeclaresInterface(t, iface) {
		return zero, false
	}
	value, ok := reflect.New(domDerefType(t)).Interface().(T)
	if !ok {
		return zero, false
	}
	return value, true
}

// domTypeDefaultCSS resolves the DEFAULT_CSS class variable for a chain entry.
func domTypeDefaultCSS(node typeNode) (string, bool) {
	if provider, ok := domNodeProvider[domDefaultCSSProvider](node); ok {
		return provider.DOMDefaultCSS(), true
	}
	if config, ok := domLookupClassConfig(node.typ); ok && config.DefaultCSS != nil {
		return *config.DefaultCSS, true
	}
	if config, ok := widgetLookupClassConfig(node.typ); ok && config.DefaultCSS != nil {
		return *config.DefaultCSS, true
	}
	return "", false
}

// domTypeScopedCSS resolves the SCOPED_CSS class variable for a chain entry.
func domTypeScopedCSS(node typeNode) (bool, bool) {
	if domIsBaseDOMNodeType(node.typ) {
		return false, false
	}
	if provider, ok := domNodeProvider[domScopedCSSProvider](node); ok {
		return provider.DOMScopedCSS(), true
	}
	if config, ok := domLookupClassConfig(node.typ); ok && config.ScopedCSS != nil {
		return *config.ScopedCSS, true
	}
	return false, false
}

// domTypeInheritCSS resolves the inherit_css option for a chain entry.
func domTypeInheritCSS(node typeNode) (bool, bool) {
	if domIsBaseDOMNodeType(node.typ) {
		return false, false
	}
	if provider, ok := domNodeProvider[domInheritCSSProvider](node); ok {
		return provider.DOMInheritCSS(), true
	}
	if config, ok := domLookupClassConfig(node.typ); ok && config.InheritCSS != nil {
		return *config.InheritCSS, true
	}
	return false, false
}

// domTypeInheritBindings resolves the inherit_bindings option for a chain entry.
func domTypeInheritBindings(node typeNode) (bool, bool) {
	if domIsBaseDOMNodeType(node.typ) {
		return false, false
	}
	if provider, ok := domNodeProvider[domInheritBindingsProvider](node); ok {
		return provider.DOMInheritBindings(), true
	}
	if config, ok := domLookupClassConfig(node.typ); ok && config.InheritBindings != nil {
		return *config.InheritBindings, true
	}
	return false, false
}

// domTypeInheritComponentClasses resolves the inherit_component_classes option
// for a chain entry.
func domTypeInheritComponentClasses(node typeNode) (bool, bool) {
	if domIsBaseDOMNodeType(node.typ) {
		return false, false
	}
	if provider, ok := domNodeProvider[domInheritComponentClassesProvider](node); ok {
		return provider.DOMInheritComponentClasses(), true
	}
	if config, ok := domLookupClassConfig(node.typ); ok && config.InheritComponentClasses != nil {
		return *config.InheritComponentClasses, true
	}
	return false, false
}

// domTypeHelp resolves the HELP class variable for a chain entry.
func domTypeHelp(node typeNode) (string, bool) {
	if domIsBaseDOMNodeType(node.typ) {
		return "", false
	}
	if provider, ok := domNodeProvider[domHelpProvider](node); ok {
		return provider.DOMHelp(), true
	}
	if config, ok := domLookupClassConfig(node.typ); ok && config.Help != nil {
		return *config.Help, true
	}
	return "", false
}

// domTypeBindingGroupTitle resolves the BINDING_GROUP_TITLE class variable for
// a chain entry.
func domTypeBindingGroupTitle(node typeNode) (string, bool) {
	if domIsBaseDOMNodeType(node.typ) {
		return "", false
	}
	if provider, ok := domNodeProvider[domBindingGroupTitleProvider](node); ok {
		return provider.DOMBindingGroupTitle(), true
	}
	if config, ok := domLookupClassConfig(node.typ); ok && config.BindingGroupTitle != nil {
		return *config.BindingGroupTitle, true
	}
	return "", false
}

// domTypeCSSTypeNameOption resolves the CSS type name override for a chain
// entry.
func domTypeCSSTypeNameOption(node typeNode) (string, bool) {
	if domIsBaseDOMNodeType(node.typ) {
		return "", false
	}
	if provider, ok := domNodeProvider[domCSSTypeNameProvider](node); ok {
		return provider.DOMCSSTypeName(), true
	}
	if config, ok := domLookupClassConfig(node.typ); ok && config.CSSTypeName != nil {
		return *config.CSSTypeName, true
	}
	return "", false
}

// domTypeCSSName resolves Python's `cls._css_type_name` for a chain entry: the
// declared DOMCSSTypeName override, otherwise the class name ("" for DOMNode).
func domTypeCSSName(node typeNode) string {
	if name, ok := domTypeCSSTypeNameOption(node); ok {
		return name
	}
	if domIsBaseDOMNodeType(node.typ) {
		return ""
	}
	return domClassName(node.typ)
}

// domTypeCSSNameIncludingBase resolves the CSS type name of a chain entry,
// returning "DOMNode" for the base DOMNode type (used for selector names).
func domTypeCSSNameIncludingBase(node typeNode) string {
	if name := domTypeCSSName(node); name != "" {
		return name
	}
	if domIsBaseDOMNodeType(node.typ) {
		return "DOMNode"
	}
	return ""
}

// domTypeCSSNameForType resolves the CSS type name of a Go type (used for type
// selectors). A type that declares DOMCSSTypeName uses it; otherwise its class
// name is returned.
func domTypeCSSNameForType(t reflect.Type) string {
	t = domDerefType(t)
	if t == nil {
		return ""
	}
	if provider, ok := domTypeProvider[domCSSTypeNameProvider](t); ok {
		if name := provider.DOMCSSTypeName(); name != "" {
			return name
		}
	}
	return domClassName(t)
}

func domTypeComponentClasses(node typeNode) ([]string, bool) {
	if domIsBaseDOMNodeType(node.typ) {
		return nil, false
	}
	if provider, ok := domNodeProvider[domComponentClassesProvider](node); ok {
		return provider.DOMComponentClasses(), true
	}
	if config, ok := domLookupClassConfig(node.typ); ok && config.ComponentClasses != nil {
		return append([]string(nil), config.ComponentClasses...), true
	}
	if config, ok := widgetLookupClassConfig(node.typ); ok && config.ComponentClasses != nil {
		return append([]string(nil), config.ComponentClasses...), true
	}
	return nil, false
}

func domTypeBindings(node typeNode) ([]BindingType, bool) {
	if domIsBaseDOMNodeType(node.typ) {
		return nil, false
	}
	if provider, ok := domNodeProvider[domBindingsProvider](node); ok {
		return provider.DOMBindings(), true
	}
	if config, ok := domLookupClassConfig(node.typ); ok && config.Bindings != nil {
		return append([]BindingType(nil), config.Bindings...), true
	}
	if config, ok := widgetLookupClassConfig(node.typ); ok && config.Bindings != nil {
		return append([]BindingType(nil), config.Bindings...), true
	}
	return nil, false
}

func domTypePseudoClasses(node typeNode) (map[string]func(*DOMNode) bool, bool) {
	if domIsBaseDOMNodeType(node.typ) {
		return nil, false
	}
	if provider, ok := domNodeProvider[domPseudoClassesProvider](node); ok {
		if checks := provider.DOMPseudoClasses(); checks != nil {
			return checks, true
		}
	}
	if config, ok := domLookupClassConfig(node.typ); ok && config.PseudoClasses != nil {
		return config.PseudoClasses, true
	}
	return nil, false
}

// ---------------------------------------------------------------------------
// DOMNode options and construction
// ---------------------------------------------------------------------------

// domNodeConfig holds the keyword arguments of DOMNode.__init__.
type domNodeConfig struct {
	name    *string
	id      *string
	classes *string
}

// DOMNodeOption configures a DOMNode (Python's DOMNode.__init__ keyword
// arguments name, id and classes).
type DOMNodeOption func(*domNodeConfig)

// WithDOMName sets the node's name (Python's name=None).
func WithDOMName(name string) DOMNodeOption {
	return func(config *domNodeConfig) {
		value := name
		config.name = &value
	}
}

// WithDOMID sets the node's id (Python's id=None).
func WithDOMID(id string) DOMNodeOption {
	return func(config *domNodeConfig) {
		value := id
		config.id = &value
	}
}

// WithDOMClasses sets the node's classes as a space separated string
// (Python's classes=None).
func WithDOMClasses(classes string) DOMNodeOption {
	return func(config *domNodeConfig) {
		value := classes
		config.classes = &value
	}
}

func applyDOMNodeOptions(options []DOMNodeOption) domNodeConfig {
	config := domNodeConfig{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	return config
}

// ---------------------------------------------------------------------------
// DOMNode
// ---------------------------------------------------------------------------

// DOMNode is the base type for objects that can be in the Textual DOM (App,
// Screen and Widget) (Python's DOMNode).
type DOMNode struct {
	MessagePump

	domInitOnce sync.Once
	mu          sync.Mutex

	initialized bool
	name        *string
	id          string
	hasID       bool
	classes     map[string]struct{}

	nodes *NodeList[any]

	cssStyles       *txcss.Styles
	inlineStyles    *txcss.Styles
	styles          *txcss.RenderStyles
	componentStyles map[string]*txcss.RenderStyles

	autoRefresh      *float64
	autoRefreshTimer *Timer

	bindings    *BindingsMap
	bindingsSet bool

	hasHoverStyle  bool
	hasFocusWithin bool
	hasOrderStyle  bool
	hasOddOrEven   bool

	reactiveConnect      map[string]domReactiveConnection
	reactiveConnectOrder []string

	pruning   bool
	trapFocus bool

	queryOneCache *txpycompat.LRUCache[queryOneCacheKey, any]

	reactiveState *ReactiveState
}

// queryOneCacheKey is the key used to cache query_one results (Python's
// QueryOneCacheKey).
type queryOneCacheKey struct {
	updates    int
	selector   string
	expectType reflect.Type
}

// domReactiveConnection records a data binding target.
type domReactiveConnection struct {
	parent     any
	reactive   any
	literal    any
	isReactive bool
}

// DOMNodeBase returns the DOMNode embedded in this node. It is promoted to all
// types that embed DOMNode, allowing DOM helpers to recover the base pointer
// from an outer widget/app value.
func (d *DOMNode) DOMNodeBase() *DOMNode { return d }

// ensureDOMInit initializes the DOM fields of a zero-value DOMNode.
func (d *DOMNode) ensureDOMInit() {
	d.domInitOnce.Do(func() {
		d.classes = map[string]struct{}{}
		d.componentStyles = map[string]*txcss.RenderStyles{}
		d.nodes = NewNodeList[any](domNodeListAccessors(d))
		d.cssStyles = txcss.NewStyles(txcss.WithStylesNode(d))
		d.inlineStyles = txcss.NewStyles(txcss.WithStylesNode(d))
		d.styles = txcss.NewRenderStyles(d, d.cssStyles, d.inlineStyles)
		d.queryOneCache = txpycompat.NewLRUCache[queryOneCacheKey, any](1024)
		d.reactiveState = NewReactiveState()
		d.bindings = &BindingsMap{KeyToBindings: map[string][]Binding{}}
	})
}

// domNodeListAccessors builds the NodeList accessors for d's children.
func domNodeListAccessors(d *DOMNode) NodeListAccessors[any] {
	return NodeListAccessors[any]{
		ID: func(node any) (string, bool) {
			if child := domNodeOf(node); child != nil {
				return child.ID(), child.HasID()
			}
			return "", false
		},
		Display: func(node any) bool {
			if child := domNodeOf(node); child != nil {
				return child.Display()
			}
			return true
		},
		Visible: func(node any) bool {
			if child := domNodeOf(node); child != nil {
				return child.Visible()
			}
			return true
		},
		SortOrder: func(node any) int {
			if provider, ok := node.(interface{ SortOrder() int }); ok {
				return provider.SortOrder()
			}
			return 0
		},
		OnUpdated: func() {
			if parent := d.ParentDOMNode(); parent != nil && parent.nodes != nil {
				parent.nodes.Updated()
			}
		},
	}
}

// refreshNodeReferences points the styles objects at the outer node.
func (d *DOMNode) refreshNodeReferences() {
	outer := d.outerSelf()
	if d.cssStyles != nil {
		d.cssStyles.Node = outer
	}
	if d.inlineStyles != nil {
		d.inlineStyles.Node = outer
	}
	if d.styles != nil {
		d.styles.Node = outer
	}
}

// Init initializes the embedded DOMNode and MessagePump for a type that
// embeds DOMNode by value (it shadows MessagePump.Init).
//
// owner is the outer object (for example the Widget); when nil the DOMNode
// itself is used. parent is the parent message pump (usually the parent's
// embedded MessagePump). Options configure name, id and classes; invalid
// identifiers panic with a *BadIdentifier (use Configure for an error result).
func (d *DOMNode) Init(owner any, parent *MessagePump, options ...DOMNodeOption) {
	d.ensureDOMInit()
	if owner == nil {
		owner = d
	}
	d.MessagePump.Init(owner, parent)
	d.refreshNodeReferences()
	d.bindings = d.MergedBindings()
	d.bindingsSet = true
	if len(options) > 0 {
		if err := d.Configure(options...); err != nil {
			panic(err)
		}
	}
	d.mu.Lock()
	d.initialized = true
	d.mu.Unlock()
}

// Configure applies constructor-style options (name, id, classes), validating
// identifiers. Unlike the Python constructor it returns an error rather than
// raising.
func (d *DOMNode) Configure(options ...DOMNodeOption) error {
	d.ensureDOMInit()
	config := applyDOMNodeOptions(options)
	if config.name != nil {
		value := *config.name
		d.mu.Lock()
		d.name = &value
		d.mu.Unlock()
	}
	if config.id != nil {
		if err := CheckIdentifiers("id", *config.id); err != nil {
			return err
		}
		d.mu.Lock()
		d.id = *config.id
		d.hasID = true
		d.mu.Unlock()
	}
	if config.classes != nil {
		names := strings.Fields(*config.classes)
		if err := CheckIdentifiers("class name", names...); err != nil {
			return err
		}
		set := make(map[string]struct{}, len(names))
		for _, name := range names {
			set[name] = struct{}{}
		}
		d.mu.Lock()
		d.classes = set
		d.mu.Unlock()
	}
	return nil
}

// NewDOMNodeChecked creates a standalone DOMNode, returning a *BadIdentifier
// error for an invalid id or class name.
func NewDOMNodeChecked(options ...DOMNodeOption) (*DOMNode, error) {
	config := applyDOMNodeOptions(options)
	if config.id != nil {
		if err := CheckIdentifiers("id", *config.id); err != nil {
			return nil, err
		}
	}
	var classNames []string
	if config.classes != nil {
		classNames = strings.Fields(*config.classes)
		if err := CheckIdentifiers("class name", classNames...); err != nil {
			return nil, err
		}
	}
	node := &DOMNode{}
	node.ensureDOMInit()
	node.MessagePump.Init(node, nil)
	node.refreshNodeReferences()
	node.bindings = node.MergedBindings()
	node.bindingsSet = true
	if config.name != nil {
		value := *config.name
		node.name = &value
	}
	if config.id != nil {
		node.id = *config.id
		node.hasID = true
	}
	if config.classes != nil {
		set := make(map[string]struct{}, len(classNames))
		for _, name := range classNames {
			set[name] = struct{}{}
		}
		node.classes = set
	}
	node.initialized = true
	return node, nil
}

// NewDOMNode creates a standalone DOMNode (Python's DOMNode(name=None,
// id=None, classes=None)). It panics with a *BadIdentifier on invalid
// identifiers; use NewDOMNodeChecked to receive the error instead.
func NewDOMNode(options ...DOMNodeOption) *DOMNode {
	node, err := NewDOMNodeChecked(options...)
	if err != nil {
		panic(err)
	}
	return node
}

// ---------------------------------------------------------------------------
// Identity helpers
// ---------------------------------------------------------------------------

// domNodeOf returns the embedded *DOMNode for a node value (a *DOMNode or any
// outer type embedding DOMNode), or nil.
func domNodeOf(value any) *DOMNode {
	if value == nil {
		return nil
	}
	switch node := value.(type) {
	case *DOMNode:
		if node == nil {
			return nil
		}
		return node
	case interface{ DOMNodeBase() *DOMNode }:
		return node.DOMNodeBase()
	}
	return nil
}

// appOf returns the *App for a value implementing AppBase, or nil.
func appOf(value any) *App {
	if value == nil {
		return nil
	}
	if app, ok := value.(interface{ AppBase() *App }); ok {
		return app.AppBase()
	}
	return nil
}

// screenOf returns the *Screen for a value implementing ScreenBase, or nil.
func screenOf(value any) *Screen {
	if value == nil {
		return nil
	}
	if screen, ok := value.(interface{ ScreenBase() *Screen }); ok {
		return screen.ScreenBase()
	}
	return nil
}

// domOverride returns the first subclass declaration of T along value's type
// chain, skipping the base DOMNode/Widget implementations. It is used for
// hooks that subclasses override without a self-dispatching base call.
func domOverride[T any](value any) (T, bool) {
	var zero T
	if value == nil {
		return zero, false
	}
	for _, node := range buildTypeChain(value) {
		if isMessagePumpType(node.typ) || domIsBaseDOMNodeType(node.typ) {
			continue
		}
		if domDerefType(node.typ) == widgetStructType {
			continue
		}
		if provider, ok := domNodeProvider[T](node); ok {
			return provider, true
		}
	}
	return zero, false
}

// outerSelf returns the outer object that owns this DOMNode (for example the
// *Widget), or the DOMNode itself when it is standalone.
func (d *DOMNode) outerSelf() any {
	if d == nil {
		return nil
	}
	owner := d.Owner()
	if owner != nil && domNodeOf(owner) == d {
		return owner
	}
	return d
}

// domOuterOf returns the outer node for a *DOMNode.
func domOuterOf(d *DOMNode) any {
	if d == nil {
		return nil
	}
	return d.outerSelf()
}

// domNodeFromReflect converts a reflected value into a *DOMNode.
func domNodeFromReflect(value reflect.Value) *DOMNode {
	if !value.IsValid() {
		return nil
	}
	if value.CanInterface() {
		if node := domNodeOf(value.Interface()); node != nil {
			return node
		}
	}
	for value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		elem := value.Elem()
		if elem.CanInterface() {
			if node := domNodeOf(elem.Interface()); node != nil {
				return node
			}
			if elem.CanAddr() && elem.Addr().CanInterface() {
				if node := domNodeOf(elem.Addr().Interface()); node != nil {
					return node
				}
			}
		}
		value = elem
	}
	if value.CanAddr() && value.Addr().CanInterface() {
		return domNodeOf(value.Addr().Interface())
	}
	return nil
}

// domRepr returns the rich repr of a node, e.g. DOMNode(name='x', id='a',
// classes='foo bar').
func domRepr(node any) string {
	if node == nil {
		return "None"
	}
	d := domNodeOf(node)
	if d == nil {
		return fmt.Sprintf("%v", node)
	}
	outer := domOuterOf(d)
	parts := make([]string, 0, 3)
	if d.HasName() {
		parts = append(parts, "name="+txpycompat.StrRepr(d.Name()))
	}
	if d.HasID() {
		parts = append(parts, "id="+txpycompat.StrRepr(d.ID()))
	}
	if classes := d.classNamesSorted(); len(classes) > 0 {
		parts = append(parts, "classes="+txpycompat.StrRepr(strings.Join(classes, " ")))
	}
	return domClassName(reflect.TypeOf(outer)) + "(" + strings.Join(parts, ", ") + ")"
}

// Repr returns the rich repr of this node.
func (d *DOMNode) Repr() string { return domRepr(d.outerSelf()) }

// String implements fmt.Stringer, returning the rich repr.
func (d *DOMNode) String() string { return d.Repr() }

// className returns the dynamic class name of the outer node.
func (d *DOMNode) className() string {
	return domClassName(reflect.TypeOf(d.outerSelf()))
}

// classChain returns the DOMNode type chain for the outer node.
func (d *DOMNode) classChain() []typeNode {
	return domClassChain(d.outerSelf())
}

// ---------------------------------------------------------------------------
// Tree relationships
// ---------------------------------------------------------------------------

// ParentDOMNode returns the parent DOMNode, or nil (Python's `parent` as a
// DOMNode).
func (d *DOMNode) ParentDOMNode() *DOMNode {
	parentPump := d.MessagePump.Parent()
	if parentPump == nil {
		return nil
	}
	owner := parentPump.Owner()
	if owner == nil {
		return nil
	}
	return domNodeOf(owner)
}

// ParentNode returns the parent node (the outer object), or nil. It implements
// the StylesParentNode hook and shadows MessagePump.Parent so that
// `node.Parent()` returns a DOM node like Python's `parent` property.
func (d *DOMNode) ParentNode() any {
	if parent := d.ParentDOMNode(); parent != nil {
		return domOuterOf(parent)
	}
	return nil
}

// Parent returns the parent node, or nil (Python's DOMNode.parent).
func (d *DOMNode) Parent() any { return d.ParentNode() }

// ParentMessagePump returns the parent message pump (MessagePump.Parent).
func (d *DOMNode) ParentMessagePump() *MessagePump { return d.MessagePump.Parent() }

// AncestorsWithSelf returns this node and its ancestors nearest first
// (Python's ancestors_with_self).
func (d *DOMNode) AncestorsWithSelf() []any {
	nodes := []any{d.outerSelf()}
	for parent := d.ParentDOMNode(); parent != nil; parent = parent.ParentDOMNode() {
		nodes = append(nodes, domOuterOf(parent))
	}
	return nodes
}

// Ancestors returns the ancestor nodes nearest first, excluding self
// (Python's ancestors).
func (d *DOMNode) Ancestors() []any {
	ancestors := d.AncestorsWithSelf()
	if len(ancestors) == 0 {
		return nil
	}
	return ancestors[1:]
}

// CSSPathNodes returns the nodes from the root down to this node (Python's
// css_path_nodes). It implements CSSPathProvider.
func (d *DOMNode) CSSPathNodes() []txcss.SelectorNode {
	ancestors := d.AncestorsWithSelf()
	path := make([]txcss.SelectorNode, 0, len(ancestors))
	for index := len(ancestors) - 1; index >= 0; index-- {
		if node, ok := ancestors[index].(txcss.SelectorNode); ok {
			path = append(path, node)
		}
	}
	return path
}

// CSSPathDOMNodes returns the nodes from the root down to this node as []any
// (Python's css_path_nodes).
func (d *DOMNode) CSSPathDOMNodes() []any {
	ancestors := d.AncestorsWithSelf()
	reversed := make([]any, len(ancestors))
	for index := range ancestors {
		reversed[len(ancestors)-1-index] = ancestors[index]
	}
	return reversed
}

// domIsScreenNode reports whether node is a Screen. Types may implement
// IsScreen() bool; otherwise a type named "Screen" in the embedding chain is
// recognised.
func domIsScreenNode(node any) bool {
	if node == nil {
		return false
	}
	if marker, ok := node.(interface{ IsScreen() bool }); ok {
		return marker.IsScreen()
	}
	for _, typeNode := range buildTypeChain(node) {
		if domClassName(typeNode.typ) == "Screen" {
			return true
		}
	}
	return false
}

// Screen returns the screen containing this node, or nil (Python's `screen`
// property; use ScreenNode for the NoScreen error).
func (d *DOMNode) Screen() any {
	for node := d.outerSelf(); node != nil; {
		if domIsScreenNode(node) {
			return node
		}
		child := domNodeOf(node)
		if child == nil {
			break
		}
		node = child.ParentNode()
	}
	return nil
}

// ScreenNode returns the screen containing this node, or a *NoScreen error
// (Python's `screen` property).
func (d *DOMNode) ScreenNode() (any, error) {
	if screen := d.Screen(); screen != nil {
		return screen, nil
	}
	return nil, NewNoScreen("node has no screen")
}

// GetDOMBase returns the DOM base node used by queries (Python's _get_dom_base).
// DOMNode returns itself; the App overrides this to return the default screen.
func (d *DOMNode) GetDOMBase() *DOMNode {
	if hook, ok := domOverride[interface{ GetDOMBase() *DOMNode }](d.outerSelf()); ok {
		if base := hook.GetDOMBase(); base != nil {
			return base
		}
	}
	return d
}

// IsPruning reports whether the node is being pruned (Python's _pruning).
func (d *DOMNode) IsPruning() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.pruning
}

// SetPruning sets the pruning flag (Python's _pruning).
func (d *DOMNode) SetPruning(value bool) {
	d.mu.Lock()
	d.pruning = value
	d.mu.Unlock()
}

// SignalIsPruning implements SignalNode (Python's _pruning).
func (d *DOMNode) SignalIsPruning() bool { return d.IsPruning() }

// SignalAncestorsWithSelf implements SignalOwner, returning the outer node and
// its ancestors nearest first.
func (d *DOMNode) SignalAncestorsWithSelf() []SignalNode {
	ancestors := d.AncestorsWithSelf()
	nodes := make([]SignalNode, 0, len(ancestors))
	for _, node := range ancestors {
		if signalNode, ok := node.(SignalNode); ok {
			nodes = append(nodes, signalNode)
		}
	}
	return nodes
}

// IsModal reports whether the node is a modal (Python's is_modal; default
// false, overridden by Screen).
func (d *DOMNode) IsModal() bool {
	if hook, ok := domOverride[interface{ IsModal() bool }](d.outerSelf()); ok {
		return hook.IsModal()
	}
	return false
}

// IsOnScreen reports whether the node was displayed in the last screen update
// (Python's is_on_screen; default false, overridden by Widget).
func (d *DOMNode) IsOnScreen() bool {
	outer := d.outerSelf()
	if hook, ok := domOverride[interface{ IsOnScreen() bool }](outer); ok {
		return hook.IsOnScreen()
	}
	if w := widgetOf(outer); w != nil {
		return w.IsOnScreen()
	}
	return false
}

// TrapFocus enables or disables focus trapping (Python's trap_focus). The
// optional argument defaults to true.
func (d *DOMNode) TrapFocus(trapFocus ...bool) {
	value := true
	if len(trapFocus) > 0 {
		value = trapFocus[0]
	}
	d.mu.Lock()
	d.trapFocus = value
	d.mu.Unlock()
}

// IsFocusTrapped reports whether focus is trapped (the `_trap_focus` flag).
func (d *DOMNode) IsFocusTrapped() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.trapFocus
}

// ---------------------------------------------------------------------------
// name / id / classes
// ---------------------------------------------------------------------------

// Name returns the name of the node ("" if unset) (Python's name property).
func (d *DOMNode) Name() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.name == nil {
		return ""
	}
	return *d.name
}

// HasName reports whether the node has a name (Python's `name is not None`).
func (d *DOMNode) HasName() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.name != nil
}

// ID returns the ID of the node ("" if unset) (Python's id property).
func (d *DOMNode) ID() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.id
}

// HasID reports whether the node has an ID (Python's `id is not None`).
func (d *DOMNode) HasID() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.hasID
}

// CSSNodeID returns the node's ID, or "" if it has none. It implements
// SelectorNode.
func (d *DOMNode) CSSNodeID() string { return d.ID() }

// SetID sets the ID (Python's id setter). The ID may only be set once.
func (d *DOMNode) SetID(newID string) error {
	if err := CheckIdentifiers("id", newID); err != nil {
		return err
	}
	if d.nodes != nil {
		d.nodes.Updated()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.hasID {
		return NewDOMValueError(fmt.Sprintf(
			"Node 'id' attribute may not be changed once set (current id=%s)",
			txpycompat.StrRepr(d.id),
		))
	}
	d.id = newID
	d.hasID = true
	return nil
}

// Classes returns a copy of the node's CSS classes (Python's `classes`
// property, a frozenset).
func (d *DOMNode) Classes() map[string]struct{} {
	d.mu.Lock()
	defer d.mu.Unlock()
	result := make(map[string]struct{}, len(d.classes))
	for name := range d.classes {
		result[name] = struct{}{}
	}
	return result
}

// classNamesSorted returns the class names sorted, for deterministic output.
func (d *DOMNode) classNamesSorted() []string {
	d.mu.Lock()
	names := make([]string, 0, len(d.classes))
	for name := range d.classes {
		names = append(names, name)
	}
	d.mu.Unlock()
	sort.Strings(names)
	return names
}

// SetClasses replaces all classes (Python's classes setter / set_classes).
// classes may be a space separated string, a []string, or any slice/array of
// strings.
func (d *DOMNode) SetClasses(classes any) error {
	names, ok := domStringsFromAny(classes)
	if !ok {
		return NewDOMTypeError(fmt.Sprintf("classes must be a string or iterable of strings, got %T", classes))
	}
	if err := CheckIdentifiers("class name", names...); err != nil {
		return err
	}
	set := make(map[string]struct{}, len(names))
	for _, name := range names {
		set[name] = struct{}{}
	}
	d.mu.Lock()
	changed := !domStringSetsEqual(d.classes, set)
	if changed {
		d.classes = set
	}
	d.mu.Unlock()
	if changed {
		d.UpdateNodeStyles()
	}
	return nil
}

// domStringsFromAny converts a string (split on whitespace) or an iterable of
// strings into a []string.
func domStringsFromAny(value any) ([]string, bool) {
	if value == nil {
		return []string{}, true
	}
	if text, ok := value.(string); ok {
		return strings.Fields(text), true
	}
	reflected := reflect.ValueOf(value)
	for reflected.Kind() == reflect.Interface || reflected.Kind() == reflect.Pointer {
		if reflected.IsNil() {
			return []string{}, true
		}
		reflected = reflected.Elem()
	}
	switch reflected.Kind() {
	case reflect.Slice, reflect.Array:
		result := make([]string, 0, reflected.Len())
		for index := 0; index < reflected.Len(); index++ {
			item := reflected.Index(index)
			for item.Kind() == reflect.Interface && !item.IsNil() {
				item = item.Elem()
			}
			if item.Kind() != reflect.String {
				return nil, false
			}
			result = append(result, item.String())
		}
		return result, true
	case reflect.Map:
		if reflected.Type().Key().Kind() != reflect.String {
			return nil, false
		}
		result := make([]string, 0, reflected.Len())
		iterator := reflected.MapRange()
		for iterator.Next() {
			result = append(result, iterator.Key().String())
		}
		return result, true
	}
	return nil, false
}

func domStringSetsEqual(first, second map[string]struct{}) bool {
	if len(first) != len(second) {
		return false
	}
	for name := range first {
		if _, ok := second[name]; !ok {
			return false
		}
	}
	return true
}

// HasClass reports whether the node has all of the given class names
// (Python's has_class). It implements SelectorNode.
func (d *DOMNode) HasClass(classNames ...string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, name := range classNames {
		if _, ok := d.classes[name]; !ok {
			return false
		}
	}
	return true
}

// SetClass adds or removes classes based on a condition (Python's set_class).
func (d *DOMNode) SetClass(add bool, classNames ...string) error {
	return d.SetClassWithUpdate(add, true, classNames...)
}

// SetClassWithUpdate is SetClass with an explicit update flag (Python's
// set_class(..., update=...)).
func (d *DOMNode) SetClassWithUpdate(add bool, update bool, classNames ...string) error {
	if add {
		return d.AddClassWithUpdate(update, classNames...)
	}
	return d.RemoveClassWithUpdate(update, classNames...)
}

// AddClass adds class names to this node (Python's add_class).
func (d *DOMNode) AddClass(classNames ...string) error {
	return d.AddClassWithUpdate(true, classNames...)
}

// AddClassWithUpdate is AddClass with an explicit update flag.
func (d *DOMNode) AddClassWithUpdate(update bool, classNames ...string) error {
	if err := CheckIdentifiers("class name", classNames...); err != nil {
		return err
	}
	d.mu.Lock()
	allPresent := true
	for _, name := range classNames {
		if _, ok := d.classes[name]; !ok {
			allPresent = false
			break
		}
	}
	if allPresent {
		d.mu.Unlock()
		return nil
	}
	for _, name := range classNames {
		d.classes[name] = struct{}{}
	}
	d.mu.Unlock()
	if update {
		d.UpdateNodeStyles()
	}
	return nil
}

// RemoveClass removes class names from this node (Python's remove_class).
func (d *DOMNode) RemoveClass(classNames ...string) error {
	return d.RemoveClassWithUpdate(true, classNames...)
}

// RemoveClassWithUpdate is RemoveClass with an explicit update flag.
func (d *DOMNode) RemoveClassWithUpdate(update bool, classNames ...string) error {
	if err := CheckIdentifiers("class name", classNames...); err != nil {
		return err
	}
	d.mu.Lock()
	disjoint := true
	for _, name := range classNames {
		if _, ok := d.classes[name]; ok {
			disjoint = false
			break
		}
	}
	if disjoint {
		d.mu.Unlock()
		return nil
	}
	for _, name := range classNames {
		delete(d.classes, name)
	}
	d.mu.Unlock()
	if update {
		d.UpdateNodeStyles()
	}
	return nil
}

// ToggleClass toggles class names on this node (Python's toggle_class).
func (d *DOMNode) ToggleClass(classNames ...string) error {
	if err := CheckIdentifiers("class name", classNames...); err != nil {
		return err
	}
	d.mu.Lock()
	changed := false
	for _, name := range classNames {
		if _, ok := d.classes[name]; ok {
			delete(d.classes, name)
			changed = true
		} else {
			d.classes[name] = struct{}{}
			changed = true
		}
	}
	d.mu.Unlock()
	if changed {
		d.UpdateNodeStyles()
	}
	return nil
}

// UpdateClassesOption configures UpdateClasses.
type UpdateClassesOption func(*updateClassesConfig)

type updateClassesConfig struct {
	update  bool
	animate bool
}

// WithUpdateClassesUpdate sets the update flag (default true).
func WithUpdateClassesUpdate(update bool) UpdateClassesOption {
	return func(config *updateClassesConfig) { config.update = update }
}

// WithUpdateClassesAnimate sets the animate flag (default true).
func WithUpdateClassesAnimate(animate bool) UpdateClassesOption {
	return func(config *updateClassesConfig) { config.animate = animate }
}

// UpdateClasses updates classes in an atomic batch (Python's update_classes).
func (d *DOMNode) UpdateClasses(classes map[string]bool, options ...UpdateClassesOption) *DOMNode {
	config := updateClassesConfig{update: true, animate: true}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	addClasses := make(map[string]struct{})
	removeClasses := make(map[string]struct{})
	for name, add := range classes {
		if add {
			addClasses[name] = struct{}{}
		} else {
			removeClasses[name] = struct{}{}
		}
	}
	d.mu.Lock()
	newClasses := make(map[string]struct{}, len(d.classes)+len(addClasses))
	for name := range d.classes {
		newClasses[name] = struct{}{}
	}
	for name := range addClasses {
		newClasses[name] = struct{}{}
	}
	for name := range removeClasses {
		delete(newClasses, name)
	}
	changed := !domStringSetsEqual(d.classes, newClasses)
	if changed {
		d.classes = newClasses
	}
	d.mu.Unlock()
	if changed && config.update {
		d.UpdateNodeStyles(config.animate)
	}
	return d
}

// ---------------------------------------------------------------------------
// CSS identifiers and selector names
// ---------------------------------------------------------------------------

// CSSIdentifier returns a CSS selector that identifies this DOM node (Python's
// css_identifier).
func (d *DOMNode) CSSIdentifier() string {
	tokens := d.className()
	if id := d.ID(); d.HasID() {
		tokens += "#" + id
	}
	return tokens
}

// CSSIdentifierStyled returns a syntax highlighted CSS identifier (Python's
// css_identifier_styled).
func (d *DOMNode) CSSIdentifierStyled() *rich.Text {
	tokens := rich.TextStyled(d.className(), nil)
	if d.HasID() {
		tokens.Append("#"+d.ID(), "bold")
	}
	if classes := d.classNamesSorted(); len(classes) > 0 {
		tokens.Append(".")
		tokens.Append(strings.Join(classes, "."), "italic")
	}
	if d.HasName() {
		tokens.Append(fmt.Sprintf("[name=%s]", d.Name()), "underline")
	}
	return tokens
}

// SelectorNames returns the set of selector names applicable to this node
// (Python's _selector_names).
func (d *DOMNode) SelectorNames() map[string]struct{} {
	selectors := map[string]struct{}{"*": {}}
	d.mu.Lock()
	for name := range d.classes {
		selectors["."+name] = struct{}{}
	}
	id, hasID := d.id, d.hasID
	d.mu.Unlock()
	for name := range d.cssTypes() {
		selectors[name] = struct{}{}
	}
	if hasID {
		selectors["#"+id] = struct{}{}
	}
	return selectors
}

// cssTypes returns the CSS type names used for selector prefiltering (Python's
// instance `_css_types`: the names of all CSS bases, including DOMNode).
func (d *DOMNode) cssTypes() map[string]struct{} {
	result := make(map[string]struct{})
	for _, node := range d.classChain() {
		if name := domTypeCSSNameIncludingBase(node); name != "" {
			result[name] = struct{}{}
		}
	}
	return result
}

// CSSTypeName returns the node's CSS type name (Python's _css_type_name; ""
// for a bare DOMNode).
func (d *DOMNode) CSSTypeName() string {
	chain := d.classChain()
	if len(chain) == 0 {
		return ""
	}
	return domTypeCSSName(chain[0])
}

// CSSTypeNames returns the set of CSS type names this node matches (Python's
// _css_type_names). A bare DOMNode has an empty set, matching upstream.
func (d *DOMNode) CSSTypeNames() map[string]struct{} {
	result := make(map[string]struct{})
	chain := d.classChain()
	if len(chain) == 0 || domIsBaseDOMNodeType(chain[0].typ) {
		return result
	}
	for _, node := range chain {
		if name := domTypeCSSNameIncludingBase(node); name != "" {
			result[name] = struct{}{}
		}
	}
	return result
}

// HasCSSTypeName reports whether name is one of the node's CSS type names. It
// implements SelectorNode.
func (d *DOMNode) HasCSSTypeName(name string) bool {
	_, ok := d.CSSTypeNames()[name]
	return ok
}

// ---------------------------------------------------------------------------
// Pseudo classes
// ---------------------------------------------------------------------------

// pseudoClassChecks returns the pseudo-class checks for the dynamic type.
func (d *DOMNode) pseudoClassChecks() map[string]func(*DOMNode) bool {
	for _, node := range d.classChain() {
		if checks, ok := domTypePseudoClasses(node); ok {
			return checks
		}
	}
	return nil
}

// GetPseudoClasses returns the names of the pseudo classes currently matching
// this node (Python's get_pseudo_classes).
func (d *DOMNode) GetPseudoClasses() map[string]struct{} {
	checks := d.pseudoClassChecks()
	result := make(map[string]struct{}, len(checks))
	for name, check := range checks {
		if check != nil && check(d) {
			result[name] = struct{}{}
		}
	}
	return result
}

// PseudoClasses returns the pseudo classes matching this node (Python's
// pseudo_classes property).
func (d *DOMNode) PseudoClasses() map[string]struct{} { return d.GetPseudoClasses() }

// HasPseudoClass reports whether the node has the given pseudo class (Python's
// has_pseudo_class).
func (d *DOMNode) HasPseudoClass(name string) bool {
	check, ok := d.pseudoClassChecks()[name]
	if !ok || check == nil {
		return false
	}
	return check(d)
}

// HasPseudoClasses reports whether the node has all of the given pseudo
// classes (Python's has_pseudo_classes). It implements SelectorNode.
func (d *DOMNode) HasPseudoClasses(pseudoClasses map[string]struct{}) bool {
	if len(pseudoClasses) == 0 {
		return true
	}
	checks := d.pseudoClassChecks()
	for name := range pseudoClasses {
		check, ok := checks[name]
		if !ok || check == nil || !check(d) {
			return false
		}
	}
	return true
}

// PseudoClassesCacheKey returns a cache key that changes when pseudo classes
// change (Python's _pseudo_classes_cache_key). Derived types may declare
// PseudoClassesCacheKey() string to override it.
func (d *DOMNode) PseudoClassesCacheKey() string {
	if w := widgetOf(d.outerSelf()); w != nil {
		if hook, ok := domOverride[interface{ PseudoClassesCacheKey() string }](d.outerSelf()); ok {
			return hook.PseudoClassesCacheKey()
		}
		return w.PseudoClassesCacheKey()
	}
	present := d.GetPseudoClasses()
	if len(present) == 0 {
		return ""
	}
	names := make([]string, 0, len(present))
	for name := range present {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, "\x00")
}

// ---------------------------------------------------------------------------
// Children
// ---------------------------------------------------------------------------

// Children returns a copy of the node's children (Python's children property).
func (d *DOMNode) Children() []any {
	if d.nodes == nil {
		return nil
	}
	return d.nodes.Values()
}

// DirectChildren returns the immediate children (used by DOMQuery).
func (d *DOMNode) DirectChildren() []any { return d.Children() }

// DisplayedChildren returns the children where display is true (Python's
// displayed_children).
func (d *DOMNode) DisplayedChildren() []any {
	if d.nodes == nil {
		return nil
	}
	return append([]any(nil), d.nodes.Displayed()...)
}

// DisplayedAndVisibleChildren returns the children where display and visible
// are both true (Python's displayed_and_visible_children).
func (d *DOMNode) DisplayedAndVisibleChildren() []any {
	if d.nodes == nil {
		return nil
	}
	return append([]any(nil), d.nodes.DisplayedAndVisible()...)
}

// IsEmpty reports whether there are no displayed children (Python's is_empty).
func (d *DOMNode) IsEmpty() bool {
	if d.nodes == nil {
		return true
	}
	for _, child := range d.nodes.Values() {
		if childNode := domNodeOf(child); childNode != nil {
			if childNode.Display() {
				return false
			}
		} else {
			return false
		}
	}
	return true
}

// ComposeAddChild adds a node to children during composition (Python's
// compose_add_child). Unlike AddChild it does not attach the child.
func (d *DOMNode) ComposeAddChild(widget any) error {
	childNode := domNodeOf(widget)
	if childNode == nil {
		return NewDOMError(fmt.Sprintf("expected a DOM node, got %T", widget))
	}
	return d.nodes.Append(domOuterOf(childNode))
}

// AddChild adds a new child node and attaches it (Python's _add_child).
func (d *DOMNode) AddChild(node any) error {
	childNode := domNodeOf(node)
	if childNode == nil {
		return NewDOMError(fmt.Sprintf("expected a DOM node, got %T", node))
	}
	if err := d.nodes.Append(domOuterOf(childNode)); err != nil {
		return err
	}
	childNode.MessagePump.Attach(&d.MessagePump)
	return nil
}

// AddChildren adds multiple children (Python's _add_children).
func (d *DOMNode) AddChildren(nodes ...any) error {
	for _, node := range nodes {
		childNode := domNodeOf(node)
		if childNode == nil {
			continue
		}
		childNode.MessagePump.Attach(&d.MessagePump)
		if err := d.nodes.Append(domOuterOf(childNode)); err != nil {
			return err
		}
		if provider, ok := node.(interface{ PendingChildren() []any }); ok {
			if pending := provider.PendingChildren(); len(pending) > 0 {
				if err := d.AddChildren(pending...); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// SortChildrenOption configures SortChildren.
type SortChildrenOption func(*sortChildrenConfig)

type sortChildrenConfig struct {
	key     func(any) any
	reverse bool
}

// WithSortChildrenKey sets the key function (Python's key=...).
func WithSortChildrenKey(key func(any) any) SortChildrenOption {
	return func(config *sortChildrenConfig) { config.key = key }
}

// WithSortChildrenReverse sorts in descending order (Python's reverse=True).
func WithSortChildrenReverse(reverse bool) SortChildrenOption {
	return func(config *sortChildrenConfig) { config.reverse = reverse }
}

// SortChildren sorts child widgets, optionally by a key function (Python's
// sort_children). Without a key the children are sorted by their sort_order.
func (d *DOMNode) SortChildren(options ...SortChildrenOption) {
	if d.nodes == nil {
		return
	}
	config := sortChildrenConfig{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	if config.key == nil {
		d.nodes.Sort(config.reverse)
	} else {
		key := config.key
		d.nodes.SortFunc(func(first, second any) int {
			return domCompareValues(key(first), key(second))
		}, config.reverse)
	}
	d.requestRefresh(WithDOMRefreshLayout(true))
}

// domCompareValues compares two sort keys (ints, uints, floats, strings, bools).
func domCompareValues(first, second any) int {
	firstValue := reflect.ValueOf(first)
	secondValue := reflect.ValueOf(second)
	if !firstValue.IsValid() || !secondValue.IsValid() {
		return 0
	}
	if firstValue.Kind() == reflect.String && secondValue.Kind() == reflect.String {
		return strings.Compare(firstValue.String(), secondValue.String())
	}
	if firstNumber, ok := domValueAsFloat(firstValue); ok {
		if secondNumber, ok := domValueAsFloat(secondValue); ok {
			switch {
			case firstNumber < secondNumber:
				return -1
			case firstNumber > secondNumber:
				return 1
			default:
				return 0
			}
		}
	}
	if firstValue.Kind() == reflect.Bool && secondValue.Kind() == reflect.Bool {
		if firstValue.Bool() == secondValue.Bool() {
			return 0
		}
		if firstValue.Bool() {
			return 1
		}
		return -1
	}
	return strings.Compare(fmt.Sprint(first), fmt.Sprint(second))
}

func domValueAsFloat(value reflect.Value) (float64, bool) {
	for value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return 0, false
		}
		value = value.Elem()
	}
	switch value.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(value.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(value.Uint()), true
	case reflect.Float32, reflect.Float64:
		return value.Float(), true
	default:
		return 0, false
	}
}

// ---------------------------------------------------------------------------
// Walking
// ---------------------------------------------------------------------------

// WalkMethod is a valid walking method for WalkChildrenWithOptions (Python's
// WalkMethod).
type WalkMethod string

// Walk methods.
const (
	// WalkMethodDepth walks depth first (parents first).
	WalkMethodDepth WalkMethod = "depth"
	// WalkMethodBreadth walks breadth first.
	WalkMethodBreadth WalkMethod = "breadth"
)

// WalkChildrenOptions configures WalkChildrenWithOptions (Python's
// walk_children keyword arguments).
type WalkChildrenOptions struct {
	// FilterType filters nodes by type, or nil for all nodes.
	FilterType reflect.Type
	// WithSelf includes the root node.
	WithSelf bool
	// Method is "depth" (default) or "breadth".
	Method WalkMethod
	// Reverse reverses the resulting order.
	Reverse bool
}

// WalkChildren walks the subtree rooted at this node and returns every
// descendant (Python's walk_children with default options: depth first,
// excluding self). It satisfies the css_stylesheet/css_query walker hook.
func (d *DOMNode) WalkChildren(withSelf bool, reverse bool) []any {
	return d.WalkChildrenWithOptions(WalkChildrenOptions{WithSelf: withSelf, Reverse: reverse})
}

// WalkChildrenWithOptions walks the subtree rooted at this node (Python's
// walk_children).
func (d *DOMNode) WalkChildrenWithOptions(options WalkChildrenOptions) []any {
	var filter func(any) bool
	if options.FilterType != nil {
		filterType := options.FilterType
		filter = func(node any) bool { return domNodeIsInstance(node, filterType) }
	}
	var nodes []any
	if options.Method == WalkMethodBreadth {
		nodes = domWalkBreadthFirst(d, filter, options.WithSelf)
	} else {
		nodes = domWalkDepthFirst(d, filter, options.WithSelf)
	}
	if options.Reverse {
		domReverseAny(nodes)
	}
	return nodes
}

// StyleChildren returns all descendants in depth-first order, reversed when
// reverse is true (the StylesChildWalker hook).
func (d *DOMNode) StyleChildren(reverse bool) []any {
	return d.WalkChildren(false, reverse)
}

func domReverseAny(values []any) {
	for left, right := 0, len(values)-1; left < right; left, right = left+1, right-1 {
		values[left], values[right] = values[right], values[left]
	}
}

// domWalkDepthFirst walks the subtree depth first (Python's walk_depth_first).
func domWalkDepthFirst(root *DOMNode, filter func(any) bool, withRoot bool) []any {
	if root == nil {
		return nil
	}
	var result []any
	if withRoot {
		rootOuter := domOuterOf(root)
		if filter == nil || filter(rootOuter) {
			result = append(result, rootOuter)
		}
	}
	type frame struct {
		children []any
		index    int
	}
	var stack []frame
	if root.nodes != nil {
		if children := root.nodes.Values(); len(children) > 0 {
			stack = append(stack, frame{children: children})
		}
	}
	for len(stack) > 0 {
		top := &stack[len(stack)-1]
		if top.index >= len(top.children) {
			stack = stack[:len(stack)-1]
			continue
		}
		child := top.children[top.index]
		top.index++
		if filter == nil || filter(child) {
			result = append(result, child)
		}
		if childNode := domNodeOf(child); childNode != nil && childNode.nodes != nil {
			if children := childNode.nodes.Values(); len(children) > 0 {
				stack = append(stack, frame{children: children})
			}
		}
	}
	return result
}

// domWalkBreadthFirst walks the subtree breadth first (Python's
// walk_breadth_first).
func domWalkBreadthFirst(root *DOMNode, filter func(any) bool, withRoot bool) []any {
	if root == nil {
		return nil
	}
	var result []any
	if withRoot {
		rootOuter := domOuterOf(root)
		if filter == nil || filter(rootOuter) {
			result = append(result, rootOuter)
		}
	}
	var queue []any
	if root.nodes != nil {
		queue = append(queue, root.nodes.Values()...)
	}
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		if filter == nil || filter(node) {
			result = append(result, node)
		}
		if childNode := domNodeOf(node); childNode != nil && childNode.nodes != nil {
			queue = append(queue, childNode.nodes.Values()...)
		}
	}
	return result
}

// domWalkBreadthSearchID walks breadth first searching for a node with the
// given id, using the NodeList ID index (Python's walk_breadth_search_id).
func domWalkBreadthSearchID(root *DOMNode, nodeID string, withRoot bool) any {
	if root == nil {
		return nil
	}
	if withRoot && root.HasID() && root.ID() == nodeID {
		return domOuterOf(root)
	}
	queue := []*DOMNode{root}
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		if node.nodes == nil {
			continue
		}
		if found, ok := node.nodes.GetByID(nodeID); ok {
			return found
		}
		for _, child := range node.nodes.Values() {
			if childNode := domNodeOf(child); childNode != nil {
				queue = append(queue, childNode)
			}
		}
	}
	return nil
}

// domNodeIsInstance reports whether node is an instance of target, following
// the embedding chain (Python's isinstance(node, target)).
func domNodeIsInstance(node any, target reflect.Type) bool {
	if target == nil {
		return true
	}
	if node == nil {
		return false
	}
	if target.Kind() == reflect.Interface {
		nodeType := reflect.TypeOf(node)
		return nodeType != nil && nodeType.Implements(target)
	}
	normalized := domNormalizeType(target)
	for _, typeNode := range buildTypeChain(node) {
		if domNormalizeType(typeNode.typ) == normalized {
			return true
		}
	}
	nodeType := reflect.TypeOf(node)
	if nodeType != nil && (nodeType.AssignableTo(target) || domDerefType(nodeType) == normalized) {
		return true
	}
	return false
}

// ---------------------------------------------------------------------------
// Queries
// ---------------------------------------------------------------------------

// domTypeNameFromSelector returns the CSS selector name for a type selector
// argument (a reflect.Type or a sample value).
func domSelectorTypeName(selector any) string {
	if nodeType, ok := selector.(reflect.Type); ok {
		return domTypeCSSNameForType(nodeType)
	}
	return domTypeCSSNameForType(reflect.TypeOf(selector))
}

// domSelectorString converts a query selector argument to a string.
func domSelectorString(selector any) (string, bool) {
	switch value := selector.(type) {
	case string:
		return value, true
	case reflect.Type:
		return domTypeCSSNameForType(value), true
	case nil:
		return "", false
	}
	return domTypeCSSNameForType(reflect.TypeOf(selector)), true
}

// domNilSelectorError is the error produced for a nil query selector
// (Python: AttributeError "'NoneType' object has no attribute '__name__'").
func domNilSelectorError() error {
	return NewDOMAttributeError("'NoneType' object has no attribute '__name__'")
}

// domSelectorRepr formats the original selector argument like Python's repr.
func domSelectorRepr(selector any, querySelector string) string {
	if _, ok := selector.(string); ok {
		return txpycompat.StrRepr(querySelector)
	}
	if _, ok := selector.(reflect.Type); ok {
		return "<class " + txpycompat.StrRepr(querySelector) + ">"
	}
	if selector == nil {
		return "None"
	}
	return "<class " + txpycompat.StrRepr(querySelector) + ">"
}

func domExpectType(expectType []reflect.Type) reflect.Type {
	if len(expectType) > 0 {
		return expectType[0]
	}
	return nil
}

func domWrongTypeMessage(selector string, expect reflect.Type, node any) string {
	return fmt.Sprintf(
		"Node matching %s is the wrong type; expected type %s, found %s",
		txpycompat.StrRepr(selector), txpycompat.StrRepr(domTypeName(expect)), domRepr(node),
	)
}

// Query returns a DOMQuery for children matching a selector or widget type
// (Python's query).
func (d *DOMNode) Query(selector any) (*DOMQuery, error) {
	return d.newQuery(selector, true)
}

// QueryChildren returns a DOMQuery for immediate children matching a selector
// or widget type (Python's query_children).
func (d *DOMNode) QueryChildren(selector any) (*DOMQuery, error) {
	return d.newQuery(selector, false)
}

func (d *DOMNode) newQuery(selector any, deep bool) (*DOMQuery, error) {
	base := d.GetDOMBase()
	outer := domOuterOf(base)
	options := make([]DOMQueryOption, 0, 2)
	if !deep {
		options = append(options, WithQueryDeep(false))
	}
	if selector != nil {
		if text, ok := selector.(string); ok {
			options = append(options, WithQueryFilter(text))
		} else {
			options = append(options, WithQueryFilter(domSelectorTypeName(selector)))
		}
	}
	return NewDOMQuery(outer, options...)
}

// QueryOne gets a widget from this node's descendants that matches a selector
// or widget type (Python's query_one).
func (d *DOMNode) QueryOne(selector any, expectType ...reflect.Type) (any, error) {
	base := d.GetDOMBase()
	base.ensureDOMInit()
	querySelector, ok := domSelectorString(selector)
	if !ok {
		return nil, domNilSelectorError()
	}
	expect := domExpectType(expectType)

	if txcss.IsIDSelector(querySelector) {
		key := queryOneCacheKey{updates: base.nodes.Updates(), selector: querySelector, expectType: expect}
		if cached, found := base.queryOneCache.Get(key); found {
			return cached, nil
		}
		if node := domWalkBreadthSearchID(base, querySelector[1:], false); node != nil {
			if expect != nil && !domNodeIsInstance(node, expect) {
				return nil, NewWrongType(domWrongTypeMessage(querySelector, expect, node))
			}
			base.queryOneCache.Set(key, node)
			return node, nil
		}
		return nil, NewNoMatches(fmt.Sprintf("No nodes match %s on %s", txpycompat.StrRepr(querySelector), domRepr(domOuterOf(base))))
	}

	selectorSet, err := txcss.ParseSelectors(querySelector)
	if err != nil {
		if txcsstokenizer.IsTokenError(err) {
			return nil, NewInvalidQueryFormat(fmt.Sprintf(
				"Unable to parse %s as a query; check for syntax errors", txpycompat.StrRepr(querySelector),
			))
		}
		return nil, err
	}

	simple := true
	for _, selectors := range selectorSet {
		if !selectors.IsSimple() {
			simple = false
			break
		}
	}
	var key queryOneCacheKey
	if simple {
		key = queryOneCacheKey{updates: base.nodes.Updates(), selector: querySelector, expectType: expect}
		if cached, found := base.queryOneCache.Get(key); found {
			return cached, nil
		}
	}

	for _, node := range domWalkBreadthFirst(base, nil, false) {
		if !txcss.Match(selectorSet, node) {
			continue
		}
		if expect != nil && !domNodeIsInstance(node, expect) {
			return nil, NewWrongType(domWrongTypeMessage(querySelector, expect, node))
		}
		if simple {
			base.queryOneCache.Set(key, node)
		}
		return node, nil
	}
	return nil, NewNoMatches(fmt.Sprintf("No nodes match %s on %s", txpycompat.StrRepr(querySelector), domRepr(domOuterOf(base))))
}

// GetChildByType returns the first immediate child whose dynamic type is T,
// matching the exact type only (Python's get_child_by_type). T is usually a
// pointer type such as *ContentTabs.
func (d *DOMNode) GetChildByType[T any]() (T, error) {
	var zero T
	targetType := reflect.TypeFor[T]()
	for _, child := range d.Children() {
		if value, ok := child.(T); ok {
			return value, nil
		}
	}
	return zero, NewNoMatches(fmt.Sprintf(
		"No immediate child of type %s; %s", domTypeName(targetType), domRepr(d.outerSelf()),
	))
}

// QueryOneAs gets a descendant matching selector and converts it to T
// (typically a concrete widget pointer such as *Label). When selector is nil
// the selector is derived from T's CSS type name.
func (d *DOMNode) QueryOneAs[T any](selector any) (T, error) {
	var zero T
	if selector == nil {
		selector = reflect.TypeFor[T]()
	}
	node, err := d.QueryOne(selector)
	if err != nil {
		return zero, err
	}
	value, ok := node.(T)
	if !ok {
		querySelector, _ := domSelectorString(selector)
		return zero, NewWrongType(domWrongTypeMessage(querySelector, reflect.TypeFor[T](), node))
	}
	return value, nil
}

// QueryAs gets all descendants matching selector and converts the matching
// nodes to T. Nodes that are not assignable to T are skipped.
func (d *DOMNode) QueryAs[T any](selector any) ([]T, error) {
	if selector == nil {
		selector = reflect.TypeFor[T]()
	}
	query, err := d.Query(selector)
	if err != nil {
		return nil, err
	}
	var results []T
	for node := range query.All() {
		if value, ok := node.(T); ok {
			results = append(results, value)
		}
	}
	return results, nil
}

// QueryOneOptional is QueryOne but returns (nil, nil) when there is no match
// (Python's query_one_optional).
func (d *DOMNode) QueryOneOptional(selector any, expectType ...reflect.Type) (any, error) {
	node, err := d.QueryOne(selector, expectType...)
	if err != nil {
		var noMatches *NoMatches
		if errorsAsNoMatches(err, &noMatches) {
			return nil, nil
		}
		return nil, err
	}
	return node, nil
}

// errorsAsNoMatches reports whether err is a *NoMatches.
func errorsAsNoMatches(err error, target **NoMatches) bool {
	if matches, ok := err.(*NoMatches); ok {
		*target = matches
		return true
	}
	return false
}

// QueryExactlyOne is like QueryOne but returns a *TooManyMatches error if more
// than one node matches (Python's query_exactly_one).
func (d *DOMNode) QueryExactlyOne(selector any, expectType ...reflect.Type) (any, error) {
	base := d.GetDOMBase()
	base.ensureDOMInit()
	querySelector, ok := domSelectorString(selector)
	if !ok {
		return nil, domNilSelectorError()
	}
	expect := domExpectType(expectType)

	selectorSet, err := txcss.ParseSelectors(querySelector)
	if err != nil {
		if txcsstokenizer.IsTokenError(err) {
			return nil, NewInvalidQueryFormat(fmt.Sprintf(
				"Unable to parse %s as a query; check for syntax errors", txpycompat.StrRepr(querySelector),
			))
		}
		return nil, err
	}

	simple := true
	for _, selectors := range selectorSet {
		if !selectors.IsSimple() {
			simple = false
			break
		}
	}
	var key queryOneCacheKey
	if simple {
		key = queryOneCacheKey{updates: base.nodes.Updates(), selector: querySelector, expectType: expect}
		if cached, found := base.queryOneCache.Get(key); found {
			return cached, nil
		}
	}

	children := domWalkBreadthFirst(base, nil, false)
	for index, node := range children {
		if !txcss.Match(selectorSet, node) {
			continue
		}
		if expect != nil && !domNodeIsInstance(node, expect) {
			return nil, NewWrongType(domWrongTypeMessage(querySelector, expect, node))
		}
		for _, laterNode := range children[index+1:] {
			if txcss.Match(selectorSet, laterNode) {
				return nil, NewTooManyMatches("Call to query_one resulted in more than one matched node")
			}
		}
		if simple {
			base.queryOneCache.Set(key, node)
		}
		return node, nil
	}
	return nil, NewNoMatches(fmt.Sprintf("No nodes match %s on %s", txpycompat.StrRepr(querySelector), domRepr(domOuterOf(base))))
}

// QueryAncestor gets an ancestor which matches a query (Python's
// query_ancestor).
func (d *DOMNode) QueryAncestor(selector any, expectType ...reflect.Type) (any, error) {
	base := d.GetDOMBase()
	base.ensureDOMInit()
	querySelector, ok := domSelectorString(selector)
	if !ok {
		return nil, domNilSelectorError()
	}
	expect := domExpectType(expectType)

	selectorSet, err := txcss.ParseSelectors(querySelector)
	if err != nil {
		if txcsstokenizer.IsTokenError(err) {
			return nil, NewInvalidQueryFormat(fmt.Sprintf(
				"Unable to parse %s as a query; check for syntax errors", txpycompat.StrRepr(querySelector),
			))
		}
		return nil, err
	}
	if parent := base.ParentDOMNode(); parent != nil {
		for _, node := range parent.AncestorsWithSelf() {
			if !txcss.Match(selectorSet, node) {
				continue
			}
			if expect != nil && !domNodeIsInstance(node, expect) {
				continue
			}
			return node, nil
		}
	}
	return nil, NewNoMatches(fmt.Sprintf(
		"No ancestor matches %s on %s",
		domSelectorRepr(selector, querySelector), domRepr(d.outerSelf()),
	))
}

// GetChildByID returns the first immediate child with the given ID (the Widget
// method, provided here for convenience).
func (d *DOMNode) GetChildByID(id string, expectType ...reflect.Type) (any, error) {
	base := d.GetDOMBase()
	var child any
	var found bool
	if base.nodes != nil {
		child, found = base.nodes.GetByID(id)
	}
	if !found {
		return nil, NewNoMatches(fmt.Sprintf("No child found with id=%s", txpycompat.StrRepr(id)))
	}
	expect := domExpectType(expectType)
	if expect != nil && !domNodeIsInstance(child, expect) {
		return nil, NewWrongType(fmt.Sprintf(
			"Child with id=%s is the wrong type; expected type %s, found %s",
			txpycompat.StrRepr(id), txpycompat.StrRepr(domTypeName(expect)), domRepr(child),
		))
	}
	return child, nil
}

// GetWidgetByID returns the first descendant with the given ID (the Widget
// method, provided here for convenience).
func (d *DOMNode) GetWidgetByID(id string, expectType ...reflect.Type) (any, error) {
	widget, err := d.QueryOne("#" + id)
	if err != nil {
		return nil, err
	}
	expect := domExpectType(expectType)
	if expect != nil && !domNodeIsInstance(widget, expect) {
		return nil, NewWrongType(fmt.Sprintf(
			"Descendant with id=%s is the wrong type; expected type %s, found %s",
			txpycompat.StrRepr(id), txpycompat.StrRepr(domTypeName(expect)), domRepr(widget),
		))
	}
	return widget, nil
}

// ---------------------------------------------------------------------------
// Styles access
// ---------------------------------------------------------------------------

// Styles returns the node's combined render styles (Python's `styles`
// attribute).
func (d *DOMNode) Styles() *txcss.RenderStyles {
	d.ensureDOMInit()
	return d.styles
}

// BaseStyles returns the CSS styles storage (Python's `_css_styles`).
func (d *DOMNode) BaseStyles() *txcss.Styles {
	d.ensureDOMInit()
	return d.cssStyles
}

// InlineStyles returns the inline styles storage (Python's `_inline_styles`).
func (d *DOMNode) InlineStyles() *txcss.Styles {
	d.ensureDOMInit()
	return d.inlineStyles
}

// ComponentStyles returns the current map of component class names to render
// styles (Python's `_component_styles`). The stylesheet never mutates the map
// in place (it publishes a new map under d.mu), so a returned map is a stable
// snapshot.
func (d *DOMNode) ComponentStyles() map[string]*txcss.RenderStyles {
	d.ensureDOMInit()
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.componentStyles
}

// GetComponentStyles returns a combined RenderStyles for the named component
// classes (Python's get_component_styles). A missing component returns a
// *DOMKeyError.
func (d *DOMNode) GetComponentStyles(names ...string) (*txcss.RenderStyles, error) {
	d.ensureDOMInit()
	styles := txcss.NewRenderStyles(d.outerSelf(), txcss.NewStyles(), txcss.NewStyles())
	// Read the published pointers under the lock the stylesheet uses to
	// publish new component styles, then merge them outside the lock.
	components := make([]*txcss.RenderStyles, len(names))
	d.mu.Lock()
	for index, name := range names {
		componentStyles, ok := d.componentStyles[name]
		if !ok {
			d.mu.Unlock()
			return nil, NewDOMKeyError(fmt.Sprintf("No %s key in COMPONENT_CLASSES", txpycompat.StrRepr(name)))
		}
		components[index] = componentStyles
	}
	d.mu.Unlock()
	for _, componentStyles := range components {
		if componentStyles != nil {
			if componentStyles.Node != nil {
				styles.UpdateNode(componentStyles.Node)
			}
			if base := componentStyles.Base(); base != nil {
				styles.Base().Merge(base)
			}
			if inline := componentStyles.Inline(); inline != nil {
				styles.Inline().Merge(inline)
			}
		}
		styles.Updates++
	}
	return styles, nil
}

// GetComponentClasses returns the component classes available to this node,
// inherited from its bases (Python's _get_component_classes).
func (d *DOMNode) GetComponentClasses() map[string]struct{} {
	result := map[string]struct{}{}
	for _, node := range d.classChain() {
		if classes, ok := domTypeComponentClasses(node); ok {
			for _, name := range classes {
				result[name] = struct{}{}
			}
		}
		if inherit, present := domTypeInheritComponentClasses(node); present && !inherit {
			break
		}
	}
	return result
}

// ComponentClasses returns the component classes available to this node.
func (d *DOMNode) ComponentClasses() map[string]struct{} { return d.GetComponentClasses() }

// NewComponentNode creates a virtual component node with the given CSS class
// attached to this node (used when processing COMPONENT_CLASSES).
func (d *DOMNode) NewComponentNode(component string) any {
	virtual := NewDOMNode(WithDOMClasses(component))
	virtual.MessagePump.Attach(&d.MessagePump)
	return virtual
}

// SetStyles sets custom styles on this node (Python's set_styles).
//
// css is parsed as TCSS declarations when non-empty; updateStyles are applied
// as individual style properties (Python's **update_styles keyword arguments).
func (d *DOMNode) SetStyles(css string, updateStyles ...map[string]any) (*DOMNode, error) {
	d.ensureDOMInit()
	if css != "" {
		newStyles, err := txcss.ParseDeclarations(css, txcsstypes.CSSLocation{Path: "set_styles", Variable: ""})
		if err != nil {
			var declarationError *txcsserrors.DeclarationError
			if errorsAsDeclarationError(err, &declarationError) {
				return d, txcsserrors.NewDeclarationError(declarationError.Name, declarationError.Token, declarationError.Message)
			}
			return d, err
		}
		d.inlineStyles.Merge(newStyles)
		d.requestRefresh(WithDOMRefreshLayout(true))
	}
	for _, updates := range updateStyles {
		for key, value := range updates {
			if err := d.styles.SetStyleProperty(key, value); err != nil {
				return d, err
			}
		}
	}
	return d, nil
}

func errorsAsDeclarationError(err error, target **txcsserrors.DeclarationError) bool {
	if declarationError, ok := err.(*txcsserrors.DeclarationError); ok {
		*target = declarationError
		return true
	}
	return false
}

// UpdateNodeStyles requests an update of this node's styles (Python's
// update_node_styles).
func (d *DOMNode) UpdateNodeStyles(animate ...bool) {
	useAnimate := true
	if len(animate) > 0 {
		useAnimate = animate[0]
	}
	app := d.App()
	if app == nil {
		return
	}
	node := d.outerSelf()
	if updater, ok := app.(interface {
		UpdateStyles(node any, animate ...bool)
	}); ok {
		updater.UpdateStyles(node, useAnimate)
		return
	}
	if updater, ok := app.(interface {
		UpdateStyles(node any, animate bool)
	}); ok {
		updater.UpdateStyles(node, useAnimate)
		return
	}
	if updater, ok := app.(interface {
		UpdateStyles(node any)
	}); ok {
		updater.UpdateStyles(node)
	}
}

// NodesUpdated marks the node's child list as updated (StylesNodesUpdater
// hook; Python's node._nodes.updated()).
func (d *DOMNode) NodesUpdated() {
	if d.nodes != nil {
		d.nodes.Updated()
	}
}

// NotifyStyleUpdate is called after styles are updated (Python's
// notify_style_update). Subclasses may override it.
func (d *DOMNode) NotifyStyleUpdate() {}

// SetPseudoStyleFlags stores the pseudo-class style flags computed by
// Stylesheet.Apply (Python's _has_hover_style etc.).
func (d *DOMNode) SetPseudoStyleFlags(flags StylesheetPseudoFlags) {
	d.mu.Lock()
	d.hasHoverStyle = flags.HasHoverStyle
	d.hasFocusWithin = flags.HasFocusWithin
	d.hasOrderStyle = flags.HasOrderStyle
	d.hasOddOrEven = flags.HasOddOrEven
	d.mu.Unlock()
}

// HasHoverStyle reports whether the node has a :hover rule (Python's
// _has_hover_style).
func (d *DOMNode) HasHoverStyle() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.hasHoverStyle
}

// HasFocusWithinStyle reports whether the node has a :focus-within rule.
func (d *DOMNode) HasFocusWithinStyle() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.hasFocusWithin
}

// HasOrderStyle reports whether the node has an ordered dependent pseudo-style
// rule.
func (d *DOMNode) HasOrderStyle() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.hasOrderStyle
}

// HasOddOrEvenStyle reports whether the node has an :odd or :even rule.
func (d *DOMNode) HasOddOrEvenStyle() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.hasOddOrEven
}

// ResetStyles resets styles back to their initial state (Python's
// reset_styles).
func (d *DOMNode) ResetStyles() {
	for _, node := range d.WalkChildrenWithOptions(WalkChildrenOptions{WithSelf: true}) {
		child := domNodeOf(node)
		if child == nil {
			continue
		}
		if child.cssStyles != nil {
			child.cssStyles.Reset()
		}
		domMarkDirty(node)
	}
}

// domMarkDirty marks a widget dirty and records that layout is required.
func domMarkDirty(node any) {
	if node == nil {
		return
	}
	if w := widgetOf(node); w != nil {
		w.MarkDirty()
		w.SetLayoutRequired(true)
		return
	}
	if dirty, ok := node.(interface{ SetDirty() }); ok {
		dirty.SetDirty()
	} else if dirty, ok := node.(interface{ MarkDirty() }); ok {
		dirty.MarkDirty()
	}
	if required, ok := node.(interface{ SetLayoutRequired(bool) }); ok {
		required.SetLayoutRequired(true)
	}
}

// DOMRefreshOptions holds the keyword arguments of DOMNode.refresh.
type DOMRefreshOptions struct {
	// Repaint requests a repaint (default true).
	Repaint bool
	// Layout requests a layout (default false).
	Layout bool
	// Recompose requests a recompose (default false).
	Recompose bool
}

// DOMRefreshOption configures DOMNode.Refresh.
type DOMRefreshOption func(*DOMRefreshOptions)

// WithDOMRefreshRepaint sets the repaint flag (Python's repaint=...).
func WithDOMRefreshRepaint(repaint bool) DOMRefreshOption {
	return func(options *DOMRefreshOptions) { options.Repaint = repaint }
}

// WithDOMRefreshLayout sets the layout flag (Python's layout=...).
func WithDOMRefreshLayout(layout bool) DOMRefreshOption {
	return func(options *DOMRefreshOptions) { options.Layout = layout }
}

// WithDOMRefreshRecompose sets the recompose flag (Python's recompose=...).
func WithDOMRefreshRecompose(recompose bool) DOMRefreshOption {
	return func(options *DOMRefreshOptions) { options.Recompose = recompose }
}

// DefaultDOMRefreshOptions returns Python's refresh defaults: repaint=true,
// layout=false, recompose=false.
func DefaultDOMRefreshOptions() DOMRefreshOptions {
	return DOMRefreshOptions{Repaint: true}
}

// Refresh requests a refresh of this node (Python's DOMNode.refresh). The base
// implementation is a no-op; Widget overrides it.
func (d *DOMNode) Refresh(options ...DOMRefreshOption) *DOMNode {
	return d
}

// requestRefresh dispatches to the widget's Refresh (or a subclass override)
// when the node belongs to a widget, otherwise to the base no-op Refresh.
func (d *DOMNode) requestRefresh(options ...DOMRefreshOption) {
	outer := d.outerSelf()
	if hook, ok := domOverride[interface {
		Refresh(...DOMRefreshOption) *Widget
	}](outer); ok {
		hook.Refresh(options...)
		return
	}
	if w := widgetOf(outer); w != nil {
		w.Refresh(options...)
		return
	}
	if hook, ok := domOverride[interface {
		Refresh(...DOMRefreshOption) *DOMNode
	}](outer); ok {
		hook.Refresh(options...)
		return
	}
	d.Refresh(options...)
}

// RefreshNodeFull requests a refresh with all three flags (query hook).
func (d *DOMNode) RefreshNodeFull(repaint, layout, recompose bool) {
	d.requestRefresh(
		WithDOMRefreshRepaint(repaint),
		WithDOMRefreshLayout(layout),
		WithDOMRefreshRecompose(recompose),
	)
}

// RefreshNode requests a refresh with layout and repaint flags (the
// StylesRefreshNode hook).
func (d *DOMNode) RefreshNode(layout bool, repaint bool) {
	d.RefreshNodeFull(repaint, layout, false)
}

// RefreshNodeSimple requests a repaint refresh (the stylesheet refresh hook).
func (d *DOMNode) RefreshNodeSimple() { d.requestRefresh() }

// RefreshBindings prompts widgets such as the Footer to update the display of
// key bindings (Python's refresh_bindings).
func (d *DOMNode) RefreshBindings() {
	if hook, ok := domOverride[interface{ RefreshBindings() }](d.outerSelf()); ok {
		hook.RefreshBindings()
		return
	}
	if !d.IsMounted() {
		return
	}
	screen := d.Screen()
	if screen == nil {
		return
	}
	screenNode := domNodeOf(screen)
	if screenNode == nil || screenNode == d {
		return
	}
	screenNode.RefreshBindings()
}

// ---------------------------------------------------------------------------
// display / visibility
// ---------------------------------------------------------------------------

// Display reports whether the node should be displayed (Python's display
// property).
func (d *DOMNode) Display() bool {
	if d.styles != nil && d.styles.Display() == txcsstypes.DisplayNone {
		return false
	}
	return !(d.IsClosing() || d.IsClosed() || d.IsPruning())
}

// SetDisplay sets the display CSS property from a bool (Python's display
// setter with True/False): true sets "block", false sets "none".
func (d *DOMNode) SetDisplay(value bool) {
	d.ensureDOMInit()
	if value {
		_ = d.styles.SetDisplay("block")
	} else {
		_ = d.styles.SetDisplay("none")
	}
}

// SetDisplayValue sets the display CSS property from a bool or a valid display
// value (Python's display setter). Invalid values return a *StyleValueError.
func (d *DOMNode) SetDisplayValue(value any) error {
	switch typed := value.(type) {
	case bool:
		d.SetDisplay(typed)
		return nil
	case string:
		if _, ok := txcssconstants.ValidDisplay[typed]; ok {
			d.ensureDOMInit()
			return d.styles.SetDisplay(typed)
		}
	case txcsstypes.Display:
		return d.SetDisplayValue(string(typed))
	}
	return txcsserrors.NewStyleValueError(fmt.Sprintf(
		"invalid value for display (received %s, expected %s)",
		txcss.StylePyRepr(value), txcsstokenizer.FriendlyList([]string{"block", "none"}),
	))
}

// Visible reports whether the node is visible (Python's visible property).
// Visibility is inherited from DOM ancestors unless set explicitly.
func (d *DOMNode) Visible() bool {
	if d.styles != nil {
		if own := d.styles.GetRule("visibility"); own != nil {
			return !domStyleValueIsString(own, "hidden")
		}
	}
	if parent := d.ParentNode(); parent != nil {
		if provider, ok := parent.(interface{ Visible() bool }); ok {
			return provider.Visible()
		}
	}
	return true
}

// domStyleValueIsString reports whether a style value equals text.
func domStyleValueIsString(value any, text string) bool {
	switch typed := value.(type) {
	case string:
		return typed == text
	case fmt.Stringer:
		return typed.String() == text
	}
	reflected := reflect.ValueOf(value)
	if reflected.IsValid() && reflected.Kind() == reflect.String {
		return reflected.String() == text
	}
	return false
}

// SetVisible sets the visibility CSS property from a bool (Python's visible
// setter): true sets "visible", false sets "hidden".
func (d *DOMNode) SetVisible(value bool) {
	d.ensureDOMInit()
	if value {
		_ = d.styles.SetVisibility("visible")
	} else {
		_ = d.styles.SetVisibility("hidden")
	}
}

// SetVisibleValue sets the visibility CSS property from a bool or a valid
// visibility value (Python's visible setter).
func (d *DOMNode) SetVisibleValue(value any) error {
	switch typed := value.(type) {
	case bool:
		d.SetVisible(typed)
		return nil
	case string:
		if _, ok := txcssconstants.ValidVisibility[typed]; ok {
			d.ensureDOMInit()
			return d.styles.SetVisibility(typed)
		}
	case txcsstypes.Visibility:
		return d.SetVisibleValue(string(typed))
	}
	return txcsserrors.NewStyleValueError(fmt.Sprintf(
		"invalid value for visibility (received %s, expected %s)",
		txcss.StylePyRepr(value), txcsstokenizer.FriendlyList([]string{"hidden", "visible"}),
	))
}

// ---------------------------------------------------------------------------
// auto refresh
// ---------------------------------------------------------------------------

// AutoRefresh returns the number of seconds between automatic refreshes, or
// nil for no automatic refresh (Python's auto_refresh property).
func (d *DOMNode) AutoRefresh() *float64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.autoRefresh == nil {
		return nil
	}
	value := *d.autoRefresh
	return &value
}

// SetAutoRefresh sets the automatic refresh interval (Python's auto_refresh
// setter). nil disables automatic refresh.
func (d *DOMNode) SetAutoRefresh(interval *float64) {
	d.mu.Lock()
	timer := d.autoRefreshTimer
	d.autoRefreshTimer = nil
	var value *float64
	if interval != nil {
		v := *interval
		value = &v
	}
	d.autoRefresh = value
	d.mu.Unlock()
	if timer != nil {
		timer.Stop()
	}
	if value != nil {
		newTimer := d.SetInterval(*value, d.AutomaticRefresh, WithTimerName(fmt.Sprintf("auto refresh %s", d.Repr())))
		d.mu.Lock()
		d.autoRefreshTimer = newTimer
		d.mu.Unlock()
	}
}

// AutomaticRefresh performs an automatic refresh (Python's automatic_refresh).
func (d *DOMNode) AutomaticRefresh() {
	if d.IsOnScreen() {
		d.requestRefresh()
	}
}

// ---------------------------------------------------------------------------
// Actions / bindings
// ---------------------------------------------------------------------------

// CheckConsumeKey reports whether the widget may consume the given key (Python's
// check_consume_key). The base implementation returns false.
func (d *DOMNode) CheckConsumeKey(key string, character *string) bool { return false }

// CheckAction reports whether an action is enabled (Python's check_action).
// It returns a pointer to true (enabled and visible), false (disabled and
// hidden) or nil (disabled but visible).
func (d *DOMNode) CheckAction(action string, parameters ...any) *bool {
	if hook, ok := domOverride[interface {
		CheckAction(string, ...any) *bool
	}](d.outerSelf()); ok {
		return hook.CheckAction(action, parameters...)
	}
	enabled := true
	return &enabled
}

// RefreshBindingsHook is a helper name used by documentation; see
// RefreshBindings.

// ActionToggle toggles a boolean attribute on the node (Python's
// action_toggle).
func (d *DOMNode) ActionToggle(attributeName string) error {
	state := d.ReactiveState()
	if state.HasAttribute(attributeName) {
		current, ok := state.GetAttribute(attributeName)
		if ok {
			newValue := !reactiveTruthy(current)
			return setReactiveAlwaysByName(d, attributeName, newValue)
		}
	}
	owner := d.outerSelf()
	value := reflect.ValueOf(owner)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return NewDOMAttributeError(fmt.Sprintf("%s object has no attribute %s", txpycompat.StrRepr(d.className()), txpycompat.StrRepr(attributeName)))
		}
		value = value.Elem()
	}
	if value.Kind() == reflect.Struct {
		for _, candidate := range []string{attributeName, domExportFieldName(attributeName)} {
			field := value.FieldByName(candidate)
			if field.IsValid() && field.CanSet() && field.Kind() == reflect.Bool {
				field.SetBool(!field.Bool())
				return nil
			}
		}
	}
	return NewDOMAttributeError(fmt.Sprintf("%s object has no attribute %s", txpycompat.StrRepr(d.className()), txpycompat.StrRepr(attributeName)))
}

func domExportFieldName(name string) string {
	if name == "" {
		return name
	}
	runes := []rune(name)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

// ---------------------------------------------------------------------------
// Colors and Rich styles
// ---------------------------------------------------------------------------

// TextStyle returns the combined text style of the node and its ancestors
// (Python's text_style property).
func (d *DOMNode) TextStyle() rich.Style {
	ancestors := d.AncestorsWithSelf()
	styles := make([]rich.Style, 0, len(ancestors))
	for index := len(ancestors) - 1; index >= 0; index-- {
		node := domNodeOf(ancestors[index])
		if node == nil || node.styles == nil {
			continue
		}
		styles = append(styles, node.styles.TextStyle())
	}
	if len(styles) == 0 {
		return rich.NullStyle()
	}
	return rich.Combine(styles...)
}

// SelectionStyle returns the style of selected text (Python's
// selection_style property).
func (d *DOMNode) SelectionStyle() rich.Style {
	screen := d.Screen()
	if screen == nil {
		return rich.NullStyle()
	}
	if provider, ok := screen.(interface {
		GetComponentRichStyle(name string, defaultStyle ...rich.Style) rich.Style
	}); ok {
		return provider.GetComponentRichStyle("screen--selection", rich.NullStyle())
	}
	return rich.NullStyle()
}

// richColorFromTextual converts a textual Color to a rich *Color.
func richColorFromTextual(color txcolor.Color) *rich.Color {
	if color.ANSI.Set {
		if color.ANSI.Index < 0 {
			value := rich.DefaultColor()
			return &value
		}
		value := rich.ColorFromAnsi(color.ANSI.Index)
		return &value
	}
	value := rich.ColorFromTriplet(rich.ColorTriplet{
		Red:   uint8(color.R),
		Green: uint8(color.G),
		Blue:  uint8(color.B),
	})
	return &value
}

// RichStyle returns a Rich Style object for this DOMNode (Python's rich_style
// property).
func (d *DOMNode) RichStyle() rich.Style {
	background := txcolor.Color{}
	color := txcolor.Color{R: 255, G: 255, B: 255, A: 0}
	style := rich.Style{}
	opacity := 1.0

	ancestors := d.AncestorsWithSelf()
	for index := len(ancestors) - 1; index >= 0; index-- {
		node := domNodeOf(ancestors[index])
		if node == nil || node.styles == nil {
			continue
		}
		styles := node.styles
		opacity *= styles.Opacity()
		var textBackground txcolor.Color
		if styles.HasRule("background") {
			tinted := styles.Background().Tint(styles.BackgroundTint())
			textBackground = background.Add(tinted)
			background = background.Add(tinted.MultiplyAlpha(opacity))
		} else {
			textBackground = background
		}
		if styles.HasRule("color") {
			color = styles.Color()
		}
		added := styles.TextStyle()
		style = style.Add(&added)
		if styles.HasRule("auto_color") && styles.AutoColor() {
			color = textBackground.GetContrastText(color.A)
		}
	}

	var foreground any
	if background.A != 0 || color.A != 0 {
		foreground = richColorFromTextual(background.Add(color))
	}
	var backgroundColor any
	if background.A != 0 {
		backgroundColor = richColorFromTextual(background)
	}
	colorStyle := rich.StyleFromColor(foreground, backgroundColor)
	style = style.Add(&colorStyle)
	return style
}

// BackgroundColors returns background colors adjusted for opacity (Python's
// background_colors property): (base background, background).
func (d *DOMNode) BackgroundColors() (txcolor.Color, txcolor.Color) {
	baseBackground := txcolor.Color{}
	background := txcolor.Color{}
	opacity := 1.0
	ancestors := d.AncestorsWithSelf()
	for index := len(ancestors) - 1; index >= 0; index-- {
		node := domNodeOf(ancestors[index])
		if node == nil || node.styles == nil {
			continue
		}
		styles := node.styles
		baseBackground = background
		opacity *= styles.Opacity()
		background = background.Add(styles.Background().Tint(styles.BackgroundTint()).MultiplyAlpha(opacity))
	}
	return baseBackground, background
}

// Colors returns the widget's background and foreground colors and the
// parent's background and foreground colors (Python's colors property):
// (parent background, parent color, background, color).
func (d *DOMNode) Colors() (txcolor.Color, txcolor.Color, txcolor.Color, txcolor.Color) {
	baseBackground := txcolor.White
	background := txcolor.White
	baseColor := txcolor.Black
	color := txcolor.Black
	ancestors := d.AncestorsWithSelf()
	for index := len(ancestors) - 1; index >= 0; index-- {
		node := domNodeOf(ancestors[index])
		if node == nil || node.styles == nil {
			continue
		}
		styles := node.styles
		baseBackground = background
		background = background.Add(styles.Background().Tint(styles.BackgroundTint()))
		if styles.HasRule("color") {
			baseColor = color
			if styles.AutoColor() {
				color = background.GetContrastText(color.A)
			} else {
				color = styles.Color()
			}
		}
	}
	return baseBackground, baseColor, background, color
}

// BindStyleAnimator binds a style animator for target using the app's animator
// (StyleAnimatorProvider hook).
func (d *DOMNode) BindStyleAnimator(target *txcss.RenderStyles) txcss.BoundAnimator {
	app := d.App()
	if app == nil {
		return nil
	}
	if provider, ok := app.(interface {
		BindStyleAnimator(target *txcss.RenderStyles) txcss.BoundAnimator
	}); ok {
		return provider.BindStyleAnimator(target)
	}
	return nil
}

// StylesheetAnimator returns the app's stylesheet animator, if any
// (StylesheetAnimatorNode hook).
func (d *DOMNode) StylesheetAnimator() StylesheetAnimator {
	app := d.App()
	if app == nil {
		return nil
	}
	if provider, ok := app.(interface {
		StylesheetAnimator() StylesheetAnimator
	}); ok {
		return provider.StylesheetAnimator()
	}
	if provider, ok := app.(interface{ Animator() StylesheetAnimator }); ok {
		return provider.Animator()
	}
	return nil
}

// ---------------------------------------------------------------------------
// Class metadata accessors
// ---------------------------------------------------------------------------

// DefaultCSS returns the DEFAULT_CSS of the node's dynamic type (Python's
// class variable DEFAULT_CSS).
func (d *DOMNode) DefaultCSS() string {
	chain := d.classChain()
	if len(chain) == 0 {
		return ""
	}
	if css, ok := domTypeDefaultCSS(chain[0]); ok {
		return css
	}
	return ""
}

// ScopedCSS reports whether default CSS is scoped to the widget type (Python's
// SCOPED_CSS class variable).
func (d *DOMNode) ScopedCSS() bool {
	chain := d.classChain()
	if len(chain) > 0 {
		if scoped, ok := domTypeScopedCSS(chain[0]); ok {
			return scoped
		}
	}
	return true
}

// InheritCSS reports whether the node inherits CSS from its base type (Python's
// _inherit_css class variable).
func (d *DOMNode) InheritCSS() bool {
	chain := d.classChain()
	if len(chain) > 0 {
		if inherit, ok := domTypeInheritCSS(chain[0]); ok {
			return inherit
		}
	}
	return true
}

// InheritBindings reports whether the node inherits bindings from its base type
// (Python's _inherit_bindings class variable).
func (d *DOMNode) InheritBindings() bool {
	chain := d.classChain()
	if len(chain) > 0 {
		if inherit, ok := domTypeInheritBindings(chain[0]); ok {
			return inherit
		}
	}
	return true
}

// InheritComponentClasses reports whether the node inherits component classes
// from its base type (Python's _inherit_component_classes class variable).
func (d *DOMNode) InheritComponentClasses() bool {
	chain := d.classChain()
	if len(chain) > 0 {
		if inherit, ok := domTypeInheritComponentClasses(chain[0]); ok {
			return inherit
		}
	}
	return true
}

// Help returns the node's help text (Python's HELP class variable).
func (d *DOMNode) Help() string {
	chain := d.classChain()
	if len(chain) > 0 {
		if help, ok := domTypeHelp(chain[0]); ok {
			return help
		}
	}
	return ""
}

// BindingGroupTitle returns the title used for bindings in the key panel
// (Python's BINDING_GROUP_TITLE class variable).
func (d *DOMNode) BindingGroupTitle() string {
	chain := d.classChain()
	if len(chain) > 0 {
		if title, ok := domTypeBindingGroupTitle(chain[0]); ok {
			return title
		}
	}
	return ""
}

// NodeBases returns the DOMNode base types including the node's own type, most
// derived first (Python's _node_bases).
func (d *DOMNode) NodeBases() []reflect.Type {
	chain := d.classChain()
	result := make([]reflect.Type, 0, len(chain))
	for _, node := range chain {
		result = append(result, domDerefType(node.typ))
	}
	return result
}

// DefaultCSSRule is an entry returned by GetDefaultCSS (Python's
// `(location, source, specificity, scope)` tuple from _get_default_css).
type DefaultCSSRule struct {
	// Location is the source location of the DEFAULT_CSS.
	Location txcsstypes.CSSLocation
	// CSS is the DEFAULT_CSS source.
	CSS string
	// Specificity is the tie-breaker specificity (-tie_breaker).
	Specificity int
	// Scope is the CSS type name the CSS is scoped to ("" when unscoped).
	Scope string
}

// GetDefaultCSS returns the default CSS for this type and its inherited bases
// (Python's _get_default_css).
func (d *DOMNode) GetDefaultCSS() []DefaultCSSRule {
	chain := d.classChain()
	rules := make([]DefaultCSSRule, 0, len(chain))
	for tieBreaker, node := range chain {
		css, ok := domTypeDefaultCSS(node)
		if !ok || css == "" {
			continue
		}
		scoped := true
		if value, ok := domTypeScopedCSS(node); ok {
			scoped = value
		}
		scope := ""
		if scoped {
			scope = domTypeCSSTypeNameFor(node)
		}
		rules = append(rules, DefaultCSSRule{
			Location:    domTypeCSSLocation(node, "DEFAULT_CSS"),
			CSS:         css,
			Specificity: -tieBreaker,
			Scope:       scope,
		})
	}
	return rules
}

// domTypeCSSTypeNameFor returns Python's `base._css_type_name` for a type in
// the chain.
func domTypeCSSTypeNameFor(node typeNode) string {
	return domTypeCSSName(node)
}

// domTypeCSSLocation returns the CSSLocation for a type's class variable.
func domTypeCSSLocation(node typeNode, variableSuffix string) txcsstypes.CSSLocation {
	path := ""
	if config, ok := domLookupClassConfig(node.typ); ok {
		path = config.LocationPath
	}
	if path == "" {
		if method, ok := domDeclaredMethod(node.typ, reflect.TypeFor[domDefaultCSSProvider]()); ok {
			if fn := runtime.FuncForPC(method.Func.Pointer()); fn != nil {
				file, _ := fn.FileLine(method.Func.Pointer())
				path = file
			}
		}
	}
	return txcsstypes.CSSLocation{Path: path, Variable: domClassName(node.typ) + "." + variableSuffix}
}

// MergedBindings computes the bindings merged from the base types (Python's
// _merge_bindings).
func (d *DOMNode) MergedBindings() *BindingsMap {
	chain := domFullClassChain(d.outerSelf())
	maps := make([]*BindingsMap, 0, len(chain))
	for index := len(chain) - 1; index >= 0; index-- {
		node := chain[index]
		if inherit, present := domTypeInheritBindings(node); present && !inherit {
			maps = nil
		}
		bindings, ok := domTypeBindings(node)
		if !ok {
			continue
		}
		merged, err := NewBindingsMap(bindings...)
		if err != nil {
			continue
		}
		maps = append(maps, merged)
	}
	keys := map[string][]Binding{}
	order := make([]string, 0)
	for _, bindingMap := range maps {
		for _, key := range bindingMap.Keys() {
			if _, exists := keys[key]; !exists {
				order = append(order, key)
			}
			keys[key] = bindingMap.KeyToBindings[key]
		}
	}
	entries := make([]BindingKeyEntry, 0, len(order))
	for _, key := range order {
		entries = append(entries, BindingKeyEntry{Key: key, Bindings: keys[key]})
	}
	return BindingsMapFromKeysOrdered(entries)
}

// Bindings returns the node's merged bindings map (Python's `_bindings`).
func (d *DOMNode) Bindings() *BindingsMap {
	d.ensureDOMInit()
	if !d.bindingsSet || d.bindings == nil {
		d.bindings = d.MergedBindings()
		d.bindingsSet = true
	}
	return d.bindings
}

// ---------------------------------------------------------------------------
// Reactive host integration
// ---------------------------------------------------------------------------

// ReactiveNodeName returns the name of the host's type (Python's
// __class__.__name__).
func (d *DOMNode) ReactiveNodeName() string { return d.className() }

// ReactiveInitialized reports whether the node has been initialized (Python's
// hasattr(obj, "_id")).
func (d *DOMNode) ReactiveInitialized() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.initialized
}

// ReactiveState returns the node's reactive state (Python's _reactives /
// __watchers / __computes).
func (d *DOMNode) ReactiveState() *ReactiveState {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.reactiveState == nil {
		d.reactiveState = NewReactiveState()
	}
	return d.reactiveState
}

// ReactiveSetClass adds or removes CSS classes (DOMNode.set_class).
func (d *DOMNode) ReactiveSetClass(add bool, classNames ...string) {
	_ = d.SetClass(add, classNames...)
}

// ReactiveRefresh requests a refresh (DOMNode.refresh).
func (d *DOMNode) ReactiveRefresh(repaint, layout, recompose bool) {
	d.requestRefresh(
		WithDOMRefreshRepaint(repaint),
		WithDOMRefreshLayout(layout),
		WithDOMRefreshRecompose(recompose),
	)
}

// ReactiveRefreshBindings prompts binding displays to update.
func (d *DOMNode) ReactiveRefreshBindings() { d.RefreshBindings() }

// ReactiveCallNext schedules a callback to run after the current message.
func (d *DOMNode) ReactiveCallNext(callback func()) {
	if callback != nil {
		d.CallNext(callback)
	}
}

// ReactiveClosing reports whether the node is closing.
func (d *DOMNode) ReactiveClosing() bool { return d.IsClosing() }

// PostMount is called after the node has been mounted (Python's _post_mount):
// it initializes reactive attributes.
func (d *DOMNode) PostMount() {
	if host, ok := d.outerSelf().(ReactiveHost); ok {
		InitializeReactives(host)
	}
}

// PostRegister is called when the widget is registered (Python's
// _post_register). The base implementation does nothing.
func (d *DOMNode) PostRegister(app any) {}

// ResetReactive clears the node's reactive watchers and computes (Python's
// Reactive._reset_object).
func (d *DOMNode) ResetReactive() {
	if host, ok := d.outerSelf().(ReactiveHost); ok {
		ResetReactiveObject(host)
	}
}

// ClearWatchers clears external reactive watchers (Python's
// Reactive._clear_watchers).
func (d *DOMNode) ClearWatchers() {
	if host, ok := d.outerSelf().(ReactiveHost); ok {
		ClearReactiveWatchers(host)
	}
}

// SetReactive sets a reactive value without invoking validators or watchers
// (Python's set_reactive).
//
// reactive must be a *Reactive[T] bound to this node.
func (d *DOMNode) SetReactive(reactive any, value any) error {
	name, ok := domReactiveName(reactive)
	if !ok {
		return NewDOMTypeError("A Reactive class is required; for example: MyApp.theme")
	}
	state := d.ReactiveState()
	if !state.HasAttribute(name) {
		return NewDOMAttributeError(fmt.Sprintf(
			"No reactive called %s; Have you called super().__init__(...) in the %s constructor?",
			txpycompat.StrRepr(name), d.className(),
		))
	}
	return domSetReactiveRaw(reactive, value)
}

// MutateReactive forces an update to a mutable reactive (Python's
// mutate_reactive).
func (d *DOMNode) MutateReactive(reactive any) error {
	name, ok := domReactiveName(reactive)
	if !ok {
		return NewDOMTypeError("A Reactive class is required; for example: MyApp.theme")
	}
	state := d.ReactiveState()
	if !state.HasAttribute(name) {
		return NewDOMAttributeError(fmt.Sprintf(
			"%s object has no attribute %s",
			txpycompat.StrRepr(d.className()), txpycompat.StrRepr("_reactive_"+name),
		))
	}
	if mutator, ok := reactive.(interface{ Mutate() error }); ok {
		return mutator.Mutate()
	}
	return nil
}

// domReactiveName returns the reactive attribute name, and whether value is a
// bound reactive descriptor.
func domReactiveName(reactive any) (string, bool) {
	if reactive == nil {
		return "", false
	}
	descriptor, ok := reactive.(interface {
		reactiveAttribute
		Name() string
	})
	if !ok {
		return "", false
	}
	return descriptor.Name(), true
}

// domReactiveOwnerType returns the owner type of a reactive, if it is bound.
func domReactiveOwnerType(reactive any) (reflect.Type, bool) {
	if ownerer, ok := reactive.(interface{ Owner() reflect.Type }); ok {
		owner := ownerer.Owner()
		if owner != nil {
			return owner, true
		}
	}
	return nil, false
}

// domSetReactiveRaw sets a reactive value without validators or watchers.
func domSetReactiveRaw(reactive any, value any) error {
	setter, ok := reactive.(interface{ attrSetRawAny(any) error })
	if !ok {
		return NewDOMTypeError("A Reactive class is required; for example: MyApp.theme")
	}
	return setter.attrSetRawAny(value)
}

// setReactiveAlwaysByName sets the reactive attribute called name with
// SetAlways semantics (used by data_bind).
func setReactiveAlwaysByName(d *DOMNode, name string, value any) error {
	state := d.ReactiveState()
	attribute := state.attribute(name)
	if attribute == nil {
		return NewDOMAttributeError(fmt.Sprintf(
			"%s object has no attribute %s",
			txpycompat.StrRepr(d.className()), txpycompat.StrRepr("_reactive_"+name),
		))
	}
	return attribute.attrSetAlwaysAny(value)
}

// Watch watches for modifications to reactive attributes on another object
// (Python's DOMNode.watch).
func (d *DOMNode) Watch(obj any, attributeName string, callback any, init ...bool) error {
	watcher, ok := d.outerSelf().(ReactiveHost)
	if !ok {
		return NewReactiveError("node is not a reactive host")
	}
	watched, ok := obj.(ReactiveHost)
	if !ok {
		if target := domNodeOf(obj); target != nil {
			watched, _ = domOuterOf(target).(ReactiveHost)
		}
	}
	if watched == nil {
		return NewReactiveError("cannot watch a non-reactive object")
	}
	return WatchReactive(watcher, watched, attributeName, callback, init...)
}

// DataBind binds reactive data so that changes to a reactive automatically
// change the reactive on this node (Python's data_bind positional arguments).
func (d *DOMNode) DataBind(reactives ...any) error {
	bindVars := make(map[string]any, len(reactives))
	order := make([]string, 0, len(reactives))
	for _, reactive := range reactives {
		name, ok := domReactiveName(reactive)
		if !ok {
			return NewReactiveError(fmt.Sprintf("Unable to bind non-reactive attribute %s on %s", txpycompat.StrRepr(fmt.Sprintf("%v", reactive)), d.Repr()))
		}
		if _, exists := bindVars[name]; !exists {
			order = append(order, name)
		}
		bindVars[name] = reactive
	}
	return d.dataBindOrdered(order, bindVars)
}

// DataBindVars binds reactive data using the keyword argument form of Python's
// data_bind (**bind_vars). Variables are bound in sorted name order for
// determinism.
func (d *DOMNode) DataBindVars(bindVars map[string]any) error {
	order := make([]string, 0, len(bindVars))
	for name := range bindVars {
		order = append(order, name)
	}
	sort.Strings(order)
	return d.dataBindOrdered(order, bindVars)
}

func (d *DOMNode) dataBindOrdered(order []string, bindVars map[string]any) error {
	parentPump := currentActiveMessagePump()
	if parentPump == nil {
		return NewReactiveError("no active message pump")
	}
	var parent any = parentPump.Owner()
	if parent == nil {
		parent = parentPump
	}
	state := d.ReactiveState()
	d.mu.Lock()
	if d.reactiveConnect == nil {
		d.reactiveConnect = map[string]domReactiveConnection{}
	}
	d.mu.Unlock()
	for _, name := range order {
		reactive := bindVars[name]
		if !state.HasAttribute(name) {
			return NewReactiveError(fmt.Sprintf(
				"Unable to bind non-reactive attribute %s on %s", txpycompat.StrRepr(name), d.Repr(),
			))
		}
		connection := domReactiveConnection{parent: parent}
		if ownerType, isReactive := domReactiveOwnerType(reactive); isReactive {
			if !domParentMatchesOwner(parent, ownerType) {
				return NewReactiveError(fmt.Sprintf(
					"Unable to bind data; %s is not defined on %s.",
					domTypeName(ownerType), domTypeName(reflect.TypeOf(parent)),
				))
			}
			connection.reactive = reactive
			connection.isReactive = true
		} else {
			connection.literal = reactive
		}
		d.mu.Lock()
		if _, exists := d.reactiveConnect[name]; !exists {
			d.reactiveConnectOrder = append(d.reactiveConnectOrder, name)
		}
		d.reactiveConnect[name] = connection
		d.mu.Unlock()
	}
	if d.IsMounted() {
		d.initializeDataBind()
	} else {
		d.CallLater(d.initializeDataBind)
	}
	return nil
}

// domParentMatchesOwner reports whether parent is an instance of owner.
func domParentMatchesOwner(parent any, owner reflect.Type) bool {
	if owner == nil {
		return false
	}
	normalized := domNormalizeType(owner)
	for _, typeNode := range buildTypeChain(parent) {
		if typeNode.typ == owner || domNormalizeType(typeNode.typ) == normalized {
			return true
		}
	}
	return false
}

// initializeDataBind initializes pending data bindings (Python's
// _initialize_data_bind).
func (d *DOMNode) initializeDataBind() {
	d.mu.Lock()
	connections := d.reactiveConnect
	order := d.reactiveConnectOrder
	d.reactiveConnect = nil
	d.reactiveConnectOrder = nil
	d.mu.Unlock()
	if len(connections) == 0 {
		return
	}
	host, _ := d.outerSelf().(ReactiveHost)
	for _, name := range order {
		connection := connections[name]
		variableName := name
		setter := func(value any) {
			if host != nil {
				InitializeReactives(host)
			}
			_ = setReactiveAlwaysByName(d, variableName, value)
		}
		if connection.isReactive {
			parentHost, ok := domReactiveHost(connection.parent)
			if !ok {
				continue
			}
			reactiveName, _ := domReactiveName(connection.reactive)
			_ = domWatchForDataBind(host, parentHost, reactiveName, setter)
		} else {
			literal := connection.literal
			d.CallLater(func() { setter(literal) })
		}
	}
}

// domReactiveHost returns obj as a ReactiveHost, unwrapping DOM nodes.
func domReactiveHost(obj any) (ReactiveHost, bool) {
	if obj == nil {
		return nil, false
	}
	if host, ok := obj.(ReactiveHost); ok {
		return host, true
	}
	if node := domNodeOf(obj); node != nil {
		if host, ok := domOuterOf(node).(ReactiveHost); ok {
			return host, true
		}
	}
	return nil, false
}

// domWatchForDataBind watches a reactive attribute for data_bind.
//
// Python's data_bind creates a fresh setter closure per binding, so several
// nodes may bind the same reactive attribute; Go function values created from
// the same closure literal share a code pointer, which WatchReactive would
// treat as duplicate callbacks. Data binding therefore registers the watcher
// directly (the init call and watcher entry are otherwise identical to
// WatchReactive).
func domWatchForDataBind(node ReactiveHost, obj ReactiveHost, attributeName string, callback func(value any)) error {
	if obj == nil {
		return NewReactiveError("cannot watch a nil object")
	}
	state := obj.ReactiveState()
	if state == nil {
		return NewReactiveError(fmt.Sprintf("host %s has no reactive state", obj.ReactiveNodeName()))
	}
	var dispatch func(node ReactiveHost, oldValue, newValue any)
	if attribute := state.attribute(attributeName); attribute != nil {
		dispatch = attribute.attrWatchAny(callback)
	} else {
		dispatch = func(_ ReactiveHost, _ any, newValue any) { callback(newValue) }
	}
	current, ok := state.getAttributeValue(attributeName)
	if !ok {
		current = nil
	}
	dispatch(node, current, current)
	state.mu.Lock()
	state.addWatcherLocked(attributeName, reactiveWatcher{
		node:     node,
		dispatch: dispatch,
	})
	state.mu.Unlock()
	return nil
}

// ---------------------------------------------------------------------------
// Workers
// ---------------------------------------------------------------------------

// Workers returns the app's worker manager (Python's workers property).
func (d *DOMNode) Workers() *WorkerManager {
	app := d.App()
	if app == nil {
		return nil
	}
	if hook, ok := domOverride[interface{ Workers() *WorkerManager }](app); ok {
		if manager := hook.Workers(); manager != nil {
			return manager
		}
	}
	return WorkersForApp(app)
}

var (
	domWorkersCacheMu sync.Mutex
	domWorkersCache   = map[string]*WorkerManager{}
)

// WorkersForApp returns the WorkerManager associated with app, creating and
// caching one if needed. Apps can implement Workers() *WorkerManager and
// return this value.
func WorkersForApp(app any) *WorkerManager {
	if app == nil {
		return nil
	}
	key := stylesheetNodeIdentity(app)
	if key == "" {
		return NewWorkerManager(app)
	}
	domWorkersCacheMu.Lock()
	defer domWorkersCacheMu.Unlock()
	if manager, ok := domWorkersCache[key]; ok {
		return manager
	}
	manager := NewWorkerManager(app)
	domWorkersCache[key] = manager
	return manager
}

// RunWorker runs work in a worker (Python's run_worker).
func (d *DOMNode) RunWorker(work any, options ...RunWorkerOption) (*Worker, error) {
	workers := d.Workers()
	if workers == nil {
		return nil, NewDOMError("no active app to run a worker")
	}
	return workers.NewWorker(work, d.outerSelf(), options...), nil
}

// ---------------------------------------------------------------------------
// Misc
// ---------------------------------------------------------------------------

// CheckActionHook is unused; retained for documentation symmetry.

// Compile-time assertions that DOMNode implements the hook interfaces.
var (
	_ txcss.SelectorNode          = (*DOMNode)(nil)
	_ txcss.CSSPathProvider       = (*DOMNode)(nil)
	_ txcss.StylesParentNode      = (*DOMNode)(nil)
	_ txcss.StylesRefreshNode     = (*DOMNode)(nil)
	_ txcss.StylesChildWalker     = (*DOMNode)(nil)
	_ txcss.StylesNodesUpdater    = (*DOMNode)(nil)
	_ txcss.StylesScreenProvider  = (*DOMNode)(nil)
	_ StylesheetPseudoFlagNode    = (*DOMNode)(nil)
	_ StylesheetNotifyNode        = (*DOMNode)(nil)
	_ ReactiveHost                = (*DOMNode)(nil)
	_ SignalOwner                 = (*DOMNode)(nil)
	_ txcss.StyleAnimatorProvider = (*DOMNode)(nil)
	_ StylesheetAnimatorNode      = (*DOMNode)(nil)
)

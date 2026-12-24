package textual

import (
	txcss "github.com/chhongzh/go-textualize/css"
)

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// layouts_factory.go is a faithful Go port of textual/layouts/factory.py.

import "fmt"

// MissingLayout is returned when a named layout doesn't exist (Python's
// MissingLayout).
type MissingLayout struct {
	// Name is the name of the missing layout.
	Name string
}

// NewMissingLayout creates a MissingLayout error.
func NewMissingLayout(name string) *MissingLayout {
	return &MissingLayout{Name: name}
}

// Error implements the error interface.
func (e *MissingLayout) Error() string {
	return fmt.Sprintf("no layout called %s, valid layouts", txpycompat.StrRepr(e.Name))
}

// LayoutFactory creates a layout object (Python's Layout class in LAYOUT_MAP).
type LayoutFactory func() Layout

// layoutMap is the map of layout names to factories (Python's LAYOUT_MAP).
var layoutMap = map[string]LayoutFactory{
	"horizontal": func() Layout { return NewHorizontalLayout() },
	"grid":       func() Layout { return NewGridLayout() },
	"vertical":   func() Layout { return NewVerticalLayout() },
	"stream":     func() Layout { return NewStreamLayout() },
}

// LayoutMap returns a copy of the map of layout names to factories (Python's
// LAYOUT_MAP).
func LayoutMap() map[string]LayoutFactory {
	result := make(map[string]LayoutFactory, len(layoutMap))
	for name, factory := range layoutMap {
		result[name] = factory
	}
	return result
}

// RegisterLayout registers a layout factory under name in the layout map.
// A nil factory removes the entry.
func RegisterLayout(name string, factory LayoutFactory) {
	if factory == nil {
		delete(layoutMap, name)
		return
	}
	layoutMap[name] = factory
}

// GetLayout gets a named layout object (Python's get_layout).
//
// It returns a *MissingLayout error if the named layout doesn't exist.
func GetLayout(name string) (Layout, error) {
	factory := layoutMap[name]
	if factory == nil {
		return nil, NewMissingLayout(name)
	}
	return factory(), nil
}

func init() {
	// Replace the placeholder layout factories registered by
	// css_style_properties.go with the real layouts.
	txcss.RegisterLayoutFactory("horizontal", func() any { return NewHorizontalLayout() })
	txcss.RegisterLayoutFactory("grid", func() any { return NewGridLayout() })
	txcss.RegisterLayoutFactory("vertical", func() any { return NewVerticalLayout() })
	txcss.RegisterLayoutFactory("stream", func() any { return NewStreamLayout() })
}

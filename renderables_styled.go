package textual

// renderables_styled.go is a Go port of textual/renderables/styled.py.

import (
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
)

// Styled is a renderable which allows you to apply a style before and after
// another renderable. This can be used to layer styles on top of each other,
// like a style sandwich. This is used, for example, in the DataTable to layer
// default CSS styles + user renderables (e.g. Text objects stored in the cells
// of the table) + CSS component styles on top of each other.
//
// It mirrors textual.renderables.styled.Styled.
type Styled struct {
	// Renderable is any renderable.
	Renderable any
	// PreStyle is a style to apply across the entire renderable. It is
	// applied before the styles from the renderable itself.
	PreStyle any
	// PostStyle is a style to apply across the entire renderable. It is
	// applied after the styles from the renderable itself.
	PostStyle any
}

// NewStyled constructs a Styled renderable.
func NewStyled(renderable, preStyle, postStyle any) *Styled {
	return &Styled{Renderable: renderable, PreStyle: preStyle, PostStyle: postStyle}
}

// Render implements [richcore.Renderable]. It mirrors Styled.__rich_console__.
func (s *Styled) Render(console richcore.Console, options richgeometry.ConsoleOptions) []richcore.Segment {
	console = renderablesConsole(console)
	preStyle := console.GetStyle(s.PreStyle)
	postStyle := console.GetStyle(s.PostStyle)
	renderedSegments := console.Render(s.Renderable, &options)
	return richcore.ApplyStyle(renderedSegments, &preStyle, &postStyle)
}

// Measure implements [richcore.Measurable]. It mirrors Styled.__rich_measure__.
func (s *Styled) Measure(console richcore.Console, options richgeometry.ConsoleOptions) richcore.Measurement {
	console = renderablesConsole(console)
	return richcore.Measurement{}.Get(console, options, s.Renderable)
}

package textual

import (
	txcss "github.com/chhongzh/go-textualize/css"
)

import (
	txrender "github.com/chhongzh/go-textualize/render"
)

import (
	txcolor "github.com/chhongzh/go-textualize/color"
)

// renderables_blank.go is a Go port of textual/renderables/blank.py.

import (
	rich "github.com/chhongzh/go-rich"
)

// Blank draws a solid background color.
//
// It mirrors textual.renderables.blank.Blank.
type Blank struct {
	richStyle rich.Style
}

// NewBlank creates a Blank with the given color (a Color or a color definition
// string). When no color is given, or it is nil, the color defaults to
// "transparent".
func NewBlank(color ...any) (*Blank, error) {
	var parsed txcolor.Color
	if len(color) == 0 || color[0] == nil {
		parsed = txcolor.Transparent
	} else {
		switch value := color[0].(type) {
		case txcolor.Color:
			parsed = value
		case *txcolor.Color:
			if value == nil {
				parsed = txcolor.Transparent
			} else {
				parsed = *value
			}
		case string:
			c, err := txcolor.ParseColor(value)
			if err != nil {
				return nil, err
			}
			parsed = c
		default:
			return nil, &txcolor.ColorParseError{Message: "unable to parse color"}
		}
	}
	richStyle := rich.StyleFromColor(nil, renderablesRichColor(parsed))
	return &Blank{richStyle: richStyle}, nil
}

// RichStyle returns the Rich background style used to render the blank.
func (b *Blank) RichStyle() rich.Style {
	return b.richStyle
}

// Visualize returns the Blank itself (Python: Blank.visualize).
func (b *Blank) Visualize() *Blank {
	return b
}

// GetOptimalWidth returns the container width (Python: Blank.get_optimal_width).
func (b *Blank) GetOptimalWidth(rules txcss.RulesMap, containerWidth int) int {
	return containerWidth
}

// GetMinimalWidth returns 1 (inherited from Visual in Python).
func (b *Blank) GetMinimalWidth(rules txcss.RulesMap) int {
	return 1
}

// GetHeight returns 1 (Python: Blank.get_height).
func (b *Blank) GetHeight(rules txcss.RulesMap, width int) int {
	return 1
}

// RenderStrips renders the Visual into an iterable of strips. It mirrors
// Blank.render_strips.
func (b *Blank) RenderStrips(width int, height *int, style Style, options RenderOptions) []*txrender.Strip {
	lineCount := 1
	if height != nil {
		lineCount = *height
	}
	if lineCount <= 0 {
		return []*txrender.Strip{}
	}
	strip := txrender.BlankStrip(width, b.richStyle)
	strips := make([]*txrender.Strip, lineCount)
	for index := range strips {
		strips[index] = strip
	}
	return strips
}

package textual

import (
	txselection "github.com/chhongzh/go-textualize/selection"
)

import (
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// widgets_digits.go is a faithful Go port of textual/widgets/_digits.py (and
// the re-export shim textual/widgets/digits.py).
//
// Digits displays numerical values using a 3x3 grid of unicode characters. The
// actual glyph rendering is performed by the Digits renderable in
// renderables_digits.go; this widget wraps it and aligns it according to the
// widget's text-align style.
//
// NAMING NOTE: the renderable type in renderables_digits.go is already called
// Digits (with constructor NewDigits), matching
// textual.renderables.digits.Digits. Go has a single package namespace, so
// the widget class (Python: textual.widgets._digits.Digits) is named
// DigitsWidget here. Its CSS type name is still "Digits".

import (
	"unicode/utf8"

	rich "github.com/chhongzh/go-rich"
)

// digitsDefaultCSS is Digits' DEFAULT_CSS (Python: Digits.DEFAULT_CSS).
const digitsDefaultCSS = `
    Digits {
        width: 1fr;
        height: auto;
        text-align: left;
        box-sizing: border-box;
    }
    `

func init() {
	css := digitsDefaultCSS
	RegisterWidgetClass(&DigitsWidget{}, WidgetClassConfig{DefaultCSS: &css})
	RegisterDOMNodeClass(&DigitsWidget{}, DOMNodeClassConfig{DefaultCSS: &css})
}

// DigitsWidget is a widget to display numerical values using a 3x3 grid of
// unicode characters (Python's Digits).
type DigitsWidget struct {
	Widget

	value string
}

// DOMCSSTypeName returns the CSS type name of the widget ("Digits").
func (d *DigitsWidget) DOMCSSTypeName() string { return "Digits" }

// Init initializes the embedded DigitsWidget for a type that embeds it
// (Python's Digits.__init__ hook for subclasses). The value defaults to "".
func (d *DigitsWidget) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = d
	}
	d.value = ""
	d.Widget.Init(owner, options...)
}

// NewDigitsWidget creates a Digits widget displaying value.
//
// Options may be WidgetOption values (name, id, classes, disabled).
func NewDigitsWidget(value string, options ...any) *DigitsWidget {
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		if widgetOption, ok := option.(WidgetOption); ok && widgetOption != nil {
			widgetOptions = append(widgetOptions, widgetOption)
		}
	}
	digits := &DigitsWidget{value: value}
	digits.Widget.Init(digits, widgetOptions...)
	return digits
}

// Value returns the current value displayed in the Digits (Python's
// Digits.value property).
func (d *DigitsWidget) Value() string { return d.value }

// GetSelection returns the digits value as the selection text (Python's
// Digits.get_selection).
func (d *DigitsWidget) GetSelection(selection txselection.Selection) (string, string, bool) {
	return d.value, "\n", true
}

// Update updates the Digits with a new value (Python's Digits.update).
func (d *DigitsWidget) Update(value string) {
	layoutRequired := utf8.RuneCountInString(value) != utf8.RuneCountInString(d.value) ||
		DigitsGetWidth(d.value) != DigitsGetWidth(value)
	d.value = value
	d.Refresh(WithDOMRefreshLayout(layoutRequired))
}

// digitAlignMethod converts the widget's text-align style into a Rich align
// method, defaulting to left for non-horizontal alignment values (Python:
// `align = "left" if text_align not in {"left", "center", "right"} else
// text_align`).
func (d *DigitsWidget) digitAlignMethod() rich.AlignMethod {
	styles := d.Styles()
	if styles == nil {
		return rich.AlignLeft
	}
	switch styles.TextAlign() {
	case txcsstypes.TextAlignCenter:
		return rich.AlignCenter
	case txcsstypes.TextAlignRight:
		return rich.AlignRight
	default:
		return rich.AlignLeft
	}
}

// Render renders the digits (Python's Digits.render).
func (d *DigitsWidget) Render() any {
	richStyle := d.RichStyle()
	if d.TextSelection() != nil {
		if screen := widgetOf(d.Screen()); screen != nil {
			richStyle = screen.GetComponentRichStylePartial("screen--selection")
		}
	}
	digits := NewDigits(d.value, richStyle)
	return rich.NewAlign(digits, d.digitAlignMethod(), rich.WithAlignStyle(richStyle))
}

// GetContentWidth returns the optimal width of the digits content (Python's
// Digits.get_content_width).
func (d *DigitsWidget) GetContentWidth(container txgeom.Size, viewport txgeom.Size) int {
	return DigitsGetWidth(d.value)
}

// GetContentHeight returns the height of the digits content, which is always 3
// lines (Python's Digits.get_content_height).
func (d *DigitsWidget) GetContentHeight(container txgeom.Size, viewport txgeom.Size, width int) int {
	return 3
}

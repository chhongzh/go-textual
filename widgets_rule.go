package textual

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

import (
	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
)

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// widgets_rule.go is a Go port of textual/widgets/_rule.py.
//
// Rule is a widget to separate content, similar to an HTML <hr> tag. It has
// two orientation values ("horizontal" and "vertical") and nine line styles.
// The widget renders a HorizontalRuleRenderable or VerticalRuleRenderable using
// the resolved Rich style of the widget.

import (
	rich "github.com/chhongzh/go-rich"
)

// RuleOrientation is the valid orientations of the rule widget (Python's
// RuleOrientation Literal).
type RuleOrientation string

// Rule orientations.
const (
	RuleOrientationHorizontal RuleOrientation = "horizontal"
	RuleOrientationVertical   RuleOrientation = "vertical"
)

// LineStyle is the valid line styles of the rule widget (Python's LineStyle
// Literal).
type LineStyle string

// Rule line styles.
const (
	LineStyleAscii  LineStyle = "ascii"
	LineStyleBlank  LineStyle = "blank"
	LineStyleDashed LineStyle = "dashed"
	LineStyleDouble LineStyle = "double"
	LineStyleHeavy  LineStyle = "heavy"
	LineStyleHidden LineStyle = "hidden"
	LineStyleNone   LineStyle = "none"
	LineStyleSolid  LineStyle = "solid"
	LineStyleThick  LineStyle = "thick"
)

// ruleValidOrientations is Python's _VALID_RULE_ORIENTATIONS.
var ruleValidOrientations = map[RuleOrientation]struct{}{
	RuleOrientationHorizontal: {},
	RuleOrientationVertical:   {},
}

// ruleValidLineStyles is Python's _VALID_LINE_STYLES.
var ruleValidLineStyles = map[LineStyle]struct{}{
	LineStyleAscii:  {},
	LineStyleBlank:  {},
	LineStyleDashed: {},
	LineStyleDouble: {},
	LineStyleHeavy:  {},
	LineStyleHidden: {},
	LineStyleNone:   {},
	LineStyleSolid:  {},
	LineStyleThick:  {},
}

// ruleOrientationNames is the sorted list of valid orientations used in error
// messages (Python: friendly_list(_VALID_RULE_ORIENTATIONS)).
var ruleOrientationNames = []string{"horizontal", "vertical"}

// ruleLineStyleNames is the sorted list of valid line styles used in error
// messages (Python: friendly_list(_VALID_LINE_STYLES)).
var ruleLineStyleNames = []string{
	"ascii", "blank", "dashed", "double", "heavy", "hidden", "none", "solid", "thick",
}

// ruleHorizontalLineChars is Python's _HORIZONTAL_LINE_CHARS.
var ruleHorizontalLineChars = map[LineStyle]string{
	LineStyleAscii:  "-",
	LineStyleBlank:  " ",
	LineStyleDashed: "╍",
	LineStyleDouble: "═",
	LineStyleHeavy:  "━",
	LineStyleHidden: " ",
	LineStyleNone:   " ",
	LineStyleSolid:  "─",
	LineStyleThick:  "█",
}

// ruleVerticalLineChars is Python's _VERTICAL_LINE_CHARS.
var ruleVerticalLineChars = map[LineStyle]string{
	LineStyleAscii:  "|",
	LineStyleBlank:  " ",
	LineStyleDashed: "╏",
	LineStyleDouble: "║",
	LineStyleHeavy:  "┃",
	LineStyleHidden: " ",
	LineStyleNone:   " ",
	LineStyleSolid:  "│",
	LineStyleThick:  "█",
}

// InvalidRuleOrientation is raised for an invalid rule orientation (Python's
// InvalidRuleOrientation).
type InvalidRuleOrientation struct {
	Message string
}

// NewInvalidRuleOrientation creates an InvalidRuleOrientation error.
func NewInvalidRuleOrientation(message string) *InvalidRuleOrientation {
	return &InvalidRuleOrientation{Message: message}
}

// Error implements the error interface.
func (e *InvalidRuleOrientation) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// InvalidLineStyle is raised for an invalid rule line style (Python's
// InvalidLineStyle).
type InvalidLineStyle struct {
	Message string
}

// NewInvalidLineStyle creates an InvalidLineStyle error.
func NewInvalidLineStyle(message string) *InvalidLineStyle {
	return &InvalidLineStyle{Message: message}
}

// Error implements the error interface.
func (e *InvalidLineStyle) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// ruleInvalidOrientationMessage builds Python's friendly_list error message.
func ruleInvalidOrientationMessage() string {
	return "Valid rule orientations are " + txcsstokenizer.FriendlyList(ruleOrientationNames)
}

// ruleInvalidLineStyleMessage builds Python's friendly_list error message.
func ruleInvalidLineStyleMessage() string {
	return "Valid rule line styles are " + txcsstokenizer.FriendlyList(ruleLineStyleNames)
}

// HorizontalRuleRenderable renders a horizontal rule (Python's
// HorizontalRuleRenderable).
type HorizontalRuleRenderable struct {
	// Character is the character used to draw the rule.
	Character string
	// Style is the Rich style of the rule.
	Style rich.Style
	// Width is the width of the rule in cells.
	Width int
}

// NewHorizontalRuleRenderable creates a HorizontalRuleRenderable.
func NewHorizontalRuleRenderable(character string, style rich.Style, width int) *HorizontalRuleRenderable {
	return &HorizontalRuleRenderable{Character: character, Style: style, Width: width}
}

// Render implements rich.Renderable (Python's __rich_console__).
func (h *HorizontalRuleRenderable) Render(console *rich.Console, options rich.ConsoleOptions) []rich.Segment {
	if h == nil {
		return nil
	}
	style := h.Style
	return []rich.Segment{{Text: renderablesRepeat(h.Character, h.Width), Style: &style}}
}

// VerticalRuleRenderable renders a vertical rule (Python's
// VerticalRuleRenderable).
type VerticalRuleRenderable struct {
	// Character is the character used to draw the rule.
	Character string
	// Style is the Rich style of the rule.
	Style rich.Style
	// Height is the height of the rule in cells.
	Height int
}

// NewVerticalRuleRenderable creates a VerticalRuleRenderable.
func NewVerticalRuleRenderable(character string, style rich.Style, height int) *VerticalRuleRenderable {
	return &VerticalRuleRenderable{Character: character, Style: style, Height: height}
}

// Render implements rich.Renderable (Python's __rich_console__).
//
// Python yields [segment, new_line] * height with the final new line removed;
// an empty height yields no segments.
func (v *VerticalRuleRenderable) Render(console *rich.Console, options rich.ConsoleOptions) []rich.Segment {
	if v == nil || v.Height <= 0 {
		return nil
	}
	style := v.Style
	segment := rich.Segment{Text: v.Character, Style: &style}
	newLine := rich.SegmentLine()
	segments := make([]rich.Segment, 0, v.Height*2-1)
	for index := 0; index < v.Height; index++ {
		if index > 0 {
			segments = append(segments, newLine)
		}
		segments = append(segments, segment)
	}
	return segments
}

// ruleDefaultCSS is Rule.DEFAULT_CSS.
const ruleDefaultCSS = `
    Rule {
        color: $secondary;
    }

    Rule.-horizontal {
        height: 1;
        margin: 1 0;
        width: 1fr;
    }

    Rule.-vertical {
        width: 1;
        margin: 0 2;
        height: 1fr;
    }
    `

func init() {
	css := ruleDefaultCSS
	RegisterWidgetClass(&Rule{}, WidgetClassConfig{DefaultCSS: &css})
}

// Rule is a rule widget to separate content, similar to an HTML <hr> tag
// (Python's Rule).
type Rule struct {
	Widget

	orientationReactive *txreactive.Reactive[RuleOrientation]
	lineStyleReactive   *txreactive.Reactive[LineStyle]
}

// ruleConfig holds the configuration of NewRule.
type ruleConfig struct {
	orientation RuleOrientation
	lineStyle   LineStyle
}

// RuleOption configures a Rule created with NewRule.
type RuleOption func(*ruleConfig)

// WithRuleOrientation sets the orientation of the rule.
func WithRuleOrientation(orientation RuleOrientation) RuleOption {
	return func(config *ruleConfig) { config.orientation = orientation }
}

// WithRuleLineStyle sets the line style of the rule.
func WithRuleLineStyle(style LineStyle) RuleOption {
	return func(config *ruleConfig) { config.lineStyle = style }
}

// ruleDefaultConfig returns the default Rule configuration (horizontal,
// solid line).
func ruleDefaultConfig() ruleConfig {
	return ruleConfig{
		orientation: RuleOrientationHorizontal,
		lineStyle:   LineStyleSolid,
	}
}

// Init initializes the embedded Rule for a type that embeds it (Python's
// Rule.__init__ hook for subclasses). It uses the default configuration: a
// horizontal rule with a solid line.
func (r *Rule) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = r
	}
	r.initRule(owner, ruleDefaultConfig(), options)
}

func (r *Rule) initRule(owner any, config ruleConfig, widgetOptions []WidgetOption) {
	r.Widget.Init(owner, widgetOptions...)
	r.bindRuleReactives()
	if err := r.SetOrientation(config.orientation); err != nil {
		panic(err)
	}
	if err := r.SetLineStyle(config.lineStyle); err != nil {
		panic(err)
	}
	_ = r.SetExpand(true)
}

// NewRule creates a Rule.
//
// Options may be RuleOption values (orientation and line style), WidgetOption
// values (name, id, classes, disabled), a RuleOrientation or a LineStyle. The
// defaults are a horizontal rule with a solid line.
func NewRule(options ...any) *Rule {
	config := ruleDefaultConfig()
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case RuleOption:
			if value != nil {
				value(&config)
			}
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case RuleOrientation:
			config.orientation = value
		case LineStyle:
			config.lineStyle = value
		}
	}

	rule := &Rule{}
	rule.initRule(rule, config, widgetOptions)
	return rule
}

// NewHorizontalRule creates a horizontal Rule (Python's Rule.horizontal).
func NewHorizontalRule(options ...any) *Rule {
	return NewRule(append([]any{WithRuleOrientation(RuleOrientationHorizontal)}, options...)...)
}

// NewVerticalRule creates a vertical Rule (Python's Rule.vertical).
func NewVerticalRule(options ...any) *Rule {
	return NewRule(append([]any{WithRuleOrientation(RuleOrientationVertical)}, options...)...)
}

// bindRuleReactives creates and binds the Rule reactive attributes.
func (r *Rule) bindRuleReactives() {
	r.orientationReactive = txreactive.NewReactive(RuleOrientationHorizontal)
	r.orientationReactive.Validate(func(value RuleOrientation) RuleOrientation {
		return r.ValidateOrientation(value)
	})
	r.orientationReactive.Watch(func(oldValue, newValue RuleOrientation) {
		r.WatchOrientation(oldValue, newValue)
	})
	_ = r.orientationReactive.Bind(r, "orientation")

	r.lineStyleReactive = txreactive.NewReactive(LineStyleSolid)
	r.lineStyleReactive.Validate(func(value LineStyle) LineStyle {
		return r.ValidateLineStyle(value)
	})
	_ = r.lineStyleReactive.Bind(r, "line_style")
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (r *Rule) DOMCSSTypeName() string { return "Rule" }

// DOMCanFocus returns can_focus=False.
func (r *Rule) DOMCanFocus() bool { return false }

// Orientation returns the orientation of the rule (Python's Rule.orientation).
func (r *Rule) Orientation() RuleOrientation {
	if r == nil || r.orientationReactive == nil {
		return RuleOrientationHorizontal
	}
	return r.orientationReactive.Get()
}

// SetOrientation sets the orientation of the rule.
//
// It returns an *InvalidRuleOrientation for an invalid orientation.
func (r *Rule) SetOrientation(orientation RuleOrientation) error {
	if _, ok := ruleValidOrientations[orientation]; !ok {
		return NewInvalidRuleOrientation(ruleInvalidOrientationMessage())
	}
	return r.orientationReactive.Set(orientation)
}

// OrientationReactive returns the bound orientation reactive.
func (r *Rule) OrientationReactive() *txreactive.Reactive[RuleOrientation] {
	return r.orientationReactive
}

// ValidateOrientation validates a rule orientation (Python's
// validate_orientation). It panics with an *InvalidRuleOrientation when the
// orientation is not valid.
func (r *Rule) ValidateOrientation(orientation RuleOrientation) RuleOrientation {
	if _, ok := ruleValidOrientations[orientation]; !ok {
		panic(NewInvalidRuleOrientation(ruleInvalidOrientationMessage()))
	}
	return orientation
}

// WatchOrientation updates the orientation CSS class when it changes
// (Python's watch_orientation).
func (r *Rule) WatchOrientation(oldOrientation, orientation RuleOrientation) {
	_ = r.RemoveClass("-" + string(oldOrientation))
	_ = r.AddClass("-" + string(orientation))
	// The orientation classes set width/height/margin, so a layout refresh is
	// required. Python gets this from the style property setters; in this port
	// stylesheet updates do not request layout themselves.
	//
	// Screen caches its arrangement separately from Widget.arrangementCache,
	// so also clear the screen's cache when the rule is laid out directly by
	// the screen (a no-op for nested rules, whose container caches are cleared
	// by the normal refresh path).
	if screen := r.Screen(); screen != nil {
		if base := appScreenBase(screen); base != nil && base.arrangeCache != nil {
			base.arrangeCache.Clear()
		}
	}
	r.Refresh(WithDOMRefreshLayout(true))
}

// LineStyle returns the line style of the rule (Python's Rule.line_style).
func (r *Rule) LineStyle() LineStyle {
	if r == nil || r.lineStyleReactive == nil {
		return LineStyleSolid
	}
	return r.lineStyleReactive.Get()
}

// SetLineStyle sets the line style of the rule.
//
// It returns an *InvalidLineStyle for an invalid line style.
func (r *Rule) SetLineStyle(style LineStyle) error {
	if _, ok := ruleValidLineStyles[style]; !ok {
		return NewInvalidLineStyle(ruleInvalidLineStyleMessage())
	}
	return r.lineStyleReactive.Set(style)
}

// LineStyleReactive returns the bound line_style reactive.
func (r *Rule) LineStyleReactive() *txreactive.Reactive[LineStyle] {
	return r.lineStyleReactive
}

// ValidateLineStyle validates a rule line style (Python's validate_line_style).
// It panics with an *InvalidLineStyle when the style is not valid.
func (r *Rule) ValidateLineStyle(style LineStyle) LineStyle {
	if _, ok := ruleValidLineStyles[style]; !ok {
		panic(NewInvalidLineStyle(ruleInvalidLineStyleMessage()))
	}
	return style
}

// Render returns the rule renderable (Python's render).
func (r *Rule) Render() any {
	style := r.RichStyle()
	switch r.Orientation() {
	case RuleOrientationVertical:
		character := ruleVerticalLineChars[r.LineStyle()]
		return &VerticalRuleRenderable{
			Character: character,
			Style:     style,
			Height:    r.ContentSize().Height,
		}
	case RuleOrientationHorizontal:
		character := ruleHorizontalLineChars[r.LineStyle()]
		return &HorizontalRuleRenderable{
			Character: character,
			Style:     style,
			Width:     r.ContentSize().Width,
		}
	default:
		panic(NewInvalidRuleOrientation(ruleInvalidOrientationMessage()))
	}
}

// GetContentWidth returns the content width (Python's get_content_width): the
// container width for horizontal rules, 1 for vertical rules.
func (r *Rule) GetContentWidth(container txgeom.Size, viewport txgeom.Size) int {
	if r.Orientation() == RuleOrientationHorizontal {
		return container.Width
	}
	return 1
}

// GetContentHeight returns the content height (Python's get_content_height): 1
// for horizontal rules, the container height for vertical rules.
func (r *Rule) GetContentHeight(container txgeom.Size, viewport txgeom.Size, width int) int {
	if r.Orientation() == RuleOrientationHorizontal {
		return 1
	}
	return container.Height
}

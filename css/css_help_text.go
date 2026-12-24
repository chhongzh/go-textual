package css

import (
	"errors"
	"slices"
	"sort"
	"strconv"
	"strings"

	txcolor "github.com/chhongzh/go-textualize/color"
	txcssconstants "github.com/chhongzh/go-textualize/css/constants"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
)

// This file is a faithful Go port of textual/css/_help_text.py.
//
// Each function builds a *HelpText describing a style error, with the same
// summaries, bullet points and examples (rich markup) as upstream. Python's
// keyword-only arguments are represented with functional options.

// StylingContext is the type of styling the user was using when the error was
// encountered (Python's StylingContext literal). Used to give help text
// specific to the context, i.e. CSS help for CSS errors and inline help for
// Python/inline style errors.
type StylingContext string

const (
	// StylingContextInline selects inline (Python attribute) help.
	StylingContextInline StylingContext = "inline"
	// StylingContextCSS selects CSS help.
	StylingContextCSS StylingContext = "css"
)

// ContextSpecificBullets holds information that differs between inline and CSS
// styling (Python's ContextSpecificBullets dataclass).
type ContextSpecificBullets struct {
	// Inline is information only relevant to users who are using inline styling.
	Inline []Bullet
	// CSS is information only relevant to users who are using CSS.
	CSS []Bullet
}

// NewContextSpecificBullets creates a ContextSpecificBullets.
func NewContextSpecificBullets(inline, css []Bullet) ContextSpecificBullets {
	return ContextSpecificBullets{Inline: inline, CSS: css}
}

// GetByContext returns the information associated with the given context
// (Python's ContextSpecificBullets.get_by_context). A context other than
// "inline" selects the CSS bullets, as in Python.
func (c ContextSpecificBullets) GetByContext(context StylingContext) []Bullet {
	if context == StylingContextInline {
		return append([]Bullet(nil), c.Inline...)
	}
	return append([]Bullet(nil), c.CSS...)
}

// pythonName converts a CSS property name to the corresponding Python
// attribute name (Python's _python_name).
func pythonName(propertyName string) string {
	return strings.ReplaceAll(propertyName, "-", "_")
}

// cssName converts a Python style attribute name to the corresponding CSS
// property name (Python's _css_name).
func cssName(propertyName string) string {
	return strings.ReplaceAll(propertyName, "_", "-")
}

// contextualizePropertyName converts a property name to CSS or inline by
// replacing "-" with "_" or vice-versa (Python's
// _contextualize_property_name).
func contextualizePropertyName(propertyName string, context StylingContext) string {
	if context == StylingContextCSS {
		return cssName(propertyName)
	}
	return pythonName(propertyName)
}

// spacingExamples returns examples for spacing properties (Python's
// _spacing_examples).
func spacingExamples(propertyName string) ContextSpecificBullets {
	return ContextSpecificBullets{
		Inline: []Bullet{
			*NewBullet(
				"Set [i]"+propertyName+"[/] to a tuple to assign spacing to each edge",
				*NewExample("widget.styles." + propertyName + " = (1, 2) [dim]# Vertical, horizontal"),
				*NewExample("widget.styles." + propertyName + " = (1, 2, 3, 4) [dim]# Top, right, bottom, left"),
			),
			*NewBullet(
				"Or to an integer to assign a single value to all edges",
				*NewExample("widget.styles." + propertyName + " = 2"),
			),
		},
		CSS: []Bullet{
			*NewBullet(
				"Supply 1, 2 or 4 integers separated by a space",
				*NewExample(propertyName + ": 1;"),
				*NewExample(propertyName + ": 1 2;     [dim]# Vertical, horizontal"),
				*NewExample(propertyName + ": 1 2 3 4; [dim]# Top, right, bottom, left"),
			),
		},
	}
}

// mapKeys returns the keys of a string-keyed map.
func mapKeys[T any](values map[string]T) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}

// PropertyInvalidValueHelpTextOption configures PropertyInvalidValueHelpText.
type PropertyInvalidValueHelpTextOption func(*propertyInvalidValueHelpTextOptions)

type propertyInvalidValueHelpTextOptions struct {
	suggestedPropertyName string
}

// WithSuggestedPropertyName suggests a valid property name (Python's
// suggested_property_name keyword argument).
func WithSuggestedPropertyName(name string) PropertyInvalidValueHelpTextOption {
	return func(options *propertyInvalidValueHelpTextOptions) {
		options.suggestedPropertyName = name
	}
}

// PropertyInvalidValueHelpText returns help text to show when the user supplies
// an invalid CSS property name (Python's property_invalid_value_help_text).
func PropertyInvalidValueHelpText(propertyName string, context StylingContext, options ...PropertyInvalidValueHelpTextOption) *HelpText {
	config := propertyInvalidValueHelpTextOptions{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	propertyName = contextualizePropertyName(propertyName, context)
	summary := "Invalid CSS property " + txcssscalar.ScalarPyReprString(propertyName)
	if config.suggestedPropertyName != "" {
		suggested := contextualizePropertyName(config.suggestedPropertyName, context)
		summary += ". Did you mean '" + suggested + "'?"
	}
	return NewHelpText(summary)
}

// SpacingWrongNumberOfValuesHelpText returns help text to show when the user
// supplies the wrong number of values for a spacing property (Python's
// spacing_wrong_number_of_values_help_text).
func SpacingWrongNumberOfValuesHelpText(propertyName string, numValuesSupplied int, context StylingContext) *HelpText {
	propertyName = contextualizePropertyName(propertyName, context)
	bullets := slices.Concat(
		[]Bullet{
			*NewBullet("You supplied " + strconv.Itoa(numValuesSupplied) + " values for the [i]" + propertyName + "[/] property"),
			*NewBullet("Spacing properties like [i]margin[/] and [i]padding[/] require either 1, 2 or 4 integer values"),
		},
		spacingExamples(propertyName).GetByContext(context),
	)
	return NewHelpText(
		"Invalid number of values for the [i]"+propertyName+"[/] property",
		bullets...,
	)
}

// SpacingInvalidValueHelpText returns help text to show when the user supplies
// an invalid value for a spacing property (Python's
// spacing_invalid_value_help_text).
func SpacingInvalidValueHelpText(propertyName string, context StylingContext) *HelpText {
	propertyName = contextualizePropertyName(propertyName, context)
	return NewHelpText(
		"Invalid value for the [i]"+propertyName+"[/] property",
		spacingExamples(propertyName).GetByContext(context)...,
	)
}

// ScalarHelpText returns help text to show when the user supplies an invalid
// value for a scalar property (Python's scalar_help_text).
func ScalarHelpText(propertyName string, context StylingContext) *HelpText {
	propertyName = contextualizePropertyName(propertyName, context)
	bullets := slices.Concat(
		[]Bullet{
			*NewBullet("Scalar properties like [i]" + propertyName + "[/] require numerical values and an optional unit"),
			*NewBullet("Valid units are " + txcsstokenizer.FriendlyList(mapKeys(txcssscalar.SymbolUnit))),
		},
		ContextSpecificBullets{
			Inline: []Bullet{
				*NewBullet(
					"Assign a string, int or Scalar object itself",
					*NewExample("widget.styles." + propertyName + ` = "50%"`),
					*NewExample("widget.styles." + propertyName + " = 10"),
					*NewExample("widget.styles." + propertyName + " = Scalar(...)"),
				),
			},
			CSS: []Bullet{
				*NewBullet(
					"Write the number followed by the unit",
					*NewExample(propertyName + ": 50%;"),
					*NewExample(propertyName + ": 5;"),
				),
			},
		}.GetByContext(context),
	)
	return NewHelpText("Invalid value for the [i]"+propertyName+"[/] property", bullets...)
}

// StringEnumHelpText returns help text to show when the user supplies an
// invalid value for a string enum property (Python's string_enum_help_text).
func StringEnumHelpText(propertyName string, validValues []string, context StylingContext) *HelpText {
	propertyName = contextualizePropertyName(propertyName, context)
	sortedValues := append([]string(nil), validValues...)
	sort.Strings(sortedValues)
	inlineExamples := make([]Example, 0, len(sortedValues))
	cssExamples := make([]Example, 0, len(sortedValues))
	for _, validValue := range sortedValues {
		inlineExamples = append(inlineExamples, *NewExample("widget.styles." + propertyName + ` = "` + validValue + `"`))
		cssExamples = append(cssExamples, *NewExample(propertyName + ": " + validValue + ";"))
	}
	bullets := slices.Concat(
		[]Bullet{
			*NewBullet("The [i]" + propertyName + "[/] property can only be set to " + txcsstokenizer.FriendlyList(validValues)),
		},
		ContextSpecificBullets{
			Inline: []Bullet{
				*NewBullet("Assign any of the valid strings to the property", inlineExamples...),
			},
			CSS: []Bullet{
				*NewBullet("Assign any of the valid strings to the property", cssExamples...),
			},
		}.GetByContext(context),
	)
	return NewHelpText("Invalid value for the [i]"+propertyName+"[/] property", bullets...)
}

// ColorPropertyHelpTextOption configures ColorPropertyHelpText.
type ColorPropertyHelpTextOption func(*colorPropertyHelpTextOptions)

type colorPropertyHelpTextOptions struct {
	err      error
	value    string
	hasValue bool
}

// WithColorPropertyError sets the error that caused the help text
// (Python's error keyword argument).
func WithColorPropertyError(err error) ColorPropertyHelpTextOption {
	return func(options *colorPropertyHelpTextOptions) { options.err = err }
}

// WithColorPropertyValue sets the invalid value (Python's value keyword
// argument).
func WithColorPropertyValue(value string) ColorPropertyHelpTextOption {
	return func(options *colorPropertyHelpTextOptions) {
		options.value = value
		options.hasValue = true
	}
}

// ColorPropertyHelpText returns help text to show when the user supplies an
// invalid value for a color property, e.g. an unparsable color string
// (Python's color_property_help_text).
func ColorPropertyHelpText(propertyName string, context StylingContext, options ...ColorPropertyHelpTextOption) *HelpText {
	config := colorPropertyHelpTextOptions{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	propertyName = contextualizePropertyName(propertyName, context)
	var summary string
	if !config.hasValue {
		summary = "Invalid value for the [i]" + propertyName + "[/] property"
	} else {
		summary = "Invalid value (" + txcssscalar.ScalarPyReprString(config.value) + ") for the [i]" + propertyName + "[/] property"
	}
	if config.err != nil {
		var colorError *txcolor.ColorParseError
		if errors.As(config.err, &colorError) && colorError.SuggestedColor != "" {
			summary += ". Did you mean '" + colorError.SuggestedColor + "'?"
		}
	}
	bullets := slices.Concat(
		[]Bullet{
			*NewBullet("The [i]" + propertyName + "[/] property can only be set to a valid color"),
			*NewBullet("Colors can be specified using hex, RGB, or ANSI color names"),
		},
		ContextSpecificBullets{
			Inline: []Bullet{
				*NewBullet(
					"Assign colors using strings or Color objects",
					*NewExample("widget.styles." + propertyName + ` = "#ff00aa"`),
					*NewExample("widget.styles." + propertyName + ` = "rgb(12,231,45)"`),
					*NewExample("widget.styles." + propertyName + ` = "red"`),
					*NewExample("widget.styles." + propertyName + " = Color(1, 5, 29, a=0.5)"),
				),
			},
			CSS: []Bullet{
				*NewBullet(
					"Colors can be set as follows",
					*NewExample(propertyName + ": [#ff00aa]#ff00aa[/];"),
					*NewExample(propertyName + ": rgb(12,231,45);"),
					*NewExample(propertyName + ": [rgb(255,0,0)]red[/];"),
				),
			},
		}.GetByContext(context),
	)
	return NewHelpText(summary, bullets...)
}

// BorderPropertyHelpText returns help text to show when the user supplies an
// invalid value for a border property (such as border, border-right, outline)
// (Python's border_property_help_text).
func BorderPropertyHelpText(propertyName string, context StylingContext) *HelpText {
	propertyName = contextualizePropertyName(propertyName, context)
	borderList := txcsstokenizer.FriendlyList(mapKeys(txcssconstants.ValidBorder))
	bullets := ContextSpecificBullets{
		Inline: []Bullet{
			*NewBullet(
				"Set [i]"+propertyName+"[/] using a tuple of the form (<bordertype>, <color>)",
				*NewExample("widget.styles." + propertyName + ` = ("solid", "red")`),
				*NewExample("widget.styles." + propertyName + ` = ("round", "#f0f0f0")`),
				*NewExample("widget.styles." + propertyName + ` = [("dashed", "#f0f0f0"), ("solid", "blue")]  [dim]# Vertical, horizontal`),
			),
			*NewBullet("Valid values for <bordertype> are:\n" + borderList),
			*NewBullet("Colors can be specified using hex, RGB, or ANSI color names"),
		},
		CSS: []Bullet{
			*NewBullet(
				"Set [i]"+propertyName+"[/] using a value of the form [i]<bordertype> <color>[/]",
				*NewExample(propertyName + ": solid red;"),
				*NewExample(propertyName + ": dashed #00ee22;"),
			),
			*NewBullet("Valid values for <bordertype> are:\n" + borderList),
			*NewBullet("Colors can be specified using hex, RGB, or ANSI color names"),
		},
	}.GetByContext(context)
	return NewHelpText("Invalid value for [i]"+propertyName+"[/] property", bullets...)
}

// LayoutPropertyHelpText returns help text to show when the user supplies an
// invalid value for a layout property (Python's layout_property_help_text).
func LayoutPropertyHelpText(propertyName string, context StylingContext) *HelpText {
	propertyName = contextualizePropertyName(propertyName, context)
	return NewHelpText(
		"Invalid value for [i]"+propertyName+"[/] property",
		*NewBullet("The [i]" + propertyName + "[/] property expects a value of " + txcsstokenizer.FriendlyList(mapKeys(txcssconstants.ValidLayout))),
	)
}

// DockPropertyHelpText returns help text to show when the user supplies an
// invalid value for dock (Python's dock_property_help_text).
func DockPropertyHelpText(propertyName string, context StylingContext) *HelpText {
	propertyName = contextualizePropertyName(propertyName, context)
	bullets := slices.Concat(
		[]Bullet{
			*NewBullet("The value must be one of 'top', 'right', 'bottom', 'left' or 'none'"),
		},
		ContextSpecificBullets{
			Inline: []Bullet{
				*NewBullet(
					"The 'dock' rule attaches a widget to the edge of a container.",
					*NewExample(`header.styles.dock = "top"`),
				),
			},
			CSS: []Bullet{
				*NewBullet(
					"The 'dock' rule attaches a widget to the edge of a container.",
					*NewExample("dock: top"),
				),
			},
		}.GetByContext(context),
	)
	return NewHelpText("Invalid value for [i]"+propertyName+"[/] property", bullets...)
}

// SplitPropertyHelpText returns help text to show when the user supplies an
// invalid value for split (Python's split_property_help_text).
func SplitPropertyHelpText(propertyName string, context StylingContext) *HelpText {
	propertyName = contextualizePropertyName(propertyName, context)
	bullets := slices.Concat(
		[]Bullet{
			*NewBullet("The value must be one of 'top', 'right', 'bottom' or 'left'"),
		},
		ContextSpecificBullets{
			Inline: []Bullet{
				*NewBullet(
					"The 'split' splits the container and aligns the widget to the given edge.",
					*NewExample(`header.styles.split = "top"`),
				),
			},
			CSS: []Bullet{
				*NewBullet(
					"The 'split' splits the container and aligns the widget to the given edge.",
					*NewExample("split: top"),
				),
			},
		}.GetByContext(context),
	)
	return NewHelpText("Invalid value for [i]"+propertyName+"[/] property", bullets...)
}

// FractionalPropertyHelpText returns help text to show when the user supplies
// an invalid value for a fractional property (Python's
// fractional_property_help_text).
func FractionalPropertyHelpText(propertyName string, context StylingContext) *HelpText {
	propertyName = contextualizePropertyName(propertyName, context)
	bullets := ContextSpecificBullets{
		Inline: []Bullet{
			*NewBullet(
				"Set [i]"+propertyName+"[/] to a string or float value",
				*NewExample("widget.styles." + propertyName + ` = "50%"`),
				*NewExample("widget.styles." + propertyName + " = 0.25"),
			),
		},
		CSS: []Bullet{
			*NewBullet(
				"Set [i]"+propertyName+"[/] to a string or float",
				*NewExample(propertyName + ": 50%;"),
				*NewExample(propertyName + ": 0.25;"),
			),
		},
	}.GetByContext(context)
	return NewHelpText("Invalid value for [i]"+propertyName+"[/] property", bullets...)
}

// OffsetPropertyHelpText returns help text to show when the user supplies an
// invalid value for the offset property (Python's offset_property_help_text).
func OffsetPropertyHelpText(context StylingContext) *HelpText {
	bullets := ContextSpecificBullets{
		Inline: []Bullet{
			*NewBullet(
				"The [i]offset[/] property expects a tuple of 2 values [i](<horizontal>, <vertical>)[/]",
				*NewExample("widget.styles.offset = (2, '50%')"),
			),
		},
		CSS: []Bullet{
			*NewBullet(
				"The [i]offset[/] property expects a value of the form [i]<horizontal> <vertical>[/]",
				*NewExample("offset: 2 3;  [dim]# Horizontal offset of 2, vertical offset of 3"),
				*NewExample("offset: 2 50%;  [dim]# Horizontal offset of 2, vertical offset of 50%"),
			),
		},
	}.GetByContext(context)
	bullets = append(bullets, *NewBullet("<horizontal> and <vertical> can be a number or scalar value"))
	return NewHelpText("Invalid value for [i]offset[/] property", bullets...)
}

// ScrollbarSizePropertyHelpText returns help text to show when the user
// supplies an invalid value for the scrollbar-size property (Python's
// scrollbar_size_property_help_text).
func ScrollbarSizePropertyHelpText(context StylingContext) *HelpText {
	bullets := ContextSpecificBullets{
		Inline: []Bullet{
			*NewBullet(
				"The [i]scrollbar_size[/] property expects a tuple of 2 values [i](<horizontal>, <vertical>)[/]",
				*NewExample("widget.styles.scrollbar_size = (2, 1)"),
			),
		},
		CSS: []Bullet{
			*NewBullet(
				"The [i]scrollbar-size[/] property expects a value of the form [i]<horizontal> <vertical>[/]",
				*NewExample("scrollbar-size: 2 3;  [dim]# Horizontal size of 2, vertical size of 3"),
			),
		},
	}.GetByContext(context)
	bullets = append(bullets, *NewBullet("<horizontal> and <vertical> must be non-negative integers."))
	return NewHelpText("Invalid value for [i]scrollbar-size[/] property", bullets...)
}

// ScrollbarSizeSingleAxisHelpText returns help text to show when the user
// supplies an invalid value for a scrollbar-size-* property (Python's
// scrollbar_size_single_axis_help_text).
func ScrollbarSizeSingleAxisHelpText(propertyName string) *HelpText {
	return NewHelpText(
		"Invalid value for [i]"+propertyName+"[/]",
		*NewBullet(
			"The [i]"+propertyName+"[/] property can only be set to a positive integer, greater than zero",
			*NewExample(propertyName + ": 2;"),
		),
	)
}

// IntegerHelpText returns help text to show when the user supplies an invalid
// integer value (Python's integer_help_text).
func IntegerHelpText(propertyName string) *HelpText {
	return NewHelpText(
		"Invalid value for [i]"+propertyName+"[/]",
		*NewBullet(
			"An integer value is expected here",
			*NewExample(propertyName + ": 2;"),
		),
	)
}

// AlignHelpText returns help text to show when the user supplies an invalid
// value for align (Python's align_help_text).
func AlignHelpText() *HelpText {
	return NewHelpText(
		"Invalid value for [i]align[/] property",
		*NewBullet(
			"The [i]align[/] property expects exactly 2 values",
			*NewExample("align: <horizontal> <vertical>"),
			*NewExample("align: center middle;  [dim]# Center vertically & horizontally within parent"),
			*NewExample("align: left middle;    [dim]# Align on the middle left of the parent"),
		),
		*NewBullet("Valid values for <horizontal> are " + txcsstokenizer.FriendlyList(mapKeys(txcssconstants.ValidAlignHorizontal))),
		*NewBullet("Valid values for <vertical> are " + txcsstokenizer.FriendlyList(mapKeys(txcssconstants.ValidAlignVertical))),
	)
}

// KeylineHelpText returns help text to show when the user supplies an invalid
// value for keyline (Python's keyline_help_text).
func KeylineHelpText() *HelpText {
	return NewHelpText(
		"Invalid value for [i]keyline[/] property",
		*NewBullet(
			"The [i]keyline[/] property expects exactly 2 values",
			*NewExample("keyline: <type> <color>"),
		),
		*NewBullet("Valid values for <type> are " + txcsstokenizer.FriendlyList(mapKeys(txcssconstants.ValidKeyline))),
	)
}

// TextAlignHelpText returns help text to show when the user supplies an
// invalid value for the text-align property (Python's text_align_help_text).
func TextAlignHelpText() *HelpText {
	return NewHelpText(
		"Invalid value for the [i]text-align[/] property.",
		*NewBullet(
			"The [i]text-align[/] property must be one of "+txcsstokenizer.FriendlyList(mapKeys(txcssconstants.ValidTextAlign)),
			*NewExample("text-align: center;"),
			*NewExample("text-align: right;"),
		),
	)
}

// OffsetSingleAxisHelpText returns help text to show when the user supplies an
// invalid value for an offset-* property (Python's
// offset_single_axis_help_text).
func OffsetSingleAxisHelpText(propertyName string) *HelpText {
	return NewHelpText(
		"Invalid value for [i]"+propertyName+"[/]",
		*NewBullet(
			"The [i]"+propertyName+"[/] property can be set to a number or scalar value",
			*NewExample(propertyName + ": 10;"),
			*NewExample(propertyName + ": 50%;"),
		),
		*NewBullet("Valid scalar units are " + txcsstokenizer.FriendlyList(mapKeys(txcssscalar.SymbolUnit))),
	)
}

// PositionHelpText returns help text to show when the user supplies the wrong
// value for position (Python's position_help_text).
func PositionHelpText(propertyName string) *HelpText {
	return NewHelpText(
		"Invalid value for [i]"+propertyName+"[/]",
		*NewBullet("Valid values are " + txcsstokenizer.FriendlyList(mapKeys(txcssconstants.ValidPosition))),
	)
}

// ExpandHelpText returns help text to show when the user supplies the wrong
// value for expand (Python's expand_help_text).
func ExpandHelpText(propertyName string) *HelpText {
	return NewHelpText(
		"Invalid value for [i]"+propertyName+"[/]",
		*NewBullet("Valid values are " + txcsstokenizer.FriendlyList(mapKeys(txcssconstants.ValidExpand))),
	)
}

// StyleFlagsPropertyHelpText returns help text to show when the user supplies
// an invalid value for a style flags property (Python's
// style_flags_property_help_text).
func StyleFlagsPropertyHelpText(propertyName string, value string, context StylingContext) *HelpText {
	propertyName = contextualizePropertyName(propertyName, context)
	bullets := slices.Concat(
		[]Bullet{
			*NewBullet("Style flag values such as [i]" + propertyName + "[/] expect space-separated values"),
			*NewBullet("Permitted values are " + txcsstokenizer.FriendlyList(mapKeys(txcssconstants.ValidStyleFlags))),
			*NewBullet("The value 'none' cannot be mixed with others"),
		},
		ContextSpecificBullets{
			Inline: []Bullet{
				*NewBullet(
					"Supply a string or Style object",
					*NewExample("widget.styles." + propertyName + ` = "bold italic underline"`),
				),
			},
			CSS: []Bullet{
				*NewBullet(
					"Supply style flags separated by spaces",
					*NewExample(propertyName + ": bold italic underline;"),
				),
			},
		}.GetByContext(context),
	)
	return NewHelpText(
		"Invalid value '"+value+"' in [i]"+propertyName+"[/] property",
		bullets...,
	)
}

// TableRowsOrColumnsHelpText returns help text for grid rows/columns errors
// (Python's table_rows_or_columns_help_text).
func TableRowsOrColumnsHelpText(propertyName string, value string, context StylingContext) *HelpText {
	propertyName = contextualizePropertyName(propertyName, context)
	return NewHelpText("Invalid value '" + value + "' in [i]" + propertyName + "[/] property")
}

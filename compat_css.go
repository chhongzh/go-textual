package textual

// Compatibility facade for package css.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txcss "github.com/chhongzh/go-textualize/css"
)

// AlignHelpText returns help text to show when the user supplies an invalid
// value for align (Python's align_help_text).
var AlignHelpText = txcss.AlignHelpText

// AlignProperty combines horizontal and vertical alignment properties into a
// single property (Python's AlignProperty).
type AlignProperty = txcss.AlignProperty

// AnimatableRules is the set of rules that may be animated (Python's
// StylesBase.ANIMATABLE).
var AnimatableRules = txcss.AnimatableRules

// AnimateOption configures RenderStyles.Animate.
type AnimateOption = txcss.AnimateOption

// AnimateOptions holds the keyword arguments of RenderStyles.animate.
type AnimateOptions = txcss.AnimateOptions

// BooleanProperty is a property that requires a bool value (Python's
// BooleanProperty).
type BooleanProperty = txcss.BooleanProperty

// BorderProperty is a descriptor for full borders and outlines (Python's
// BorderProperty).
type BorderProperty = txcss.BorderProperty

// BorderPropertyHelpText returns help text to show when the user supplies an
// invalid value for a border property (such as border, border-right, outline)
// (Python's border_property_help_text).
var BorderPropertyHelpText = txcss.BorderPropertyHelpText

// BorderSpec is a border or outline edge definition whose color may be a
// Color or a color string (Python's tuple[EdgeType, str | Color]).
type BorderSpec = txcss.BorderSpec

// BoundAnimator is a bound animator (the callable returned by Python's
// Animator.bind). It schedules animations for the bound RenderStyles.
type BoundAnimator = txcss.BoundAnimator

// BoxModelProvider is implemented by widgets that can resolve their own box
// model (Python's Widget._get_box_model). Styles returns the widget's render
// styles.
type BoxModelProvider = txcss.BoxModelProvider

// BoxProperty is a descriptor for a single border or outline edge (Python's
// BoxProperty).
type BoxProperty = txcss.BoxProperty

// Bullet is a renderable for a single "bullet point" containing information
// and optionally some examples pertaining to that information (Python's Bullet).
type Bullet = txcss.Bullet

// CSSPathProvider is implemented by DOM nodes that expose their CSS path,
// i.e. the list of nodes from the root to this node (Python's
// DOMNode.css_path_nodes).
type CSSPathProvider = txcss.CSSPathProvider

// CheckSelectors matches a list of selectors against DOM nodes (Python's
// _check_selectors). cssPathNodes are the nodes from the root to the node being
// matched, with the node itself last.
//
// It returns true if the path matches the selectors.
var CheckSelectors = txcss.CheckSelectors

// ColorProperty is a descriptor for color properties (Python's ColorProperty).
type ColorProperty = txcss.ColorProperty

// ColorPropertyHelpText returns help text to show when the user supplies an
// invalid value for a color property, e.g. an unparsable color string
// (Python's color_property_help_text).
var ColorPropertyHelpText = txcss.ColorPropertyHelpText

// ColorPropertyHelpTextOption configures ColorPropertyHelpText.
type ColorPropertyHelpTextOption = txcss.ColorPropertyHelpTextOption

// CombinatorChild means the selector is an immediate child of the previous
// selector.
const CombinatorChild = txcss.CombinatorChild

// CombinatorDescendent means the selector is a descendant of the previous
// selector.
const CombinatorDescendent = txcss.CombinatorDescendent

// CombinatorSame means the selector is combined with the previous selector.
const CombinatorSame = txcss.CombinatorSame

// CombinatorType is the type of a selector combinator (Python's
// CombinatorType enum).
type CombinatorType = txcss.CombinatorType

// ContextSpecificBullets holds information that differs between inline and CSS
// styling (Python's ContextSpecificBullets dataclass).
type ContextSpecificBullets = txcss.ContextSpecificBullets

// Declaration is a single CSS declaration (not yet processed)
// (Python's Declaration dataclass).
type Declaration = txcss.Declaration

// DeclarationBuilder turns parsed declarations into styles. It is implemented
// by the StylesBuilder port of textual/css/_styles_builder.py.
type DeclarationBuilder = txcss.DeclarationBuilder

// DefaultAnimateOptions returns the defaults of Python's RenderStyles.animate:
// no final value, no duration/speed, no delay, DEFAULT_EASING and level
// "full".
var DefaultAnimateOptions = txcss.DefaultAnimateOptions

// DefaultResolveBoxModelsConfig returns the defaults of Python's
// resolve_box_models: resolve_dimension "width", greedy true.
var DefaultResolveBoxModelsConfig = txcss.DefaultResolveBoxModelsConfig

// DefaultTransition returns a Transition with Python's default values:
// duration 1.0, easing "linear" and delay 0.0.
var DefaultTransition = txcss.DefaultTransition

// DockProperty is a descriptor for the dock property (Python's DockProperty).
type DockProperty = txcss.DockProperty

// DockPropertyHelpText returns help text to show when the user supplies an
// invalid value for dock (Python's dock_property_help_text).
var DockPropertyHelpText = txcss.DockPropertyHelpText

// Edges stores the edges for a border or outline (Python's Edges NamedTuple).
type Edges = txcss.Edges

// Example is a renderable for an example, which can appear below bullet
// points in the help text (Python's Example).
type Example = txcss.Example

// ExpandHelpText returns help text to show when the user supplies the wrong
// value for expand (Python's expand_help_text).
var ExpandHelpText = txcss.ExpandHelpText

// ExtractedRule is a rule name, specificity and value produced by
// ExtractRules (Python's `tuple[str, Specificity6, Any]`).
type ExtractedRule = txcss.ExtractedRule

// FractionalProperty is a property set as a float or percentage string and
// clamped to the range 0 to 1 (Python's FractionalProperty).
type FractionalProperty = txcss.FractionalProperty

// FractionalPropertyHelpText returns help text to show when the user supplies
// an invalid value for a fractional property (Python's
// fractional_property_help_text).
var FractionalPropertyHelpText = txcss.FractionalPropertyHelpText

// GenericProperty is a descriptor that abstracts away common machinery for
// style descriptors (Python's GenericProperty).
type GenericProperty = txcss.GenericProperty

// GetStyleLayout returns a layout object for the given name (Python's
// get_layout). It returns an error when the layout is not registered.
var GetStyleLayout = txcss.GetStyleLayout

// HatchProperty is a descriptor for the hatch property (Python's
// HatchProperty).
type HatchProperty = txcss.HatchProperty

// HatchStyle is a hatch character paired with its color (Python's
// tuple[str, Color]).
type HatchStyle = txcss.HatchStyle

// HelpText is a renderable for help text - the user is shown this when they
// encounter a style-related error, e.g. setting a style property to an invalid
// value (Python's HelpText).
type HelpText = txcss.HelpText

// IntegerHelpText returns help text to show when the user supplies an invalid
// integer value (Python's integer_help_text).
var IntegerHelpText = txcss.IntegerHelpText

// IntegerProperty is a property that requires an int value (Python's
// IntegerProperty).
type IntegerProperty = txcss.IntegerProperty

// IsAnimatable reports whether a rule may be animated (Python's
// StylesBase.is_animatable).
var IsAnimatable = txcss.IsAnimatable

// IsIDSelector reports whether the selector is a single ID selector, i.e.
// "#foo" (Python's is_id_selector).
var IsIDSelector = txcss.IsIDSelector

// KeylineHelpText returns help text to show when the user supplies an invalid
// value for keyline (Python's keyline_help_text).
var KeylineHelpText = txcss.KeylineHelpText

// KeylineProperty is a descriptor for the keyline property (Python's
// KeylineProperty).
type KeylineProperty = txcss.KeylineProperty

// LayoutEdge is any object that defines an edge (such as a Layout) in
// Python's EdgeProtocol.
type LayoutEdge = txcss.LayoutEdge

// LayoutProperty is a descriptor for the layout property (Python's
// LayoutProperty).
type LayoutProperty = txcss.LayoutProperty

// LayoutPropertyHelpText returns help text to show when the user supplies an
// invalid value for a layout property (Python's layout_property_help_text).
var LayoutPropertyHelpText = txcss.LayoutPropertyHelpText

// LayoutResolve divides total space to satisfy size, fraction, and minSize
// constraints (Python's layout_resolve).
//
// The returned list of integers should add up to total in most cases, unless
// it is impossible to satisfy all the constraints. For instance, if there are
// two edges with a minimum size of 20 each and total is 30 then the returned
// list will be greater than total.
var LayoutResolve = txcss.LayoutResolve

// LookupStyleProperty returns the property descriptor for a style property
// name (including composite properties such as "border" and "align").
var LookupStyleProperty = txcss.LookupStyleProperty

// Match reports whether a given node matches any of the given selector sets
// (Python's match).
//
// node may be any value exposing its CSS path via CSSPathProvider, or a
// SelectorNode whose parent links can be walked.
var Match = txcss.Match

// NameListProperty is a descriptor for lists of names (Python's
// NameListProperty).
type NameListProperty = txcss.NameListProperty

// NameProperty is a descriptor for name properties (Python's NameProperty).
type NameProperty = txcss.NameProperty

// NewAlignProperty creates an AlignProperty for name, combining
// name+"_horizontal" and name+"_vertical".
var NewAlignProperty = txcss.NewAlignProperty

// NewBooleanProperty creates a BooleanProperty.
var NewBooleanProperty = txcss.NewBooleanProperty

// NewBorderProperty creates a BorderProperty for "border" or "outline".
var NewBorderProperty = txcss.NewBorderProperty

// NewBoxProperty creates a BoxProperty for a rule name such as "border_top".
var NewBoxProperty = txcss.NewBoxProperty

// NewBullet creates a Bullet (Python's Bullet(markup, examples=None)).
var NewBullet = txcss.NewBullet

// NewColorProperty creates a ColorProperty. defaultColor may be a Color or a
// color string (as in Python's ColorProperty(default_color)).
var NewColorProperty = txcss.NewColorProperty

// NewContextSpecificBullets creates a ContextSpecificBullets.
var NewContextSpecificBullets = txcss.NewContextSpecificBullets

// NewDeclaration creates a Declaration (Python's Declaration(token, name)).
var NewDeclaration = txcss.NewDeclaration

// NewDockProperty creates a DockProperty.
var NewDockProperty = txcss.NewDockProperty

// NewExample creates an Example (Python's Example(markup)).
var NewExample = txcss.NewExample

// NewFractionalProperty creates a FractionalProperty. Python's defaults are
// default=1.0 and children=False.
var NewFractionalProperty = txcss.NewFractionalProperty

// NewGenericProperty creates a GenericProperty.
var NewGenericProperty = txcss.NewGenericProperty

// NewHatchProperty creates a HatchProperty.
var NewHatchProperty = txcss.NewHatchProperty

// NewHelpText creates a HelpText (Python's HelpText(summary, *, bullets=None)).
var NewHelpText = txcss.NewHelpText

// NewIntegerProperty creates an IntegerProperty.
var NewIntegerProperty = txcss.NewIntegerProperty

// NewKeylineProperty creates a KeylineProperty (bound to "keyline").
var NewKeylineProperty = txcss.NewKeylineProperty

// NewLayoutEdge creates a LayoutEdge (Python's Edge(size, fraction, min_size)
// NamedTuple with defaults fraction=1 and min_size=1).
var NewLayoutEdge = txcss.NewLayoutEdge

// NewLayoutProperty creates a LayoutProperty bound to "layout".
var NewLayoutProperty = txcss.NewLayoutProperty

// NewNameListProperty creates a NameListProperty.
var NewNameListProperty = txcss.NewNameListProperty

// NewNameProperty creates a NameProperty.
var NewNameProperty = txcss.NewNameProperty

// NewOffsetProperty creates an OffsetProperty bound to "offset".
var NewOffsetProperty = txcss.NewOffsetProperty

// NewOverflowProperty creates an OverflowProperty.
var NewOverflowProperty = txcss.NewOverflowProperty

// NewRenderStyles creates a RenderStyles combining base and inline styles
// (Python's RenderStyles(node, base, inline_styles)).
var NewRenderStyles = txcss.NewRenderStyles

// NewRuleSet creates a RuleSet with empty selector name and pseudo-class sets
// (the Go equivalent of Python's RuleSet dataclass defaults). If styles is
// nil, a new Styles is created.
var NewRuleSet = txcss.NewRuleSet

// NewScalarAnimation creates a ScalarAnimation (Python's
// ScalarAnimation.__init__).
//
// One of options.Speed or options.Duration is required. When Speed is set the
// duration is distance / speed (only supported for ScalarOffset attributes,
// which resolve to Offset values with a distance).
var NewScalarAnimation = txcss.NewScalarAnimation

// NewScalarListProperty creates a ScalarListProperty.
var NewScalarListProperty = txcss.NewScalarListProperty

// NewScalarProperty creates a ScalarProperty.
var NewScalarProperty = txcss.NewScalarProperty

// NewScrollbarColorProperty creates a ScrollbarColorProperty.
var NewScrollbarColorProperty = txcss.NewScrollbarColorProperty

// NewSelector creates a Selector with Python's defaults: combinator
// DESCENDENT, type TYPE, no pseudo-classes, specificity (0, 0, 0) and advance
// 1.
var NewSelector = txcss.NewSelector

// NewSelectorSet creates a SelectorSet, setting each selector's advance as
// Python's SelectorSet.__post_init__ does: a selector advances when the
// following selector is not combined (SAME) with it, and the last selector
// keeps its existing advance value.
//
// The selectors are copied, so the caller's slice is not mutated.
var NewSelectorSet = txcss.NewSelectorSet

// NewSpacingProperty creates a SpacingProperty.
var NewSpacingProperty = txcss.NewSpacingProperty

// NewSplitProperty creates a SplitProperty.
var NewSplitProperty = txcss.NewSplitProperty

// NewStringEnumProperty creates a StringEnumProperty.
var NewStringEnumProperty = txcss.NewStringEnumProperty

// NewStyleFlagsProperty creates a StyleFlagsProperty.
var NewStyleFlagsProperty = txcss.NewStyleFlagsProperty

// NewStyles creates an empty Styles (Python's Styles()).
var NewStyles = txcss.NewStyles

// NewStylesBuilder creates a StylesBuilder with an empty Styles object.
var NewStylesBuilder = txcss.NewStylesBuilder

// NewTransition creates a Transition (Python's Transition(duration, easing,
// delay)).
var NewTransition = txcss.NewTransition

// NewTransitions creates an empty Transitions mapping.
var NewTransitions = txcss.NewTransitions

// NewTransitionsProperty creates a TransitionsProperty.
var NewTransitionsProperty = txcss.NewTransitionsProperty

// OffsetProperty is a descriptor for the offset property (Python's
// OffsetProperty).
type OffsetProperty = txcss.OffsetProperty

// OffsetPropertyHelpText returns help text to show when the user supplies an
// invalid value for the offset property (Python's offset_property_help_text).
var OffsetPropertyHelpText = txcss.OffsetPropertyHelpText

// OffsetSingleAxisHelpText returns help text to show when the user supplies an
// invalid value for an offset-* property (Python's
// offset_single_axis_help_text).
var OffsetSingleAxisHelpText = txcss.OffsetSingleAxisHelpText

// OverflowProperty is a StringEnumProperty that refreshes widget scrollbars
// when changed (Python's OverflowProperty).
type OverflowProperty = txcss.OverflowProperty

// Parse parses CSS by tokenizing it, performing variable substitution, and
// generating rule sets from it (Python's parse).
//
// scope is a CSS type name used to scope the rules ("" for global scope).
// readFrom is the source location of the CSS.
//
// Errors are *TokenError, *UnexpectedEnd or *UnresolvedVariableError values.
var Parse = txcss.Parse

// ParseDeclarations parses declarations and returns a Styles object
// (Python's parse_declarations).
var ParseDeclarations = txcss.ParseDeclarations

// ParseOption configures Parse (the Go equivalent of the keyword arguments of
// Python's parse function).
type ParseOption = txcss.ParseOption

// ParseSelectors parses a CSS selector string into selector sets (Python's
// parse_selectors). A blank string returns an empty result.
var ParseSelectors = txcss.ParseSelectors

// ParseStyles parses CSS declarations and returns a Styles object (Python's
// StylesBase.parse). It uses the registered DeclarationBuilder.
var ParseStyles = txcss.ParseStyles

// PositionHelpText returns help text to show when the user supplies the wrong
// value for position (Python's position_help_text).
var PositionHelpText = txcss.PositionHelpText

// PropertyInvalidValueHelpText returns help text to show when the user supplies
// an invalid CSS property name (Python's property_invalid_value_help_text).
var PropertyInvalidValueHelpText = txcss.PropertyInvalidValueHelpText

// PropertyInvalidValueHelpTextOption configures PropertyInvalidValueHelpText.
type PropertyInvalidValueHelpTextOption = txcss.PropertyInvalidValueHelpTextOption

// PropertyOption configures a style property descriptor (the Go equivalent of
// keyword arguments such as layout=True on Python's descriptors).
type PropertyOption = txcss.PropertyOption

// RefreshConfig holds the keyword arguments of StylesBase.refresh.
type RefreshConfig = txcss.RefreshConfig

// RefreshOption configures a Refresh call (Python keyword-only arguments).
type RefreshOption = txcss.RefreshOption

// RegisterDeclarationBuilder sets the factory used by Parse and
// ParseDeclarations to create the declaration builder (the port of
// StylesBuilder). Passing nil restores the no-op placeholder builder.
//
// The css_styles_builder.go port should call this from an init function:
//
//	func init() { RegisterDeclarationBuilder(func() DeclarationBuilder { return NewStylesBuilder() }) }
var RegisterDeclarationBuilder = txcss.RegisterDeclarationBuilder

// RegisterLayoutFactory registers a factory used by GetStyleLayout to create a
// layout object (the port of textual.layouts.factory.LAYOUT_MAP).
var RegisterLayoutFactory = txcss.RegisterLayoutFactory

// RenderStyles presents a combined view of two Styles objects: a base Styles
// and inline Styles (Python's RenderStyles).
type RenderStyles = txcss.RenderStyles

// Resolve resolves a list of dimensions (Python's resolve).
//
// dimensions are Scalars for column / row sizes, total is the total space to
// divide, gutter is the gutter between rows / columns, size is the size of the
// container and viewport is the size of the viewport.
//
// It returns a list of offsets and lengths. Options mirror Python's keyword
// arguments expand, shrink and minimums.
var Resolve = txcss.Resolve

// ResolveBoxModels resolves box models for a list of dimensions (Python's
// resolve_box_models).
//
// dimensions are Scalars (or nil) for each dimension, widgets are the widgets
// in resolve, size is the container size, viewport is the viewport size and
// margin is the total space occupied by margin.
var ResolveBoxModels = txcss.ResolveBoxModels

// ResolveBoxModelsConfig holds the keyword arguments of ResolveBoxModels.
type ResolveBoxModelsConfig = txcss.ResolveBoxModelsConfig

// ResolveBoxModelsOption configures ResolveBoxModels.
type ResolveBoxModelsOption = txcss.ResolveBoxModelsOption

// ResolveConfig holds the keyword arguments of Resolve.
type ResolveConfig = txcss.ResolveConfig

// ResolveFractionUnit calculates the fraction unit (the value of 1fr)
// (Python's resolve_fraction_unit).
//
// widgetStyles are the styles for widgets with fraction units, size is the
// container size, viewportSize is the viewport size, remainingSpace is the
// remaining space for fr units and resolveDimension ("width" or "height",
// default "width") selects which dimension to resolve.
var ResolveFractionUnit = txcss.ResolveFractionUnit

// ResolveOption configures Resolve.
type ResolveOption = txcss.ResolveOption

// ResolvedDimension is a resolved offset and length (Python's
// tuple[<OFFSET>, <LENGTH>]).
type ResolvedDimension = txcss.ResolvedDimension

// RuleError is an error recorded against a RuleSet while parsing its
// declarations (Python's `tuple[Token, str | HelpText]`). Message is either a
// string or a help text renderable such as *HelpText.
type RuleError = txcss.RuleError

// RuleItem is a rule name and its property value (one entry of Python's
// StylesBase.items()).
type RuleItem = txcss.RuleItem

// RuleNameSet is the set of valid rule names (Python's RULE_NAMES_SET).
var RuleNameSet = txcss.RuleNameSet

// RuleNames lists every rule name in the order of Python's RulesMap
// annotations.
var RuleNames = txcss.RuleNames

// RuleNamesSet is an alias for RuleNameSet, matching Python's RULE_NAMES_SET
// spelling.
var RuleNamesSet = txcss.RuleNamesSet

// RuleSet is a set of selectors with their styles and errors (Python's RuleSet
// dataclass).
type RuleSet = txcss.RuleSet

// RulesMap is a mapping of CSS rule names to their values (Python's RulesMap
// TypedDict). Any key may be absent, indicating the rule has not been set.
//
// Canonical Go value types stored in a RulesMap:
//
//	string            enum-like properties (display, visibility, position, ...)
//	bool              boolean properties (auto_color, auto_link_color, ...)
//	Color             color properties
//	rich.Style        text_style, link_style, border_title_style, ...
//	float64           opacity, text_opacity
//	Spacing           padding, margin
//	ScalarOffset      offset
//	Scalar            width, height, min_*/max_*
//	[]Scalar          grid_rows, grid_columns
//	EdgeStyle         border_*/outline_* and keyline
//	[]string          layers
//	Transitions       transitions
//	any layout object layout (any value implementing StyleLayout or exposing name)
//	HatchStyle|string hatch (HatchStyle, or "none")
//	int               integer properties
//
// A rule may also map to nil, which represents CSS "initial".
type RulesMap = txcss.RulesMap

// ScalarAnimation animates a Scalar or ScalarOffset style attribute (Python's
// ScalarAnimation).
type ScalarAnimation = txcss.ScalarAnimation

// ScalarAnimationOptions holds the keyword arguments of Python's
// ScalarAnimation constructor.
type ScalarAnimationOptions = txcss.ScalarAnimationOptions

// ScalarAnimationWidget is the subset of Widget used by ScalarAnimation.
type ScalarAnimationWidget = txcss.ScalarAnimationWidget

// ScalarHelpText returns help text to show when the user supplies an invalid
// value for a scalar property (Python's scalar_help_text).
var ScalarHelpText = txcss.ScalarHelpText

// ScalarListProperty is a descriptor for lists of scalars (Python's
// ScalarListProperty).
type ScalarListProperty = txcss.ScalarListProperty

// ScalarProperty is a descriptor for scalar properties (Python's
// ScalarProperty).
type ScalarProperty = txcss.ScalarProperty

// ScalarPropertyOption configures a ScalarProperty.
type ScalarPropertyOption = txcss.ScalarPropertyOption

// ScrollbarColorProperty is a ColorProperty that refreshes visible scrollbars
// after a change (Python's ScrollbarColorProperty).
type ScrollbarColorProperty = txcss.ScrollbarColorProperty

// ScrollbarSizePropertyHelpText returns help text to show when the user
// supplies an invalid value for the scrollbar-size property (Python's
// scrollbar_size_property_help_text).
var ScrollbarSizePropertyHelpText = txcss.ScrollbarSizePropertyHelpText

// ScrollbarSizeSingleAxisHelpText returns help text to show when the user
// supplies an invalid value for a scrollbar-size-* property (Python's
// scrollbar_size_single_axis_help_text).
var ScrollbarSizeSingleAxisHelpText = txcss.ScrollbarSizeSingleAxisHelpText

// Selector represents a CSS selector, e.g. *, Header.title, App > Content
// (Python's Selector dataclass).
//
// Use NewSelector (or the parser) to create a Selector: the Go zero value of
// Combinator is not a valid CombinatorType, while Python's default is
// CombinatorDescendent.
type Selector = txcss.Selector

// SelectorMap maps selector token names to their selector type and specificity
// (Python's SELECTOR_MAP).
var SelectorMap = txcss.SelectorMap

// SelectorMapEntry holds the selector type and specificity associated with a
// selector token name.
type SelectorMapEntry = txcss.SelectorMapEntry

// SelectorNode is the view of a DOM node required to match selectors
// (Python's model.py accesses DOMNode.has_class, DOMNode._css_type_names,
// DOMNode._classes, DOMNode.id and DOMNode.has_pseudo_classes).
//
// The full DOMNode port (textual/dom.py) must implement this interface.
type SelectorNode = txcss.SelectorNode

// SelectorOption configures a Selector created by NewSelector (the Go
// equivalent of the keyword arguments of Python's Selector constructor).
type SelectorOption = txcss.SelectorOption

// SelectorSet is a set of selectors associated with a rule set (Python's
// SelectorSet dataclass).
type SelectorSet = txcss.SelectorSet

// SelectorSetFromSelectors builds one SelectorSet per selector list, computing
// each set's specificity from its selectors (Python's
// SelectorSet.from_selectors classmethod).
var SelectorSetFromSelectors = txcss.SelectorSetFromSelectors

// SelectorType is the type of a selector (Python's SelectorType enum).
type SelectorType = txcss.SelectorType

// SelectorTypeClass is a CSS class, e.g. .loaded.
const SelectorTypeClass = txcss.SelectorTypeClass

// SelectorTypeID is a CSS ID, e.g. #main.
const SelectorTypeID = txcss.SelectorTypeID

// SelectorTypeNested is the placeholder for the nesting operator, i.e. &.
const SelectorTypeNested = txcss.SelectorTypeNested

// SelectorTypeType is a CSS type, e.g. Label.
const SelectorTypeType = txcss.SelectorTypeType

// SelectorTypeUniversal is the universal selector, i.e. the * operator.
const SelectorTypeUniversal = txcss.SelectorTypeUniversal

// SpacingInvalidValueHelpText returns help text to show when the user supplies
// an invalid value for a spacing property (Python's
// spacing_invalid_value_help_text).
var SpacingInvalidValueHelpText = txcss.SpacingInvalidValueHelpText

// SpacingProperty is a descriptor for spacing properties such as padding and
// margin (Python's SpacingProperty).
type SpacingProperty = txcss.SpacingProperty

// SpacingWrongNumberOfValuesHelpText returns help text to show when the user
// supplies the wrong number of values for a spacing property (Python's
// spacing_wrong_number_of_values_help_text).
var SpacingWrongNumberOfValuesHelpText = txcss.SpacingWrongNumberOfValuesHelpText

// SplitProperty is a descriptor for the split property (Python's
// SplitProperty).
type SplitProperty = txcss.SplitProperty

// SplitPropertyHelpText returns help text to show when the user supplies an
// invalid value for split (Python's split_property_help_text).
var SplitPropertyHelpText = txcss.SplitPropertyHelpText

// StringEnumHelpText returns help text to show when the user supplies an
// invalid value for a string enum property (Python's string_enum_help_text).
var StringEnumHelpText = txcss.StringEnumHelpText

// StringEnumProperty is a descriptor for string properties restricted to a set
// of valid values (Python's StringEnumProperty).
type StringEnumProperty = txcss.StringEnumProperty

// StyleAnimatorProvider is implemented by nodes whose app exposes an animator
// (DOMNode.app.animator). BindStyleAnimator returns an animator bound to the
// RenderStyles target.
type StyleAnimatorProvider = txcss.StyleAnimatorProvider

// StyleFlagsProperty is a descriptor for Rich style flags such as "bold
// italic" (Python's StyleFlagsProperty).
type StyleFlagsProperty = txcss.StyleFlagsProperty

// StyleFlagsPropertyHelpText returns help text to show when the user supplies
// an invalid value for a style flags property (Python's
// style_flags_property_help_text).
var StyleFlagsPropertyHelpText = txcss.StyleFlagsPropertyHelpText

// StyleLayout is the subset of a layout object used by the layout style
// property: its name (Python's Layout.name).
type StyleLayout = txcss.StyleLayout

// StyleProperty is the common interface of style property descriptors.
type StyleProperty = txcss.StyleProperty

// Styles is the style storage type; it is an alias of StylesBase (Python's
// Styles class).
type Styles = txcss.Styles

// StylesBase is the shared style storage and accessor type (Python's
// StylesBase and Styles). Styles is an alias of StylesBase.
//
// The zero value is an empty Styles whose Rules and Important maps are
// lazily initialized by mutating methods; NewStyles initializes them eagerly.
type StylesBase = txcss.StylesBase

// StylesBuilder takes tokens parsed from CSS and converts them to the
// appropriate internal types (Python's StylesBuilder).
type StylesBuilder = txcss.StylesBuilder

// StylesChildWalker is implemented by nodes that can walk their children.
// reverse corresponds to Python's reverse=True and with_self is always false.
type StylesChildWalker = txcss.StylesChildWalker

// StylesMountedNode is implemented by nodes exposing Python's `_is_mounted`.
type StylesMountedNode = txcss.StylesMountedNode

// StylesNodesUpdater is implemented by nodes whose node manager can be
// notified of display changes (Python's node._nodes.updated()).
type StylesNodesUpdater = txcss.StylesNodesUpdater

// StylesOption configures a Styles created by NewStyles.
type StylesOption = txcss.StylesOption

// StylesParentNode is implemented by nodes exposing their parent.
type StylesParentNode = txcss.StylesParentNode

// StylesParseOption configures ParseStyles (Python keyword arguments of
// StylesBase.parse).
type StylesParseOption = txcss.StylesParseOption

// StylesPointerScreen is implemented by screens that can update the pointer
// shape (Python's screen.update_pointer_shape()).
type StylesPointerScreen = txcss.StylesPointerScreen

// StylesProvider is implemented by Styles and RenderStyles (any type that can
// expose a *StylesBase for merging and comparing).
type StylesProvider = txcss.StylesProvider

// StylesRefreshNode is implemented by nodes supporting refresh(layout=...,
// repaint=...).
type StylesRefreshNode = txcss.StylesRefreshNode

// StylesRichNode is implemented by nodes exposing their rich style.
type StylesRichNode = txcss.StylesRichNode

// StylesScreenProvider is implemented by nodes exposing their screen.
type StylesScreenProvider = txcss.StylesScreenProvider

// StylesScrollbarRefreshNode is implemented by widgets whose scrollbars can be
// refreshed individually (used by ScrollbarColorProperty).
type StylesScrollbarRefreshNode = txcss.StylesScrollbarRefreshNode

// StylesScrollbarRefresher is implemented by widgets that can refresh their
// scrollbars (Python's Widget._refresh_scrollbars()).
type StylesScrollbarRefresher = txcss.StylesScrollbarRefresher

// StylingContext is the type of styling the user was using when the error was
// encountered (Python's StylingContext literal). Used to give help text
// specific to the context, i.e. CSS help for CSS errors and inline help for
// Python/inline style errors.
type StylingContext = txcss.StylingContext

// StylingContextCSS selects CSS help.
const StylingContextCSS = txcss.StylingContextCSS

// StylingContextInline selects inline (Python attribute) help.
const StylingContextInline = txcss.StylingContextInline

// SubstituteReferences replaces variable references with values by
// substituting variable reference tokens with the tokens representing their
// values (Python's substitute_references).
//
// cssVariables are the known CSS variables (the tokenized values of
// variables); it may be omitted for no predefined variables. On error the
// tokens produced so far are returned along with the error.
var SubstituteReferences = txcss.SubstituteReferences

// TableRowsOrColumnsHelpText returns help text for grid rows/columns errors
// (Python's table_rows_or_columns_help_text).
var TableRowsOrColumnsHelpText = txcss.TableRowsOrColumnsHelpText

// TextAlignHelpText returns help text to show when the user supplies an
// invalid value for the text-align property (Python's text_align_help_text).
var TextAlignHelpText = txcss.TextAlignHelpText

// Transition is a CSS transition (Python's Transition NamedTuple).
//
// Python's NamedTuple has default values duration=1.0, easing="linear" and
// delay=0.0. Go structs cannot express field defaults, so use
// DefaultTransition (or NewTransition) to obtain a transition with Python's
// defaults.
type Transition = txcss.Transition

// TransitionItem is a property name and the transition applied to it.
type TransitionItem = txcss.TransitionItem

// Transitions maps CSS property names to transitions while preserving
// insertion order, matching Python's dict iteration order (Go maps are
// unordered).
//
// The zero value is a valid empty mapping. Copying a Transitions value shares
// the underlying mapping, like copying a Python dict reference; use Copy for
// an independent copy.
type Transitions = txcss.Transitions

// TransitionsFromMap creates a Transitions mapping from a plain Go map. Since
// Go map iteration order is undefined, keys are sorted alphabetically to give
// deterministic order.
var TransitionsFromMap = txcss.TransitionsFromMap

// TransitionsProperty is a descriptor for the transitions property (Python's
// TransitionsProperty).
type TransitionsProperty = txcss.TransitionsProperty

// WithAdvance sets the selector advance.
var WithAdvance = txcss.WithAdvance

// WithAnimateDelay sets the animation delay in seconds.
var WithAnimateDelay = txcss.WithAnimateDelay

// WithAnimateDuration sets the animation duration in seconds.
var WithAnimateDuration = txcss.WithAnimateDuration

// WithAnimateEasing sets the easing function (a name string or a
// func(float64) float64).
var WithAnimateEasing = txcss.WithAnimateEasing

// WithAnimateFinalValue sets the animation's final value.
var WithAnimateFinalValue = txcss.WithAnimateFinalValue

// WithAnimateLevel sets the minimum animation level.
var WithAnimateLevel = txcss.WithAnimateLevel

// WithAnimateOnComplete sets the completion callback.
var WithAnimateOnComplete = txcss.WithAnimateOnComplete

// WithAnimateSpeed sets the animation speed.
var WithAnimateSpeed = txcss.WithAnimateSpeed

// WithColorPropertyError sets the error that caused the help text
// (Python's error keyword argument).
var WithColorPropertyError = txcss.WithColorPropertyError

// WithColorPropertyValue sets the invalid value (Python's value keyword
// argument).
var WithColorPropertyValue = txcss.WithColorPropertyValue

// WithCombinator sets the selector combinator.
var WithCombinator = txcss.WithCombinator

// WithDeclarationBuilder overrides the declaration builder factory used while
// parsing (defaults to the registered StylesBuilder factory).
var WithDeclarationBuilder = txcss.WithDeclarationBuilder

// WithIsDefaultRules marks the parsed rules as default (widget level) rules.
var WithIsDefaultRules = txcss.WithIsDefaultRules

// WithPropertyDisplay marks the property as changing display.
var WithPropertyDisplay = txcss.WithPropertyDisplay

// WithPropertyLayout marks the property as requiring a layout refresh.
var WithPropertyLayout = txcss.WithPropertyLayout

// WithPropertyPointer marks the property as changing the pointer shape.
var WithPropertyPointer = txcss.WithPropertyPointer

// WithPropertyRefreshChildren marks the property as refreshing children.
var WithPropertyRefreshChildren = txcss.WithPropertyRefreshChildren

// WithPropertyRefreshParent marks the property as refreshing the parent.
var WithPropertyRefreshParent = txcss.WithPropertyRefreshParent

// WithPseudoClasses sets the selector pseudo-classes (a copy is stored).
var WithPseudoClasses = txcss.WithPseudoClasses

// WithRefreshChildren sets the children flag.
var WithRefreshChildren = txcss.WithRefreshChildren

// WithRefreshLayout sets the layout flag.
var WithRefreshLayout = txcss.WithRefreshLayout

// WithRefreshParent sets the parent flag.
var WithRefreshParent = txcss.WithRefreshParent

// WithRefreshRepaint sets the repaint flag (default true).
var WithRefreshRepaint = txcss.WithRefreshRepaint

// WithResolveDimension selects the dimension to resolve ("width" or
// "height").
var WithResolveDimension = txcss.WithResolveDimension

// WithResolveExpand sets the expand flag (Python's expand=True).
var WithResolveExpand = txcss.WithResolveExpand

// WithResolveGreedy sets the greedy flag passed to GetBoxModel.
var WithResolveGreedy = txcss.WithResolveGreedy

// WithResolveMinimums sets the minimum sizes used when shrinking (Python's
// minimums=[...]).
var WithResolveMinimums = txcss.WithResolveMinimums

// WithResolveShrink sets the shrink flag (Python's shrink=True).
var WithResolveShrink = txcss.WithResolveShrink

// WithScalarAllowAuto sets whether the "auto" unit is permitted.
var WithScalarAllowAuto = txcss.WithScalarAllowAuto

// WithScalarUnits sets the units accepted by a ScalarProperty. Passing no
// units restores the default (all symbol units).
var WithScalarUnits = txcss.WithScalarUnits

// WithSelectorType sets the selector type.
var WithSelectorType = txcss.WithSelectorType

// WithSpecificity sets the selector specificity.
var WithSpecificity = txcss.WithSpecificity

// WithStylesImportant sets the important rule set.
var WithStylesImportant = txcss.WithStylesImportant

// WithStylesNode sets the DOM node associated with the styles.
var WithStylesNode = txcss.WithStylesNode

// WithStylesParseNode sets the node associated with the parsed styles
// (Python's `node` keyword argument).
var WithStylesParseNode = txcss.WithStylesParseNode

// WithStylesRules sets the initial rules (the map is copied).
var WithStylesRules = txcss.WithStylesRules

// WithStylesUpdates sets the update counter.
var WithStylesUpdates = txcss.WithStylesUpdates

// WithSuggestedPropertyName suggests a valid property name (Python's
// suggested_property_name keyword argument).
var WithSuggestedPropertyName = txcss.WithSuggestedPropertyName

// WithTieBreaker sets the specificity tie breaker for the parsed rules.
var WithTieBreaker = txcss.WithTieBreaker

// WithVariableTokens sets pre-tokenized substitution variables
// (name -> tokens), as produced by TokenizeValues.
var WithVariableTokens = txcss.WithVariableTokens

// WithVariables sets substitution variables (name -> CSS value string).
var WithVariables = txcss.WithVariables

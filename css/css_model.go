package css

import (
	"sort"
	"strconv"
	"strings"

	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

// This file is a faithful Go port of textual/css/model.py.
//
// It defines the CSS model objects produced by the parser: SelectorType,
// CombinatorType, Selector, Declaration, SelectorSet and RuleSet.
//
// NOTE: RuleSet.Styles is typed as *Styles. The real Styles type is provided
// by css_styles.go (a port of textual/css/styles.py) and supplies the
// `CSSLines() []string` method used when rendering rules.

// ---------------------------------------------------------------------------
// Shared CSS names and values
// ---------------------------------------------------------------------------

// CSS property names, keyword values and tokenizer token names shared across
// the css package.
const (
	cssWidth   = "width"
	cssColor   = "color"
	cssLayout  = "layout"
	cssOffset  = "offset"
	cssKeyline = "keyline"
	cssBottom  = "bottom"
	cssLeft    = "left"
	cssRight   = "right"
	cssNone    = "none"
	cssPyNone  = "None"
	cssToken   = "token"
	cssScalar  = "scalar"
	cssNumber  = "number"
)

// ---------------------------------------------------------------------------
// SelectorType
// ---------------------------------------------------------------------------

// SelectorType is the type of a selector (Python's SelectorType enum).
type SelectorType int

// Selector types.
const (
	// SelectorTypeUniversal is the universal selector, i.e. the * operator.
	SelectorTypeUniversal SelectorType = 1
	// SelectorTypeType is a CSS type, e.g. Label.
	SelectorTypeType SelectorType = 2
	// SelectorTypeClass is a CSS class, e.g. .loaded.
	SelectorTypeClass SelectorType = 3
	// SelectorTypeID is a CSS ID, e.g. #main.
	SelectorTypeID SelectorType = 4
	// SelectorTypeNested is the placeholder for the nesting operator, i.e. &.
	SelectorTypeNested SelectorType = 5
)

// String returns the enum member name, e.g. "TYPE" (Python's SelectorType.TYPE.name).
func (t SelectorType) String() string {
	switch t {
	case SelectorTypeUniversal:
		return "UNIVERSAL"
	case SelectorTypeType:
		return "TYPE"
	case SelectorTypeClass:
		return "CLASS"
	case SelectorTypeID:
		return "ID"
	case SelectorTypeNested:
		return "NESTED"
	default:
		return "SelectorType(" + strconv.Itoa(int(t)) + ")"
	}
}

// ---------------------------------------------------------------------------
// CombinatorType
// ---------------------------------------------------------------------------

// CombinatorType is the type of a selector combinator (Python's
// CombinatorType enum).
type CombinatorType int

// Combinator types.
const (
	// CombinatorSame means the selector is combined with the previous selector.
	CombinatorSame CombinatorType = 1
	// CombinatorDescendent means the selector is a descendant of the previous
	// selector.
	CombinatorDescendent CombinatorType = 2
	// CombinatorChild means the selector is an immediate child of the previous
	// selector.
	CombinatorChild CombinatorType = 3
)

// String returns the enum member name, e.g. "DESCENDENT" (Python's
// CombinatorType.DESCENDENT.name). The spelling matches upstream.
func (c CombinatorType) String() string {
	switch c {
	case CombinatorSame:
		return "SAME"
	case CombinatorDescendent:
		return "DESCENDENT"
	case CombinatorChild:
		return "CHILD"
	default:
		return "CombinatorType(" + strconv.Itoa(int(c)) + ")"
	}
}

// ---------------------------------------------------------------------------
// Selector
// ---------------------------------------------------------------------------

// SelectorNode is the view of a DOM node required to match selectors
// (Python's model.py accesses DOMNode.has_class, DOMNode._css_type_names,
// DOMNode._classes, DOMNode.id and DOMNode.has_pseudo_classes).
//
// The full DOMNode port (textual/dom.py) must implement this interface.
type SelectorNode interface {
	// HasClass reports whether the node has all of the given CSS classes
	// (DOMNode.has_class).
	HasClass(classNames ...string) bool
	// HasCSSTypeName reports whether name is one of the node's CSS type names
	// (`name in node._css_type_names`).
	HasCSSTypeName(name string) bool
	// CSSNodeID returns the node's ID (DOMNode.id), or "" if it has none.
	CSSNodeID() string
	// HasPseudoClasses reports whether the node has all of the given pseudo
	// classes (DOMNode.has_pseudo_classes).
	HasPseudoClasses(pseudoClasses map[string]struct{}) bool
}

// Selector represents a CSS selector, e.g. *, Header.title, App > Content
// (Python's Selector dataclass).
//
// Use NewSelector (or the parser) to create a Selector: the Go zero value of
// Combinator is not a valid CombinatorType, while Python's default is
// CombinatorDescendent.
type Selector struct {
	// Name is the selector name, without its leading ., # or & character.
	Name string
	// Combinator describes how this selector combines with the previous one.
	Combinator CombinatorType
	// Type is the selector type.
	Type SelectorType
	// PseudoClasses is the set of pseudo-classes applied to the selector.
	PseudoClasses map[string]struct{}
	// Specificity is the CSS specificity triple.
	Specificity txcsstypes.Specificity3
	// Advance is the number of nodes to advance when matching (0 when the next
	// selector is combined with this one, 1 otherwise).
	Advance int
}

// SelectorOption configures a Selector created by NewSelector (the Go
// equivalent of the keyword arguments of Python's Selector constructor).
type SelectorOption func(*Selector)

// WithCombinator sets the selector combinator.
func WithCombinator(combinator CombinatorType) SelectorOption {
	return func(s *Selector) { s.Combinator = combinator }
}

// WithSelectorType sets the selector type.
func WithSelectorType(selectorType SelectorType) SelectorOption {
	return func(s *Selector) { s.Type = selectorType }
}

// WithPseudoClasses sets the selector pseudo-classes (a copy is stored).
func WithPseudoClasses(pseudoClasses map[string]struct{}) SelectorOption {
	return func(s *Selector) { s.PseudoClasses = clonePseudoClasses(pseudoClasses) }
}

// WithSpecificity sets the selector specificity.
func WithSpecificity(specificity txcsstypes.Specificity3) SelectorOption {
	return func(s *Selector) { s.Specificity = specificity }
}

// WithAdvance sets the selector advance.
func WithAdvance(advance int) SelectorOption {
	return func(s *Selector) { s.Advance = advance }
}

// NewSelector creates a Selector with Python's defaults: combinator
// DESCENDENT, type TYPE, no pseudo-classes, specificity (0, 0, 0) and advance
// 1.
func NewSelector(name string, options ...SelectorOption) Selector {
	selector := Selector{
		Name:        name,
		Combinator:  CombinatorDescendent,
		Type:        SelectorTypeType,
		Specificity: txcsstypes.Specificity3{},
		Advance:     1,
	}
	for _, option := range options {
		option(&selector)
	}
	return selector
}

// clonePseudoClasses copies a pseudo-class set, preserving nil for an empty
// set.
func clonePseudoClasses(pseudoClasses map[string]struct{}) map[string]struct{} {
	if len(pseudoClasses) == 0 {
		return nil
	}
	clone := make(map[string]struct{}, len(pseudoClasses))
	for name := range pseudoClasses {
		clone[name] = struct{}{}
	}
	return clone
}

// mergePseudoClasses returns the union of two pseudo-class sets (Python's
// set | set).
func mergePseudoClasses(first, second map[string]struct{}) map[string]struct{} {
	if len(first) == 0 && len(second) == 0 {
		return nil
	}
	merged := make(map[string]struct{}, len(first)+len(second))
	for name := range first {
		merged[name] = struct{}{}
	}
	for name := range second {
		merged[name] = struct{}{}
	}
	return merged
}

// CSS rebuilds the selector as it would appear in CSS (Python's Selector.css
// property).
func (s Selector) CSS() string {
	names := make([]string, 0, len(s.PseudoClasses))
	for name := range s.PseudoClasses {
		names = append(names, name)
	}
	sort.Strings(names)
	var pseudoSuffix strings.Builder
	for _, name := range names {
		pseudoSuffix.WriteByte(':')
		pseudoSuffix.WriteString(name)
	}
	switch s.Type {
	case SelectorTypeUniversal:
		return "*"
	case SelectorTypeType:
		return s.Name + pseudoSuffix.String()
	case SelectorTypeClass:
		return "." + s.Name + pseudoSuffix.String()
	default:
		return "#" + s.Name + pseudoSuffix.String()
	}
}

// AddPseudoClass adds a pseudo-class and updates the specificity
// (Python's Selector._add_pseudo_class).
func (s *Selector) AddPseudoClass(pseudoClass string) {
	if s.PseudoClasses == nil {
		s.PseudoClasses = make(map[string]struct{})
	}
	s.PseudoClasses[pseudoClass] = struct{}{}
	s.Specificity = txcsstypes.Specificity3{s.Specificity[0], s.Specificity[1] + 1, s.Specificity[2]}
}

// Check reports whether a given node matches the selector (Python's
// Selector.check).
func (s Selector) Check(node SelectorNode) bool {
	if node == nil {
		return false
	}
	var matched bool
	switch s.Type {
	case SelectorTypeUniversal, SelectorTypeNested:
		matched = !node.HasClass("-textual-system")
	case SelectorTypeType:
		matched = node.HasCSSTypeName(s.Name)
	case SelectorTypeClass:
		matched = node.HasClass(s.Name)
	case SelectorTypeID:
		matched = node.CSSNodeID() == s.Name
	}
	if !matched {
		return false
	}
	if len(s.PseudoClasses) > 0 {
		return node.HasPseudoClasses(s.PseudoClasses)
	}
	return true
}

// ---------------------------------------------------------------------------
// Declaration
// ---------------------------------------------------------------------------

// Declaration is a single CSS declaration (not yet processed)
// (Python's Declaration dataclass).
type Declaration struct {
	// Token is the token where the declaration started (the declaration_set_start
	// for the first declaration, otherwise the declaration_name token).
	Token txcsstokenizer.Token
	// Name is the declaration name, without the trailing colon.
	Name string
	// Tokens are the value tokens of the declaration.
	Tokens []txcsstokenizer.Token
}

// NewDeclaration creates a Declaration (Python's Declaration(token, name)).
func NewDeclaration(token txcsstokenizer.Token, name string) Declaration {
	return Declaration{Token: token, Name: name}
}

// ---------------------------------------------------------------------------
// SelectorSet
// ---------------------------------------------------------------------------

// SelectorSet is a set of selectors associated with a rule set (Python's
// SelectorSet dataclass).
type SelectorSet struct {
	// Selectors are the selectors in this set.
	Selectors []Selector
	// Specificity is the combined specificity of the selectors.
	Specificity txcsstypes.Specificity3
}

// NewSelectorSet creates a SelectorSet, setting each selector's advance as
// Python's SelectorSet.__post_init__ does: a selector advances when the
// following selector is not combined (SAME) with it, and the last selector
// keeps its existing advance value.
//
// The selectors are copied, so the caller's slice is not mutated.
func NewSelectorSet(selectors []Selector, specificity txcsstypes.Specificity3) SelectorSet {
	advance := make([]Selector, len(selectors))
	copy(advance, selectors)
	for index := 0; index+1 < len(advance); index++ {
		if advance[index+1].Combinator != CombinatorSame {
			advance[index].Advance = 1
		} else {
			advance[index].Advance = 0
		}
	}
	return SelectorSet{Selectors: advance, Specificity: specificity}
}

// CSS returns the CSS for the selectors (Python's SelectorSet.css property).
func (s SelectorSet) CSS() string {
	return selectorSetToCSS(s.Selectors)
}

// IsSimple reports whether all the selectors are simple, i.e. only dependent
// on static DOM state (Python's SelectorSet.is_simple property).
func (s SelectorSet) IsSimple() bool {
	for _, selector := range s.Selectors {
		simpleType := selector.Type == SelectorTypeID || selector.Type == SelectorTypeType
		if !simpleType || len(selector.PseudoClasses) > 0 {
			return false
		}
	}
	return true
}

// TotalSpecificity calculates and sets the total specificity of the selectors
// and returns the receiver (Python's SelectorSet._total_specificity).
func (s *SelectorSet) TotalSpecificity() *SelectorSet {
	idTotal, classTotal, typeTotal := 0, 0, 0
	for _, selector := range s.Selectors {
		idTotal += selector.Specificity[0]
		classTotal += selector.Specificity[1]
		typeTotal += selector.Specificity[2]
	}
	s.Specificity = txcsstypes.Specificity3{idTotal, classTotal, typeTotal}
	return s
}

// SelectorSetFromSelectors builds one SelectorSet per selector list, computing
// each set's specificity from its selectors (Python's
// SelectorSet.from_selectors classmethod).
func SelectorSetFromSelectors(lists [][]Selector) []SelectorSet {
	selectorSets := make([]SelectorSet, 0, len(lists))
	for _, selectorList := range lists {
		idTotal, classTotal, typeTotal := 0, 0, 0
		for _, selector := range selectorList {
			idTotal += selector.Specificity[0]
			classTotal += selector.Specificity[1]
			typeTotal += selector.Specificity[2]
		}
		selectorSets = append(selectorSets, NewSelectorSet(selectorList, txcsstypes.Specificity3{idTotal, classTotal, typeTotal}))
	}
	return selectorSets
}

// ---------------------------------------------------------------------------
// RuleSet
// ---------------------------------------------------------------------------

// RuleError is an error recorded against a RuleSet while parsing its
// declarations (Python's `tuple[Token, str | HelpText]`). Message is either a
// string or a help text renderable such as *HelpText.
type RuleError struct {
	Token   txcsstokenizer.Token
	Message any
}

// RuleSet is a set of selectors with their styles and errors (Python's RuleSet
// dataclass).
type RuleSet struct {
	// SelectorSet is the list of selector sets for this rule set.
	SelectorSet []SelectorSet
	// Styles holds the styles built from the declarations.
	Styles *Styles
	// Errors holds the declaration errors found while parsing.
	Errors []RuleError
	// IsDefaultRules is true if the rules are default (widget level) rules.
	IsDefaultRules bool
	// TieBreaker is the specificity tie breaker for these rules.
	TieBreaker int
	// SelectorNames is the set of selector names (e.g. ".foo", "#bar", "Label",
	// "*") built by PostParse.
	SelectorNames map[string]struct{}
	// PseudoClasses is the set of pseudo-classes used by the rule set, built by
	// PostParse.
	PseudoClasses map[string]struct{}
}

// NewRuleSet creates a RuleSet with empty selector name and pseudo-class sets
// (the Go equivalent of Python's RuleSet dataclass defaults). If styles is
// nil, a new Styles is created.
func NewRuleSet(selectorSet []SelectorSet, styles *Styles, errors []RuleError, isDefaultRules bool, tieBreaker int) *RuleSet {
	if styles == nil {
		styles = &Styles{}
	}
	return &RuleSet{
		SelectorSet:    selectorSet,
		Styles:         styles,
		Errors:         errors,
		IsDefaultRules: isDefaultRules,
		TieBreaker:     tieBreaker,
		SelectorNames:  map[string]struct{}{},
		PseudoClasses:  map[string]struct{}{},
	}
}

// selectorSetToCSS renders a list of selectors as CSS (Python's
// RuleSet._selector_to_css classmethod).
func selectorSetToCSS(selectors []Selector) string {
	var builder strings.Builder
	for _, selector := range selectors {
		switch selector.Combinator {
		case CombinatorSame:
			// Combined selectors have no separator.
		case CombinatorDescendent:
			builder.WriteByte(' ')
		case CombinatorChild:
			builder.WriteString(" > ")
		}
		builder.WriteString(selector.CSS())
	}
	return strings.TrimSpace(builder.String())
}

// Selectors returns the rule set's selectors as a CSS string (Python's
// RuleSet.selectors property).
func (r *RuleSet) Selectors() string {
	parts := make([]string, len(r.SelectorSet))
	for index, selectorSet := range r.SelectorSet {
		parts[index] = selectorSetToCSS(selectorSet.Selectors)
	}
	return strings.Join(parts, ", ")
}

// CSS generates the CSS this RuleSet represents (Python's RuleSet.css
// property).
func (r *RuleSet) CSS() string {
	var cssLines []string
	if r.Styles != nil {
		cssLines = r.Styles.CSSLines()
	}
	return RuleSetCSSText(r.Selectors(), cssLines)
}

// ruleSetCSSText formats a rule set given its selectors and style lines
// (separated out so it can be tested without a Styles implementation).
func RuleSetCSSText(selectors string, cssLines []string) string {
	lines := make([]string, len(cssLines))
	for index, line := range cssLines {
		lines[index] = "    " + line
	}
	return selectors + " {\n" + strings.Join(lines, "\n") + "\n}"
}

// PostParse builds the selector name and pseudo-class sets after parsing
// (Python's RuleSet._post_parse).
func (r *RuleSet) PostParse() {
	if r.SelectorNames == nil {
		r.SelectorNames = make(map[string]struct{})
	}
	if r.PseudoClasses == nil {
		r.PseudoClasses = make(map[string]struct{})
	}
	for _, selectorSet := range r.SelectorSet {
		for _, selector := range selectorSet.Selectors {
			for pseudoClass := range selector.PseudoClasses {
				r.PseudoClasses[pseudoClass] = struct{}{}
			}
		}
		if len(selectorSet.Selectors) == 0 {
			continue
		}
		selector := selectorSet.Selectors[len(selectorSet.Selectors)-1]
		switch selector.Type {
		case SelectorTypeUniversal:
			r.SelectorNames["*"] = struct{}{}
		case SelectorTypeType:
			r.SelectorNames[selector.Name] = struct{}{}
		case SelectorTypeClass:
			r.SelectorNames["."+selector.Name] = struct{}{}
		case SelectorTypeID:
			r.SelectorNames["#"+selector.Name] = struct{}{}
		case SelectorTypeNested:
			// The nesting operator (&) is not recorded as a selector name.
		}
	}
}

package css

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"

	richcolor "github.com/chhongzh/go-rich/color"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcontracts "github.com/chhongzh/go-textualize/contracts"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// ---------------------------------------------------------------------------
// Rule names
// ---------------------------------------------------------------------------

// RulesMap is a mapping of CSS rule names to their values (Python's RulesMap
// TypedDict). Any key may be absent, indicating the rule has not been set.
//
// Canonical Go value types stored in a RulesMap:
//
//	string            enum-like properties (display, visibility, position, ...)
//	bool              boolean properties (auto_color, auto_link_color, ...)
//	Color             color properties
//	richstyle.Style        text_style, link_style, border_title_style, ...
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
type RulesMap map[string]any

// RuleNames lists every rule name in the order of Python's RulesMap
// annotations.
var RuleNames = []string{
	"display",
	"visibility",
	cssLayout,
	"auto_color",
	cssColor,
	"background",
	"text_style",
	"background_tint",
	"opacity",
	"text_opacity",
	"padding",
	"margin",
	cssOffset,
	"position",
	"border_top",
	"border_right",
	"border_bottom",
	"border_left",
	"border_title_align",
	"border_subtitle_align",
	"outline_top",
	"outline_right",
	"outline_bottom",
	"outline_left",
	cssKeyline,
	"box_sizing",
	cssWidth,
	"height",
	"min_width",
	"min_height",
	"max_width",
	"max_height",
	"dock",
	"split",
	"overflow_x",
	"overflow_y",
	"layers",
	"layer",
	"transitions",
	"tint",
	"scrollbar_color",
	"scrollbar_color_hover",
	"scrollbar_color_active",
	"scrollbar_corner_color",
	"scrollbar_background",
	"scrollbar_background_hover",
	"scrollbar_background_active",
	"scrollbar_gutter",
	"scrollbar_size_vertical",
	"scrollbar_size_horizontal",
	"scrollbar_visibility",
	"align_horizontal",
	"align_vertical",
	"content_align_horizontal",
	"content_align_vertical",
	"grid_size_rows",
	"grid_size_columns",
	"grid_gutter_horizontal",
	"grid_gutter_vertical",
	"grid_rows",
	"grid_columns",
	"row_span",
	"column_span",
	"text_align",
	"link_color",
	"auto_link_color",
	"link_background",
	"link_style",
	"link_color_hover",
	"auto_link_color_hover",
	"link_background_hover",
	"link_style_hover",
	"auto_border_title_color",
	"border_title_color",
	"border_title_background",
	"border_title_style",
	"auto_border_subtitle_color",
	"border_subtitle_color",
	"border_subtitle_background",
	"border_subtitle_style",
	"hatch",
	"overlay",
	"constrain_x",
	"constrain_y",
	"text_wrap",
	"text_overflow",
	"expand",
	"line_pad",
	"pointer",
}

// RuleNameSet is the set of valid rule names (Python's RULE_NAMES_SET).
var RuleNameSet = func() map[string]struct{} {
	set := make(map[string]struct{}, len(RuleNames))
	for _, name := range RuleNames {
		set[name] = struct{}{}
	}
	return set
}()

// RuleNamesSet is an alias for RuleNameSet, matching Python's RULE_NAMES_SET
// spelling.
var RuleNamesSet = RuleNameSet

// AnimatableRules is the set of rules that may be animated (Python's
// StylesBase.ANIMATABLE).
var AnimatableRules = map[string]struct{}{
	cssOffset:                     {},
	"padding":                     {},
	"margin":                      {},
	cssWidth:                      {},
	"height":                      {},
	"min_width":                   {},
	"min_height":                  {},
	"max_width":                   {},
	"max_height":                  {},
	"auto_color":                  {},
	cssColor:                      {},
	"background":                  {},
	"background_tint":             {},
	"opacity":                     {},
	"position":                    {},
	"text_opacity":                {},
	"tint":                        {},
	"scrollbar_color":             {},
	"scrollbar_color_hover":       {},
	"scrollbar_color_active":      {},
	"scrollbar_background":        {},
	"scrollbar_background_hover":  {},
	"scrollbar_background_active": {},
	"scrollbar_visibility":        {},
	"link_color":                  {},
	"link_background":             {},
	"link_color_hover":            {},
	"link_background_hover":       {},
	"text_wrap":                   {},
	"text_overflow":               {},
	"line_pad":                    {},
}

// IsAnimatable reports whether a rule may be animated (Python's
// StylesBase.is_animatable).
func IsAnimatable(rule string) bool {
	_, ok := AnimatableRules[rule]
	return ok
}

// ---------------------------------------------------------------------------
// Refresh options
// ---------------------------------------------------------------------------

// RefreshConfig holds the keyword arguments of StylesBase.refresh.
type RefreshConfig struct {
	Layout   bool
	Children bool
	Parent   bool
	Repaint  bool
}

// RefreshOption configures a Refresh call (Python keyword-only arguments).
type RefreshOption func(*RefreshConfig)

// WithRefreshLayout sets the layout flag.
func WithRefreshLayout(layout bool) RefreshOption {
	return func(config *RefreshConfig) { config.Layout = layout }
}

// WithRefreshChildren sets the children flag.
func WithRefreshChildren(children bool) RefreshOption {
	return func(config *RefreshConfig) { config.Children = children }
}

// WithRefreshParent sets the parent flag.
func WithRefreshParent(parent bool) RefreshOption {
	return func(config *RefreshConfig) { config.Parent = parent }
}

// WithRefreshRepaint sets the repaint flag (default true).
func WithRefreshRepaint(repaint bool) RefreshOption {
	return func(config *RefreshConfig) { config.Repaint = repaint }
}

func applyRefreshOptions(options []RefreshOption) RefreshConfig {
	config := RefreshConfig{Repaint: true}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	return config
}

// ---------------------------------------------------------------------------
// StylesBase / Styles
// ---------------------------------------------------------------------------

// StylesBase is the shared style storage and accessor type (Python's
// StylesBase and Styles). Styles is an alias of StylesBase.
//
// The zero value is an empty Styles whose Rules and Important maps are
// lazily initialized by mutating methods; NewStyles initializes them eagerly.
type StylesBase struct {
	// mu guards the mutable rule state below. Widget message pumps run on
	// separate goroutines, so one pump may read rules while another applies
	// CSS updates. It is only held for leaf operations (map lookups/writes)
	// and never across calls that re-enter StylesBase, to avoid recursive
	// locking on Go's non-reentrant RWMutex.
	mu sync.RWMutex

	// Node is the DOM node these styles apply to, or nil (Python's Styles.node).
	Node any
	// Rules holds the rules set on these styles (Python's Styles._rules).
	Rules RulesMap
	// Important is the set of rule names marked !important.
	Important map[string]struct{}
	// Updates counts style modifications (Python's Styles._updates).
	Updates int

	// render is non-nil for RenderStyles, in which case rule access
	// delegates to the inline and base styles.
	Render *RenderState

	// ruleOrder tracks rule insertion order for non-render styles, matching
	// Python dict iteration order (Go maps are unordered). Direct mutations of
	// Rules are reconciled lazily by ruleNameOrder.
	RuleOrder []string
}

// Styles is the style storage type; it is an alias of StylesBase (Python's
// Styles class).
type Styles = StylesBase

type RenderState struct {
	base   *StylesBase
	inline *StylesBase
}

// StylesOption configures a Styles created by NewStyles.
type StylesOption func(*StylesBase)

// WithStylesNode sets the DOM node associated with the styles.
func WithStylesNode(node any) StylesOption {
	return func(styles *StylesBase) { styles.Node = node }
}

// WithStylesRules sets the initial rules (the map is copied).
func WithStylesRules(rules RulesMap) StylesOption {
	return func(styles *StylesBase) {
		styles.Rules = make(RulesMap, len(rules))
		for name, value := range rules {
			styles.Rules[name] = value
		}
		styles.RuleOrder = styleSortedMapKeys(rules)
	}
}

// WithStylesImportant sets the important rule set.
func WithStylesImportant(important map[string]struct{}) StylesOption {
	return func(styles *StylesBase) {
		if important == nil {
			important = map[string]struct{}{}
		}
		styles.Important = important
	}
}

// WithStylesUpdates sets the update counter.
func WithStylesUpdates(updates int) StylesOption {
	return func(styles *StylesBase) { styles.Updates = updates }
}

// NewStyles creates an empty Styles (Python's Styles()).
func NewStyles(options ...StylesOption) *Styles {
	styles := &StylesBase{
		Rules:     make(RulesMap),
		Important: make(map[string]struct{}),
	}
	for _, option := range options {
		if option != nil {
			option(styles)
		}
	}
	return styles
}

// StylesProvider is implemented by Styles and RenderStyles (any type that can
// expose a *StylesBase for merging and comparing).
type StylesProvider interface {
	StyleBase() *StylesBase
}

// StyleBase returns the underlying StylesBase.
func (s *StylesBase) StyleBase() *StylesBase { return s }

func (s *StylesBase) ensureRules() {
	if s.Rules == nil {
		s.Rules = make(RulesMap)
	}
}

func (s *StylesBase) EnsureImportant() {
	if s.Important == nil {
		s.Important = make(map[string]struct{})
	}
}

func styleSortedMapKeys(rules RulesMap) []string {
	names := make([]string, 0, len(rules))
	for name := range rules {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (s *StylesBase) removeRuleOrder(name string) {
	for index, existing := range s.RuleOrder {
		if existing == name {
			s.RuleOrder = append(s.RuleOrder[:index], s.RuleOrder[index+1:]...)
			return
		}
	}
}

func (s *StylesBase) AppendRuleOrder(name string) {
	for _, existing := range s.RuleOrder {
		if existing == name {
			return
		}
	}
	s.RuleOrder = append(s.RuleOrder, name)
}

// ruleNameOrder returns the rule names in insertion order (Python dict
// iteration order), reconciled with any direct mutations of Rules. Names not
// tracked in ruleOrder are appended in sorted order for determinism.
func (s *StylesBase) RuleNameOrder() []string {
	// The render view delegates to its base and inline styles, which each
	// take their own lock; no lock is held here while calling into them.
	if s.Render != nil {
		seen := make(map[string]struct{})
		order := make([]string, 0)
		add := func(styles *StylesBase) {
			if styles == nil {
				return
			}
			rules := styles.GetRules()
			for _, name := range styles.RuleNameOrder() {
				if _, ok := rules[name]; !ok {
					continue
				}
				if _, duplicate := seen[name]; duplicate {
					continue
				}
				seen[name] = struct{}{}
				order = append(order, name)
			}
		}
		add(s.Render.base)
		add(s.Render.inline)
		return order
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	order := make([]string, 0, len(s.Rules))
	seen := make(map[string]struct{}, len(s.Rules))
	for _, name := range s.RuleOrder {
		if _, ok := s.Rules[name]; !ok {
			continue
		}
		if _, duplicate := seen[name]; duplicate {
			continue
		}
		seen[name] = struct{}{}
		order = append(order, name)
	}
	if len(s.Rules) > len(seen) {
		rest := make([]string, 0, len(s.Rules)-len(order))
		for name := range s.Rules {
			if _, ok := seen[name]; !ok {
				rest = append(rest, name)
			}
		}
		sort.Strings(rest)
		order = append(order, rest...)
	}
	return order
}

// rawRule looks up a rule without applying render merging defaults. In render
// mode the inline styles take precedence over the base styles.
func (s *StylesBase) RawRule(name string) (any, bool) {
	if s.Render != nil {
		if inline := s.Render.inline; inline != nil {
			if value, ok := inline.RawRule(name); ok {
				return value, true
			}
		}
		if base := s.Render.base; base != nil {
			return base.RawRule(name)
		}
		return nil, false
	}
	s.mu.RLock()
	value, ok := s.Rules[name]
	s.mu.RUnlock()
	return value, ok
}

// ImportantContains reports whether a rule is marked !important. It is safe
// for concurrent use.
func (s *StylesBase) ImportantContains(name string) bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	_, ok := s.Important[name]
	s.mu.RUnlock()
	return ok
}

// updatesCount returns the number of style modifications, safely.
func (s *StylesBase) UpdatesCount() int {
	if s == nil {
		return 0
	}
	s.mu.RLock()
	value := s.Updates
	s.mu.RUnlock()
	return value
}

// getRuleOrDefault returns the rule value, falling back to defaultValue when
// the rule is absent or explicitly nil.
func (s *StylesBase) getRuleOrDefault(name string, defaultValue any) any {
	if value, ok := s.RawRule(name); ok && value != nil {
		return value
	}
	return defaultValue
}

// GetRule returns an individual rule (Python's StylesBase.get_rule). When
// defaultValue is omitted the default is nil.
func (s *StylesBase) GetRule(name string, defaultValue ...any) any {
	var def any
	if len(defaultValue) > 0 {
		def = defaultValue[0]
	}
	if value, ok := s.RawRule(name); ok {
		return value
	}
	return def
}

// HasRule reports whether a rule is set on the styles (Python's
// Styles.has_rule). A rule set to nil ("initial") still counts as set.
func (s *StylesBase) HasRule(name string) bool {
	_, ok := s.RawRule(name)
	return ok
}

// SetRule sets a rule (Python's Styles.set_rule). Passing nil removes the rule.
// It returns true if the rule changed.
func (s *StylesBase) SetRule(name string, value any) bool {
	if s.Render != nil {
		if inline := s.Render.inline; inline != nil {
			return inline.SetRule(name, value)
		}
		return false
	}
	if value == nil {
		changed := false
		s.mu.Lock()
		if s.Rules != nil {
			if existing, ok := s.Rules[name]; ok {
				delete(s.Rules, name)
				s.removeRuleOrder(name)
				if existing != nil {
					changed = true
				}
			}
		}
		if changed {
			s.Updates++
		}
		s.mu.Unlock()
		return changed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureRules()
	current, exists := s.Rules[name]
	if !exists {
		s.AppendRuleOrder(name)
	}
	s.Rules[name] = value
	changed := !exists || !StyleRuleValuesEqual(current, value)
	if changed {
		s.Updates++
	}
	return changed
}

// ClearRule removes the rule from the styles, as if it had never been set.
// It returns true if a rule was cleared (Python's Styles.clear_rule).
func (s *StylesBase) ClearRule(name string) bool {
	if s.Render != nil {
		if inline := s.Render.inline; inline != nil {
			return inline.ClearRule(name)
		}
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Rules == nil {
		return false
	}
	existing, ok := s.Rules[name]
	if !ok {
		return false
	}
	delete(s.Rules, name)
	s.removeRuleOrder(name)
	if existing == nil {
		return false
	}
	s.Updates++
	return true
}

// GetRules returns a shallow copy of the rules (Python's Styles.get_rules). In
// render mode the base rules overlaid with the inline rules are returned.
func (s *StylesBase) GetRules() RulesMap {
	if s.Render != nil {
		result := make(RulesMap)
		if base := s.Render.base; base != nil {
			if rules := base.CopyRules(); rules != nil {
				for name, value := range rules {
					result[name] = value
				}
			}
		}
		if inline := s.Render.inline; inline != nil {
			if rules := inline.CopyRules(); rules != nil {
				for name, value := range rules {
					result[name] = value
				}
			}
		}
		return result
	}
	rules := s.CopyRules()
	if rules == nil {
		return RulesMap{}
	}
	return rules
}

// copyRules returns a shallow copy of the rules map under the read lock, or
// nil when no rules have been set.
func (s *StylesBase) CopyRules() RulesMap {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.Rules == nil {
		return nil
	}
	result := make(RulesMap, len(s.Rules))
	for name, value := range s.Rules {
		result[name] = value
	}
	return result
}

// Refresh marks the styles as requiring a refresh (Python's Styles.refresh).
func (s *StylesBase) Refresh(options ...RefreshOption) {
	config := applyRefreshOptions(options)
	if s.Render != nil {
		if inline := s.Render.inline; inline != nil {
			inline.Refresh(options...)
		}
		return
	}
	node := s.Node
	if node == nil || !StyleNodeIsMounted(node) {
		return
	}
	if config.Parent {
		if parent := StyleNodeParent(node); parent != nil {
			StyleRefreshNode(parent, false, config.Repaint)
		}
	}
	// Python calls node.refresh(layout=layout), leaving repaint at its default
	// of True.
	StyleRefreshNode(node, config.Layout, true)
	if config.Children {
		for _, child := range StyleWalkChildren(node, true) {
			StyleRefreshNode(child, config.Layout, config.Repaint)
		}
	}
}

// Reset resets the rules to the initial state (Python's Styles.reset).
func (s *StylesBase) Reset() {
	if s.Render != nil {
		if inline := s.Render.inline; inline != nil {
			inline.Reset()
		}
		s.mu.Lock()
		s.Updates++
		s.mu.Unlock()
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Updates++
	if s.Rules != nil {
		clear(s.Rules)
	}
	s.RuleOrder = nil
}

// Merge merges values from another styles object (Python's Styles.merge).
func (s *StylesBase) Merge(other StylesProvider) {
	if other == nil {
		return
	}
	base := other.StyleBase()
	if base == nil {
		return
	}
	if s.Render != nil {
		if inline := s.Render.inline; inline != nil {
			inline.Merge(other)
		}
		s.mu.Lock()
		s.Updates++
		s.mu.Unlock()
		return
	}
	// Read from the other styles before taking this styles' lock.
	rules := base.GetRules()
	order := base.RuleNameOrder()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Updates++
	s.ensureRules()
	for _, name := range order {
		value, ok := rules[name]
		if !ok {
			continue
		}
		if _, exists := s.Rules[name]; !exists {
			s.AppendRuleOrder(name)
		}
		s.Rules[name] = value
	}
	// Defensive fallback for providers whose order may omit a rule.
	for _, name := range styleSortedMapKeys(rules) {
		if _, exists := s.Rules[name]; exists {
			continue
		}
		s.AppendRuleOrder(name)
		s.Rules[name] = rules[name]
	}
}

// MergeRules merges rules into the styles (Python's Styles.merge_rules).
func (s *StylesBase) MergeRules(rules RulesMap) {
	if s.Render != nil {
		if inline := s.Render.inline; inline != nil {
			inline.MergeRules(rules)
		}
		s.mu.Lock()
		s.Updates++
		s.mu.Unlock()
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Updates++
	s.ensureRules()
	for _, name := range styleSortedMapKeys(rules) {
		if _, exists := s.Rules[name]; !exists {
			s.AppendRuleOrder(name)
		}
		s.Rules[name] = rules[name]
	}
}

// ExtractedRule is a rule name, specificity and value produced by
// ExtractRules (Python's `tuple[str, Specificity6, Any]`).
type ExtractedRule struct {
	Name        string
	Specificity txcsstypes.Specificity6
	Value       any
}

// ExtractRules extracts the rules of the styles object, applying !important
// CSS specificity as well as higher specificity of user CSS versus widget CSS
// (Python's Styles.extract_rules). Rules are emitted in insertion order, like
// Python's dict iteration order.
func (s *StylesBase) ExtractRules(specificity txcsstypes.Specificity3, isDefaultRules bool, tieBreaker int) []ExtractedRule {
	rules := s.GetRules()
	names := s.RuleNameOrder()

	defaultRules := 1
	if isDefaultRules {
		defaultRules = 0
	}

	result := make([]ExtractedRule, 0, len(names))
	for _, name := range names {
		value, ok := rules[name]
		if !ok {
			continue
		}
		important := 0
		if s.ImportantContains(name) {
			important = 1
		}
		result = append(result, ExtractedRule{
			Name: name,
			Specificity: txcsstypes.Specificity6{
				defaultRules,
				important,
				specificity[0],
				specificity[1],
				specificity[2],
				tieBreaker,
			},
			Value: value,
		})
	}
	return result
}

// GetRenderRules returns every rule name mapped to its property value,
// including defaults (Python's StylesBase.get_render_rules).
func (s *StylesBase) GetRenderRules() RulesMap {
	rules := make(RulesMap, len(RuleNames))
	for _, name := range RuleNames {
		property := StyleRuleProperties[name]
		rules[name] = property.GetProperty(s)
	}
	return rules
}

// Copy returns a copy of the styles (Python's Styles.copy). The rules map is
// copied shallowly and the Important set is shared, as in Python.
func (s *StylesBase) Copy() *Styles {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	important := s.Important
	s.mu.RUnlock()
	if important == nil {
		important = make(map[string]struct{})
	}
	return &Styles{
		Node:      s.Node,
		Rules:     s.GetRules(),
		Important: important,
		RuleOrder: s.RuleNameOrder(),
	}
}

// Equal reports whether the styles contain the same rules (Python's
// StylesBase.__eq__).
func (s *StylesBase) Equal(other any) bool {
	if s == nil || other == nil {
		return false
	}
	if value := reflect.ValueOf(other); value.Kind() == reflect.Pointer && value.IsNil() {
		return false
	}
	provider, ok := other.(interface{ GetRules() RulesMap })
	if !ok {
		return false
	}
	return CssRulesEqual(s.GetRules(), provider.GetRules())
}

// Keys returns the rule names in canonical order (Python's StylesBase.keys).
func (s *StylesBase) Keys() []string {
	return append([]string(nil), RuleNames...)
}

// RuleItem is a rule name and its property value (one entry of Python's
// StylesBase.items()).
type RuleItem struct {
	Name  string
	Value any
}

// Values returns the property values for every rule name (Python's
// StylesBase.values).
func (s *StylesBase) Values() []any {
	values := make([]any, len(RuleNames))
	for index, name := range RuleNames {
		values[index] = StyleRuleProperties[name].GetProperty(s)
	}
	return values
}

// Items returns (rule name, property value) pairs (Python's
// StylesBase.items).
func (s *StylesBase) Items() []RuleItem {
	items := make([]RuleItem, len(RuleNames))
	for index, name := range RuleNames {
		items[index] = RuleItem{Name: name, Value: StyleRuleProperties[name].GetProperty(s)}
	}
	return items
}

// Len returns the number of rule names (Python's StylesBase.__len__).
func (s *StylesBase) Len() int { return len(RuleNames) }

// Contains reports whether name is a valid rule name (Python's
// StylesBase.__contains__).
func (s *StylesBase) Contains(name string) bool {
	_, ok := RuleNameSet[name]
	return ok
}

// Get returns the property value for a rule name, or defaultValue if the name
// is not a known rule (Python's StylesBase.get). The default default is nil.
func (s *StylesBase) Get(name string, defaultValue ...any) any {
	if property, ok := StyleRuleProperties[name]; ok {
		return property.GetProperty(s)
	}
	if len(defaultValue) > 0 {
		return defaultValue[0]
	}
	return nil
}

// GetItem returns the property value for a rule name, or an error equivalent
// to Python's KeyError when the name is unknown (Python's
// StylesBase.__getitem__).
func (s *StylesBase) GetItem(name string) (any, error) {
	property, ok := StyleRuleProperties[name]
	if !ok {
		return nil, fmt.Errorf("%s", txcssscalar.ScalarPyReprString(name))
	}
	return property.GetProperty(s), nil
}

// LookupStyleProperty returns the property descriptor for a style property
// name (including composite properties such as "border" and "align").
func LookupStyleProperty(name string) (StyleProperty, bool) {
	property, ok := StylePropertyByName[name]
	return property, ok
}

// SetStyleProperty validates and sets a style property by name using its
// descriptor. Passing nil clears the property.
func (s *StylesBase) SetStyleProperty(name string, value any) error {
	property, ok := StylePropertyByName[name]
	if !ok {
		return fmt.Errorf("unknown style property %q", name)
	}
	return property.SetProperty(s, value)
}

// IsAnimatable reports whether a rule may be animated.
func (s *StylesBase) IsAnimatable(rule string) bool { return IsAnimatable(rule) }

// GetTransition returns the transition for a rule name, if the rule is
// animatable and has a transition (Python's StylesBase._get_transition).
func (s *StylesBase) GetTransition(key string) (Transition, bool) {
	if _, ok := AnimatableRules[key]; !ok {
		return Transition{}, false
	}
	return s.Transitions().Get(key)
}

// ---------------------------------------------------------------------------
// Typed property accessors
// ---------------------------------------------------------------------------

// Display returns the display mode.
func (s *StylesBase) Display() txcsstypes.Display { return txcsstypes.Display(propDisplay.Get(s)) }

// SetDisplay sets the display mode.
func (s *StylesBase) SetDisplay(value any) error { return propDisplay.Set(s, value) }

// Visibility returns the visibility.
func (s *StylesBase) Visibility() txcsstypes.Visibility {
	return txcsstypes.Visibility(propVisibility.Get(s))
}

// SetVisibility sets the visibility.
func (s *StylesBase) SetVisibility(value any) error { return propVisibility.Set(s, value) }

// Layout returns the layout object (Python's Styles.layout), or nil when unset.
func (s *StylesBase) Layout() any { return propLayout.Get(s) }

// SetLayout sets the layout property from a layout name or a layout object.
func (s *StylesBase) SetLayout(value any) error { return propLayout.Set(s, value) }

// AutoColor returns whether automatic contrast color selection is enabled.
func (s *StylesBase) AutoColor() bool { return propAutoColor.Get(s) }

// SetAutoColor sets auto_color.
func (s *StylesBase) SetAutoColor(value any) error { return propAutoColor.Set(s, value) }

// Color returns the foreground (text) color.
func (s *StylesBase) Color() txcolor.Color { return propColor.Get(s) }

// SetColor sets the foreground color.
func (s *StylesBase) SetColor(value any) error { return propColor.Set(s, value) }

// Background returns the background color.
func (s *StylesBase) Background() txcolor.Color { return propBackground.Get(s) }

// SetBackground sets the background color.
func (s *StylesBase) SetBackground(value any) error { return propBackground.Set(s, value) }

// BackgroundTint returns the background tint color.
func (s *StylesBase) BackgroundTint() txcolor.Color { return propBackgroundTint.Get(s) }

// SetBackgroundTint sets the background tint color.
func (s *StylesBase) SetBackgroundTint(value any) error { return propBackgroundTint.Set(s, value) }

// TextStyle returns the Rich text style flags.
func (s *StylesBase) TextStyle() richstyle.Style { return propTextStyle.Get(s) }

// SetTextStyle sets the text style flags.
func (s *StylesBase) SetTextStyle(value any) error { return propTextStyle.Set(s, value) }

// Opacity returns the widget opacity (0 to 1).
func (s *StylesBase) Opacity() float64 { return propOpacity.Get(s) }

// SetOpacity sets the widget opacity.
func (s *StylesBase) SetOpacity(value any) error { return propOpacity.Set(s, value) }

// TextOpacity returns the content text opacity (0 to 1).
func (s *StylesBase) TextOpacity() float64 { return propTextOpacity.Get(s) }

// SetTextOpacity sets the content text opacity.
func (s *StylesBase) SetTextOpacity(value any) error { return propTextOpacity.Set(s, value) }

// Padding returns the padding.
func (s *StylesBase) Padding() txgeom.Spacing { return propPadding.Get(s) }

// SetPadding sets the padding.
func (s *StylesBase) SetPadding(value any) error { return propPadding.Set(s, value) }

// Margin returns the margin.
func (s *StylesBase) Margin() txgeom.Spacing { return propMargin.Get(s) }

// SetMargin sets the margin.
func (s *StylesBase) SetMargin(value any) error { return propMargin.Set(s, value) }

// Offset returns the widget offset.
func (s *StylesBase) Offset() txcssscalar.ScalarOffset { return propOffset.Get(s) }

// SetOffset sets the widget offset.
func (s *StylesBase) SetOffset(value any) error { return propOffset.Set(s, value) }

// Position returns the position mode.
func (s *StylesBase) Position() txcsstypes.Position { return txcsstypes.Position(propPosition.Get(s)) }

// SetPosition sets the position mode.
func (s *StylesBase) SetPosition(value any) error { return propPosition.Set(s, value) }

// Border returns the border edges.
func (s *StylesBase) Border() Edges { return propBorder.Get(s) }

// SetBorder sets the border.
func (s *StylesBase) SetBorder(value any) error { return propBorder.Set(s, value) }

// BorderTop returns the top border edge.
func (s *StylesBase) BorderTop() txcsstypes.EdgeStyle { return propBorderTop.Get(s) }

// SetBorderTop sets the top border edge.
func (s *StylesBase) SetBorderTop(value any) error { return propBorderTop.Set(s, value) }

// BorderRight returns the right border edge.
func (s *StylesBase) BorderRight() txcsstypes.EdgeStyle { return propBorderRight.Get(s) }

// SetBorderRight sets the right border edge.
func (s *StylesBase) SetBorderRight(value any) error { return propBorderRight.Set(s, value) }

// BorderBottom returns the bottom border edge.
func (s *StylesBase) BorderBottom() txcsstypes.EdgeStyle { return propBorderBottom.Get(s) }

// SetBorderBottom sets the bottom border edge.
func (s *StylesBase) SetBorderBottom(value any) error { return propBorderBottom.Set(s, value) }

// BorderLeft returns the left border edge.
func (s *StylesBase) BorderLeft() txcsstypes.EdgeStyle { return propBorderLeft.Get(s) }

// SetBorderLeft sets the left border edge.
func (s *StylesBase) SetBorderLeft(value any) error { return propBorderLeft.Set(s, value) }

// BorderTitleAlign returns the border title alignment.
func (s *StylesBase) BorderTitleAlign() txcsstypes.AlignHorizontal {
	return txcsstypes.AlignHorizontal(propBorderTitleAlign.Get(s))
}

// SetBorderTitleAlign sets the border title alignment.
func (s *StylesBase) SetBorderTitleAlign(value any) error {
	return propBorderTitleAlign.Set(s, value)
}

// BorderSubtitleAlign returns the border subtitle alignment.
func (s *StylesBase) BorderSubtitleAlign() txcsstypes.AlignHorizontal {
	return txcsstypes.AlignHorizontal(propBorderSubtitleAlign.Get(s))
}

// SetBorderSubtitleAlign sets the border subtitle alignment.
func (s *StylesBase) SetBorderSubtitleAlign(value any) error {
	return propBorderSubtitleAlign.Set(s, value)
}

// Outline returns the outline edges.
func (s *StylesBase) Outline() Edges { return propOutline.Get(s) }

// SetOutline sets the outline.
func (s *StylesBase) SetOutline(value any) error { return propOutline.Set(s, value) }

// OutlineTop returns the top outline edge.
func (s *StylesBase) OutlineTop() txcsstypes.EdgeStyle { return propOutlineTop.Get(s) }

// SetOutlineTop sets the top outline edge.
func (s *StylesBase) SetOutlineTop(value any) error { return propOutlineTop.Set(s, value) }

// OutlineRight returns the right outline edge.
func (s *StylesBase) OutlineRight() txcsstypes.EdgeStyle { return propOutlineRight.Get(s) }

// SetOutlineRight sets the right outline edge.
func (s *StylesBase) SetOutlineRight(value any) error { return propOutlineRight.Set(s, value) }

// OutlineBottom returns the bottom outline edge.
func (s *StylesBase) OutlineBottom() txcsstypes.EdgeStyle { return propOutlineBottom.Get(s) }

// SetOutlineBottom sets the bottom outline edge.
func (s *StylesBase) SetOutlineBottom(value any) error { return propOutlineBottom.Set(s, value) }

// OutlineLeft returns the left outline edge.
func (s *StylesBase) OutlineLeft() txcsstypes.EdgeStyle { return propOutlineLeft.Get(s) }

// SetOutlineLeft sets the left outline edge.
func (s *StylesBase) SetOutlineLeft(value any) error { return propOutlineLeft.Set(s, value) }

// Keyline returns the keyline edge and color.
func (s *StylesBase) Keyline() txcsstypes.EdgeStyle { return propKeyline.Get(s) }

// SetKeyline sets the keyline.
func (s *StylesBase) SetKeyline(value any) error { return propKeyline.Set(s, value) }

// BoxSizing returns the box sizing mode.
func (s *StylesBase) BoxSizing() txcsstypes.BoxSizing {
	return txcsstypes.BoxSizing(propBoxSizing.Get(s))
}

// SetBoxSizing sets the box sizing mode.
func (s *StylesBase) SetBoxSizing(value any) error { return propBoxSizing.Set(s, value) }

// Width returns the width scalar, or nil when unset.
func (s *StylesBase) Width() *txcssscalar.Scalar { return propWidth.Get(s) }

// SetWidth sets the width.
func (s *StylesBase) SetWidth(value any) error { return propWidth.Set(s, value) }

// Height returns the height scalar, or nil when unset.
func (s *StylesBase) Height() *txcssscalar.Scalar { return propHeight.Get(s) }

// SetHeight sets the height.
func (s *StylesBase) SetHeight(value any) error { return propHeight.Set(s, value) }

// MinWidth returns the minimum width scalar, or nil when unset.
func (s *StylesBase) MinWidth() *txcssscalar.Scalar { return propMinWidth.Get(s) }

// SetMinWidth sets the minimum width.
func (s *StylesBase) SetMinWidth(value any) error { return propMinWidth.Set(s, value) }

// MinHeight returns the minimum height scalar, or nil when unset.
func (s *StylesBase) MinHeight() *txcssscalar.Scalar { return propMinHeight.Get(s) }

// SetMinHeight sets the minimum height.
func (s *StylesBase) SetMinHeight(value any) error { return propMinHeight.Set(s, value) }

// MaxWidth returns the maximum width scalar, or nil when unset.
func (s *StylesBase) MaxWidth() *txcssscalar.Scalar { return propMaxWidth.Get(s) }

// SetMaxWidth sets the maximum width.
func (s *StylesBase) SetMaxWidth(value any) error { return propMaxWidth.Set(s, value) }

// MaxHeight returns the maximum height scalar, or nil when unset.
func (s *StylesBase) MaxHeight() *txcssscalar.Scalar { return propMaxHeight.Get(s) }

// SetMaxHeight sets the maximum height.
func (s *StylesBase) SetMaxHeight(value any) error { return propMaxHeight.Set(s, value) }

// Dock returns the dock edge.
func (s *StylesBase) Dock() txcsstypes.DockEdge { return propDock.Get(s) }

// SetDock sets the dock edge.
func (s *StylesBase) SetDock(value any) error { return propDock.Set(s, value) }

// Split returns the split edge.
func (s *StylesBase) Split() txcsstypes.DockEdge { return propSplit.Get(s) }

// SetSplit sets the split edge.
func (s *StylesBase) SetSplit(value any) error { return propSplit.Set(s, value) }

// OverflowX returns the horizontal overflow mode.
func (s *StylesBase) OverflowX() txcsstypes.Overflow {
	return txcsstypes.Overflow(propOverflowX.Get(s))
}

// SetOverflowX sets the horizontal overflow mode.
func (s *StylesBase) SetOverflowX(value any) error { return propOverflowX.Set(s, value) }

// OverflowY returns the vertical overflow mode.
func (s *StylesBase) OverflowY() txcsstypes.Overflow {
	return txcsstypes.Overflow(propOverflowY.Get(s))
}

// SetOverflowY sets the vertical overflow mode.
func (s *StylesBase) SetOverflowY(value any) error { return propOverflowY.Set(s, value) }

// Layer returns the layer name.
func (s *StylesBase) Layer() string { return propLayer.Get(s) }

// SetLayer sets the layer name.
func (s *StylesBase) SetLayer(value any) error { return propLayer.Set(s, value) }

// Layers returns the layer names.
func (s *StylesBase) Layers() []string { return propLayers.Get(s) }

// SetLayers sets the layer names.
func (s *StylesBase) SetLayers(value any) error { return propLayers.Set(s, value) }

// Transitions returns the transition mapping.
func (s *StylesBase) Transitions() Transitions { return propTransitions.Get(s) }

// SetTransitions sets the transition mapping.
func (s *StylesBase) SetTransitions(value any) error { return propTransitions.Set(s, value) }

// Tint returns the tint color.
func (s *StylesBase) Tint() txcolor.Color { return propTint.Get(s) }

// SetTint sets the tint color.
func (s *StylesBase) SetTint(value any) error { return propTint.Set(s, value) }

// ScrollbarColor returns the scrollbar handle color.
func (s *StylesBase) ScrollbarColor() txcolor.Color { return propScrollbarColor.Get(s) }

// SetScrollbarColor sets the scrollbar handle color.
func (s *StylesBase) SetScrollbarColor(value any) error { return propScrollbarColor.Set(s, value) }

// ScrollbarColorHover returns the hovered scrollbar handle color.
func (s *StylesBase) ScrollbarColorHover() txcolor.Color { return propScrollbarColorHover.Get(s) }

// SetScrollbarColorHover sets the hovered scrollbar handle color.
func (s *StylesBase) SetScrollbarColorHover(value any) error {
	return propScrollbarColorHover.Set(s, value)
}

// ScrollbarColorActive returns the active scrollbar handle color.
func (s *StylesBase) ScrollbarColorActive() txcolor.Color { return propScrollbarColorActive.Get(s) }

// SetScrollbarColorActive sets the active scrollbar handle color.
func (s *StylesBase) SetScrollbarColorActive(value any) error {
	return propScrollbarColorActive.Set(s, value)
}

// ScrollbarCornerColor returns the scrollbar corner color.
func (s *StylesBase) ScrollbarCornerColor() txcolor.Color { return propScrollbarCornerColor.Get(s) }

// SetScrollbarCornerColor sets the scrollbar corner color.
func (s *StylesBase) SetScrollbarCornerColor(value any) error {
	return propScrollbarCornerColor.Set(s, value)
}

// ScrollbarBackground returns the scrollbar track color.
func (s *StylesBase) ScrollbarBackground() txcolor.Color { return propScrollbarBackground.Get(s) }

// SetScrollbarBackground sets the scrollbar track color.
func (s *StylesBase) SetScrollbarBackground(value any) error {
	return propScrollbarBackground.Set(s, value)
}

// ScrollbarBackgroundHover returns the hovered scrollbar track color.
func (s *StylesBase) ScrollbarBackgroundHover() txcolor.Color {
	return propScrollbarBackgroundHover.Get(s)
}

// SetScrollbarBackgroundHover sets the hovered scrollbar track color.
func (s *StylesBase) SetScrollbarBackgroundHover(value any) error {
	return propScrollbarBackgroundHover.Set(s, value)
}

// ScrollbarBackgroundActive returns the active scrollbar track color.
func (s *StylesBase) ScrollbarBackgroundActive() txcolor.Color {
	return propScrollbarBackgroundActive.Get(s)
}

// SetScrollbarBackgroundActive sets the active scrollbar track color.
func (s *StylesBase) SetScrollbarBackgroundActive(value any) error {
	return propScrollbarBackgroundActive.Set(s, value)
}

// ScrollbarGutter returns the scrollbar gutter behavior.
func (s *StylesBase) ScrollbarGutter() txcsstypes.ScrollbarGutter {
	return txcsstypes.ScrollbarGutter(propScrollbarGutter.Get(s))
}

// SetScrollbarGutter sets the scrollbar gutter behavior.
func (s *StylesBase) SetScrollbarGutter(value any) error {
	return propScrollbarGutter.Set(s, value)
}

// ScrollbarSizeVertical returns the vertical scrollbar width in cells.
func (s *StylesBase) ScrollbarSizeVertical() int { return propScrollbarSizeVertical.Get(s) }

// SetScrollbarSizeVertical sets the vertical scrollbar width.
func (s *StylesBase) SetScrollbarSizeVertical(value any) error {
	return propScrollbarSizeVertical.Set(s, value)
}

// ScrollbarSizeHorizontal returns the horizontal scrollbar height in cells.
func (s *StylesBase) ScrollbarSizeHorizontal() int {
	return propScrollbarSizeHorizontal.Get(s)
}

// SetScrollbarSizeHorizontal sets the horizontal scrollbar height.
func (s *StylesBase) SetScrollbarSizeHorizontal(value any) error {
	return propScrollbarSizeHorizontal.Set(s, value)
}

// ScrollbarVisibility returns the scrollbar visibility.
func (s *StylesBase) ScrollbarVisibility() txcsstypes.ScrollbarVisibility {
	return txcsstypes.ScrollbarVisibility(propScrollbarVisibility.Get(s))
}

// SetScrollbarVisibility sets the scrollbar visibility.
func (s *StylesBase) SetScrollbarVisibility(value any) error {
	return propScrollbarVisibility.Set(s, value)
}

// AlignHorizontal returns the horizontal alignment.
func (s *StylesBase) AlignHorizontal() txcsstypes.AlignHorizontal {
	return txcsstypes.AlignHorizontal(propAlignHorizontal.Get(s))
}

// SetAlignHorizontal sets the horizontal alignment.
func (s *StylesBase) SetAlignHorizontal(value any) error {
	return propAlignHorizontal.Set(s, value)
}

// AlignVertical returns the vertical alignment.
func (s *StylesBase) AlignVertical() txcsstypes.AlignVertical {
	return txcsstypes.AlignVertical(propAlignVertical.Get(s))
}

// SetAlignVertical sets the vertical alignment.
func (s *StylesBase) SetAlignVertical(value any) error { return propAlignVertical.Set(s, value) }

// Align returns the horizontal and vertical alignment.
func (s *StylesBase) Align() (txcsstypes.AlignHorizontal, txcsstypes.AlignVertical) {
	horizontal, vertical := propAlign.Get(s)
	return txcsstypes.AlignHorizontal(horizontal), txcsstypes.AlignVertical(vertical)
}

// SetAlign sets the horizontal and vertical alignment.
func (s *StylesBase) SetAlign(horizontal, vertical any) error {
	return propAlign.Set(s, horizontal, vertical)
}

// ContentAlignHorizontal returns the horizontal content alignment.
func (s *StylesBase) ContentAlignHorizontal() txcsstypes.AlignHorizontal {
	return txcsstypes.AlignHorizontal(propContentAlignHorizontal.Get(s))
}

// SetContentAlignHorizontal sets the horizontal content alignment.
func (s *StylesBase) SetContentAlignHorizontal(value any) error {
	return propContentAlignHorizontal.Set(s, value)
}

// ContentAlignVertical returns the vertical content alignment.
func (s *StylesBase) ContentAlignVertical() txcsstypes.AlignVertical {
	return txcsstypes.AlignVertical(propContentAlignVertical.Get(s))
}

// SetContentAlignVertical sets the vertical content alignment.
func (s *StylesBase) SetContentAlignVertical(value any) error {
	return propContentAlignVertical.Set(s, value)
}

// ContentAlign returns the horizontal and vertical content alignment.
func (s *StylesBase) ContentAlign() (txcsstypes.AlignHorizontal, txcsstypes.AlignVertical) {
	horizontal, vertical := propContentAlign.Get(s)
	return txcsstypes.AlignHorizontal(horizontal), txcsstypes.AlignVertical(vertical)
}

// SetContentAlign sets the horizontal and vertical content alignment.
func (s *StylesBase) SetContentAlign(horizontal, vertical any) error {
	return propContentAlign.Set(s, horizontal, vertical)
}

// GridRows returns the grid row scalars, or nil when unset.
func (s *StylesBase) GridRows() []txcssscalar.Scalar { return propGridRows.Get(s) }

// SetGridRows sets the grid row scalars.
func (s *StylesBase) SetGridRows(value any) error { return propGridRows.Set(s, value) }

// GridColumns returns the grid column scalars, or nil when unset.
func (s *StylesBase) GridColumns() []txcssscalar.Scalar { return propGridColumns.Get(s) }

// SetGridColumns sets the grid column scalars.
func (s *StylesBase) SetGridColumns(value any) error { return propGridColumns.Set(s, value) }

// GridSizeColumns returns the number of grid columns.
func (s *StylesBase) GridSizeColumns() int { return propGridSizeColumns.Get(s) }

// SetGridSizeColumns sets the number of grid columns.
func (s *StylesBase) SetGridSizeColumns(value any) error {
	return propGridSizeColumns.Set(s, value)
}

// GridSizeRows returns the number of grid rows.
func (s *StylesBase) GridSizeRows() int { return propGridSizeRows.Get(s) }

// SetGridSizeRows sets the number of grid rows.
func (s *StylesBase) SetGridSizeRows(value any) error { return propGridSizeRows.Set(s, value) }

// GridGutterHorizontal returns the horizontal grid gutter.
func (s *StylesBase) GridGutterHorizontal() int { return propGridGutterHorizontal.Get(s) }

// SetGridGutterHorizontal sets the horizontal grid gutter.
func (s *StylesBase) SetGridGutterHorizontal(value any) error {
	return propGridGutterHorizontal.Set(s, value)
}

// GridGutterVertical returns the vertical grid gutter.
func (s *StylesBase) GridGutterVertical() int { return propGridGutterVertical.Get(s) }

// SetGridGutterVertical sets the vertical grid gutter.
func (s *StylesBase) SetGridGutterVertical(value any) error {
	return propGridGutterVertical.Set(s, value)
}

// RowSpan returns the grid row span.
func (s *StylesBase) RowSpan() int { return propRowSpan.Get(s) }

// SetRowSpan sets the grid row span.
func (s *StylesBase) SetRowSpan(value any) error { return propRowSpan.Set(s, value) }

// ColumnSpan returns the grid column span.
func (s *StylesBase) ColumnSpan() int { return propColumnSpan.Get(s) }

// SetColumnSpan sets the grid column span.
func (s *StylesBase) SetColumnSpan(value any) error { return propColumnSpan.Set(s, value) }

// TextAlign returns the text alignment.
func (s *StylesBase) TextAlign() txcsstypes.TextAlign {
	return txcsstypes.TextAlign(propTextAlign.Get(s))
}

// SetTextAlign sets the text alignment.
func (s *StylesBase) SetTextAlign(value any) error { return propTextAlign.Set(s, value) }

// LinkColor returns the link color.
func (s *StylesBase) LinkColor() txcolor.Color { return propLinkColor.Get(s) }

// SetLinkColor sets the link color.
func (s *StylesBase) SetLinkColor(value any) error { return propLinkColor.Set(s, value) }

// AutoLinkColor returns whether automatic link color selection is enabled.
func (s *StylesBase) AutoLinkColor() bool { return propAutoLinkColor.Get(s) }

// SetAutoLinkColor sets auto_link_color.
func (s *StylesBase) SetAutoLinkColor(value any) error { return propAutoLinkColor.Set(s, value) }

// LinkBackground returns the link background color.
func (s *StylesBase) LinkBackground() txcolor.Color { return propLinkBackground.Get(s) }

// SetLinkBackground sets the link background color.
func (s *StylesBase) SetLinkBackground(value any) error { return propLinkBackground.Set(s, value) }

// LinkStyle returns the link style flags.
func (s *StylesBase) LinkStyle() richstyle.Style { return propLinkStyle.Get(s) }

// SetLinkStyle sets the link style flags.
func (s *StylesBase) SetLinkStyle(value any) error { return propLinkStyle.Set(s, value) }

// LinkColorHover returns the hovered link color.
func (s *StylesBase) LinkColorHover() txcolor.Color { return propLinkColorHover.Get(s) }

// SetLinkColorHover sets the hovered link color.
func (s *StylesBase) SetLinkColorHover(value any) error { return propLinkColorHover.Set(s, value) }

// AutoLinkColorHover returns whether automatic hovered link color selection is
// enabled.
func (s *StylesBase) AutoLinkColorHover() bool { return propAutoLinkColorHover.Get(s) }

// SetAutoLinkColorHover sets auto_link_color_hover.
func (s *StylesBase) SetAutoLinkColorHover(value any) error {
	return propAutoLinkColorHover.Set(s, value)
}

// LinkBackgroundHover returns the hovered link background color.
func (s *StylesBase) LinkBackgroundHover() txcolor.Color { return propLinkBackgroundHover.Get(s) }

// SetLinkBackgroundHover sets the hovered link background color.
func (s *StylesBase) SetLinkBackgroundHover(value any) error {
	return propLinkBackgroundHover.Set(s, value)
}

// LinkStyleHover returns the hovered link style flags.
func (s *StylesBase) LinkStyleHover() richstyle.Style { return propLinkStyleHover.Get(s) }

// SetLinkStyleHover sets the hovered link style flags.
func (s *StylesBase) SetLinkStyleHover(value any) error {
	return propLinkStyleHover.Set(s, value)
}

// AutoBorderTitleColor returns whether automatic border title color selection
// is enabled.
func (s *StylesBase) AutoBorderTitleColor() bool {
	return propAutoBorderTitleColor.Get(s)
}

// SetAutoBorderTitleColor sets auto_border_title_color.
func (s *StylesBase) SetAutoBorderTitleColor(value any) error {
	return propAutoBorderTitleColor.Set(s, value)
}

// BorderTitleColor returns the border title color.
func (s *StylesBase) BorderTitleColor() txcolor.Color { return propBorderTitleColor.Get(s) }

// SetBorderTitleColor sets the border title color.
func (s *StylesBase) SetBorderTitleColor(value any) error {
	return propBorderTitleColor.Set(s, value)
}

// BorderTitleBackground returns the border title background color.
func (s *StylesBase) BorderTitleBackground() txcolor.Color {
	return propBorderTitleBackground.Get(s)
}

// SetBorderTitleBackground sets the border title background color.
func (s *StylesBase) SetBorderTitleBackground(value any) error {
	return propBorderTitleBackground.Set(s, value)
}

// BorderTitleStyle returns the border title style flags.
func (s *StylesBase) BorderTitleStyle() richstyle.Style { return propBorderTitleStyle.Get(s) }

// SetBorderTitleStyle sets the border title style flags.
func (s *StylesBase) SetBorderTitleStyle(value any) error {
	return propBorderTitleStyle.Set(s, value)
}

// AutoBorderSubtitleColor returns whether automatic border subtitle color
// selection is enabled.
func (s *StylesBase) AutoBorderSubtitleColor() bool {
	return propAutoBorderSubtitleColor.Get(s)
}

// SetAutoBorderSubtitleColor sets auto_border_subtitle_color.
func (s *StylesBase) SetAutoBorderSubtitleColor(value any) error {
	return propAutoBorderSubtitleColor.Set(s, value)
}

// BorderSubtitleColor returns the border subtitle color.
func (s *StylesBase) BorderSubtitleColor() txcolor.Color { return propBorderSubtitleColor.Get(s) }

// SetBorderSubtitleColor sets the border subtitle color.
func (s *StylesBase) SetBorderSubtitleColor(value any) error {
	return propBorderSubtitleColor.Set(s, value)
}

// BorderSubtitleBackground returns the border subtitle background color.
func (s *StylesBase) BorderSubtitleBackground() txcolor.Color {
	return propBorderSubtitleBackground.Get(s)
}

// SetBorderSubtitleBackground sets the border subtitle background color.
func (s *StylesBase) SetBorderSubtitleBackground(value any) error {
	return propBorderSubtitleBackground.Set(s, value)
}

// BorderSubtitleStyle returns the border subtitle style flags.
func (s *StylesBase) BorderSubtitleStyle() richstyle.Style {
	return propBorderSubtitleStyle.Get(s)
}

// SetBorderSubtitleStyle sets the border subtitle style flags.
func (s *StylesBase) SetBorderSubtitleStyle(value any) error {
	return propBorderSubtitleStyle.Set(s, value)
}

// Hatch returns the hatch value: nil when unset, "none", or a HatchStyle.
func (s *StylesBase) Hatch() any { return propHatch.Get(s) }

// SetHatch sets the hatch value.
func (s *StylesBase) SetHatch(value any) error { return propHatch.Set(s, value) }

// Overlay returns the overlay mode.
func (s *StylesBase) Overlay() txcsstypes.Overlay { return txcsstypes.Overlay(propOverlay.Get(s)) }

// SetOverlay sets the overlay mode.
func (s *StylesBase) SetOverlay(value any) error { return propOverlay.Set(s, value) }

// ConstrainX returns the horizontal constrain mode.
func (s *StylesBase) ConstrainX() txcsstypes.Constrain {
	return txcsstypes.Constrain(propConstrainX.Get(s))
}

// SetConstrainX sets the horizontal constrain mode.
func (s *StylesBase) SetConstrainX(value any) error { return propConstrainX.Set(s, value) }

// ConstrainY returns the vertical constrain mode.
func (s *StylesBase) ConstrainY() txcsstypes.Constrain {
	return txcsstypes.Constrain(propConstrainY.Get(s))
}

// SetConstrainY sets the vertical constrain mode.
func (s *StylesBase) SetConstrainY(value any) error { return propConstrainY.Set(s, value) }

// TextWrap returns the text wrap mode.
func (s *StylesBase) TextWrap() txcsstypes.TextWrap { return txcsstypes.TextWrap(propTextWrap.Get(s)) }

// SetTextWrap sets the text wrap mode.
func (s *StylesBase) SetTextWrap(value any) error { return propTextWrap.Set(s, value) }

// TextOverflow returns the text overflow mode.
func (s *StylesBase) TextOverflow() txcsstypes.TextOverflow {
	return txcsstypes.TextOverflow(propTextOverflow.Get(s))
}

// SetTextOverflow sets the text overflow mode.
func (s *StylesBase) SetTextOverflow(value any) error { return propTextOverflow.Set(s, value) }

// Expand returns the expand mode.
func (s *StylesBase) Expand() txcsstypes.Expand { return txcsstypes.Expand(propExpand.Get(s)) }

// SetExpand sets the expand mode.
func (s *StylesBase) SetExpand(value any) error { return propExpand.Set(s, value) }

// LinePad returns the line padding.
func (s *StylesBase) LinePad() int { return propLinePad.Get(s) }

// SetLinePad sets the line padding.
func (s *StylesBase) SetLinePad(value any) error { return propLinePad.Set(s, value) }

// Pointer returns the mouse pointer shape.
func (s *StylesBase) Pointer() txcsstypes.PointerShape {
	return txcsstypes.PointerShape(propPointer.Get(s))
}

// SetPointer sets the mouse pointer shape.
func (s *StylesBase) SetPointer(value any) error { return propPointer.Set(s, value) }

// ---------------------------------------------------------------------------
// Composite properties
// ---------------------------------------------------------------------------

// Gutter returns the space around the widget content, i.e. padding plus the
// border spacing (Python's StylesBase.gutter).
func (s *StylesBase) Gutter() txgeom.Spacing {
	return s.Padding().Add(s.Border().Spacing())
}

// AutoDimensions reports whether width or height is set to "auto" (Python's
// StylesBase.auto_dimensions).
func (s *StylesBase) AutoDimensions() bool {
	if s.HasRule(cssWidth) {
		if width := s.Width(); width != nil && width.IsAuto() {
			return true
		}
	}
	if s.HasRule("height") {
		if height := s.Height(); height != nil && height.IsAuto() {
			return true
		}
	}
	return false
}

// IsRelativeWidth reports whether the width uses a fraction or percentage
// unit (Python's StylesBase.is_relative_width).
func (s *StylesBase) IsRelativeWidth() bool {
	width := s.Width()
	return width != nil && (width.Unit == txcssscalar.UnitFraction || width.Unit == txcssscalar.UnitPercent)
}

// IsRelativeHeight reports whether the height uses a fraction or percentage
// unit (Python's StylesBase.is_relative_height).
func (s *StylesBase) IsRelativeHeight() bool {
	height := s.Height()
	return height != nil && (height.Unit == txcssscalar.UnitFraction || height.Unit == txcssscalar.UnitPercent)
}

// IsAutoWidth reports whether the width is "auto".
func (s *StylesBase) IsAutoWidth() bool {
	width := s.Width()
	return width != nil && width.Unit == txcssscalar.UnitAuto
}

// IsAutoHeight reports whether the height is "auto".
func (s *StylesBase) IsAutoHeight() bool {
	height := s.Height()
	return height != nil && height.Unit == txcssscalar.UnitAuto
}

// IsDynamicHeight reports whether the height uses a dynamic (not fixed) unit.
func (s *StylesBase) IsDynamicHeight() bool {
	height := s.Height()
	return height != nil && (height.Unit == txcssscalar.UnitAuto || height.Unit == txcssscalar.UnitFraction || height.Unit == txcssscalar.UnitPercent)
}

// IsDocked reports whether the widget is docked.
func (s *StylesBase) IsDocked() bool { return s.Dock() != txcsstypes.DockEdgeNone }

// IsSplit reports whether the widget is split.
func (s *StylesBase) IsSplit() bool { return s.Split() != txcsstypes.DockEdgeNone }

// ---------------------------------------------------------------------------
// Alignment helpers
// ---------------------------------------------------------------------------

func styleFloorDiv(a, b int) int {
	quotient := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		quotient--
	}
	return quotient
}

// AlignWidth aligns a width within a parent width (Python's
// StylesBase._align_width).
func (s *StylesBase) AlignWidth(width, parentWidth int) int {
	offsetX := 0
	alignHorizontal := s.AlignHorizontal()
	if alignHorizontal != txcsstypes.AlignHorizontalLeft {
		if alignHorizontal == txcsstypes.AlignHorizontalCenter {
			offsetX = styleFloorDiv(parentWidth-width, 2)
		} else {
			offsetX = parentWidth - width
		}
	}
	return offsetX
}

// AlignHeight aligns a height within a parent height (Python's
// StylesBase._align_height).
func (s *StylesBase) AlignHeight(height, parentHeight int) int {
	offsetY := 0
	alignVertical := s.AlignVertical()
	if alignVertical != txcsstypes.AlignVerticalTop {
		if alignVertical == txcsstypes.AlignVerticalMiddle {
			offsetY = styleFloorDiv(parentHeight-height, 2)
		} else {
			offsetY = parentHeight - height
		}
	}
	return offsetY
}

// AlignSize aligns a child size within a parent size (Python's
// StylesBase._align_size).
func (s *StylesBase) AlignSize(child, parent txgeom.Size) txgeom.Offset {
	return txgeom.Offset{
		X: s.AlignWidth(child.Width, parent.Width),
		Y: s.AlignHeight(child.Height, parent.Height),
	}
}

// ---------------------------------------------------------------------------
// Rich style
// ---------------------------------------------------------------------------

// styleRichColor converts a textual Color to a go-rich Color (Python's
// Color.rich_color).
func StyleRichColor(color txcolor.Color) *richcolor.Color {
	var parsed richcolor.Color
	if color.ANSI.Set {
		if color.ANSI.Index < 0 {
			parsed, _ = richcolor.ParseColor("default")
		} else {
			parsed = richcolor.ColorFromAnsi(color.ANSI.Index)
		}
	} else {
		parsed, _ = richcolor.ParseColor(color.Hex6())
	}
	return &parsed
}

// PartialRichStyle returns the Rich style properties associated with these
// styles only (Python's StylesBase.partial_rich_style).
func (s *StylesBase) PartialRichStyle() richstyle.Style {
	var style richstyle.Style
	if s.HasRule(cssColor) {
		color := s.Color()
		if color.A > 0 {
			style.Color = StyleRichColor(color)
		}
	}
	if s.HasRule("background") {
		background := s.Background()
		if background.A > 0 {
			style.Bgcolor = StyleRichColor(background)
		}
	}
	textStyle := s.TextStyle()
	return style.Add(&textStyle)
}

// ---------------------------------------------------------------------------
// Parsing and animation
// ---------------------------------------------------------------------------

// StylesParseOption configures ParseStyles (Python keyword arguments of
// StylesBase.parse).
type StylesParseOption func(*stylesParseConfig)

type stylesParseConfig struct {
	node any
}

// WithStylesParseNode sets the node associated with the parsed styles
// (Python's `node` keyword argument).
func WithStylesParseNode(node any) StylesParseOption {
	return func(config *stylesParseConfig) { config.node = node }
}

// ParseStyles parses CSS declarations and returns a Styles object (Python's
// StylesBase.parse). It uses the registered DeclarationBuilder.
func ParseStyles(css string, readFrom txcsstypes.CSSLocation, options ...StylesParseOption) (*Styles, error) {
	styles, err := ParseDeclarations(css, readFrom)
	if err != nil {
		return nil, err
	}
	config := stylesParseConfig{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	styles.Node = config.node
	return styles, nil
}

// Parse parses CSS declarations and returns a Styles object (Python's
// StylesBase.parse classmethod).
func (s *StylesBase) Parse(css string, readFrom txcsstypes.CSSLocation, options ...StylesParseOption) (*Styles, error) {
	return ParseStyles(css, readFrom, options...)
}

// TextualAnimation creates a ScalarAnimation when animating a Scalar or
// ScalarOffset style property (Python's StylesBase.__textual_animation__). It
// returns nil, nil when the attribute cannot be animated with a scalar
// animation.
func (s *StylesBase) TextualAnimation(
	attribute string,
	startValue any,
	value any,
	startTime float64,
	options ScalarAnimationOptions,
) (*ScalarAnimation, error) {
	if s.Node == nil {
		return nil, nil //nolint:nilnil // mirrors Python returning None when not animatable
	}

	scalarStart := false
	switch startValue.(type) {
	case txcssscalar.Scalar, *txcssscalar.Scalar, txcssscalar.ScalarOffset, *txcssscalar.ScalarOffset:
		scalarStart = true
	}
	if !scalarStart {
		return nil, nil //nolint:nilnil // mirrors Python returning None when not animatable
	}

	if number, ok := StyleAsNumber(value); ok {
		value = txcssscalar.Scalar{Value: number, Unit: txcssscalar.UnitCells, PercentUnit: txcssscalar.UnitCells}
	}
	switch value.(type) {
	case txcssscalar.Scalar, *txcssscalar.Scalar, txcssscalar.ScalarOffset, *txcssscalar.ScalarOffset:
	default:
		return nil, nil //nolint:nilnil // mirrors Python returning None when not animatable
	}

	widget, ok := s.Node.(ScalarAnimationWidget)
	if !ok {
		return nil, fmt.Errorf("assertion failed: node is not a widget")
	}

	onComplete := options.OnComplete
	if onComplete != nil {
		callback := onComplete
		onComplete = func() { widget.CallLater(callback) }
	}
	animationOptions := options
	animationOptions.OnComplete = onComplete
	return NewScalarAnimation(widget, s, startTime, attribute, value, animationOptions)
}

// ---------------------------------------------------------------------------
// CSS generation
// ---------------------------------------------------------------------------

// styleRuleStringValue converts a stored rule value to a string like Python's
// f-string formatting. nil becomes "None".
func StyleRuleStringValue(value any) string {
	if style, ok := styleAsStringValue(value); ok {
		return style
	}
	if value == nil {
		return cssPyNone
	}
	return StylePyStr(value)
}

func styleAsStringValue(value any) (string, bool) {
	return StyleAsString(value)
}

func StyleStyleStringValue(value any) string {
	switch style := value.(type) {
	case richstyle.Style:
		return style.String()
	case *richstyle.Style:
		if style != nil {
			return style.String()
		}
	case nil:
		return cssPyNone
	}
	return StylePyStr(value)
}

type styleCSSPair struct {
	name  string
	value string
}

// borderCSSLines returns the declarations for border or outline edge rules
// (Python's Styles._get_border_css_lines).
func (s *StylesBase) borderCSSLines(rules RulesMap, name string) []styleCSSPair {
	edgeValue := func(edge string) (txcsstypes.EdgeStyle, bool) {
		value, ok := rules[name+"_"+edge]
		if !ok || value == nil {
			return txcsstypes.EdgeStyle{}, false
		}
		return StyleAsEdgeStyle(value)
	}

	edgeNames := []string{"top", cssRight, cssBottom, cssLeft}
	has := map[string]bool{}
	for _, edge := range edgeNames {
		_, has[edge] = rules[name+"_"+edge]
	}
	if !has["top"] && !has[cssRight] && !has[cssBottom] && !has[cssLeft] {
		return nil
	}

	if has["top"] && has[cssRight] && has[cssBottom] && has[cssLeft] {
		top, okTop := edgeValue("top")
		right, okRight := edgeValue(cssRight)
		bottom, okBottom := edgeValue(cssBottom)
		left, okLeft := edgeValue(cssLeft)
		if okTop && okRight && okBottom && okLeft && top == right && right == bottom && bottom == left {
			return []styleCSSPair{{
				name:  name,
				value: fmt.Sprintf("%s %s", string(top.Edge), top.Color.Hex()),
			}}
		}
	}

	result := make([]styleCSSPair, 0, 4)
	for _, edge := range edgeNames {
		if !has[edge] {
			continue
		}
		value, ok := edgeValue(edge)
		if !ok {
			continue
		}
		result = append(result, styleCSSPair{
			name:  name + "-" + edge,
			value: fmt.Sprintf("%s %s", string(value.Edge), value.Color.Hex()),
		})
	}
	return result
}

func StyleScalarPtrString(scalar *txcssscalar.Scalar) string {
	if scalar == nil {
		return cssPyNone
	}
	return scalar.String()
}

func styleJoinScalars(scalars []txcssscalar.Scalar) string {
	parts := make([]string, len(scalars))
	for index, scalar := range scalars {
		parts[index] = scalar.String()
	}
	return strings.Join(parts, " ")
}

// CSSLines returns the lines of CSS for the styles (Python's Styles.css_lines).
func (s *StylesBase) CSSLines() []string {
	if s == nil {
		return nil
	}
	if s.Render != nil {
		combined := NewStyles()
		if s.Render.base != nil {
			combined.Merge(s.Render.base)
		}
		if s.Render.inline != nil {
			combined.Merge(s.Render.inline)
		}
		return combined.CSSLines()
	}

	lines := make([]string, 0)
	appendDeclaration := func(name, value string) {
		if s.Important != nil {
			if _, important := s.Important[name]; important {
				lines = append(lines, name+": "+value+" !important;")
				return
			}
		}
		lines = append(lines, name+": "+value+";")
	}

	rules := s.GetRules()
	hasRule := func(name string) bool {
		_, ok := rules[name]
		return ok
	}

	s.appendCoreCSSLines(rules, hasRule, appendDeclaration)
	s.appendScrollbarCSSLines(rules, hasRule, appendDeclaration)
	s.appendBoxCSSLines(rules, hasRule, appendDeclaration)
	s.appendAlignCSSLines(rules, hasRule, appendDeclaration)
	s.appendGridCSSLines(rules, hasRule, appendDeclaration)
	s.appendLinkCSSLines(rules, hasRule, appendDeclaration)
	s.appendTextCSSLines(rules, hasRule, appendDeclaration)

	sort.Strings(lines)
	return lines
}

// appendCoreCSSLines appends the corresponding CSS declarations to the output of
// StylesBase.CSSLines.
func (s *StylesBase) appendCoreCSSLines(rules RulesMap, hasRule func(string) bool, appendDeclaration func(string, string)) {
	if hasRule("display") {
		appendDeclaration("display", StyleRuleStringValue(rules["display"]))
	}
	if hasRule("visibility") {
		appendDeclaration("visibility", StyleRuleStringValue(rules["visibility"]))
	}
	if hasRule("padding") {
		value := s.Padding()
		if raw, ok := rules["padding"].(txgeom.Spacing); ok {
			value = raw
		}
		appendDeclaration("padding", value.CSS())
	}
	if hasRule("margin") {
		value := s.Margin()
		if raw, ok := rules["margin"].(txgeom.Spacing); ok {
			value = raw
		}
		appendDeclaration("margin", value.CSS())
	}

	for _, pair := range s.borderCSSLines(rules, "border") {
		appendDeclaration(pair.name, pair.value)
	}
	for _, pair := range s.borderCSSLines(rules, "outline") {
		appendDeclaration(pair.name, pair.value)
	}

	if hasRule(cssOffset) {
		offset := s.Offset()
		appendDeclaration(cssOffset, offset.X.String()+" "+offset.Y.String())
	}
	if hasRule("position") {
		appendDeclaration("position", StyleRuleStringValue(rules["position"]))
	}
	if hasRule("dock") {
		appendDeclaration("dock", StyleRuleStringValue(rules["dock"]))
	}
	if hasRule("split") {
		appendDeclaration("split", StyleRuleStringValue(rules["split"]))
	}
	if hasRule("layers") {
		appendDeclaration("layers", strings.Join(s.Layers(), " "))
	}
	if hasRule("layer") {
		appendDeclaration("layer", s.Layer())
	}
	if hasRule(cssLayout) {
		if raw := rules[cssLayout]; raw != nil {
			appendDeclaration(cssLayout, StyleLayoutName(raw))
		}
	}

	if hasRule(cssColor) {
		appendDeclaration(cssColor, s.Color().Hex())
	}
	if hasRule("background") {
		appendDeclaration("background", s.Background().Hex())
	}
	if hasRule("background_tint") {
		appendDeclaration("background-tint", s.BackgroundTint().Hex())
	}
	if hasRule("text_style") {
		appendDeclaration("text-style", StyleStyleStringValue(rules["text_style"]))
	}
	if hasRule("tint") {
		appendDeclaration("tint", s.Tint().CSS())
	}

	if hasRule("overflow_x") {
		appendDeclaration("overflow-x", StyleRuleStringValue(rules["overflow_x"]))
	}
	if hasRule("overflow_y") {
		appendDeclaration("overflow-y", StyleRuleStringValue(rules["overflow_y"]))
	}
}

// appendScrollbarCSSLines appends the corresponding CSS declarations to the output of
// StylesBase.CSSLines.
func (s *StylesBase) appendScrollbarCSSLines(rules RulesMap, hasRule func(string) bool, appendDeclaration func(string, string)) {
	if hasRule("scrollbar_color") {
		appendDeclaration("scrollbar-color", s.ScrollbarColor().CSS())
	}
	if hasRule("scrollbar_color_hover") {
		appendDeclaration("scrollbar-color-hover", s.ScrollbarColorHover().CSS())
	}
	if hasRule("scrollbar_color_active") {
		appendDeclaration("scrollbar-color-active", s.ScrollbarColorActive().CSS())
	}
	if hasRule("scrollbar_corner_color") {
		appendDeclaration("scrollbar-corner-color", s.ScrollbarCornerColor().CSS())
	}
	if hasRule("scrollbar_background") {
		appendDeclaration("scrollbar-background", s.ScrollbarBackground().CSS())
	}
	if hasRule("scrollbar_background_hover") {
		appendDeclaration("scrollbar-background-hover", s.ScrollbarBackgroundHover().CSS())
	}
	if hasRule("scrollbar_background_active") {
		appendDeclaration("scrollbar-background-active", s.ScrollbarBackgroundActive().CSS())
	}

	if hasRule("scrollbar_gutter") {
		appendDeclaration("scrollbar-gutter", StyleRuleStringValue(rules["scrollbar_gutter"]))
	}
	if hasRule("scrollbar_size") {
		appendDeclaration(
			"scrollbar-size",
			fmt.Sprintf("%d %d", s.ScrollbarSizeHorizontal(), s.ScrollbarSizeVertical()),
		)
	} else {
		if hasRule("scrollbar_size_horizontal") {
			appendDeclaration("scrollbar-size-horizontal", StyleRuleStringValue(rules["scrollbar_size_horizontal"]))
		}
		if hasRule("scrollbar_size_vertical") {
			appendDeclaration("scrollbar-size-vertical", StyleRuleStringValue(rules["scrollbar_size_vertical"]))
		}
	}
	if hasRule("scrollbar_visibility") {
		appendDeclaration("scrollbar-visibility", StyleRuleStringValue(rules["scrollbar_visibility"]))
	}
}

// appendBoxCSSLines appends the corresponding CSS declarations to the output of
// StylesBase.CSSLines.
func (s *StylesBase) appendBoxCSSLines(rules RulesMap, hasRule func(string) bool, appendDeclaration func(string, string)) {
	if hasRule("box_sizing") {
		appendDeclaration("box-sizing", StyleRuleStringValue(rules["box_sizing"]))
	}
	if hasRule(cssWidth) {
		appendDeclaration(cssWidth, StyleScalarPtrString(s.Width()))
	}
	if hasRule("height") {
		appendDeclaration("height", StyleScalarPtrString(s.Height()))
	}
	if hasRule("min_width") {
		appendDeclaration("min-width", StyleScalarPtrString(s.MinWidth()))
	}
	if hasRule("min_height") {
		appendDeclaration("min-height", StyleScalarPtrString(s.MinHeight()))
	}
	if hasRule("max_width") {
		appendDeclaration("max-width", StyleScalarPtrString(s.MaxWidth()))
	}
	if hasRule("max_height") {
		appendDeclaration("max-height", StyleScalarPtrString(s.MaxHeight()))
	}
	if hasRule("transitions") {
		items := s.Transitions().Items()
		parts := make([]string, len(items))
		for index, item := range items {
			parts[index] = item.Name + " " + item.Transition.String()
		}
		appendDeclaration("transition", strings.Join(parts, ", "))
	}
}

// appendAlignCSSLines appends the corresponding CSS declarations to the output of
// StylesBase.CSSLines.
func (s *StylesBase) appendAlignCSSLines(rules RulesMap, hasRule func(string) bool, appendDeclaration func(string, string)) {
	switch {
	case hasRule("align_horizontal") && hasRule("align_vertical"):
		appendDeclaration("align", StyleRuleStringValue(rules["align_horizontal"])+" "+StyleRuleStringValue(rules["align_vertical"]))
	case hasRule("align_horizontal"):
		appendDeclaration("align-horizontal", StyleRuleStringValue(rules["align_horizontal"]))
	case hasRule("align_vertical"):
		appendDeclaration("align-vertical", StyleRuleStringValue(rules["align_vertical"]))
	}

	switch {
	case hasRule("content_align_horizontal") && hasRule("content_align_vertical"):
		appendDeclaration(
			"content-align",
			StyleRuleStringValue(rules["content_align_horizontal"])+" "+StyleRuleStringValue(rules["content_align_vertical"]),
		)
	case hasRule("content_align_horizontal"):
		appendDeclaration("content-align-horizontal", StyleRuleStringValue(rules["content_align_horizontal"]))
	case hasRule("content_align_vertical"):
		appendDeclaration("content-align-vertical", StyleRuleStringValue(rules["content_align_vertical"]))
	}

	if hasRule("text_align") {
		appendDeclaration("text-align", StyleRuleStringValue(rules["text_align"]))
	}
	if hasRule("border_title_align") {
		appendDeclaration("border-title-align", StyleRuleStringValue(rules["border_title_align"]))
	}
	if hasRule("border_subtitle_align") {
		appendDeclaration("border-subtitle-align", StyleRuleStringValue(rules["border_subtitle_align"]))
	}

	if hasRule("opacity") {
		appendDeclaration("opacity", StyleRuleStringValue(rules["opacity"]))
	}
	if hasRule("text_opacity") {
		appendDeclaration("text-opacity", StyleRuleStringValue(rules["text_opacity"]))
	}
}

// appendGridCSSLines appends the corresponding CSS declarations to the output of
// StylesBase.CSSLines.
func (s *StylesBase) appendGridCSSLines(rules RulesMap, hasRule func(string) bool, appendDeclaration func(string, string)) {
	if hasRule("grid_columns") {
		appendDeclaration("grid-columns", styleJoinScalars(s.GridColumns()))
	}
	if hasRule("grid_rows") {
		appendDeclaration("grid-rows", styleJoinScalars(s.GridRows()))
	}
	if hasRule("grid_size_columns") {
		appendDeclaration("grid-size-columns", StyleRuleStringValue(rules["grid_size_columns"]))
	}
	if hasRule("grid_size_rows") {
		appendDeclaration("grid-size-rows", StyleRuleStringValue(rules["grid_size_rows"]))
	}
	if hasRule("grid_gutter_horizontal") {
		appendDeclaration("grid-gutter-horizontal", StyleRuleStringValue(rules["grid_gutter_horizontal"]))
	}
	if hasRule("grid_gutter_vertical") {
		appendDeclaration("grid-gutter-vertical", StyleRuleStringValue(rules["grid_gutter_vertical"]))
	}
	if hasRule("row_span") {
		appendDeclaration("row-span", StyleRuleStringValue(rules["row_span"]))
	}
	if hasRule("column_span") {
		appendDeclaration("column-span", StyleRuleStringValue(rules["column_span"]))
	}
}

// appendLinkCSSLines appends the corresponding CSS declarations to the output of
// StylesBase.CSSLines.
func (s *StylesBase) appendLinkCSSLines(rules RulesMap, hasRule func(string) bool, appendDeclaration func(string, string)) {
	if hasRule("link_color") {
		appendDeclaration("link-color", s.LinkColor().CSS())
	}
	if hasRule("link_background") {
		appendDeclaration("link-background", s.LinkBackground().CSS())
	}
	if hasRule("link_style") {
		appendDeclaration("link-style", StyleStyleStringValue(rules["link_style"]))
	}

	if hasRule("link_color_hover") {
		appendDeclaration("link-color-hover", s.LinkColorHover().CSS())
	}
	if hasRule("link_background_hover") {
		appendDeclaration("link-background-hover", s.LinkBackgroundHover().CSS())
	}
	if hasRule("link_style_hover") {
		appendDeclaration("link-style-hover", StyleStyleStringValue(rules["link_style_hover"]))
	}

	if hasRule("border_title_color") {
		appendDeclaration("title-color", s.BorderTitleColor().CSS())
	}
	if hasRule("border_title_background") {
		appendDeclaration("title-background", s.BorderTitleBackground().CSS())
	}
	if hasRule("border_title_style") {
		appendDeclaration("title-text-style", StyleStyleStringValue(rules["border_title_style"]))
	}

	if hasRule("border_subtitle_color") {
		appendDeclaration("subtitle-color", s.BorderSubtitleColor().CSS())
	}
	if hasRule("border_subtitle_background") {
		appendDeclaration("subtitle-background", s.BorderSubtitleBackground().CSS())
	}
	// Matches upstream styles.py, which checks "border_subtitle_text_style"
	// (a typo for "border_subtitle_style"), so this branch is normally not
	// taken.
	if hasRule("border_subtitle_text_style") {
		appendDeclaration("subtitle-text-style", StyleStyleStringValue(s.BorderSubtitleStyle()))
	}
	if hasRule("overlay") {
		appendDeclaration("overlay", StyleRuleStringValue(rules["overlay"]))
	}
	switch {
	case hasRule("constrain_x") && hasRule("constrain_y"):
		constrainX := StyleRuleStringValue(rules["constrain_x"])
		constrainY := StyleRuleStringValue(rules["constrain_y"])
		if constrainX == constrainY {
			appendDeclaration("constrain", constrainX)
		} else {
			appendDeclaration("constrain", constrainX+" "+constrainY)
		}
	case hasRule("constrain_x"):
		appendDeclaration("constrain-x", StyleRuleStringValue(rules["constrain_x"]))
	case hasRule("constrain_y"):
		appendDeclaration("constrain-y", StyleRuleStringValue(rules["constrain_y"]))
	}

	if hasRule(cssKeyline) {
		keyline := s.Keyline()
		if keyline.Edge != txcsstypes.EdgeTypeNone {
			appendDeclaration(cssKeyline, string(keyline.Edge)+", "+keyline.Color.CSS())
		}
	}
	if hasRule("hatch") {
		raw := rules["hatch"]
		switch hatch := raw.(type) {
		case HatchStyle:
			appendDeclaration("hatch", "\""+hatch.Character+"\" "+hatch.Color.CSS())
		case *HatchStyle:
			if hatch != nil {
				appendDeclaration("hatch", "\""+hatch.Character+"\" "+hatch.Color.CSS())
			}
		}
	}
}

// appendTextCSSLines appends the corresponding CSS declarations to the output of
// StylesBase.CSSLines.
func (s *StylesBase) appendTextCSSLines(rules RulesMap, hasRule func(string) bool, appendDeclaration func(string, string)) {
	if hasRule("text_wrap") {
		appendDeclaration("text-wrap", StyleRuleStringValue(rules["text_wrap"]))
	}
	if hasRule("text_overflow") {
		appendDeclaration("text-overflow", StyleRuleStringValue(rules["text_overflow"]))
	}
	if hasRule("expand") {
		appendDeclaration("expand", StyleRuleStringValue(rules["expand"]))
	}
	if hasRule("line_pad") {
		appendDeclaration("line-pad", StyleRuleStringValue(rules["line_pad"]))
	}
}

// CSS returns the CSS for the styles (Python's Styles.css). In render mode a
// combined temporary Styles is created from the base and inline styles.
func (s *StylesBase) CSS() string {
	return strings.Join(s.CSSLines(), "\n")
}

// ---------------------------------------------------------------------------
// RenderStyles
// ---------------------------------------------------------------------------

// RenderStyles presents a combined view of two Styles objects: a base Styles
// and inline Styles (Python's RenderStyles).
type RenderStyles struct {
	StylesBase

	baseStyles   *Styles
	inlineStyles *Styles

	animate BoundAnimator

	// gutterMu guards the cached gutter value, which is computed lazily and
	// may be read from more than one goroutine.
	gutterMu    sync.Mutex
	gutterValid bool
	gutterKey   int
	gutter      txgeom.Spacing
}

// NewRenderStyles creates a RenderStyles combining base and inline styles
// (Python's RenderStyles(node, base, inline_styles)).
func NewRenderStyles(node any, base, inline *Styles) *RenderStyles {
	if base == nil {
		base = NewStyles()
	}
	if inline == nil {
		inline = NewStyles()
	}
	return &RenderStyles{
		StylesBase: StylesBase{
			Node: node,
			Render: &RenderState{
				base:   base,
				inline: inline,
			},
		},
		baseStyles:   base,
		inlineStyles: inline,
	}
}

// UpdateNode updates the associated DOM node (Python's
// RenderStyles._update_node).
func (r *RenderStyles) UpdateNode(node any) {
	r.Node = node
}

// Base returns the base (CSS) styles (Python's RenderStyles.base).
func (r *RenderStyles) Base() *Styles { return r.baseStyles }

// Inline returns the inline styles (Python's RenderStyles.inline).
func (r *RenderStyles) Inline() *Styles { return r.inlineStyles }

// Equal reports whether two RenderStyles have the same base and inline rules
// (Python's RenderStyles.__eq__).
func (r *RenderStyles) Equal(other any) bool {
	o, ok := other.(*RenderStyles)
	if !ok || r == nil || o == nil {
		return false
	}
	var baseRules, otherBaseRules, inlineRules, otherInlineRules RulesMap
	if r.baseStyles != nil {
		baseRules = r.baseStyles.GetRules()
	}
	if o.baseStyles != nil {
		otherBaseRules = o.baseStyles.GetRules()
	}
	if r.inlineStyles != nil {
		inlineRules = r.inlineStyles.GetRules()
	}
	if o.inlineStyles != nil {
		otherInlineRules = o.inlineStyles.GetRules()
	}
	return CssRulesEqual(baseRules, otherBaseRules) && CssRulesEqual(inlineRules, otherInlineRules)
}

// CacheKey returns an opaque key that changes when any style changes
// (Python's RenderStyles._cache_key).
func (r *RenderStyles) CacheKey() int {
	key := r.UpdatesCount()
	if r.baseStyles != nil {
		key += r.baseStyles.UpdatesCount()
	}
	if r.inlineStyles != nil {
		key += r.inlineStyles.UpdatesCount()
	}
	return key
}

// RichStyle returns the Rich style for the node (Python's
// RenderStyles.rich_style).
func (r *RenderStyles) RichStyle() richstyle.Style {
	if r.Node == nil {
		return richstyle.NullStyle()
	}
	if node, ok := r.Node.(StylesRichNode); ok {
		return node.RichStyle()
	}
	return richstyle.NullStyle()
}

// Gutter returns the space around the widget, padding plus border spacing,
// cached by cache key (Python's RenderStyles.gutter).
func (r *RenderStyles) Gutter() txgeom.Spacing {
	key := r.CacheKey()
	r.gutterMu.Lock()
	if r.gutterValid && r.gutterKey == key {
		gutter := r.gutter
		r.gutterMu.Unlock()
		return gutter
	}
	r.gutterMu.Unlock()
	gutter := r.Padding().Add(r.Border().Spacing())
	r.gutterMu.Lock()
	r.gutter = gutter
	r.gutterKey = key
	r.gutterValid = true
	r.gutterMu.Unlock()
	return gutter
}

// HasAnyRules reports whether any of the supplied rules have been set
// (Python's RenderStyles.has_any_rules).
func (r *RenderStyles) HasAnyRules(ruleNames ...string) bool {
	for _, name := range ruleNames {
		if r.inlineStyles != nil && r.inlineStyles.HasRule(name) {
			return true
		}
		if r.baseStyles != nil && r.baseStyles.HasRule(name) {
			return true
		}
	}
	return false
}

// AnimateOptions holds the keyword arguments of RenderStyles.animate.
type AnimateOptions struct {
	// FinalValue is the final value of the animation. When HasFinalValue is
	// false the value defaults to the animation's target value (Python's
	// final_value=...).
	FinalValue    any
	HasFinalValue bool
	// Duration is the duration in seconds, or nil to use Speed.
	Duration *float64
	// Speed is the animation speed, or nil to use Duration.
	Speed *float64
	// Delay is the delay in seconds before the animation starts.
	Delay float64
	// Easing is an easing function name (string) or func(float64) float64.
	Easing any
	// OnComplete is called when the animation completes.
	OnComplete func()
	// Level is the minimum animation level (AnimationLevelNone,
	// AnimationLevelBasic or AnimationLevelFull).
	Level txcontracts.AnimationLevel
}

// AnimateOption configures RenderStyles.Animate.
type AnimateOption func(*AnimateOptions)

// DefaultAnimateOptions returns the defaults of Python's RenderStyles.animate:
// no final value, no duration/speed, no delay, DEFAULT_EASING and level
// "full".
func DefaultAnimateOptions() AnimateOptions {
	return AnimateOptions{
		Easing: "in_out_cubic",
		Level:  txcontracts.AnimationLevelFull,
	}
}

// WithAnimateFinalValue sets the animation's final value.
func WithAnimateFinalValue(value any) AnimateOption {
	return func(options *AnimateOptions) {
		options.FinalValue = value
		options.HasFinalValue = true
	}
}

// WithAnimateDuration sets the animation duration in seconds.
func WithAnimateDuration(duration float64) AnimateOption {
	return func(options *AnimateOptions) { options.Duration = &duration }
}

// WithAnimateSpeed sets the animation speed.
func WithAnimateSpeed(speed float64) AnimateOption {
	return func(options *AnimateOptions) { options.Speed = &speed }
}

// WithAnimateDelay sets the animation delay in seconds.
func WithAnimateDelay(delay float64) AnimateOption {
	return func(options *AnimateOptions) { options.Delay = delay }
}

// WithAnimateEasing sets the easing function (a name string or a
// func(float64) float64).
func WithAnimateEasing(easing any) AnimateOption {
	return func(options *AnimateOptions) { options.Easing = easing }
}

// WithAnimateOnComplete sets the completion callback.
func WithAnimateOnComplete(onComplete func()) AnimateOption {
	return func(options *AnimateOptions) { options.OnComplete = onComplete }
}

// WithAnimateLevel sets the minimum animation level.
func WithAnimateLevel(level txcontracts.AnimationLevel) AnimateOption {
	return func(options *AnimateOptions) { options.Level = level }
}

// BoundAnimator is a bound animator (the callable returned by Python's
// Animator.bind). It schedules animations for the bound RenderStyles.
type BoundAnimator interface {
	Animate(attribute string, value any, options AnimateOptions)
}

// StyleAnimatorProvider is implemented by nodes whose app exposes an animator
// (DOMNode.app.animator). BindStyleAnimator returns an animator bound to the
// RenderStyles target.
type StyleAnimatorProvider interface {
	BindStyleAnimator(target *RenderStyles) BoundAnimator
}

// Animate animates a style attribute (Python's RenderStyles.animate).
func (r *RenderStyles) Animate(attribute string, value any, options ...AnimateOption) error {
	if r.animate == nil {
		if r.Node == nil {
			return fmt.Errorf("no node associated with styles")
		}
		provider, ok := r.Node.(StyleAnimatorProvider)
		if !ok {
			return fmt.Errorf("node does not provide an animator")
		}
		animator := provider.BindStyleAnimator(r)
		if animator == nil {
			return fmt.Errorf("node did not provide a bound animator")
		}
		r.animate = animator
	}
	config := DefaultAnimateOptions()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	r.animate.Animate(attribute, value, config)
	return nil
}

// ---------------------------------------------------------------------------
// Value comparison
// ---------------------------------------------------------------------------

// styleRuleValuesEqual compares two rule values like Python's !=.
func StyleRuleValuesEqual(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if styleA, ok := a.(richstyle.Style); ok {
		if styleB, ok := b.(richstyle.Style); ok {
			return styleA.Equal(styleB)
		}
		return false
	}
	if styleA, ok := a.(*richstyle.Style); ok {
		if styleB, ok := b.(*richstyle.Style); ok {
			if styleA == nil || styleB == nil {
				return styleA == styleB
			}
			return styleA.Equal(*styleB)
		}
		return false
	}
	if transitionA, ok := a.(Transition); ok {
		if transitionB, ok := b.(Transition); ok {
			return transitionA.Equal(transitionB)
		}
		return false
	}
	if transitionsA, ok := a.(Transitions); ok {
		switch typed := b.(type) {
		case Transitions:
			return transitionsA.Equal(typed)
		case map[string]Transition:
			return StyleTransitionsEqualMap(transitionsA, typed)
		}
		return false
	}
	if transitions, ok := a.(map[string]Transition); ok {
		switch typed := b.(type) {
		case map[string]Transition:
			if len(transitions) != len(typed) {
				return false
			}
			for name, transition := range transitions {
				other, ok := typed[name]
				if !ok || !transition.Equal(other) {
					return false
				}
			}
			return true
		case Transitions:
			return StyleTransitionsEqualMap(typed, transitions)
		}
		return false
	}
	if numberA, ok := StyleAsNumber(a); ok {
		if numberB, ok := StyleAsNumber(b); ok {
			return numberA == numberB
		}
		return false
	}
	return reflect.DeepEqual(a, b)
}

func StyleTransitionsEqualMap(transitions Transitions, other map[string]Transition) bool {
	if transitions.Len() != len(other) {
		return false
	}
	items := transitions.Items()
	for _, item := range items {
		value, ok := other[item.Name]
		if !ok || !item.Transition.Equal(value) {
			return false
		}
	}
	return true
}

// cssRulesEqual compares two rules maps like Python dict equality.
//
//nolint:revive // legacy exported name
func CssRulesEqual(first, second RulesMap) bool {
	if len(first) != len(second) {
		return false
	}
	for name, value := range first {
		other, ok := second[name]
		if !ok {
			return false
		}
		if !StyleRuleValuesEqual(value, other) {
			return false
		}
	}
	return true
}

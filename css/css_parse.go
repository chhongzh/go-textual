package css

import (
	"errors"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	txcsserrors "github.com/chhongzh/go-textual/css/errors"
	txcssscalar "github.com/chhongzh/go-textual/css/scalar"
	txcsstokenizer "github.com/chhongzh/go-textual/css/tokenizer"
	txcsstypes "github.com/chhongzh/go-textual/css/types"
)

// This file is a faithful Go port of textual/css/parse.py.
//
// It parses TCSS (Textual CSS) into RuleSets: tokenizing, substituting CSS
// variable references, parsing selectors and declarations, and combining
// nested rule sets. ParseSelectors and ParseDeclarations expose the selector
// and declaration parsers used by queries and programmatic styles.
//
// Python's generators are replaced by (1) lazy internal token streams for
// tokenize -> substitute -> parse, so that the first error in source order is
// reported exactly as in Python, and (2) functions that collect the yielded
// RuleSets into a slice.
//
// Dependency on the styles builder: textual/css/_styles_builder.py is ported
// separately (css_styles_builder.go). The parser talks to it through the
// DeclarationBuilder interface below; the StylesBuilder port registers its
// factory with RegisterDeclarationBuilder (typically from init). Until then a
// no-op placeholder builder is used, which records no styles and no errors.

// reIDSelector is the Go equivalent of Python's
// `RE_ID_SELECTOR = re.compile("#" + IDENTIFIER)`.
var reIDSelector = regexp.MustCompile(`\A\#[a-zA-Z_\-][a-zA-Z0-9_\-]*\z`)

// IsIDSelector reports whether the selector is a single ID selector, i.e.
// "#foo" (Python's is_id_selector).
func IsIDSelector(selector string) bool {
	return reIDSelector.MatchString(selector)
}

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

// ErrListIndexOutOfRange is returned where Python raises IndexError (for
// example a pseudo-class with no preceding selector).
var ErrListIndexOutOfRange = errors.New("list index out of range")

// ErrGeneratorStopIteration mirrors the RuntimeError("generator raised
// StopIteration") that Python raises (PEP 479) when parse_rule_set's bare
// next(tokens) exhausts the token stream.
var ErrGeneratorStopIteration = errors.New("generator raised StopIteration")

// tokenWhitespace is the name of the whitespace token produced by the CSS
// tokenizer.
const tokenWhitespace = "whitespace"

// ---------------------------------------------------------------------------
// Selector map
// ---------------------------------------------------------------------------

// SelectorMapEntry holds the selector type and specificity associated with a
// selector token name.
type SelectorMapEntry struct {
	Type        SelectorType
	Specificity txcsstypes.Specificity3
}

// SelectorMap maps selector token names to their selector type and specificity
// (Python's SELECTOR_MAP).
var SelectorMap = map[string]SelectorMapEntry{
	"selector":                 {Type: SelectorTypeType, Specificity: txcsstypes.Specificity3{0, 0, 1}},
	"selector_start":           {Type: SelectorTypeType, Specificity: txcsstypes.Specificity3{0, 0, 1}},
	"selector_class":           {Type: SelectorTypeClass, Specificity: txcsstypes.Specificity3{0, 1, 0}},
	"selector_start_class":     {Type: SelectorTypeClass, Specificity: txcsstypes.Specificity3{0, 1, 0}},
	"selector_id":              {Type: SelectorTypeID, Specificity: txcsstypes.Specificity3{1, 0, 0}},
	"selector_start_id":        {Type: SelectorTypeID, Specificity: txcsstypes.Specificity3{1, 0, 0}},
	"selector_universal":       {Type: SelectorTypeUniversal, Specificity: txcsstypes.Specificity3{0, 0, 0}},
	"selector_start_universal": {Type: SelectorTypeUniversal, Specificity: txcsstypes.Specificity3{0, 0, 0}},
	"nested":                   {Type: SelectorTypeNested, Specificity: txcsstypes.Specificity3{0, 0, 0}},
}

// lookupSelector looks up a selector token name, defaulting to a TYPE selector
// with zero specificity (Python's `SELECTOR_MAP.get(name, (SelectorType.TYPE,
// (0, 0, 0)))`).
func lookupSelector(tokenName string) (SelectorType, txcsstypes.Specificity3) {
	if entry, ok := SelectorMap[tokenName]; ok {
		return entry.Type, entry.Specificity
	}
	return SelectorTypeType, txcsstypes.Specificity3{0, 0, 0}
}

// ---------------------------------------------------------------------------
// Declaration builder interface
// ---------------------------------------------------------------------------

// DeclarationBuilder turns parsed declarations into styles. It is implemented
// by the StylesBuilder port of textual/css/_styles_builder.py.
type DeclarationBuilder interface {
	// AddDeclaration processes a declaration. It returns a *DeclarationError
	// when the declaration is invalid (Python raises DeclarationError) and nil
	// on success.
	AddDeclaration(declaration Declaration) *txcsserrors.DeclarationError
	// Styles returns the styles accumulated so far (Python's
	// StylesBuilder.styles attribute).
	Styles() *Styles
}

// PlaceholderDeclarationBuilder is the builder used until the StylesBuilder
// port registers via RegisterDeclarationBuilder. It accepts every declaration
// and returns empty styles.
type PlaceholderDeclarationBuilder struct {
	styles Styles
}

func (b *PlaceholderDeclarationBuilder) AddDeclaration(Declaration) *txcsserrors.DeclarationError {
	return nil
}

func (b *PlaceholderDeclarationBuilder) Styles() *Styles { return &b.styles }

var (
	DeclarationBuilderMu      sync.RWMutex
	DeclarationBuilderFactory = newPlaceholderDeclarationBuilder
)

func newPlaceholderDeclarationBuilder() DeclarationBuilder {
	return &PlaceholderDeclarationBuilder{}
}

// RegisterDeclarationBuilder sets the factory used by Parse and
// ParseDeclarations to create the declaration builder (the port of
// StylesBuilder). Passing nil restores the no-op placeholder builder.
//
// The css_styles_builder.go port should call this from an init function:
//
//	func init() { RegisterDeclarationBuilder(func() DeclarationBuilder { return NewStylesBuilder() }) }
func RegisterDeclarationBuilder(factory func() DeclarationBuilder) {
	DeclarationBuilderMu.Lock()
	defer DeclarationBuilderMu.Unlock()
	if factory == nil {
		DeclarationBuilderFactory = newPlaceholderDeclarationBuilder
		return
	}
	DeclarationBuilderFactory = factory
}

func NewDeclarationBuilder() DeclarationBuilder {
	DeclarationBuilderMu.RLock()
	defer DeclarationBuilderMu.RUnlock()
	return DeclarationBuilderFactory()
}

func cssNewBuilder(factory func() DeclarationBuilder) DeclarationBuilder {
	if factory != nil {
		return factory()
	}
	return NewDeclarationBuilder()
}

// CssErrorToken extracts the Token from a DeclarationError.Token value.
//
//nolint:revive // legacy exported name
func CssErrorToken(value any) txcsstokenizer.Token {
	switch token := value.(type) {
	case txcsstokenizer.Token:
		return token
	case *txcsstokenizer.Token:
		if token != nil {
			return *token
		}
	}
	return txcsstokenizer.Token{}
}

// ---------------------------------------------------------------------------
// Selector parsing
// ---------------------------------------------------------------------------

// ParseSelectors parses a CSS selector string into selector sets (Python's
// parse_selectors). A blank string returns an empty result.
func ParseSelectors(cssSelectors string) ([]SelectorSet, error) {
	if txcssscalar.ScalarPyStrip(cssSelectors) == "" {
		return []SelectorSet{}, nil
	}
	stream := txcsstokenizer.NewTCSSTokenStream(txcsstokenizer.DefaultTCSSState, cssSelectors, txcsstypes.CSSLocation{})
	combinator := CombinatorDescendent
	combinatorNone := false
	var selectors []Selector
	var ruleSelectors [][]Selector

selectorLoop:
	for {
		token, ok, err := stream.Next()
		if err != nil {
			var unexpected *txcsstokenizer.UnexpectedEnd
			if errors.As(err, &unexpected) {
				// Python catches UnexpectedEnd and processes the tokens
				// collected so far.
				break selectorLoop
			}
			return nil, err
		}
		if !ok {
			break selectorLoop
		}
		switch token.Name {
		case "pseudo_class":
			if len(selectors) == 0 {
				return nil, ErrListIndexOutOfRange
			}
			selectors[len(selectors)-1].AddPseudoClass(strings.TrimLeft(token.Value, ":"))
		case tokenWhitespace:
			if combinatorNone || combinator == CombinatorSame {
				combinator = CombinatorDescendent
				combinatorNone = false
			}
		case "new_selector":
			ruleSelectors = append(ruleSelectors, slices.Clone(selectors))
			selectors = nil
			combinatorNone = true
		case "declaration_set_start":
			break selectorLoop
		case "combinator_child":
			combinator = CombinatorChild
			combinatorNone = false
		default:
			selectorType, specificity := lookupSelector(token.Name)
			selectorCombinator := combinator
			if combinatorNone {
				selectorCombinator = CombinatorDescendent
			}
			selectors = append(selectors, Selector{
				Name:        strings.TrimLeft(token.Value, ".#"),
				Combinator:  selectorCombinator,
				Type:        selectorType,
				Specificity: specificity,
				Advance:     1,
			})
			combinator = CombinatorSame
			combinatorNone = false
		}
	}
	if len(selectors) > 0 {
		ruleSelectors = append(ruleSelectors, slices.Clone(selectors))
	}
	return SelectorSetFromSelectors(ruleSelectors), nil
}

// CombineSelectors combines two lists of selectors, processing any nesting
// (Python's combine_selectors inside parse_rule_set).
func CombineSelectors(selectors1, selectors2 []Selector) ([]Selector, error) {
	if len(selectors2) > 0 && selectors2[0].Type == SelectorTypeNested {
		if len(selectors1) == 0 {
			return nil, ErrListIndexOutOfRange
		}
		finalSelector := selectors1[len(selectors1)-1]
		nestedSelector := selectors2[0]
		// Python's dataclasses.replace copies every attribute, then replaces
		// pseudo_classes and specificity.
		merged := finalSelector
		merged.PseudoClasses = mergePseudoClasses(finalSelector.PseudoClasses, nestedSelector.PseudoClasses)
		merged.Specificity = finalSelector.Specificity.Add(nestedSelector.Specificity)
		combined := make([]Selector, 0, len(selectors1)+len(selectors2)-1)
		combined = append(combined, selectors1[:len(selectors1)-1]...)
		combined = append(combined, merged)
		combined = append(combined, selectors2[1:]...)
		return combined, nil
	}
	combined := make([]Selector, 0, len(selectors1)+len(selectors2))
	combined = append(combined, selectors1...)
	combined = append(combined, selectors2...)
	return combined, nil
}

// parseRuleSetSelectors consumes selector tokens up to the opening brace and
// returns the rule selectors together with the declaration set start token
// (Python's selector parsing loop inside parse_rule_set).
func parseRuleSetSelectors(
	scope string,
	tokens txcsstokenizer.TokenStream,
	token txcsstokenizer.Token,
) ([][]Selector, txcsstokenizer.Token, error) {
	combinator := CombinatorDescendent
	combinatorNone := false
	var selectors []Selector
	var ruleSelectors [][]Selector

selectorLoop:
	for {
		switch token.Name {
		case "pseudo_class":
			if len(selectors) == 0 {
				return nil, token, ErrListIndexOutOfRange
			}
			selectors[len(selectors)-1].AddPseudoClass(strings.TrimLeft(token.Value, ":"))
		case tokenWhitespace:
			if combinatorNone || combinator == CombinatorSame {
				combinator = CombinatorDescendent
				combinatorNone = false
			}
		case "new_selector":
			ruleSelectors = append(ruleSelectors, slices.Clone(selectors))
			selectors = nil
			combinatorNone = true
		case "declaration_set_start":
			break selectorLoop
		case "combinator_child":
			combinator = CombinatorChild
			combinatorNone = false
		default:
			selectorType, specificity := lookupSelector(token.Name)
			selectorCombinator := combinator
			if combinatorNone {
				selectorCombinator = CombinatorDescendent
			}
			selectors = append(selectors, Selector{
				Name:        strings.TrimLeft(token.Value, ".#"),
				Combinator:  selectorCombinator,
				Type:        selectorType,
				Specificity: specificity,
				Advance:     1,
			})
			combinator = CombinatorSame
			combinatorNone = false
		}
		nextToken, ok, err := tokens.Next()
		if err != nil {
			return nil, token, err
		}
		if !ok {
			return nil, token, ErrGeneratorStopIteration
		}
		token = nextToken
	}

	if len(selectors) > 0 {
		if scope != "" && selectors[0].Name != scope {
			scopeSelector, scopeSpecificity := lookupSelector(scope)
			scoped := Selector{
				Name:        scope,
				Combinator:  CombinatorDescendent,
				Type:        scopeSelector,
				Specificity: scopeSpecificity,
				Advance:     1,
			}
			selectors = append([]Selector{scoped}, selectors...)
		}
		ruleSelectors = append(ruleSelectors, slices.Clone(selectors))
	}
	return ruleSelectors, token, nil
}

// appendDeclarationError adds declaration to builder, collecting any error it
// reports.
func appendDeclarationError(ruleErrors []RuleError, builder DeclarationBuilder, declaration Declaration) []RuleError {
	if declarationError := builder.AddDeclaration(declaration); declarationError != nil {
		ruleErrors = append(ruleErrors, RuleError{
			Token:   CssErrorToken(declarationError.Token),
			Message: declarationError.Message,
		})
	}
	return ruleErrors
}

// mergeNestedRuleSets combines the recursively parsed nested rule sets with
// the enclosing rule selectors (Python's combine_selectors loop inside
// parse_rule_set).
func mergeNestedRuleSets(ruleSelectors [][]Selector, recursiveParse []RuleSet, tieBreaker int) ([]RuleSet, error) {
	var nestedRules []RuleSet
	for _, ruleSelector := range ruleSelectors {
		for _, ruleSet := range recursiveParse {
			selectorSets := make([]SelectorSet, 0, len(ruleSet.SelectorSet))
			for _, recursiveSelectors := range ruleSet.SelectorSet {
				combined, err := CombineSelectors(ruleSelector, recursiveSelectors.Selectors)
				if err != nil {
					return nil, err
				}
				selectorSet := NewSelectorSet(combined, txcsstypes.Specificity3{})
				selectorSet.TotalSpecificity()
				selectorSets = append(selectorSets, selectorSet)
			}
			nestedRules = append(nestedRules, RuleSet{
				SelectorSet:    selectorSets,
				Styles:         ruleSet.Styles,
				Errors:         ruleSet.Errors,
				IsDefaultRules: ruleSet.IsDefaultRules,
				TieBreaker:     ruleSet.TieBreaker + tieBreaker,
			})
		}
	}
	return nestedRules, nil
}

// parseRuleSet parses a rule set from the token stream (Python's
// parse_rule_set). It returns the rule set followed by its nested rule sets,
// in the order Python yields them.
func parseRuleSet(builderFactory func() DeclarationBuilder, scope string, tokens txcsstokenizer.TokenStream, token txcsstokenizer.Token, isDefaultRules bool, tieBreaker int) ([]RuleSet, error) {
	ruleSelectors, token, parseErr := parseRuleSetSelectors(scope, tokens, token)
	if parseErr != nil {
		return nil, parseErr
	}
	builder := cssNewBuilder(builderFactory)
	declaration := Declaration{Token: token}
	var ruleErrors []RuleError
	var nestedRules []RuleSet

declarationLoop:
	for {
		nextToken, ok, err := tokens.Next()
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrGeneratorStopIteration
		}
		token = nextToken
		name := token.Name
		if name == tokenWhitespace || name == "declaration_end" {
			continue
		}
		switch name {
		case "selector_start_id", "selector_start_class", "selector_start_universal", "selector_start", "nested":
			recursiveParse, err := parseRuleSet(builderFactory, "", tokens, token, isDefaultRules, tieBreaker)
			if err != nil {
				return nil, err
			}
			merged, err := mergeNestedRuleSets(ruleSelectors, recursiveParse, tieBreaker)
			if err != nil {
				return nil, err
			}
			nestedRules = append(nestedRules, merged...)
		case "declaration_name":
			ruleErrors = appendDeclarationError(ruleErrors, builder, declaration)
			declaration = Declaration{Token: token, Name: strings.TrimRight(token.Value, ":")}
		case "declaration_set_end":
			break declarationLoop
		default:
			declaration.Tokens = append(declaration.Tokens, token)
		}
	}

	ruleErrors = appendDeclarationError(ruleErrors, builder, declaration)

	ruleSet := RuleSet{
		SelectorSet:    SelectorSetFromSelectors(ruleSelectors),
		Styles:         builder.Styles(),
		Errors:         ruleErrors,
		IsDefaultRules: isDefaultRules,
		TieBreaker:     tieBreaker,
	}
	// Python's RuleSet._post_parse indexes selector_set.selectors[-1], which
	// raises IndexError for an empty selector list (e.g. "A,,B { color: red; }").
	// RuleSet.PostParse guards against empty selector sets instead of panicking,
	// so the error is reported here to match the Python parser.
	if cssHasEmptySelectorSet(ruleSet) {
		return nil, ErrListIndexOutOfRange
	}
	ruleSet.PostParse()
	ruleSets := make([]RuleSet, 0, 1+len(nestedRules))
	ruleSets = append(ruleSets, ruleSet)
	for index := range nestedRules {
		if cssHasEmptySelectorSet(nestedRules[index]) {
			return nil, ErrListIndexOutOfRange
		}
		nestedRules[index].PostParse()
		ruleSets = append(ruleSets, nestedRules[index])
	}
	return ruleSets, nil
}

// cssHasEmptySelectorSet reports whether any selector set of rule has no
// selectors. Python's RuleSet._post_parse indexes the last selector of every
// selector set, raising IndexError on an empty one.
func cssHasEmptySelectorSet(rule RuleSet) bool {
	for _, selectorSet := range rule.SelectorSet {
		if len(selectorSet.Selectors) == 0 {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Declarations parsing
// ---------------------------------------------------------------------------

// ParseDeclarations parses declarations and returns a Styles object
// (Python's parse_declarations).
func ParseDeclarations(css string, readFrom txcsstypes.CSSLocation) (*Styles, error) {
	stream := txcsstokenizer.NewTCSSTokenStream(&txcsstokenizer.DefaultDeclarationState.TCSSTokenizerState, css, readFrom)
	builder := NewDeclarationBuilder()

	var declaration *Declaration

declarationLoop:
	for {
		token, ok, err := stream.Next()
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		name := token.Name
		if name == tokenWhitespace || name == "declaration_end" || name == "eof" {
			continue
		}
		switch name {
		case "declaration_name":
			if declaration != nil {
				if declarationError := builder.AddDeclaration(*declaration); declarationError != nil {
					return nil, declarationError
				}
			}
			declaration = &Declaration{Token: token, Name: strings.TrimRight(token.Value, ":")}
		case "declaration_set_end":
			break declarationLoop
		default:
			if declaration != nil {
				declaration.Tokens = append(declaration.Tokens, token)
			}
		}
	}

	if declaration != nil {
		if declarationError := builder.AddDeclaration(*declaration); declarationError != nil {
			return nil, declarationError
		}
	}
	return builder.Styles(), nil
}

// ---------------------------------------------------------------------------
// Variable substitution
// ---------------------------------------------------------------------------

// cssTokenList is a mutable list of tokens, used to reproduce Python's
// aliasing of variable token lists.
type cssTokenList struct {
	tokens     []txcsstokenizer.Token
	inOrigin   bool
	originName string
}

// cssVariableScope holds CSS variables while substituting references.
//
// Python's substitute_references does `variables = css_variables.copy()`, a
// shallow copy, so the token lists inside it are shared with the caller's
// dict. When the CSS being parsed defines a variable with the same name as a
// known variable, the tokens are appended to that shared list, which both
// extends the variable's value for the rest of the substitution and mutates
// the caller's dict (whose cached token lists are reused). This type
// reproduces that behaviour.
type cssVariableScope struct {
	local  map[string]*cssTokenList
	origin map[string][]txcsstokenizer.Token
}

func newCSSVariableScope(cssVariables map[string][]txcsstokenizer.Token) *cssVariableScope {
	scope := &cssVariableScope{
		local:  make(map[string]*cssTokenList, len(cssVariables)),
		origin: cssVariables,
	}
	for name, tokens := range cssVariables {
		scope.local[name] = &cssTokenList{
			tokens:     append([]txcsstokenizer.Token(nil), tokens...),
			inOrigin:   true,
			originName: name,
		}
	}
	return scope
}

// get returns the token list for name (Python's `name in variables`).
func (s *cssVariableScope) get(name string) (*cssTokenList, bool) {
	list, ok := s.local[name]
	return list, ok
}

// setDefault returns the token list for name, creating an empty one if it does
// not exist yet (Python's variables.setdefault(name, [])).
func (s *cssVariableScope) setDefault(name string) *cssTokenList {
	if list, ok := s.local[name]; ok {
		return list
	}
	list := &cssTokenList{}
	s.local[name] = list
	return list
}

// names returns the defined variable names, sorted (Python's variables.keys()).
func (s *cssVariableScope) names() []string {
	names := make([]string, 0, len(s.local))
	for name := range s.local {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// sync propagates a mutation of a token list that also exists in the caller's
// map (Python's shared list aliasing).
func (s *cssVariableScope) sync(list *cssTokenList) {
	if list.inOrigin && s.origin != nil {
		s.origin[list.originName] = list.tokens
	}
}

func (s *cssVariableScope) appendToken(list *cssTokenList, token txcsstokenizer.Token) {
	list.tokens = append(list.tokens, token)
	s.sync(list)
}

func (s *cssVariableScope) appendTokens(list *cssTokenList, tokens []txcsstokenizer.Token) {
	list.tokens = append(list.tokens, tokens...)
	s.sync(list)
}

const (
	substituteStateMain = iota
	substituteStateVarLeadingWhitespace
	substituteStateVarValue
)

// substituteTokenStream implements Python's substitute_references generator
// as a lazy stream.
type substituteTokenStream struct {
	source    txcsstokenizer.TokenStream
	scope     *cssVariableScope
	state     int
	varHolder *cssTokenList
	current   txcsstokenizer.Token
	needFetch bool
	pending   []txcsstokenizer.Token
	done      bool
}

func NewSubstituteTokenStream(source txcsstokenizer.TokenStream, cssVariables map[string][]txcsstokenizer.Token) txcsstokenizer.TokenStream {
	return &substituteTokenStream{
		source: source,
		scope:  newCSSVariableScope(cssVariables),
		state:  substituteStateMain,
	}
}

func (s *substituteTokenStream) Next() (txcsstokenizer.Token, bool, error) {
	if len(s.pending) > 0 {
		token := s.pending[0]
		s.pending = s.pending[1:]
		return token, true, nil
	}
	for !s.done {
		var (
			token txcsstokenizer.Token
			ok    bool
			err   error
		)
		switch s.state {
		case substituteStateMain:
			token, ok, err = s.nextMain()
		case substituteStateVarLeadingWhitespace:
			token, ok, err = s.nextVarLeadingWhitespace()
		case substituteStateVarValue:
			token, ok, err = s.nextVarValue()
		}
		if err != nil {
			return txcsstokenizer.Token{}, false, err
		}
		if ok {
			return token, true, nil
		}
	}
	return txcsstokenizer.Token{}, false, nil
}

// nextMain processes the main substitution state (Python's
// substitute_references loop outside of a variable declaration).
func (s *substituteTokenStream) nextMain() (txcsstokenizer.Token, bool, error) {
	token, ok, nextErr := s.source.Next()
	if nextErr != nil {
		return txcsstokenizer.Token{}, false, nextErr
	}
	if !ok {
		s.done = true
		return txcsstokenizer.Token{}, false, nil
	}
	switch token.Name {
	case "variable_name":
		// Trim the $ and the :, i.e. "$x:" -> "x".
		name := token.Value[1 : len(token.Value)-1]
		s.varHolder = s.scope.setDefault(name)
		s.state = substituteStateVarLeadingWhitespace
		return token, true, nil
	case "variable_ref":
		expansion, err := s.expandReference(token)
		if err != nil {
			return txcsstokenizer.Token{}, false, err
		}
		if len(expansion) == 0 {
			return txcsstokenizer.Token{}, false, nil
		}
		s.pending = expansion[1:]
		return expansion[0], true, nil
	default:
		return token, true, nil
	}
}

// nextVarLeadingWhitespace processes the state entered after a variable name,
// which skips the whitespace separating the name from its value.
func (s *substituteTokenStream) nextVarLeadingWhitespace() (txcsstokenizer.Token, bool, error) {
	token, ok, err := s.source.Next()
	if err != nil {
		return txcsstokenizer.Token{}, false, err
	}
	if !ok {
		s.done = true
		return txcsstokenizer.Token{}, false, nil
	}
	if token.Name == tokenWhitespace {
		return token, true, nil
	}
	s.current = token
	s.needFetch = false
	s.state = substituteStateVarValue
	return txcsstokenizer.Token{}, false, nil
}

// nextVarValue processes the value of a variable declaration.
func (s *substituteTokenStream) nextVarValue() (txcsstokenizer.Token, bool, error) {
	if s.needFetch {
		s.needFetch = false
		token, ok, err := s.source.Next()
		if err != nil {
			return txcsstokenizer.Token{}, false, err
		}
		if !ok {
			s.done = true
			return txcsstokenizer.Token{}, false, nil
		}
		s.current = token
	}
	token := s.current
	switch token.Name {
	case tokenWhitespace:
		s.scope.appendToken(s.varHolder, token)
		s.needFetch = true
		return token, true, nil
	case "variable_value_end":
		s.state = substituteStateMain
		return token, true, nil
	case "variable_ref":
		expansion, err := s.expandVarValueReference(token)
		if err != nil {
			return txcsstokenizer.Token{}, false, err
		}
		s.needFetch = true
		if len(expansion) == 0 {
			return txcsstokenizer.Token{}, false, nil
		}
		s.pending = expansion[1:]
		return expansion[0], true, nil
	default:
		s.scope.appendToken(s.varHolder, token)
		s.needFetch = true
		return token, true, nil
	}
}

// expandVarValueReference resolves a variable reference inside a variable's
// value, extending the variable's token holder with the referenced tokens.
func (s *substituteTokenStream) expandVarValueReference(token txcsstokenizer.Token) ([]txcsstokenizer.Token, error) {
	refName := token.Value[1:]
	refHolder, ok := s.scope.get(refName)
	if !ok {
		return nil, cssUnresolvedVariableError(refName, s.scope.names(), token)
	}
	before := append([]txcsstokenizer.Token(nil), refHolder.tokens...)
	s.scope.appendTokens(s.varHolder, before)
	expandFrom := before
	if refHolder == s.varHolder {
		// Extending a list with itself doubles it in Python; the
		// reference tokens iterated below are the extended list.
		expandFrom = append([]txcsstokenizer.Token(nil), s.varHolder.tokens...)
	}
	expansion := make([]txcsstokenizer.Token, len(expandFrom))
	for index, refToken := range expandFrom {
		expansion[index] = refToken.WithReference(newReferencedBy(refName, token))
	}
	return expansion, nil
}

// newReferencedBy builds the reference information attached to tokens
// substituted for a variable reference.
func newReferencedBy(refName string, token txcsstokenizer.Token) *txcsstokenizer.ReferencedBy {
	return &txcsstokenizer.ReferencedBy{
		Name:     refName,
		Location: token.Location,
		Length:   utf8.RuneCountInString(token.Value),
		Code:     token.Code,
	}
}

// expandReference substitutes a variable reference token with the tokens of
// the referenced variable, attaching reference information.
func (s *substituteTokenStream) expandReference(token txcsstokenizer.Token) ([]txcsstokenizer.Token, error) {
	refName := token.Value[1:]
	holder, ok := s.scope.get(refName)
	if !ok {
		return nil, cssUnresolvedVariableError(refName, s.scope.names(), token)
	}
	reference := newReferencedBy(refName, token)
	expansion := make([]txcsstokenizer.Token, len(holder.tokens))
	for index, refToken := range holder.tokens {
		expansion[index] = refToken.WithReference(reference)
	}
	return expansion, nil
}

// cssUnresolvedVariableError builds the error raised for a reference to an
// undefined CSS variable (Python's _unresolved).
func cssUnresolvedVariableError(variableName string, variables []string, token txcsstokenizer.Token) *txcsserrors.UnresolvedVariableError {
	message := "reference to undefined variable '$" + variableName + "'"
	if suggested := txcsstokenizer.CssGetSuggestion(variableName, variables); suggested != "" {
		message += "; did you mean '$" + suggested + "'?"
	}
	return txcsserrors.NewUnresolvedVariableError(token.ReadFrom, token.Code, token.Start(), message, token.End())
}

// SubstituteReferences replaces variable references with values by
// substituting variable reference tokens with the tokens representing their
// values (Python's substitute_references).
//
// cssVariables are the known CSS variables (the tokenized values of
// variables); it may be omitted for no predefined variables. On error the
// tokens produced so far are returned along with the error.
func SubstituteReferences(tokens []txcsstokenizer.Token, cssVariables ...map[string][]txcsstokenizer.Token) ([]txcsstokenizer.Token, error) {
	var variables map[string][]txcsstokenizer.Token
	if len(cssVariables) > 0 {
		variables = cssVariables[0]
	}
	stream := NewSubstituteTokenStream(txcsstokenizer.NewSliceTokenStream(tokens), variables)
	var substituted []txcsstokenizer.Token
	for {
		token, ok, err := stream.Next()
		if err != nil {
			return substituted, err
		}
		if !ok {
			break
		}
		substituted = append(substituted, token)
	}
	return substituted, nil
}

// ---------------------------------------------------------------------------
// Parse
// ---------------------------------------------------------------------------

type parseConfig struct {
	variables      map[string]string
	variableTokens map[string][]txcsstokenizer.Token
	isDefaultRules bool
	tieBreaker     int
	builderFactory func() DeclarationBuilder
}

// ParseOption configures Parse (the Go equivalent of the keyword arguments of
// Python's parse function).
type ParseOption func(*parseConfig)

// WithVariables sets substitution variables (name -> CSS value string).
func WithVariables(variables map[string]string) ParseOption {
	return func(config *parseConfig) { config.variables = variables }
}

// WithVariableTokens sets pre-tokenized substitution variables
// (name -> tokens), as produced by TokenizeValues.
func WithVariableTokens(variableTokens map[string][]txcsstokenizer.Token) ParseOption {
	return func(config *parseConfig) { config.variableTokens = variableTokens }
}

// WithIsDefaultRules marks the parsed rules as default (widget level) rules.
func WithIsDefaultRules(isDefaultRules bool) ParseOption {
	return func(config *parseConfig) { config.isDefaultRules = isDefaultRules }
}

// WithTieBreaker sets the specificity tie breaker for the parsed rules.
func WithTieBreaker(tieBreaker int) ParseOption {
	return func(config *parseConfig) { config.tieBreaker = tieBreaker }
}

// WithDeclarationBuilder overrides the declaration builder factory used while
// parsing (defaults to the registered StylesBuilder factory).
func WithDeclarationBuilder(factory func() DeclarationBuilder) ParseOption {
	return func(config *parseConfig) { config.builderFactory = factory }
}

// Parse parses CSS by tokenizing it, performing variable substitution, and
// generating rule sets from it (Python's parse).
//
// scope is a CSS type name used to scope the rules ("" for global scope).
// readFrom is the source location of the CSS.
//
// Errors are *TokenError, *UnexpectedEnd or *UnresolvedVariableError values.
func Parse(scope, css string, readFrom txcsstypes.CSSLocation, options ...ParseOption) ([]RuleSet, error) {
	config := parseConfig{}
	for _, option := range options {
		option(&config)
	}

	// Upstream (parse.py) tokenizes `variables` into reference_tokens and then
	// merges variable_tokens, but passes the original `variable_tokens`
	// argument to substitute_references. The tokenization of `variables` is
	// kept here because it may raise a TokenError, as it does in Python.
	if config.variables != nil {
		if _, err := txcsstokenizer.TokenizeValues(config.variables); err != nil {
			return nil, err
		}
	}

	stream := NewSubstituteTokenStream(
		txcsstokenizer.NewTCSSTokenStream(txcsstokenizer.DefaultTCSSState, css, readFrom),
		config.variableTokens,
	)

	var rules []RuleSet
	for {
		token, ok, err := stream.Next()
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		if strings.HasPrefix(token.Name, "selector_start") {
			ruleSets, err := parseRuleSet(config.builderFactory, scope, stream, token, config.isDefaultRules, config.tieBreaker)
			if err != nil {
				return nil, err
			}
			rules = append(rules, ruleSets...)
		}
	}
	return rules, nil
}

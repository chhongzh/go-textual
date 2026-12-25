package css

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	richcells "github.com/chhongzh/go-rich/cells"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcssconstants "github.com/chhongzh/go-textualize/css/constants"
	txcsserrors "github.com/chhongzh/go-textualize/css/errors"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

func init() {
	RegisterDeclarationBuilder(func() DeclarationBuilder { return NewStylesBuilder() })
}

// StylesBuilder takes tokens parsed from CSS and converts them to the
// appropriate internal types (Python's StylesBuilder).
type StylesBuilder struct {
	StylesValue *Styles
}

// NewStylesBuilder creates a StylesBuilder with an empty Styles object.
func NewStylesBuilder() *StylesBuilder {
	return &StylesBuilder{StylesValue: NewStyles()}
}

// Styles returns the styles accumulated so far (Python's StylesBuilder.styles).
func (b *StylesBuilder) Styles() *Styles {
	if b.StylesValue == nil {
		b.StylesValue = NewStyles()
	}
	return b.StylesValue
}

// stylesBuilderProcessor is the signature of every declaration handler.
// Handlers return a *DeclarationError for declaration errors; other errors
// (such as ScalarParseError) are wrapped by AddDeclaration exactly as Python's
// add_declaration wraps unexpected exceptions.
type stylesBuilderProcessor func(b *StylesBuilder, name string, tokens []txcsstokenizer.Token) error

var stylesBuilderProcessors = map[string]stylesBuilderProcessor{
	"display":                     (*StylesBuilder).processDisplay,
	"box_sizing":                  (*StylesBuilder).ProcessBoxSizing,
	cssWidth:                      (*StylesBuilder).processWidth,
	"height":                      (*StylesBuilder).processHeight,
	"min_width":                   (*StylesBuilder).processMinWidth,
	"min_height":                  (*StylesBuilder).processMinHeight,
	"max_width":                   (*StylesBuilder).processMaxWidth,
	"max_height":                  (*StylesBuilder).processMaxHeight,
	"overflow":                    (*StylesBuilder).processOverflow,
	"overflow_x":                  (*StylesBuilder).processOverflowX,
	"overflow_y":                  (*StylesBuilder).ProcessOverflowY,
	"visibility":                  (*StylesBuilder).processVisibility,
	"text_wrap":                   (*StylesBuilder).processTextWrap,
	"text_overflow":               (*StylesBuilder).processTextOverflow,
	"opacity":                     (*StylesBuilder).ProcessFractional,
	"text_opacity":                (*StylesBuilder).ProcessFractional,
	"padding":                     (*StylesBuilder).ProcessSpace,
	"margin":                      (*StylesBuilder).ProcessSpace,
	"margin_top":                  (*StylesBuilder).ProcessSpacePartial,
	"margin_right":                (*StylesBuilder).ProcessSpacePartial,
	"margin_bottom":               (*StylesBuilder).ProcessSpacePartial,
	"margin_left":                 (*StylesBuilder).ProcessSpacePartial,
	"padding_top":                 (*StylesBuilder).ProcessSpacePartial,
	"padding_right":               (*StylesBuilder).ProcessSpacePartial,
	"padding_bottom":              (*StylesBuilder).ProcessSpacePartial,
	"padding_left":                (*StylesBuilder).ProcessSpacePartial,
	"border":                      (*StylesBuilder).processBorder,
	"border_top":                  (*StylesBuilder).processBorderTop,
	"border_right":                (*StylesBuilder).processBorderRight,
	"border_bottom":               (*StylesBuilder).processBorderBottom,
	"border_left":                 (*StylesBuilder).processBorderLeft,
	"outline":                     (*StylesBuilder).ProcessOutline,
	"outline_top":                 (*StylesBuilder).processOutlineTop,
	"outline_right":               (*StylesBuilder).processOutlineRight,
	"outline_bottom":              (*StylesBuilder).processOutlineBottom,
	"outline_left":                (*StylesBuilder).processOutlineLeft,
	cssKeyline:                    (*StylesBuilder).ProcessKeyline,
	cssOffset:                     (*StylesBuilder).ProcessOffset,
	"offset_x":                    (*StylesBuilder).ProcessOffsetX,
	"offset_y":                    (*StylesBuilder).ProcessOffsetY,
	"position":                    (*StylesBuilder).ProcessPosition,
	cssLayout:                     (*StylesBuilder).ProcessLayout,
	cssColor:                      (*StylesBuilder).ProcessColor,
	"tint":                        (*StylesBuilder).ProcessColor,
	"background":                  (*StylesBuilder).ProcessColor,
	"background_tint":             (*StylesBuilder).ProcessColor,
	"scrollbar_color":             (*StylesBuilder).ProcessColor,
	"scrollbar_color_hover":       (*StylesBuilder).ProcessColor,
	"scrollbar_color_active":      (*StylesBuilder).ProcessColor,
	"scrollbar_corner_color":      (*StylesBuilder).ProcessColor,
	"scrollbar_background":        (*StylesBuilder).ProcessColor,
	"scrollbar_background_hover":  (*StylesBuilder).ProcessColor,
	"scrollbar_background_active": (*StylesBuilder).ProcessColor,
	"scrollbar_visibility":        (*StylesBuilder).processScrollbarVisibility,
	"link_color":                  (*StylesBuilder).ProcessColor,
	"link_background":             (*StylesBuilder).ProcessColor,
	"link_color_hover":            (*StylesBuilder).ProcessColor,
	"link_background_hover":       (*StylesBuilder).ProcessColor,
	"border_title_color":          (*StylesBuilder).ProcessColor,
	"border_title_background":     (*StylesBuilder).ProcessColor,
	"border_subtitle_color":       (*StylesBuilder).ProcessColor,
	"border_subtitle_background":  (*StylesBuilder).ProcessColor,
	"text_style":                  (*StylesBuilder).processTextStyle,
	"link_style":                  (*StylesBuilder).processTextStyle,
	"link_style_hover":            (*StylesBuilder).processTextStyle,
	"border_title_style":          (*StylesBuilder).processTextStyle,
	"border_subtitle_style":       (*StylesBuilder).processTextStyle,
	"text_align":                  (*StylesBuilder).ProcessTextAlign,
	"dock":                        (*StylesBuilder).ProcessDock,
	"split":                       (*StylesBuilder).ProcessSplit,
	"layer":                       (*StylesBuilder).ProcessLayer,
	"layers":                      (*StylesBuilder).processLayers,
	"transition":                  (*StylesBuilder).ProcessTransition,
	"align":                       (*StylesBuilder).ProcessAlign,
	"align_horizontal":            (*StylesBuilder).processAlignHorizontal,
	"align_vertical":              (*StylesBuilder).processAlignVertical,
	"content_align":               (*StylesBuilder).ProcessAlign,
	"content_align_horizontal":    (*StylesBuilder).processAlignHorizontal,
	"content_align_vertical":      (*StylesBuilder).processAlignVertical,
	"border_title_align":          (*StylesBuilder).processAlignHorizontal,
	"border_subtitle_align":       (*StylesBuilder).processAlignHorizontal,
	"scrollbar_gutter":            (*StylesBuilder).processScrollbarGutter,
	"scrollbar_size":              (*StylesBuilder).ProcessScrollbarSize,
	"scrollbar_size_vertical":     (*StylesBuilder).ProcessScrollbarSizeVertical,
	"scrollbar_size_horizontal":   (*StylesBuilder).processScrollbarSizeHorizontal,
	"grid_rows":                   (*StylesBuilder).ProcessGridRowsOrColumns,
	"grid_columns":                (*StylesBuilder).ProcessGridRowsOrColumns,
	"grid_gutter_horizontal":      (*StylesBuilder).ProcessInteger,
	"grid_gutter_vertical":        (*StylesBuilder).ProcessInteger,
	"column_span":                 (*StylesBuilder).ProcessInteger,
	"row_span":                    (*StylesBuilder).ProcessInteger,
	"grid_size_columns":           (*StylesBuilder).ProcessInteger,
	"grid_size_rows":              (*StylesBuilder).ProcessInteger,
	"line_pad":                    (*StylesBuilder).ProcessInteger,
	"grid_gutter":                 (*StylesBuilder).ProcessGridGutter,
	"grid_size":                   (*StylesBuilder).ProcessGridSize,
	"overlay":                     (*StylesBuilder).processOverlay,
	"constrain":                   (*StylesBuilder).ProcessConstrain,
	"constrain_x":                 (*StylesBuilder).processConstrainX,
	"constrain_y":                 (*StylesBuilder).processConstrainY,
	"hatch":                       (*StylesBuilder).ProcessHatch,
	"expand":                      (*StylesBuilder).ProcessExpand,
	"pointer":                     (*StylesBuilder).processPointer,
}

// stylesBuilderProcessableNames is the sorted list of processable rule names,
// equivalent to `[attr[8:] for attr in dir(self) if attr.startswith("process_")]`.
var stylesBuilderProcessableNames = func() []string {
	names := make([]string, 0, len(stylesBuilderProcessors))
	for name := range stylesBuilderProcessors {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}()

func (b *StylesBuilder) EnsureStyles() *Styles {
	if b.StylesValue == nil {
		b.StylesValue = NewStyles()
	}
	return b.StylesValue
}

// setRule stores a rule directly, matching Python's
// `self.styles._rules[name] = value` assignments (preserving insertion order).
func (b *StylesBuilder) SetRule(name string, value any) {
	styles := b.EnsureStyles()
	styles.mu.Lock()
	defer styles.mu.Unlock()
	if styles.Rules == nil {
		styles.Rules = make(RulesMap)
	}
	if _, exists := styles.Rules[name]; !exists {
		styles.AppendRuleOrder(name)
	}
	styles.Rules[name] = value
}

// markImportant adds a rule name to the styles' important set.
func (b *StylesBuilder) MarkImportant(name string) {
	styles := b.EnsureStyles()
	styles.mu.Lock()
	defer styles.mu.Unlock()
	if styles.Important == nil {
		styles.Important = make(map[string]struct{})
	}
	styles.Important[name] = struct{}{}
}

// declarationError builds a DeclarationError (Python's StylesBuilder.error).
func declarationError(name string, token txcsstokenizer.Token, message any) *txcsserrors.DeclarationError {
	return txcsserrors.NewDeclarationError(name, token, message)
}

// AddDeclaration processes a declaration and records its style rules
// (Python's StylesBuilder.add_declaration).
func (b *StylesBuilder) AddDeclaration(declaration Declaration) *txcsserrors.DeclarationError {
	if declaration.Name == "" {
		return nil
	}
	ruleName := strings.ReplaceAll(declaration.Name, "-", "_")

	if len(declaration.Tokens) == 0 {
		return declarationError(
			ruleName,
			declaration.Token,
			"Missing property value for '"+declaration.Name+":'",
		)
	}

	processMethod, ok := stylesBuilderProcessors[ruleName]
	if !ok {
		suggestedPropertyName := b.getSuggestedPropertyNameForRule(declaration.Name)
		return declarationError(
			declaration.Name,
			declaration.Token,
			PropertyInvalidValueHelpText(
				declaration.Name,
				StylingContextCSS,
				WithSuggestedPropertyName(suggestedPropertyName),
			),
		)
	}

	tokens := declaration.Tokens

	if len(tokens) > 0 && tokens[len(tokens)-1].Name == "important" {
		tokens = tokens[:len(tokens)-1]
		b.MarkImportant(ruleName)
	}

	if len(tokens) == 0 {
		// Python evaluates tokens[0] and raises IndexError (e.g. for
		// "overflow: !important;"). Report it as a declaration error rather
		// than panicking.
		return declarationError(declaration.Name, declaration.Token, ErrListIndexOutOfRange.Error())
	}

	if tokens[0].Name == cssToken && tokens[0].Value == "initial" {
		b.SetRule(ruleName, nil)
		return nil
	}

	if err := processMethod(b, declaration.Name, tokens); err != nil {
		var declErr *txcsserrors.DeclarationError
		if errors.As(err, &declErr) {
			return declErr
		}
		// Python catches unexpected exceptions and re-raises them as
		// DeclarationError(declaration.name, declaration.token, str(error)).
		return declarationError(declaration.Name, declaration.Token, err.Error())
	}
	return nil
}

// processEnumMultiple is generic code to process a declaration with up to two
// enumerations, like `overflow: auto auto` (Python's _process_enum_multiple).
func (b *StylesBuilder) ProcessEnumMultiple(name string, tokens []txcsstokenizer.Token, validValues map[string]struct{}, count int) ([]string, error) {
	if len(tokens) == 0 {
		return nil, ErrListIndexOutOfRange
	}
	if len(tokens) > count {
		return nil, declarationError(name, tokens[0], fmt.Sprintf("expected 1 to %d tokens here", count))
	}
	results := make([]string, 0, len(tokens))
	for _, token := range tokens {
		if token.Name != cssToken {
			return nil, declarationError(
				name,
				token,
				fmt.Sprintf("invalid token %s; expected %s", txcssscalar.ScalarPyReprString(token.Value), txcsstokenizer.FriendlyList(mapKeys(validValues))),
			)
		}
		results = append(results, token.Value)
	}
	shortResults := append([]string(nil), results...)
	for len(results) < count {
		results = append(results, shortResults...)
	}
	if len(results) > count {
		results = results[:count]
	}
	return results, nil
}

// processEnum processes a declaration that expects an enum (Python's
// _process_enum).
func (b *StylesBuilder) ProcessEnum(name string, tokens []txcsstokenizer.Token, validValues map[string]struct{}) (string, error) {
	if len(tokens) != 1 {
		if len(tokens) == 0 {
			return "", ErrListIndexOutOfRange
		}
		return "", declarationError(name, tokens[0], StringEnumHelpText(name, mapKeys(validValues), StylingContextCSS))
	}
	token := tokens[0]
	if token.Name != cssToken {
		return "", declarationError(name, token, StringEnumHelpText(name, mapKeys(validValues), StylingContextCSS))
	}
	if _, valid := validValues[token.Value]; !valid {
		return "", declarationError(name, token, StringEnumHelpText(name, mapKeys(validValues), StylingContextCSS))
	}
	return token.Value, nil
}

func (b *StylesBuilder) processDisplay(_ string, tokens []txcsstokenizer.Token) error {
	for _, token := range tokens {
		if token.Name == cssToken {
			value := strings.ToLower(token.Value)
			if _, valid := txcssconstants.ValidDisplay[value]; valid {
				b.SetRule("display", value)
			} else {
				return declarationError(token.Name, token, StringEnumHelpText("display", mapKeys(txcssconstants.ValidDisplay), StylingContextCSS))
			}
		} else {
			return declarationError(token.Name, token, StringEnumHelpText("display", mapKeys(txcssconstants.ValidDisplay), StylingContextCSS))
		}
	}
	return nil
}

func (b *StylesBuilder) ProcessBoxSizing(_ string, tokens []txcsstokenizer.Token) error {
	for _, token := range tokens {
		if token.Name == cssToken {
			value := strings.ToLower(token.Value)
			if _, valid := txcssconstants.ValidBoxSizing[value]; valid {
				b.SetRule("box_sizing", value)
			} else {
				return declarationError(token.Name, token, StringEnumHelpText("box-sizing", mapKeys(txcssconstants.ValidBoxSizing), StylingContextCSS))
			}
		} else {
			return declarationError(token.Name, token, StringEnumHelpText("box-sizing", mapKeys(txcssconstants.ValidBoxSizing), StylingContextCSS))
		}
	}
	return nil
}

func (b *StylesBuilder) ProcessScalar(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return nil
	}
	scalarError := func() error {
		return declarationError(name, tokens[0], ScalarHelpText(name, StylingContextCSS))
	}
	if len(tokens) == 1 {
		scalar, err := txcssscalar.ParseScalar(tokens[0].Value)
		if err != nil {
			var parseError *txcssscalar.ScalarParseError
			if errors.As(err, &parseError) {
				return scalarError()
			}
			return err
		}
		b.SetRule(strings.ReplaceAll(name, "-", "_"), scalar)
		return nil
	}
	return scalarError()
}

func (b *StylesBuilder) processWidth(name string, tokens []txcsstokenizer.Token) error {
	return b.ProcessScalar(name, tokens)
}

func (b *StylesBuilder) processHeight(name string, tokens []txcsstokenizer.Token) error {
	return b.ProcessScalar(name, tokens)
}

func (b *StylesBuilder) processMinWidth(name string, tokens []txcsstokenizer.Token) error {
	return b.ProcessScalar(name, tokens)
}

func (b *StylesBuilder) processMinHeight(name string, tokens []txcsstokenizer.Token) error {
	return b.ProcessScalar(name, tokens)
}

func (b *StylesBuilder) processMaxWidth(name string, tokens []txcsstokenizer.Token) error {
	return b.ProcessScalar(name, tokens)
}

func (b *StylesBuilder) processMaxHeight(name string, tokens []txcsstokenizer.Token) error {
	return b.ProcessScalar(name, tokens)
}

func (b *StylesBuilder) processOverflow(name string, tokens []txcsstokenizer.Token) error {
	values, err := b.ProcessEnumMultiple(name, tokens, txcssconstants.ValidOverflow, 2)
	if err != nil {
		return err
	}
	b.SetRule("overflow_x", values[0])
	b.SetRule("overflow_y", values[1])
	b.distributeImportance("overflow", "x", "y")
	return nil
}

func (b *StylesBuilder) processOverflowX(name string, tokens []txcsstokenizer.Token) error {
	value, err := b.ProcessEnum(name, tokens, txcssconstants.ValidOverflow)
	if err != nil {
		return err
	}
	b.SetRule("overflow_x", value)
	return nil
}

func (b *StylesBuilder) ProcessOverflowY(name string, tokens []txcsstokenizer.Token) error {
	value, err := b.ProcessEnum(name, tokens, txcssconstants.ValidOverflow)
	if err != nil {
		return err
	}
	b.SetRule("overflow_y", value)
	return nil
}

func (b *StylesBuilder) processVisibility(_ string, tokens []txcsstokenizer.Token) error {
	for _, token := range tokens {
		if token.Name == cssToken {
			value := strings.ToLower(token.Value)
			if _, valid := txcssconstants.ValidVisibility[value]; valid {
				b.SetRule("visibility", value)
			} else {
				return declarationError(token.Name, token, StringEnumHelpText("visibility", mapKeys(txcssconstants.ValidVisibility), StylingContextCSS))
			}
		}
		// Note: upstream computes the help text for non-token tokens but does
		// not raise an error, so they are ignored.
	}
	return nil
}

func (b *StylesBuilder) processTextWrap(_ string, tokens []txcsstokenizer.Token) error {
	for _, token := range tokens {
		if token.Name == cssToken {
			value := strings.ToLower(token.Value)
			if _, valid := txcssconstants.ValidTextWrap[value]; valid {
				b.SetRule("text_wrap", value)
			} else {
				return declarationError(token.Name, token, StringEnumHelpText("text-wrap", mapKeys(txcssconstants.ValidTextWrap), StylingContextCSS))
			}
		}
	}
	return nil
}

func (b *StylesBuilder) processTextOverflow(_ string, tokens []txcsstokenizer.Token) error {
	for _, token := range tokens {
		if token.Name == cssToken {
			value := strings.ToLower(token.Value)
			if _, valid := txcssconstants.ValidTextOverflow[value]; valid {
				b.SetRule("text_overflow", value)
			} else {
				return declarationError(token.Name, token, StringEnumHelpText("text-overflow", mapKeys(txcssconstants.ValidTextOverflow), StylingContextCSS))
			}
		}
	}
	return nil
}

// processFractional handles opacity and text-opacity (Python's
// _process_fractional).
func (b *StylesBuilder) ProcessFractional(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return nil
	}
	token := tokens[0]
	failed := false
	if len(tokens) != 1 {
		failed = true
	} else {
		ruleName := strings.ReplaceAll(name, "-", "_")
		switch {
		case token.Name == cssScalar && strings.HasSuffix(token.Value, "%"):
			value, err := txcssscalar.PercentageStringToFloat(token.Value)
			if err != nil {
				failed = true
			} else {
				b.EnsureStyles().SetRule(ruleName, value)
			}
		case token.Name == cssNumber:
			value, err := txcssscalar.ScalarParsePyFloat(token.Value)
			if err != nil {
				failed = true
			} else {
				b.EnsureStyles().SetRule(ruleName, txgeom.Clamp(value, 0.0, 1.0))
			}
		default:
			failed = true
		}
	}
	if failed {
		return declarationError(name, token, FractionalPropertyHelpText(name, StylingContextCSS))
	}
	return nil
}

// distributeImportance distributes importance amongst all aspects of a style
// (Python's _distribute_importance).
func (b *StylesBuilder) distributeImportance(prefix string, suffixes ...string) {
	styles := b.EnsureStyles()
	styles.mu.Lock()
	defer styles.mu.Unlock()
	if _, important := styles.Important[prefix]; !important {
		return
	}
	delete(styles.Important, prefix)
	for _, suffix := range suffixes {
		styles.Important[prefix+"_"+suffix] = struct{}{}
	}
}

// processSpace handles padding and margin (Python's _process_space).
func (b *StylesBuilder) ProcessSpace(name string, tokens []txcsstokenizer.Token) error {
	space := make([]int, 0, len(tokens))
	for _, token := range tokens {
		if token.Name == cssNumber {
			value, err := StylesBuilderPyInt(token.Value)
			if err != nil {
				return declarationError(name, token, SpacingInvalidValueHelpText(name, StylingContextCSS))
			}
			space = append(space, value)
		} else {
			return declarationError(name, token, SpacingInvalidValueHelpText(name, StylingContextCSS))
		}
	}
	if len(space) != 1 && len(space) != 2 && len(space) != 4 {
		if len(tokens) == 0 {
			return ErrListIndexOutOfRange
		}
		return declarationError(
			name,
			tokens[0],
			SpacingWrongNumberOfValuesHelpText(name, len(space), StylingContextCSS),
		)
	}
	spacing, err := txgeom.SpacingUnpack(space...)
	if err != nil {
		return err
	}
	b.SetRule(name, spacing)
	return nil
}

// processSpacePartial handles granular margin / padding declarations
// (Python's _process_space_partial).
func (b *StylesBuilder) ProcessSpacePartial(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) != 1 {
		if len(tokens) == 0 {
			return ErrListIndexOutOfRange
		}
		return declarationError(name, tokens[0], SpacingInvalidValueHelpText(name, StylingContextCSS))
	}
	token := tokens[0]
	if token.Name != cssNumber {
		return declarationError(name, token, SpacingInvalidValueHelpText(name, StylingContextCSS))
	}
	space, err := StylesBuilderPyInt(token.Value)
	if err != nil {
		return err
	}

	underscored := strings.ReplaceAll(name, "-", "_")
	styleName := underscored
	edge := ""
	if index := strings.IndexByte(underscored, '_'); index >= 0 {
		styleName = underscored[:index]
		edge = underscored[index+1:]
	}

	current := txgeom.Spacing{}
	builderStyles := b.EnsureStyles()
	builderStyles.mu.RLock()
	raw, exists := builderStyles.Rules[styleName]
	builderStyles.mu.RUnlock()
	if exists {
		switch value := raw.(type) {
		case txgeom.Spacing:
			current = value
		case *txgeom.Spacing:
			if value == nil {
				return fmt.Errorf("'NoneType' object is not iterable")
			}
			current = *value
		case nil:
			return fmt.Errorf("'NoneType' object is not iterable")
		default:
			return fmt.Errorf("%s object is not iterable", StylePyTypeName(raw))
		}
	}
	switch edge {
	case "top":
		current.Top = space
	case cssRight:
		current.Right = space
	case cssBottom:
		current.Bottom = space
	case cssLeft:
		current.Left = space
	default:
		return fmt.Errorf("%s", txcssscalar.ScalarPyReprString(edge))
	}
	b.SetRule(styleName, current)
	return nil
}

// parseBorder parses a border or outline value (Python's _parse_border).
func (b *StylesBuilder) ParseBorder(name string, tokens []txcsstokenizer.Token) (txcsstypes.EdgeStyle, error) {
	borderType := "solid"
	borderColor := txcolor.NewColor(0, 255, 0)
	var borderAlpha *float64

	borderValueError := func(token txcsstokenizer.Token) error {
		return declarationError(name, token, BorderPropertyHelpText(name, StylingContextCSS))
	}

	for _, token := range tokens {
		switch token.Name {
		case cssToken:
			if _, valid := txcssconstants.ValidBorder[token.Value]; valid {
				borderType = token.Value
			} else {
				color, err := txcolor.ParseColor(token.Value)
				if err != nil {
					return txcsstypes.EdgeStyle{}, borderValueError(token)
				}
				borderColor = color
			}
		case cssColor:
			color, err := txcolor.ParseColor(token.Value)
			if err != nil {
				return txcsstypes.EdgeStyle{}, borderValueError(token)
			}
			borderColor = color
		case cssScalar:
			alphaScalar, err := txcssscalar.ParseScalar(token.Value)
			if err != nil {
				return txcsstypes.EdgeStyle{}, err
			}
			if alphaScalar.Unit != txcssscalar.UnitPercent {
				return txcsstypes.EdgeStyle{}, declarationError(name, token, "alpha must be given as a percentage.")
			}
			alpha := alphaScalar.Value / 100.0
			borderAlpha = &alpha
		default:
			return txcsstypes.EdgeStyle{}, borderValueError(token)
		}
	}

	if borderAlpha != nil {
		borderColor = borderColor.MultiplyAlpha(*borderAlpha)
	}
	return txcsstypes.EdgeStyle{Edge: styleNormalizeEdgeType(txcsstypes.EdgeType(borderType)), Color: borderColor}, nil
}

func (b *StylesBuilder) processBorderEdge(edge, name string, tokens []txcsstokenizer.Token) error {
	border, err := b.ParseBorder(name, tokens)
	if err != nil {
		return err
	}
	b.SetRule("border_"+edge, border)
	return nil
}

func (b *StylesBuilder) processBorder(name string, tokens []txcsstokenizer.Token) error {
	border, err := b.ParseBorder(name, tokens)
	if err != nil {
		return err
	}
	b.SetRule("border_top", border)
	b.SetRule("border_right", border)
	b.SetRule("border_bottom", border)
	b.SetRule("border_left", border)
	b.distributeImportance("border", "top", cssLeft, cssBottom, cssRight)
	return nil
}

func (b *StylesBuilder) processBorderTop(name string, tokens []txcsstokenizer.Token) error {
	return b.processBorderEdge("top", name, tokens)
}

func (b *StylesBuilder) processBorderRight(name string, tokens []txcsstokenizer.Token) error {
	return b.processBorderEdge(cssRight, name, tokens)
}

func (b *StylesBuilder) processBorderBottom(name string, tokens []txcsstokenizer.Token) error {
	return b.processBorderEdge(cssBottom, name, tokens)
}

func (b *StylesBuilder) processBorderLeft(name string, tokens []txcsstokenizer.Token) error {
	return b.processBorderEdge(cssLeft, name, tokens)
}

func (b *StylesBuilder) ProcessOutlineEdge(edge, name string, tokens []txcsstokenizer.Token) error {
	border, err := b.ParseBorder(name, tokens)
	if err != nil {
		return err
	}
	b.SetRule("outline_"+edge, border)
	return nil
}

func (b *StylesBuilder) ProcessOutline(name string, tokens []txcsstokenizer.Token) error {
	border, err := b.ParseBorder(name, tokens)
	if err != nil {
		return err
	}
	b.SetRule("outline_top", border)
	b.SetRule("outline_right", border)
	b.SetRule("outline_bottom", border)
	b.SetRule("outline_left", border)
	b.distributeImportance("outline", "top", cssLeft, cssBottom, cssRight)
	return nil
}

func (b *StylesBuilder) processOutlineTop(name string, tokens []txcsstokenizer.Token) error {
	return b.ProcessOutlineEdge("top", name, tokens)
}

func (b *StylesBuilder) processOutlineRight(name string, tokens []txcsstokenizer.Token) error {
	return b.ProcessOutlineEdge(cssRight, name, tokens)
}

func (b *StylesBuilder) processOutlineBottom(name string, tokens []txcsstokenizer.Token) error {
	return b.ProcessOutlineEdge(cssBottom, name, tokens)
}

func (b *StylesBuilder) processOutlineLeft(name string, tokens []txcsstokenizer.Token) error {
	return b.ProcessOutlineEdge(cssLeft, name, tokens)
}

func (b *StylesBuilder) ProcessKeyline(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return nil
	}
	if len(tokens) > 3 {
		return declarationError(name, tokens[0], KeylineHelpText())
	}
	keylineStyle := cssNone
	keylineColor, err := txcolor.ParseColor("green")
	if err != nil {
		keylineColor = txcolor.NewColor(0, 128, 0)
	}
	keylineAlpha := 1.0
	for _, token := range tokens {
		switch token.Name {
		case cssColor:
			color, err := txcolor.ParseColor(token.Value)
			if err != nil {
				return declarationError(
					name,
					token,
					ColorPropertyHelpText(
						name,
						StylingContextCSS,
						WithColorPropertyError(err),
						WithColorPropertyValue(token.Value),
					),
				)
			}
			keylineColor = color
		case cssToken:
			color, err := txcolor.ParseColor(token.Value)
			if err == nil {
				keylineColor = color
			} else {
				keylineStyle = token.Value
				if _, valid := txcssconstants.ValidKeyline[keylineStyle]; !valid {
					return declarationError(name, token, KeylineHelpText())
				}
			}
		case cssScalar:
			alphaScalar, err := txcssscalar.ParseScalar(token.Value)
			if err != nil {
				return err
			}
			if alphaScalar.Unit != txcssscalar.UnitPercent {
				return declarationError(name, token, "alpha must be given as a percentage.")
			}
			keylineAlpha = alphaScalar.Value / 100.0
		}
	}
	b.SetRule(cssKeyline, txcsstypes.EdgeStyle{Edge: txcsstypes.EdgeType(keylineStyle), Color: keylineColor.MultiplyAlpha(keylineAlpha)})
	return nil
}

func (b *StylesBuilder) ProcessOffset(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return nil
	}
	offsetError := func(token txcsstokenizer.Token) error {
		return declarationError(name, token, OffsetPropertyHelpText(StylingContextCSS))
	}
	if len(tokens) != 2 {
		return offsetError(tokens[0])
	}
	token1, token2 := tokens[0], tokens[1]
	if token1.Name != cssScalar && token1.Name != cssNumber {
		return offsetError(token1)
	}
	if token2.Name != cssScalar && token2.Name != cssNumber {
		return offsetError(token2)
	}
	scalarX, err := txcssscalar.ParseScalar(token1.Value, txcssscalar.UnitWidth)
	if err != nil {
		return err
	}
	scalarY, err := txcssscalar.ParseScalar(token2.Value, txcssscalar.UnitHeight)
	if err != nil {
		return err
	}
	b.SetRule(cssOffset, txcssscalar.NewScalarOffset(scalarX, scalarY))
	return nil
}

func (b *StylesBuilder) ProcessOffsetX(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return nil
	}
	if len(tokens) != 1 {
		return declarationError(name, tokens[0], OffsetSingleAxisHelpText(name))
	}
	token := tokens[0]
	if token.Name != cssScalar && token.Name != cssNumber {
		return declarationError(name, token, OffsetSingleAxisHelpText(name))
	}
	x, err := txcssscalar.ParseScalar(token.Value, txcssscalar.UnitWidth)
	if err != nil {
		return err
	}
	y := b.EnsureStyles().Offset().Y
	b.SetRule(cssOffset, txcssscalar.NewScalarOffset(x, y))
	return nil
}

func (b *StylesBuilder) ProcessOffsetY(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return nil
	}
	if len(tokens) != 1 {
		return declarationError(name, tokens[0], OffsetSingleAxisHelpText(name))
	}
	token := tokens[0]
	if token.Name != cssScalar && token.Name != cssNumber {
		return declarationError(name, token, OffsetSingleAxisHelpText(name))
	}
	y, err := txcssscalar.ParseScalar(token.Value, txcssscalar.UnitHeight)
	if err != nil {
		return err
	}
	x := b.EnsureStyles().Offset().X
	b.SetRule(cssOffset, txcssscalar.NewScalarOffset(x, y))
	return nil
}

func (b *StylesBuilder) ProcessPosition(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return nil
	}
	if len(tokens) != 1 {
		return declarationError(name, tokens[0], OffsetSingleAxisHelpText(name))
	}
	token := tokens[0]
	if _, valid := txcssconstants.ValidPosition[token.Value]; !valid {
		return declarationError(name, tokens[0], PositionHelpText(name))
	}
	b.SetRule("position", token.Value)
	return nil
}

func (b *StylesBuilder) ProcessLayout(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return nil
	}
	if len(tokens) != 1 {
		return declarationError(name, tokens[0], LayoutPropertyHelpText(name, StylingContextCSS))
	}
	layout, err := GetStyleLayout(tokens[0].Value)
	if err != nil {
		return declarationError(name, tokens[0], LayoutPropertyHelpText(name, StylingContextCSS))
	}
	b.SetRule(cssLayout, layout)
	return nil
}

// processColor processes a simple color declaration (Python's process_color).
func (b *StylesBuilder) ProcessColor(name string, tokens []txcsstokenizer.Token) error {
	name = strings.ReplaceAll(name, "-", "_")

	var color *txcolor.Color
	var alpha *float64

	b.SetRule("auto_"+name, false)
	for _, token := range tokens {
		switch {
		case !strings.Contains(name, "background") && token.Name == cssToken && token.Value == "auto":
			b.SetRule("auto_"+name, true)
		case token.Name == cssScalar:
			alphaScalar, err := txcssscalar.ParseScalar(token.Value)
			if err != nil {
				return err
			}
			if alphaScalar.Unit != txcssscalar.UnitPercent {
				return declarationError(name, token, "alpha must be given as a percentage.")
			}
			value := alphaScalar.Value / 100.0
			alpha = &value
		case token.Name == cssColor || token.Name == cssToken:
			parsed, err := txcolor.ParseColor(token.Value)
			if err != nil {
				return declarationError(
					name,
					token,
					ColorPropertyHelpText(
						name,
						StylingContextCSS,
						WithColorPropertyError(err),
						WithColorPropertyValue(token.Value),
					),
				)
			}
			color = &parsed
		default:
			return declarationError(
				name,
				token,
				ColorPropertyHelpText(name, StylingContextCSS, WithColorPropertyValue(token.Value)),
			)
		}
	}

	if color != nil || alpha != nil {
		if alpha != nil {
			base := txcolor.NewColor(255, 255, 255)
			if color != nil {
				base = *color
			}
			multiplied := base.MultiplyAlpha(*alpha)
			color = &multiplied
		}
		b.SetRule(name, *color)
	}
	return nil
}

func (b *StylesBuilder) processScrollbarVisibility(name string, tokens []txcsstokenizer.Token) error {
	value, err := b.ProcessEnum(name, tokens, txcssconstants.ValidScrollbarVisibility)
	if err != nil {
		return err
	}
	b.SetRule("scrollbar_visibility", value)
	return nil
}

func (b *StylesBuilder) processTextStyle(name string, tokens []txcsstokenizer.Token) error {
	for _, token := range tokens {
		if _, valid := txcssconstants.ValidStyleFlags[token.Value]; !valid {
			return declarationError(name, token, StyleFlagsPropertyHelpText(name, token.Value, StylingContextCSS))
		}
	}
	values := make([]string, len(tokens))
	for index, token := range tokens {
		values[index] = token.Value
	}
	b.SetRule(strings.ReplaceAll(name, "-", "_"), strings.Join(values, " "))
	return nil
}

func (b *StylesBuilder) ProcessTextAlign(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return nil
	}
	if len(tokens) > 1 {
		return declarationError(name, tokens[0], TextAlignHelpText())
	}
	if _, valid := txcssconstants.ValidTextAlign[tokens[0].Value]; !valid {
		return declarationError(name, tokens[0], TextAlignHelpText())
	}
	b.SetRule("text_align", tokens[0].Value)
	return nil
}

func (b *StylesBuilder) ProcessDock(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return nil
	}
	if len(tokens) > 1 {
		return declarationError(name, tokens[0], DockPropertyHelpText(name, StylingContextCSS))
	}
	if _, valid := txcssconstants.ValidEdge[tokens[0].Value]; !valid {
		return declarationError(name, tokens[0], DockPropertyHelpText(name, StylingContextCSS))
	}
	b.SetRule("dock", tokens[0].Value)
	return nil
}

func (b *StylesBuilder) ProcessSplit(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return nil
	}
	if len(tokens) > 1 {
		return declarationError(name, tokens[0], SplitPropertyHelpText(name, StylingContextCSS))
	}
	if _, valid := txcssconstants.ValidEdge[tokens[0].Value]; !valid {
		return declarationError(name, tokens[0], SplitPropertyHelpText(name, StylingContextCSS))
	}
	b.SetRule("split", tokens[0].Value)
	return nil
}

func (b *StylesBuilder) ProcessLayer(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return ErrListIndexOutOfRange
	}
	if len(tokens) > 1 {
		return declarationError(name, tokens[1], "unexpected tokens in dock-edge declaration")
	}
	b.SetRule("layer", tokens[0].Value)
	return nil
}

func (b *StylesBuilder) processLayers(name string, tokens []txcsstokenizer.Token) error {
	layers := make([]string, 0, len(tokens))
	for _, token := range tokens {
		if token.Name != cssToken && token.Name != "string" {
			return declarationError(name, token, token.Name+" not expected here")
		}
		layers = append(layers, token.Value)
	}
	b.SetRule("layers", layers)
	return nil
}

// transitionMakeGroups batches tokens into comma-separated groups.
func transitionMakeGroups(tokens []txcsstokenizer.Token) [][]txcsstokenizer.Token {
	var groups [][]txcsstokenizer.Token
	var group []txcsstokenizer.Token
	for _, token := range tokens {
		if token.Name == "comma" {
			if len(group) > 0 {
				groups = append(groups, group)
			}
			group = nil
		} else {
			group = append(group, token)
		}
	}
	if len(group) > 0 {
		groups = append(groups, group)
	}
	return groups
}

func (b *StylesBuilder) ProcessTransition(name string, tokens []txcsstokenizer.Token) error {
	transitions := NewTransitions()
	for _, group := range transitionMakeGroups(tokens) {
		cssProperty, transition, err := parseTransitionGroup(name, group)
		if err != nil {
			return err
		}
		transitions.Set(cssProperty, transition)
	}
	b.SetRule("transitions", transitions)
	return nil
}

// parseTransitionGroup parses a single comma-separated transition group:
// property, duration, easing and delay, where only the property is required.
func parseTransitionGroup(name string, group []txcsstokenizer.Token) (string, Transition, error) {
	duration := 1.0
	easing := "linear"
	delay := 0.0

	tokenAt := func(index int) (txcsstokenizer.Token, bool) {
		if index < len(group) {
			return group[index], true
		}
		return txcsstokenizer.Token{}, false
	}

	propertyToken, ok := tokenAt(0)
	if !ok {
		return "", NewTransition(duration, easing, delay), nil
	}
	if propertyToken.Name != cssToken {
		return "", Transition{}, declarationError(name, propertyToken, "expected property")
	}
	cssProperty := propertyToken.Value

	durationToken, ok := tokenAt(1)
	if !ok {
		return cssProperty, NewTransition(duration, easing, delay), nil
	}
	if durationToken.Name != "duration" && durationToken.Name != cssNumber {
		return "", Transition{}, declarationError(name, durationToken, "expected duration or number")
	}
	value, err := StylesBuilderDurationAsSeconds(durationToken.Value)
	if err != nil {
		return "", Transition{}, declarationError(name, durationToken, err.Error())
	}
	duration = value

	easingToken, ok := tokenAt(2)
	if !ok {
		return cssProperty, NewTransition(duration, easing, delay), nil
	}
	if easingToken.Name != cssToken {
		return "", Transition{}, declarationError(name, easingToken, "easing function expected")
	}
	if _, valid := stylesBuilderEasingNames[easingToken.Value]; !valid {
		return "", Transition{}, declarationError(name, easingToken, "expected easing function; found "+txcssscalar.ScalarPyReprString(easingToken.Value))
	}
	easing = easingToken.Value

	delayToken, ok := tokenAt(3)
	if !ok {
		return cssProperty, NewTransition(duration, easing, delay), nil
	}
	if delayToken.Name != "duration" && delayToken.Name != cssNumber {
		return "", Transition{}, declarationError(name, delayToken, "expected duration or number")
	}
	value, err = StylesBuilderDurationAsSeconds(delayToken.Value)
	if err != nil {
		return "", Transition{}, declarationError(name, delayToken, err.Error())
	}
	delay = value

	return cssProperty, NewTransition(duration, easing, delay), nil
}

func (b *StylesBuilder) ProcessAlign(name string, tokens []txcsstokenizer.Token) error {
	alignError := func(token txcsstokenizer.Token) error {
		return declarationError(name, token, AlignHelpText())
	}
	if len(tokens) != 2 {
		if len(tokens) == 0 {
			return ErrListIndexOutOfRange
		}
		return alignError(tokens[0])
	}
	tokenHorizontal := tokens[0]
	tokenVertical := tokens[1]

	if tokenHorizontal.Name != cssToken {
		return alignError(tokenHorizontal)
	}
	if _, valid := txcssconstants.ValidAlignHorizontal[tokenHorizontal.Value]; !valid {
		return alignError(tokenHorizontal)
	}
	if tokenVertical.Name != cssToken {
		return alignError(tokenVertical)
	}
	if _, valid := txcssconstants.ValidAlignVertical[tokenVertical.Value]; !valid {
		// Upstream reports the horizontal token here.
		return alignError(tokenHorizontal)
	}

	ruleName := strings.ReplaceAll(name, "-", "_")
	b.SetRule(ruleName+"_horizontal", tokenHorizontal.Value)
	b.SetRule(ruleName+"_vertical", tokenVertical.Value)
	b.distributeImportance(ruleName, "horizontal", "vertical")
	return nil
}

func (b *StylesBuilder) processAlignHorizontal(name string, tokens []txcsstokenizer.Token) error {
	value, err := b.ProcessEnum(name, tokens, txcssconstants.ValidAlignHorizontal)
	if err != nil {
		return err
	}
	b.SetRule(strings.ReplaceAll(name, "-", "_"), value)
	return nil
}

func (b *StylesBuilder) processAlignVertical(name string, tokens []txcsstokenizer.Token) error {
	value, err := b.ProcessEnum(name, tokens, txcssconstants.ValidAlignVertical)
	if err != nil {
		return err
	}
	b.SetRule(strings.ReplaceAll(name, "-", "_"), value)
	return nil
}

func (b *StylesBuilder) processScrollbarGutter(name string, tokens []txcsstokenizer.Token) error {
	value, err := b.ProcessEnum(name, tokens, txcssconstants.ValidScrollbarGutter)
	if err != nil {
		return err
	}
	b.SetRule(strings.ReplaceAll(name, "-", "_"), value)
	return nil
}

func (b *StylesBuilder) ProcessScrollbarSize(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return nil
	}
	scrollbarSizeError := func(token txcsstokenizer.Token) error {
		return declarationError(name, token, ScrollbarSizePropertyHelpText(StylingContextCSS))
	}
	if len(tokens) != 2 {
		return scrollbarSizeError(tokens[0])
	}
	token1, token2 := tokens[0], tokens[1]
	if token1.Name != cssNumber || !StylesBuilderIsPyDigits(token1.Value) {
		return scrollbarSizeError(token1)
	}
	if token2.Name != cssNumber || !StylesBuilderIsPyDigits(token2.Value) {
		return scrollbarSizeError(token2)
	}
	horizontal, err := StylesBuilderPyInt(token1.Value)
	if err != nil {
		return err
	}
	vertical, err := StylesBuilderPyInt(token2.Value)
	if err != nil {
		return err
	}
	b.SetRule("scrollbar_size_horizontal", horizontal)
	b.SetRule("scrollbar_size_vertical", vertical)
	b.distributeImportance("scrollbar_size", "horizontal", "vertical")
	return nil
}

func (b *StylesBuilder) ProcessScrollbarSizeVertical(name string, tokens []txcsstokenizer.Token) error {
	return b.processScrollbarSizeSingleAxis(name, tokens, "scrollbar_size_vertical")
}

func (b *StylesBuilder) processScrollbarSizeHorizontal(name string, tokens []txcsstokenizer.Token) error {
	return b.processScrollbarSizeSingleAxis(name, tokens, "scrollbar_size_horizontal")
}

func (b *StylesBuilder) processScrollbarSizeSingleAxis(name string, tokens []txcsstokenizer.Token, ruleName string) error {
	if len(tokens) == 0 {
		return nil
	}
	if len(tokens) != 1 {
		return declarationError(name, tokens[0], ScrollbarSizeSingleAxisHelpText(name))
	}
	token := tokens[0]
	if token.Name != cssNumber || !StylesBuilderIsPyDigits(token.Value) {
		return declarationError(name, token, ScrollbarSizeSingleAxisHelpText(name))
	}
	value, err := StylesBuilderPyInt(token.Value)
	if err != nil {
		return err
	}
	b.SetRule(ruleName, value)
	return nil
}

func (b *StylesBuilder) ProcessGridRowsOrColumns(name string, tokens []txcsstokenizer.Token) error {
	scalars := make([]txcssscalar.Scalar, 0, len(tokens))
	percentUnit := txcssscalar.UnitHeight
	if name == "grid-columns" {
		percentUnit = txcssscalar.UnitWidth
	}
	for _, token := range tokens {
		switch {
		case token.Name == cssNumber:
			value, err := txcssscalar.ScalarParsePyFloat(token.Value)
			if err != nil {
				return err
			}
			scalars = append(scalars, txcssscalar.ScalarFromNumber(value))
		case token.Name == cssScalar:
			scalar, err := txcssscalar.ParseScalar(token.Value, percentUnit)
			if err != nil {
				return err
			}
			scalars = append(scalars, scalar)
		case token.Name == cssToken && token.Value == "auto":
			scalar, err := txcssscalar.ParseScalar("auto")
			if err != nil {
				return err
			}
			scalars = append(scalars, scalar)
		default:
			return declarationError(name, token, TableRowsOrColumnsHelpText(name, token.Value, StylingContextCSS))
		}
	}
	b.SetRule(strings.ReplaceAll(name, "-", "_"), scalars)
	return nil
}

func (b *StylesBuilder) ProcessInteger(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return nil
	}
	if len(tokens) != 1 {
		return declarationError(name, tokens[0], IntegerHelpText(name))
	}
	token := tokens[0]
	if token.Name != cssNumber || !StylesBuilderIsPyDigits(token.Value) {
		return declarationError(name, token, IntegerHelpText(name))
	}
	value, err := StylesBuilderPyInt(token.Value)
	if err != nil {
		return err
	}
	if value == 0 {
		return declarationError(name, token, IntegerHelpText(name))
	}
	b.SetRule(strings.ReplaceAll(name, "-", "_"), value)
	return nil
}

func (b *StylesBuilder) ProcessGridGutter(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return nil
	}
	switch len(tokens) {
	case 1:
		token := tokens[0]
		if token.Name != cssNumber {
			return declarationError(name, token, IntegerHelpText(name))
		}
		value, err := StylesBuilderPyInt(token.Value)
		if err != nil {
			return err
		}
		value = max(0, value)
		b.SetRule("grid_gutter_horizontal", value)
		b.SetRule("grid_gutter_vertical", value)
	case 2:
		token := tokens[0]
		if token.Name != cssNumber {
			return declarationError(name, token, IntegerHelpText(name))
		}
		value, err := StylesBuilderPyInt(token.Value)
		if err != nil {
			return err
		}
		value = max(0, value)
		b.SetRule("grid_gutter_horizontal", value)

		token = tokens[1]
		if token.Name != cssNumber {
			return declarationError(name, token, IntegerHelpText(name))
		}
		value, err = StylesBuilderPyInt(token.Value)
		if err != nil {
			return err
		}
		value = max(0, value)
		b.SetRule("grid_gutter_vertical", value)
	default:
		return declarationError(name, tokens[0], "expected two integers here")
	}
	return nil
}

func (b *StylesBuilder) ProcessGridSize(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return nil
	}
	switch len(tokens) {
	case 1:
		token := tokens[0]
		if token.Name != cssNumber {
			return declarationError(name, token, IntegerHelpText(name))
		}
		value, err := StylesBuilderPyInt(token.Value)
		if err != nil {
			return err
		}
		value = max(0, value)
		b.SetRule("grid_size_columns", value)
		b.SetRule("grid_size_rows", 0)
	case 2:
		token := tokens[0]
		if token.Name != cssNumber {
			return declarationError(name, token, IntegerHelpText(name))
		}
		value, err := StylesBuilderPyInt(token.Value)
		if err != nil {
			return err
		}
		value = max(0, value)
		b.SetRule("grid_size_columns", value)

		token = tokens[1]
		if token.Name != cssNumber {
			return declarationError(name, token, IntegerHelpText(name))
		}
		value, err = StylesBuilderPyInt(token.Value)
		if err != nil {
			return err
		}
		value = max(0, value)
		b.SetRule("grid_size_rows", value)
	default:
		return declarationError(name, tokens[0], "expected two integers here")
	}
	return nil
}

func (b *StylesBuilder) processOverlay(name string, tokens []txcsstokenizer.Token) error {
	value, err := b.ProcessEnum(name, tokens, txcssconstants.ValidOverlay)
	if err != nil {
		return err
	}
	b.SetRule(name, value)
	return nil
}

func (b *StylesBuilder) ProcessConstrain(name string, tokens []txcsstokenizer.Token) error {
	switch len(tokens) {
	case 1:
		value, err := b.ProcessEnum(name, tokens, txcssconstants.ValidConstrain)
		if err != nil {
			return err
		}
		b.SetRule("constrain_x", value)
		b.SetRule("constrain_y", value)
	case 2:
		values, err := b.ProcessEnumMultiple(name, tokens, txcssconstants.ValidConstrain, 2)
		if err != nil {
			return err
		}
		b.SetRule("constrain_x", values[0])
		b.SetRule("constrain_y", values[1])
	default:
		if len(tokens) == 0 {
			return ErrListIndexOutOfRange
		}
		return declarationError(name, tokens[0], "one or two values expected here")
	}
	return nil
}

func (b *StylesBuilder) processConstrainX(name string, tokens []txcsstokenizer.Token) error {
	value, err := b.ProcessEnum(name, tokens, txcssconstants.ValidConstrain)
	if err != nil {
		return err
	}
	// Upstream stores the rule under the raw declaration name (e.g.
	// "constrain-x"); this quirk is preserved.
	b.SetRule(name, value)
	return nil
}

func (b *StylesBuilder) processConstrainY(name string, tokens []txcsstokenizer.Token) error {
	value, err := b.ProcessEnum(name, tokens, txcssconstants.ValidConstrain)
	if err != nil {
		return err
	}
	// Upstream stores the rule under the raw declaration name (e.g.
	// "constrain-y"); this quirk is preserved.
	b.SetRule(name, value)
	return nil
}

func (b *StylesBuilder) ProcessHatch(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return nil
	}
	character := ""
	var color txcolor.Color
	opacity := 1.0

	if len(tokens) == 1 && tokens[0].Value == cssNone {
		b.SetRule(name, cssNone)
		return nil
	}
	if len(tokens) != 2 && len(tokens) != 3 {
		return declarationError(name, tokens[0], "2 or 3 values expected here")
	}

	characterToken := tokens[0]
	colorToken := tokens[1]
	var opacityTokens []txcsstokenizer.Token
	if len(tokens) == 3 {
		opacityTokens = tokens[2:]
	}

	switch characterToken.Name {
	case cssToken:
		if _, valid := txcssconstants.ValidHatch[characterToken.Value]; !valid {
			return declarationError(name, tokens[0], StringEnumHelpText(name, mapKeys(txcssconstants.ValidHatch), StylingContextCSS))
		}
		character = txcssconstants.Hatches[characterToken.Value]
	case "string":
		if len(characterToken.Value) >= 2 {
			character = characterToken.Value[1 : len(characterToken.Value)-1]
		}
		if utf8.RuneCountInString(character) != 1 {
			return declarationError(
				name,
				characterToken,
				fmt.Sprintf("Hatch type requires a string of length 1; got %s", characterToken.Value),
			)
		}
		if richcells.CellLen(character) != 1 {
			return declarationError(
				name,
				characterToken,
				fmt.Sprintf("Hatch type requires a string with a *cell length* of 1; got %s", characterToken.Value),
			)
		}
	}

	if colorToken.Name == cssColor || colorToken.Name == cssToken {
		parsed, err := txcolor.ParseColor(colorToken.Value)
		if err != nil {
			return declarationError(
				name,
				colorToken,
				ColorPropertyHelpText(
					name,
					StylingContextCSS,
					WithColorPropertyError(err),
					WithColorPropertyValue(colorToken.Value),
				),
			)
		}
		color = parsed
	} else {
		return declarationError(name, colorToken, fmt.Sprintf("Expected a color; found %s", txcssscalar.ScalarPyReprString(colorToken.Value)))
	}

	if len(opacityTokens) > 0 {
		opacityToken := opacityTokens[0]
		if opacityToken.Name == cssScalar {
			opacityScalar, err := txcssscalar.ParseScalar(opacityToken.Value)
			if err != nil {
				return err
			}
			if opacityScalar.Unit != txcssscalar.UnitPercent {
				return declarationError(name, opacityToken, "hatch alpha must be given as a percentage.")
			}
			opacity = txgeom.Clamp(opacityScalar.Value/100.0, 0.0, 1.0)
		} else {
			return declarationError(name, opacityToken, fmt.Sprintf("expected a percentage here; found %s", txcssscalar.ScalarPyReprString(opacityToken.Value)))
		}
	}

	characterOrSpace := character
	if characterOrSpace == "" {
		characterOrSpace = " "
	}
	b.SetRule(name, HatchStyle{Character: characterOrSpace, Color: color.MultiplyAlpha(opacity)})
	return nil
}

func (b *StylesBuilder) ProcessExpand(name string, tokens []txcsstokenizer.Token) error {
	if len(tokens) == 0 {
		return nil
	}
	if len(tokens) != 1 {
		return declarationError(name, tokens[0], OffsetSingleAxisHelpText(name))
	}
	token := tokens[0]
	if _, valid := txcssconstants.ValidExpand[token.Value]; !valid {
		return declarationError(name, tokens[0], ExpandHelpText(name))
	}
	b.SetRule("expand", token.Value)
	return nil
}

func (b *StylesBuilder) processPointer(_ string, tokens []txcsstokenizer.Token) error {
	for _, token := range tokens {
		if token.Name == cssToken {
			value := strings.ToLower(token.Value)
			if _, valid := txcssconstants.ValidPointer[value]; valid {
				b.SetRule("pointer", value)
			} else {
				return declarationError(token.Name, token, StringEnumHelpText("pointer", mapKeys(txcssconstants.ValidPointer), StylingContextCSS))
			}
		}
	}
	return nil
}

// getSuggestedPropertyNameForRule returns a valid CSS property "Python" name,
// or "" if no close matches could be found (Python's
// _get_suggested_property_name_for_rule).
func (b *StylesBuilder) getSuggestedPropertyNameForRule(ruleName string) string {
	return txcsstokenizer.CssGetSuggestion(ruleName, stylesBuilderProcessableNames)
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// stylesBuilderEasingNames is the set of easing function names from
// textual/_easing.py's EASING mapping, used to validate transitions.
var stylesBuilderEasingNames = map[string]struct{}{
	cssNone:          {},
	"round":          {},
	"linear":         {},
	"in_sine":        {},
	"in_out_sine":    {},
	"out_sine":       {},
	"in_quad":        {},
	"in_out_quad":    {},
	"out_quad":       {},
	"in_cubic":       {},
	"in_out_cubic":   {},
	"out_cubic":      {},
	"in_quart":       {},
	"in_out_quart":   {},
	"out_quart":      {},
	"in_quint":       {},
	"in_out_quint":   {},
	"out_quint":      {},
	"in_expo":        {},
	"in_out_expo":    {},
	"out_expo":       {},
	"in_circ":        {},
	"in_out_circ":    {},
	"out_circ":       {},
	"in_back":        {},
	"in_out_back":    {},
	"out_back":       {},
	"in_elastic":     {},
	"in_out_elastic": {},
	"out_elastic":    {},
	"in_bounce":      {},
	"in_out_bounce":  {},
	"out_bounce":     {},
}

var stylesBuilderDurationRE = regexp.MustCompile(`^(-?[0-9]+\.?[0-9]*)(s|ms)$`)

// stylesBuilderDurationAsSeconds parses a CSS duration (Python's
// _duration_as_seconds). A string without a unit is assumed to be in seconds.
func StylesBuilderDurationAsSeconds(duration string) (float64, error) {
	normalized, ok := txcssscalar.ScalarNormalizeDigits(duration)
	if ok {
		if match := stylesBuilderDurationRE.FindStringSubmatch(normalized); match != nil {
			value, err := strconv.ParseFloat(match[1], 64)
			if err == nil {
				if match[2] == "ms" {
					return value / 1000.0, nil
				}
				return value, nil
			}
		}
	}
	value, err := txcssscalar.ScalarParsePyFloat(duration)
	if err != nil {
		return 0, fmt.Errorf("%s is not a valid duration.", txcssscalar.ScalarPyReprString(duration)) //nolint:revive,staticcheck // mirrors Python error message
	}
	return value, nil
}

// stylesBuilderIsPyDigits reports whether value is a non-empty string of
// decimal digits, like Python's str.isdigit for tokenizer number tokens.
func StylesBuilderIsPyDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if txcssscalar.ScalarDigitValue(r) < 0 {
			return false
		}
	}
	return true
}

// stylesBuilderPyInt parses an integer like Python's int(value) (base 10).
// The error message matches Python's ValueError for invalid literals.
func StylesBuilderPyInt(value string) (int, error) {
	trimmed := txcssscalar.ScalarPyStrip(value)
	invalid := func() (int, error) {
		return 0, fmt.Errorf("invalid literal for int() with base 10: %s", txcssscalar.ScalarPyReprString(trimmed))
	}
	normalized, ok := txcssscalar.ScalarNormalizeDigits(trimmed)
	if !ok {
		return invalid()
	}
	// Python's int() accepts underscores between digits (e.g. "1_000") and a
	// leading sign.
	if strings.ContainsRune(normalized, '_') {
		var builder strings.Builder
		runes := []rune(normalized)
		for index, r := range runes {
			if r == '_' {
				if index == 0 || index == len(runes)-1 || !IsASCIIDigit(runes[index-1]) || !IsASCIIDigit(runes[index+1]) {
					return invalid()
				}
				continue
			}
			builder.WriteRune(r)
		}
		normalized = builder.String()
	}
	result, err := strconv.ParseInt(normalized, 10, 64)
	if err != nil {
		return invalid()
	}
	return int(result), nil
}

func IsASCIIDigit(r rune) bool { return r >= '0' && r <= '9' }

// stylePyTypeName returns a Python-style type name for error messages.
func StylePyTypeName(value any) string {
	switch value.(type) {
	case nil:
		return "NoneType"
	case txgeom.Spacing, *txgeom.Spacing:
		return "Spacing"
	default:
		return fmt.Sprintf("%T", value)
	}
}

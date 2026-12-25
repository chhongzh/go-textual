package textual

import (
	richcolor "github.com/chhongzh/go-rich/color"
	richstyle "github.com/chhongzh/go-rich/style"
	txcolor "github.com/chhongzh/go-textualize/color"
)

// TextAreaTheme is a theme for the TextArea widget (Python's TextAreaTheme).
type TextAreaTheme struct {
	// Name is the name of the theme.
	Name string
	// BaseStyle is the background style of the text area. If nil the parent
	// style will be used.
	BaseStyle *richstyle.Style
	// GutterStyle is the style of the gutter. If nil, a legible Style will be
	// generated.
	GutterStyle *richstyle.Style
	// CursorStyle is the style of the cursor. If nil, a legible Style will be
	// generated.
	CursorStyle *richstyle.Style
	// CursorLineStyle is the style to apply to the line the cursor is on.
	CursorLineStyle *richstyle.Style
	// CursorLineGutterStyle is the style to apply to the gutter of the line
	// the cursor is on. If nil, a legible Style will be generated.
	CursorLineGutterStyle *richstyle.Style
	// BracketMatchingStyle is the style to apply to matching brackets. If nil,
	// a legible Style will be generated.
	BracketMatchingStyle *richstyle.Style
	// SelectionStyle is the style of the selection. If nil a default selection
	// Style will be generated.
	SelectionStyle *richstyle.Style
	// SyntaxStyles maps tree-sitter names from the highlight query to Rich
	// styles.
	SyntaxStyles map[string]richstyle.Style

	// themeConfiguredAttributes records which attributes were set via the
	// theme object (as opposed to CSS components) (Python's
	// _theme_configured_attributes).
	themeConfiguredAttributes map[string]struct{}
}

// TextAreaThemeOption configures a TextAreaTheme created by NewTextAreaTheme.
type TextAreaThemeOption func(*TextAreaTheme)

// WithTextAreaThemeBaseStyle sets the base style of a theme (Python's
// base_style field).
func WithTextAreaThemeBaseStyle(style richstyle.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStyle("base_style", style) }
}

// WithTextAreaThemeBaseStylePtr sets the base style of a theme from a pointer;
// a nil pointer leaves the field as nil.
func WithTextAreaThemeBaseStylePtr(style *richstyle.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStylePtr("base_style", style) }
}

// WithTextAreaThemeGutterStyle sets the gutter style of a theme.
func WithTextAreaThemeGutterStyle(style richstyle.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStyle("gutter_style", style) }
}

// WithTextAreaThemeGutterStylePtr sets the gutter style from a pointer.
func WithTextAreaThemeGutterStylePtr(style *richstyle.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStylePtr("gutter_style", style) }
}

// WithTextAreaThemeCursorStyle sets the cursor style of a theme.
func WithTextAreaThemeCursorStyle(style richstyle.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStyle("cursor_style", style) }
}

// WithTextAreaThemeCursorStylePtr sets the cursor style from a pointer.
func WithTextAreaThemeCursorStylePtr(style *richstyle.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStylePtr("cursor_style", style) }
}

// WithTextAreaThemeCursorLineStyle sets the cursor line style of a theme.
func WithTextAreaThemeCursorLineStyle(style richstyle.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStyle("cursor_line_style", style) }
}

// WithTextAreaThemeCursorLineStylePtr sets the cursor line style from a pointer.
func WithTextAreaThemeCursorLineStylePtr(style *richstyle.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStylePtr("cursor_line_style", style) }
}

// WithTextAreaThemeCursorLineGutterStyle sets the cursor line gutter style.
func WithTextAreaThemeCursorLineGutterStyle(style richstyle.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) {
		theme.setConfiguredStyle("cursor_line_gutter_style", style)
	}
}

// WithTextAreaThemeCursorLineGutterStylePtr sets the cursor line gutter style
// from a pointer.
func WithTextAreaThemeCursorLineGutterStylePtr(style *richstyle.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) {
		theme.setConfiguredStylePtr("cursor_line_gutter_style", style)
	}
}

// WithTextAreaThemeBracketMatchingStyle sets the bracket matching style.
func WithTextAreaThemeBracketMatchingStyle(style richstyle.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStyle("bracket_matching_style", style) }
}

// WithTextAreaThemeBracketMatchingStylePtr sets the bracket matching style
// from a pointer.
func WithTextAreaThemeBracketMatchingStylePtr(style *richstyle.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStylePtr("bracket_matching_style", style) }
}

// WithTextAreaThemeSelectionStyle sets the selection style.
func WithTextAreaThemeSelectionStyle(style richstyle.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStyle("selection_style", style) }
}

// WithTextAreaThemeSelectionStylePtr sets the selection style from a pointer.
func WithTextAreaThemeSelectionStylePtr(style *richstyle.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStylePtr("selection_style", style) }
}

// WithTextAreaThemeSyntaxStyles sets the syntax styles mapping.
func WithTextAreaThemeSyntaxStyles(styles map[string]richstyle.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) {
		if styles == nil {
			styles = map[string]richstyle.Style{}
		}
		theme.SyntaxStyles = styles
	}
}

// setConfiguredStyle stores a style value and marks the field as configured.
func (t *TextAreaTheme) setConfiguredStyle(name string, style richstyle.Style) {
	value := style
	t.setConfiguredStylePtr(name, &value)
}

// setConfiguredStylePtr stores a style pointer and marks the field as
// configured when non-nil.
func (t *TextAreaTheme) setConfiguredStylePtr(name string, style *richstyle.Style) {
	if style == nil {
		return
	}
	value := *style
	switch name {
	case "base_style":
		t.BaseStyle = &value
	case "gutter_style":
		t.GutterStyle = &value
	case "cursor_style":
		t.CursorStyle = &value
	case "cursor_line_style":
		t.CursorLineStyle = &value
	case "cursor_line_gutter_style":
		t.CursorLineGutterStyle = &value
	case "bracket_matching_style":
		t.BracketMatchingStyle = &value
	case "selection_style":
		t.SelectionStyle = &value
	}
	t.markConfigured(name)
}

// markConfigured records that an attribute was set via the theme object.
func (t *TextAreaTheme) markConfigured(name string) {
	if t.themeConfiguredAttributes == nil {
		t.themeConfiguredAttributes = map[string]struct{}{}
	}
	t.themeConfiguredAttributes[name] = struct{}{}
}

// NewTextAreaTheme creates a TextAreaTheme (Python's TextAreaTheme dataclass).
//
// The options correspond to the dataclass keyword arguments; fields that are
// not set remain nil. As in Python's __post_init__, any field that is non-nil
// when the theme is created is recorded in _theme_configured_attributes.
func NewTextAreaTheme(name string, options ...TextAreaThemeOption) *TextAreaTheme {
	theme := &TextAreaTheme{
		Name:                      name,
		SyntaxStyles:              map[string]richstyle.Style{},
		themeConfiguredAttributes: map[string]struct{}{},
	}
	for _, option := range options {
		if option != nil {
			option(theme)
		}
	}
	if name != "" {
		theme.markConfigured("name")
	}
	if theme.SyntaxStyles != nil {
		theme.markConfigured("syntax_styles")
	}
	return theme
}

// Clone returns a copy of the theme (the Go equivalent of dataclasses.replace
// in TextArea._set_theme).
//
// Like __post_init__, the copy's _theme_configured_attributes is rebuilt from
// the non-nil fields of the copy.
func (t *TextAreaTheme) Clone() *TextAreaTheme {
	if t == nil {
		return nil
	}
	clone := &TextAreaTheme{
		Name:                      t.Name,
		BaseStyle:                 taCloneRichStylePtr(t.BaseStyle),
		GutterStyle:               taCloneRichStylePtr(t.GutterStyle),
		CursorStyle:               taCloneRichStylePtr(t.CursorStyle),
		CursorLineStyle:           taCloneRichStylePtr(t.CursorLineStyle),
		CursorLineGutterStyle:     taCloneRichStylePtr(t.CursorLineGutterStyle),
		BracketMatchingStyle:      taCloneRichStylePtr(t.BracketMatchingStyle),
		SelectionStyle:            taCloneRichStylePtr(t.SelectionStyle),
		SyntaxStyles:              t.SyntaxStyles,
		themeConfiguredAttributes: map[string]struct{}{},
	}
	if clone.Name != "" {
		clone.markConfigured("name")
	}
	if clone.BaseStyle != nil {
		clone.markConfigured("base_style")
	}
	if clone.GutterStyle != nil {
		clone.markConfigured("gutter_style")
	}
	if clone.CursorStyle != nil {
		clone.markConfigured("cursor_style")
	}
	if clone.CursorLineStyle != nil {
		clone.markConfigured("cursor_line_style")
	}
	if clone.CursorLineGutterStyle != nil {
		clone.markConfigured("cursor_line_gutter_style")
	}
	if clone.BracketMatchingStyle != nil {
		clone.markConfigured("bracket_matching_style")
	}
	if clone.SelectionStyle != nil {
		clone.markConfigured("selection_style")
	}
	if clone.SyntaxStyles != nil {
		clone.markConfigured("syntax_styles")
	}
	return clone
}

// taCloneRichStylePtr clones a Rich style pointer.
func taCloneRichStylePtr(style *richstyle.Style) *richstyle.Style {
	if style == nil {
		return nil
	}
	copied := style.Copy()
	return &copied
}

// taThemeConfigured reports whether an attribute was configured on the theme.
func (t *TextAreaTheme) taThemeConfigured(name string) bool {
	if t == nil || t.themeConfiguredAttributes == nil {
		return false
	}
	_, ok := t.themeConfiguredAttributes[name]
	return ok
}

// taRichColorFromThemeString parses a theme color string (for example
// "#0178D4"); it returns nil when the string is empty or invalid.
func taRichColorFromThemeString(value string) *richcolor.Color {
	if value == "" {
		return nil
	}
	parsed, err := richcolor.ParseColor(value)
	if err != nil {
		return nil
	}
	return &parsed
}

// taColorFromThemeString parses a theme color string into a textual Color,
// returning fallback when the string cannot be parsed.
func taColorFromThemeString(value string, fallback txcolor.Color) txcolor.Color {
	if value == "" {
		return fallback
	}
	parsed, err := txcolor.ParseColor(value)
	if err != nil {
		return fallback
	}
	return parsed
}

// ApplyCSS applies CSS rules from a TextArea to be used for fallback styling
// (Python's TextAreaTheme.apply_css).
//
// If any attributes in the theme aren't supplied, they'll be filled with the
// appropriate base CSS (e.g. color, background, etc.) and component CSS (e.g.
// text-area--cursor) from the supplied TextArea.
func (t *TextAreaTheme) ApplyCSS(textArea *TextArea) {
	if t == nil || textArea == nil {
		return
	}
	baseStyle := textArea.RichStyle()
	t.BaseStyle = &baseStyle

	if t.BaseStyle.Color == nil {
		base := richstyle.NewStyle(richstyle.WithColor("#f3f3f3"), richstyle.WithBgcolor(t.BaseStyle.Bgcolor))
		t.BaseStyle = &base
	}

	appTheme := textArea.appTheme()

	if t.BaseStyle.Bgcolor == nil {
		base := richstyle.NewStyle(
			richstyle.WithColor(t.BaseStyle.Color),
			richstyle.WithBgcolor(taRichColorFromThemeString(appTheme.Surface)),
		)
		t.BaseStyle = &base
	}

	configured := t.taThemeConfigured

	getStyle := func(name string) richstyle.Style {
		return taComponentRichStyle(textArea, []string{name}, false)
	}

	if !configured("gutter_style") {
		gutterStyle := getStyle("text-area--gutter")
		if !gutterStyle.IsNull() {
			t.GutterStyle = &gutterStyle
		} else {
			base := t.BaseStyle.Copy()
			t.GutterStyle = &base
		}
	}

	backgroundColor := widgetColorFromRich(t.BaseStyle.Bgcolor)
	if !configured("cursor_style") {
		// If the theme doesn't contain a cursor style, fallback to component styles.
		cursorStyle := getStyle("text-area--cursor")
		if !cursorStyle.IsNull() {
			t.CursorStyle = &cursorStyle
		} else {
			// There's no component style either, fallback to a default.
			cursorStyle = richstyle.StyleFromColor(
				richColorFromTextual(backgroundColor),
				richColorFromTextual(backgroundColor.Inverse()),
			)
			t.CursorStyle = &cursorStyle
		}
	}

	// Apply fallbacks for the styles of the active line and active line gutter.
	if !configured("cursor_line_style") {
		cursorLineStyle := getStyle("text-area--cursor-line")
		t.CursorLineStyle = &cursorLineStyle
	}

	if !configured("cursor_line_gutter_style") {
		cursorLineGutterStyle := getStyle("text-area--cursor-gutter")
		t.CursorLineGutterStyle = &cursorLineGutterStyle
	}

	if !configured("bracket_matching_style") {
		matchingBracketStyle := getStyle("text-area--matching-bracket")
		if !matchingBracketStyle.IsNull() {
			t.BracketMatchingStyle = &matchingBracketStyle
		} else {
			bracketMatchingBackground := backgroundColor.Blend(backgroundColor.Inverse(), 0.05)
			style := richstyle.NewStyle(richstyle.WithBgcolor(richColorFromTextual(bracketMatchingBackground)))
			t.BracketMatchingStyle = &style
		}
	}

	if !configured("selection_style") {
		selectionStyle := getStyle("text-area--selection")
		if !selectionStyle.IsNull() {
			t.SelectionStyle = &selectionStyle
		} else {
			primary := taColorFromThemeString(appTheme.Primary, txcolor.Black)
			selectionBackgroundColor := backgroundColor.Blend(primary, 0.5)
			style := richstyle.StyleFromColor(nil, richColorFromTextual(selectionBackgroundColor))
			t.SelectionStyle = &style
		}
	}
}

// taComponentRichStyle computes the rich style for component class names
// without going through Widget.richStyleCache. The theme is applied during
// rendering (which may run concurrently with a reactive refresh that clears
// the widget's rich style cache), so this mirrors widgetComponentRichStyle
// using the component styles directly.
func taComponentRichStyle(textArea *TextArea, names []string, partial bool) richstyle.Style {
	if textArea == nil {
		return richstyle.NullStyle()
	}
	componentStyles, err := textArea.GetComponentStyles(names...)
	if err != nil {
		return richstyle.NullStyle()
	}
	if partial {
		return componentStyles.PartialRichStyle()
	}
	style := componentStyles.RichStyle()
	textOpacity := componentStyles.TextOpacity()
	if textOpacity < 1 && style.Bgcolor != nil {
		background := widgetColorFromRich(style.Bgcolor)
		color := background.Add(componentStyles.Color().MultiplyAlpha(textOpacity))
		added := richstyle.StyleFromColor(richColorFromTextual(color))
		style = style.Add(&added)
	}
	return style
}

// GetHighlight returns the Rich style corresponding to the name defined in
// the tree-sitter highlight query for the current theme (Python's
// TextAreaTheme.get_highlight).
func (t *TextAreaTheme) GetHighlight(name string) *richstyle.Style {
	if t == nil {
		return nil
	}
	style, ok := t.SyntaxStyles[name]
	if !ok {
		return nil
	}
	return &style
}

// GetBuiltinTextAreaTheme gets a builtin TextAreaTheme by name (Python's
// TextAreaTheme.get_builtin_theme classmethod). It returns nil when the theme
// isn't found.
func GetBuiltinTextAreaTheme(themeName string) *TextAreaTheme {
	return builtinTextAreaThemes[themeName]
}

// BuiltinTextAreaThemes returns all builtin TextAreaThemes (Python's
// TextAreaTheme.builtin_themes classmethod). The order matches Python's
// _BUILTIN_THEMES insertion order.
func BuiltinTextAreaThemes() []*TextAreaTheme {
	return []*TextAreaTheme{
		builtinTextAreaThemes["css"],
		builtinTextAreaThemes["monokai"],
		builtinTextAreaThemes["dracula"],
		builtinTextAreaThemes["vscode_dark"],
		builtinTextAreaThemes["github_light"],
	}
}

// taRichStyle parses a Rich style definition, panicking on invalid input (the
// builtin theme definitions are static and valid).
func taRichStyle(definition string) *richstyle.Style {
	style := richstyle.MustParseStyle(definition)
	return &style
}

// taRichSyntaxStyles builds a syntax styles mapping from style definitions.
func taRichSyntaxStyles(definitions map[string]string) map[string]richstyle.Style {
	styles := make(map[string]richstyle.Style, len(definitions))
	for name, definition := range definitions {
		styles[name] = richstyle.MustParseStyle(definition)
	}
	return styles
}

// builtinTextAreaThemes is Python's _BUILTIN_THEMES.
var builtinTextAreaThemes map[string]*TextAreaTheme

// Common text area theme syntax keys, style tokens and colors.
const (
	taSyntaxKeyString    = "string"
	taSyntaxKeyFloat     = "float"
	taSyntaxKeyType      = "type"
	taSyntaxKeyFunction  = "function"
	taStyleBold          = "bold"
	taStyleItalic        = "italic"
	taStyleStrike        = "strike"
	taColorMonokaiPink   = "#F92672"
	taColorMonokaiFg     = "#f8f8f2"
	taColorMonokaiGreen  = "#A6E22E"
	taColorDraculaPink   = "#ff79c6"
	taColorDraculaPurple = "#bd93f9"
	taColorDraculaGreen  = "#50fa7b"
	taColorVSCodeBlue    = "#569cd6"
	taColorVSCodeTeal    = "#4EC9B0"
	taColorVSCodeCyan    = "#7DAF9C"
	taColorGitHubRed     = "#CF222E"
	taColorGitHubPurple  = "#6639BB"
)

// newTAMonokaiTheme creates the built-in Monokai text area theme.
func newTAMonokaiTheme() *TextAreaTheme {
	return NewTextAreaTheme("monokai",
		WithTextAreaThemeBaseStyle(*taRichStyle("#f8f8f2 on #272822")),
		WithTextAreaThemeGutterStyle(*taRichStyle("#90908a on #272822")),
		WithTextAreaThemeCursorStyle(*taRichStyle("#272822 on #f8f8f0")),
		WithTextAreaThemeCursorLineStyle(*taRichStyle("on #3e3d32")),
		WithTextAreaThemeCursorLineGutterStyle(*taRichStyle("#c2c2bf on #3e3d32")),
		WithTextAreaThemeBracketMatchingStyle(*taRichStyle("bold on #838889")),
		WithTextAreaThemeSelectionStyle(*taRichStyle("on #65686a")),
		WithTextAreaThemeSyntaxStyles(taRichSyntaxStyles(map[string]string{
			taSyntaxKeyString:           "#E6DB74",
			"string.documentation":      "#E6DB74",
			"comment":                   "#75715E",
			"heading.marker":            "#90908a",
			"keyword":                   taColorMonokaiPink,
			"operator":                  taColorMonokaiFg,
			"repeat":                    taColorMonokaiPink,
			"exception":                 taColorMonokaiPink,
			"include":                   taColorMonokaiPink,
			"keyword.function":          taColorMonokaiPink,
			"keyword.return":            taColorMonokaiPink,
			"keyword.operator":          taColorMonokaiPink,
			"conditional":               taColorMonokaiPink,
			"number":                    "#AE81FF",
			taSyntaxKeyFloat:            "#AE81FF",
			"class":                     taColorMonokaiGreen,
			taSyntaxKeyType:             taColorMonokaiGreen,
			"type.class":                taColorMonokaiGreen,
			"type.builtin":              taColorMonokaiPink,
			"variable.builtin":          taColorMonokaiFg,
			taSyntaxKeyFunction:         taColorMonokaiGreen,
			"function.call":             taColorMonokaiGreen,
			"method":                    taColorMonokaiGreen,
			"method.call":               taColorMonokaiGreen,
			"boolean":                   "#66D9EF italic",
			"constant.builtin":          "#66D9EF italic",
			"json.null":                 "#66D9EF italic",
			"regex.punctuation.bracket": taColorMonokaiPink,
			"regex.operator":            taColorMonokaiPink,
			"html.end_tag_error":        "red underline",
			"tag":                       taColorMonokaiPink,
			"yaml.field":                "#F92672 bold",
			"json.label":                "#F92672 bold",
			"toml.type":                 taColorMonokaiPink,
			"toml.datetime":             "#AE81FF",
			"css.property":              "#AE81FF",
			"heading":                   "#F92672 bold",
			taStyleBold:                 taStyleBold,
			taStyleItalic:               taStyleItalic,
			"strikethrough":             taStyleStrike,
			"link.label":                taColorMonokaiPink,
			"link.uri":                  "#66D9EF underline",
			"list.marker":               "#90908a",
			"inline_code":               "#E6DB74",
			"punctuation.bracket":       taColorMonokaiFg,
			"punctuation.delimiter":     taColorMonokaiFg,
			"punctuation.special":       taColorMonokaiFg,
		})),
	)
}

// newTADraculaTheme creates the built-in Dracula text area theme.
func newTADraculaTheme() *TextAreaTheme {
	return NewTextAreaTheme("dracula",
		WithTextAreaThemeBaseStyle(*taRichStyle("#f8f8f2 on #1E1F35")),
		WithTextAreaThemeGutterStyle(*taRichStyle("#6272a4")),
		WithTextAreaThemeCursorStyle(*taRichStyle("#282a36 on #f8f8f0")),
		WithTextAreaThemeCursorLineStyle(*taRichStyle("on #282b45")),
		WithTextAreaThemeCursorLineGutterStyle(*taRichStyle("#c2c2bf bold on #282b45")),
		WithTextAreaThemeBracketMatchingStyle(*taRichStyle("bold underline on #99999d")),
		WithTextAreaThemeSelectionStyle(*taRichStyle("on #44475A")),
		WithTextAreaThemeSyntaxStyles(taRichSyntaxStyles(map[string]string{
			taSyntaxKeyString:           "#f1fa8c",
			"string.documentation":      "#f1fa8c",
			"comment":                   "#6272a4",
			"heading.marker":            "#6272a4",
			"keyword":                   taColorDraculaPink,
			"operator":                  taColorMonokaiFg,
			"repeat":                    taColorDraculaPink,
			"exception":                 taColorDraculaPink,
			"include":                   taColorDraculaPink,
			"keyword.function":          taColorDraculaPink,
			"keyword.return":            taColorDraculaPink,
			"keyword.operator":          taColorDraculaPink,
			"conditional":               taColorDraculaPink,
			"number":                    taColorDraculaPurple,
			taSyntaxKeyFloat:            taColorDraculaPurple,
			"class":                     taColorDraculaGreen,
			taSyntaxKeyType:             taColorDraculaPink,
			"type.class":                taColorDraculaGreen,
			"type.builtin":              taColorDraculaPurple,
			"variable.builtin":          taColorMonokaiFg,
			taSyntaxKeyFunction:         taColorDraculaGreen,
			"function.call":             taColorDraculaGreen,
			"method":                    taColorDraculaGreen,
			"method.call":               taColorDraculaGreen,
			"boolean":                   taColorDraculaGreen,
			"constant.builtin":          taColorDraculaPurple,
			"json.null":                 taColorDraculaPurple,
			"regex.punctuation.bracket": taColorDraculaPink,
			"regex.operator":            taColorDraculaPink,
			"html.end_tag_error":        "#F83333 underline",
			"tag":                       taColorDraculaPink,
			"yaml.field":                "#ff79c6 bold",
			"json.label":                "#ff79c6 bold",
			"toml.type":                 taColorDraculaPink,
			"toml.datetime":             taColorDraculaPurple,
			"css.property":              taColorDraculaPurple,
			"heading":                   "#ff79c6 bold",
			taStyleBold:                 taStyleBold,
			taStyleItalic:               taStyleItalic,
			"strikethrough":             taStyleStrike,
			"link.label":                taColorDraculaPink,
			"link.uri":                  "#bd93f9 underline",
			"list.marker":               "#6272a4",
			"inline_code":               "#f1fa8c",
			"punctuation.bracket":       taColorMonokaiFg,
			"punctuation.delimiter":     taColorMonokaiFg,
			"punctuation.special":       taColorMonokaiFg,
		})),
	)
}

// newTAVSCodeDarkTheme creates the built-in VS Code dark text area theme.
func newTAVSCodeDarkTheme() *TextAreaTheme {
	return NewTextAreaTheme("vscode_dark",
		WithTextAreaThemeBaseStyle(*taRichStyle("#CCCCCC on #1F1F1F")),
		WithTextAreaThemeGutterStyle(*taRichStyle("#6E7681 on #1F1F1F")),
		WithTextAreaThemeCursorStyle(*taRichStyle("#1e1e1e on #f0f0f0")),
		WithTextAreaThemeCursorLineStyle(*taRichStyle("on #2b2b2b")),
		WithTextAreaThemeBracketMatchingStyle(*taRichStyle("bold on #3a3a3a")),
		WithTextAreaThemeCursorLineGutterStyle(*taRichStyle("#CCCCCC on #2b2b2b")),
		WithTextAreaThemeSelectionStyle(*taRichStyle("on #264F78")),
		WithTextAreaThemeSyntaxStyles(taRichSyntaxStyles(map[string]string{
			taSyntaxKeyString:       "#ce9178",
			"string.documentation":  "#ce9178",
			"comment":               "#6A9955",
			"heading.marker":        "#6E7681",
			"keyword":               "#C586C0",
			"operator":              "#CCCCCC",
			"conditional":           taColorVSCodeBlue,
			"keyword.function":      taColorVSCodeBlue,
			"keyword.return":        taColorVSCodeBlue,
			"keyword.operator":      taColorVSCodeBlue,
			"repeat":                taColorVSCodeBlue,
			"exception":             taColorVSCodeBlue,
			"include":               taColorVSCodeBlue,
			"number":                "#b5cea8",
			taSyntaxKeyFloat:        "#b5cea8",
			"class":                 taColorVSCodeTeal,
			taSyntaxKeyType:         "#EFCB43",
			"type.class":            taColorVSCodeTeal,
			"type.builtin":          "#9CDCFE",
			taSyntaxKeyFunction:     "#DCDCAA",
			"function.call":         "#DCDCAA",
			"method":                taColorVSCodeTeal,
			"method.call":           taColorVSCodeTeal,
			"constructor":           taColorVSCodeTeal,
			"boolean":               taColorVSCodeCyan,
			"constant.builtin":      taColorVSCodeCyan,
			"json.null":             taColorVSCodeCyan,
			"tag":                   "#EFCB43",
			"yaml.field":            "#569cd6 bold",
			"json.label":            "#569cd6 bold",
			"toml.type":             taColorVSCodeBlue,
			"toml.datetime":         "#C586C0 italic",
			"css.property":          taColorVSCodeBlue,
			"heading":               "#569cd6 bold",
			taStyleBold:             taStyleBold,
			taStyleItalic:           taStyleItalic,
			"strikethrough":         taStyleStrike,
			"link.uri":              "#40A6FF underline",
			"link.label":            taColorVSCodeBlue,
			"list.marker":           "#6E7681",
			"inline_code":           "#ce9178",
			"info_string":           "#ce9178 bold italic",
			"punctuation.bracket":   "#CCCCCC",
			"punctuation.delimiter": "#CCCCCC",
			"punctuation.special":   "#CCCCCC",
		})),
	)
}

// newTAGitHubLightTheme creates the built-in GitHub light text area theme.
func newTAGitHubLightTheme() *TextAreaTheme {
	return NewTextAreaTheme("github_light",
		WithTextAreaThemeBaseStyle(*taRichStyle("#24292e on #f0f0f0")),
		WithTextAreaThemeGutterStyle(*taRichStyle("#BBBBBB on #f0f0f0")),
		WithTextAreaThemeCursorStyle(*taRichStyle("#fafbfc on #24292e")),
		WithTextAreaThemeCursorLineStyle(*taRichStyle("on #ebebeb")),
		WithTextAreaThemeBracketMatchingStyle(*taRichStyle("#24292e underline")),
		WithTextAreaThemeCursorLineGutterStyle(*taRichStyle("#A4A4A4 on #ebebeb")),
		WithTextAreaThemeSelectionStyle(*taRichStyle("on #c8c8fa")),
		WithTextAreaThemeSyntaxStyles(taRichSyntaxStyles(map[string]string{
			taSyntaxKeyString:       "#093069",
			"string.documentation":  "#093069",
			"comment":               "#6a737d",
			"heading.marker":        "#A4A4A4",
			taSyntaxKeyType:         "#A4A4A4",
			"type.class":            "#A4A4A4",
			"type.builtin":          taColorVSCodeCyan,
			"keyword":               "#d73a49",
			"operator":              "#0450AE",
			"conditional":           taColorGitHubRed,
			"keyword.function":      taColorGitHubRed,
			"keyword.return":        taColorGitHubRed,
			"keyword.operator":      taColorGitHubRed,
			"repeat":                taColorGitHubRed,
			"exception":             taColorGitHubRed,
			"include":               taColorGitHubRed,
			"number":                "#d73a49",
			taSyntaxKeyFloat:        "#d73a49",
			"parameter":             "#24292e",
			"class":                 "#963800",
			"variable":              "#e36209",
			taSyntaxKeyFunction:     taColorGitHubPurple,
			"method":                taColorGitHubPurple,
			"boolean":               taColorVSCodeCyan,
			"constant.builtin":      taColorVSCodeCyan,
			"tag":                   taColorGitHubPurple,
			"yaml.field":            taColorGitHubPurple,
			"json.label":            taColorGitHubPurple,
			"toml.type":             taColorGitHubPurple,
			"css.property":          taColorGitHubPurple,
			"heading":               "#24292e bold",
			taStyleBold:             taStyleBold,
			taStyleItalic:           taStyleItalic,
			"strikethrough":         taStyleStrike,
			"link.uri":              "#40A6FF underline",
			"link.label":            taColorGitHubPurple,
			"list.marker":           "#A4A4A4",
			"inline_code":           "#093069",
			"punctuation.bracket":   "#24292e",
			"punctuation.delimiter": "#24292e",
			"punctuation.special":   "#24292e",
		})),
	)
}

func init() {
	monokai := newTAMonokaiTheme()
	dracula := newTADraculaTheme()
	darkVS := newTAVSCodeDarkTheme()
	githubLight := newTAGitHubLightTheme()

	// Python: _CSS_THEME = TextAreaTheme(name="css", syntax_styles=_DARK_VS.syntax_styles)
	cssTheme := NewTextAreaTheme("css", WithTextAreaThemeSyntaxStyles(darkVS.SyntaxStyles))

	builtinTextAreaThemes = map[string]*TextAreaTheme{
		"css":          cssTheme,
		"monokai":      monokai,
		"dracula":      dracula,
		"vscode_dark":  darkVS,
		"github_light": githubLight,
	}
}

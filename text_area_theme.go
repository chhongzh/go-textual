package textual

import (
	txcolor "github.com/chhongzh/go-textualize/color"
)

// text_area_theme.go is a faithful Go port of textual/_text_area_theme.py.
//
// TextAreaTheme allows theming the general TextArea widget (gutter,
// selections, cursor, and so on) and mapping of tree-sitter tokens to Rich
// styles.
//
// Python uses a dataclass with `None` defaults and records which fields were
// explicitly configured in `_theme_configured_attributes` (used by `apply_css`
// to decide which attributes fall back to CSS component styles). Go has no
// keyword arguments, so a theme is constructed with NewTextAreaTheme and
// functional options; fields are stored as pointers so `nil` means "not
// configured", matching Python's `None`.

import (
	rich "github.com/chhongzh/go-rich"
)

// TextAreaTheme is a theme for the TextArea widget (Python's TextAreaTheme).
type TextAreaTheme struct {
	// Name is the name of the theme.
	Name string
	// BaseStyle is the background style of the text area. If nil the parent
	// style will be used.
	BaseStyle *rich.Style
	// GutterStyle is the style of the gutter. If nil, a legible Style will be
	// generated.
	GutterStyle *rich.Style
	// CursorStyle is the style of the cursor. If nil, a legible Style will be
	// generated.
	CursorStyle *rich.Style
	// CursorLineStyle is the style to apply to the line the cursor is on.
	CursorLineStyle *rich.Style
	// CursorLineGutterStyle is the style to apply to the gutter of the line
	// the cursor is on. If nil, a legible Style will be generated.
	CursorLineGutterStyle *rich.Style
	// BracketMatchingStyle is the style to apply to matching brackets. If nil,
	// a legible Style will be generated.
	BracketMatchingStyle *rich.Style
	// SelectionStyle is the style of the selection. If nil a default selection
	// Style will be generated.
	SelectionStyle *rich.Style
	// SyntaxStyles maps tree-sitter names from the highlight query to Rich
	// styles.
	SyntaxStyles map[string]rich.Style

	// themeConfiguredAttributes records which attributes were set via the
	// theme object (as opposed to CSS components) (Python's
	// _theme_configured_attributes).
	themeConfiguredAttributes map[string]struct{}
}

// TextAreaThemeOption configures a TextAreaTheme created by NewTextAreaTheme.
type TextAreaThemeOption func(*TextAreaTheme)

// WithTextAreaThemeBaseStyle sets the base style of a theme (Python's
// base_style field).
func WithTextAreaThemeBaseStyle(style rich.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStyle("base_style", style) }
}

// WithTextAreaThemeBaseStylePtr sets the base style of a theme from a pointer;
// a nil pointer leaves the field as nil.
func WithTextAreaThemeBaseStylePtr(style *rich.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStylePtr("base_style", style) }
}

// WithTextAreaThemeGutterStyle sets the gutter style of a theme.
func WithTextAreaThemeGutterStyle(style rich.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStyle("gutter_style", style) }
}

// WithTextAreaThemeGutterStylePtr sets the gutter style from a pointer.
func WithTextAreaThemeGutterStylePtr(style *rich.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStylePtr("gutter_style", style) }
}

// WithTextAreaThemeCursorStyle sets the cursor style of a theme.
func WithTextAreaThemeCursorStyle(style rich.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStyle("cursor_style", style) }
}

// WithTextAreaThemeCursorStylePtr sets the cursor style from a pointer.
func WithTextAreaThemeCursorStylePtr(style *rich.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStylePtr("cursor_style", style) }
}

// WithTextAreaThemeCursorLineStyle sets the cursor line style of a theme.
func WithTextAreaThemeCursorLineStyle(style rich.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStyle("cursor_line_style", style) }
}

// WithTextAreaThemeCursorLineStylePtr sets the cursor line style from a pointer.
func WithTextAreaThemeCursorLineStylePtr(style *rich.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStylePtr("cursor_line_style", style) }
}

// WithTextAreaThemeCursorLineGutterStyle sets the cursor line gutter style.
func WithTextAreaThemeCursorLineGutterStyle(style rich.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) {
		theme.setConfiguredStyle("cursor_line_gutter_style", style)
	}
}

// WithTextAreaThemeCursorLineGutterStylePtr sets the cursor line gutter style
// from a pointer.
func WithTextAreaThemeCursorLineGutterStylePtr(style *rich.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) {
		theme.setConfiguredStylePtr("cursor_line_gutter_style", style)
	}
}

// WithTextAreaThemeBracketMatchingStyle sets the bracket matching style.
func WithTextAreaThemeBracketMatchingStyle(style rich.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStyle("bracket_matching_style", style) }
}

// WithTextAreaThemeBracketMatchingStylePtr sets the bracket matching style
// from a pointer.
func WithTextAreaThemeBracketMatchingStylePtr(style *rich.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStylePtr("bracket_matching_style", style) }
}

// WithTextAreaThemeSelectionStyle sets the selection style.
func WithTextAreaThemeSelectionStyle(style rich.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStyle("selection_style", style) }
}

// WithTextAreaThemeSelectionStylePtr sets the selection style from a pointer.
func WithTextAreaThemeSelectionStylePtr(style *rich.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) { theme.setConfiguredStylePtr("selection_style", style) }
}

// WithTextAreaThemeSyntaxStyles sets the syntax styles mapping.
func WithTextAreaThemeSyntaxStyles(styles map[string]rich.Style) TextAreaThemeOption {
	return func(theme *TextAreaTheme) {
		if styles == nil {
			styles = map[string]rich.Style{}
		}
		theme.SyntaxStyles = styles
	}
}

// setConfiguredStyle stores a style value and marks the field as configured.
func (t *TextAreaTheme) setConfiguredStyle(name string, style rich.Style) {
	value := style
	t.setConfiguredStylePtr(name, &value)
}

// setConfiguredStylePtr stores a style pointer and marks the field as
// configured when non-nil.
func (t *TextAreaTheme) setConfiguredStylePtr(name string, style *rich.Style) {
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
		SyntaxStyles:              map[string]rich.Style{},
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
func taCloneRichStylePtr(style *rich.Style) *rich.Style {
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
func taRichColorFromThemeString(value string) *rich.Color {
	if value == "" {
		return nil
	}
	parsed, err := rich.ParseColor(value)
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
		base := rich.NewStyle(rich.WithColor("#f3f3f3"), rich.WithBgcolor(t.BaseStyle.Bgcolor))
		t.BaseStyle = &base
	}

	appTheme := textArea.appTheme()

	if t.BaseStyle.Bgcolor == nil {
		base := rich.NewStyle(
			rich.WithColor(t.BaseStyle.Color),
			rich.WithBgcolor(taRichColorFromThemeString(appTheme.Surface)),
		)
		t.BaseStyle = &base
	}

	configured := t.taThemeConfigured

	getStyle := func(name string) rich.Style {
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
			cursorStyle = rich.StyleFromColor(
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
			style := rich.NewStyle(rich.WithBgcolor(richColorFromTextual(bracketMatchingBackground)))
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
			style := rich.StyleFromColor(nil, richColorFromTextual(selectionBackgroundColor))
			t.SelectionStyle = &style
		}
	}
}

// taComponentRichStyle computes the rich style for component class names
// without going through Widget.richStyleCache. The theme is applied during
// rendering (which may run concurrently with a reactive refresh that clears
// the widget's rich style cache), so this mirrors widgetComponentRichStyle
// using the component styles directly.
func taComponentRichStyle(textArea *TextArea, names []string, partial bool) rich.Style {
	if textArea == nil {
		return rich.NullStyle()
	}
	componentStyles, err := textArea.GetComponentStyles(names...)
	if err != nil {
		return rich.NullStyle()
	}
	if partial {
		return componentStyles.PartialRichStyle()
	}
	style := componentStyles.RichStyle()
	textOpacity := componentStyles.TextOpacity()
	if textOpacity < 1 && style.Bgcolor != nil {
		background := widgetColorFromRich(style.Bgcolor)
		color := background.Add(componentStyles.Color().MultiplyAlpha(textOpacity))
		added := rich.StyleFromColor(richColorFromTextual(color))
		style = style.Add(&added)
	}
	return style
}

// GetHighlight returns the Rich style corresponding to the name defined in
// the tree-sitter highlight query for the current theme (Python's
// TextAreaTheme.get_highlight).
func (t *TextAreaTheme) GetHighlight(name string) *rich.Style {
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
func taRichStyle(definition string) *rich.Style {
	style := rich.MustParseStyle(definition)
	return &style
}

// taRichSyntaxStyles builds a syntax styles mapping from style definitions.
func taRichSyntaxStyles(definitions map[string]string) map[string]rich.Style {
	styles := make(map[string]rich.Style, len(definitions))
	for name, definition := range definitions {
		styles[name] = rich.MustParseStyle(definition)
	}
	return styles
}

// builtinTextAreaThemes is Python's _BUILTIN_THEMES.
var builtinTextAreaThemes map[string]*TextAreaTheme

func init() {
	monokai := NewTextAreaTheme("monokai",
		WithTextAreaThemeBaseStyle(*taRichStyle("#f8f8f2 on #272822")),
		WithTextAreaThemeGutterStyle(*taRichStyle("#90908a on #272822")),
		WithTextAreaThemeCursorStyle(*taRichStyle("#272822 on #f8f8f0")),
		WithTextAreaThemeCursorLineStyle(*taRichStyle("on #3e3d32")),
		WithTextAreaThemeCursorLineGutterStyle(*taRichStyle("#c2c2bf on #3e3d32")),
		WithTextAreaThemeBracketMatchingStyle(*taRichStyle("bold on #838889")),
		WithTextAreaThemeSelectionStyle(*taRichStyle("on #65686a")),
		WithTextAreaThemeSyntaxStyles(taRichSyntaxStyles(map[string]string{
			"string":                    "#E6DB74",
			"string.documentation":      "#E6DB74",
			"comment":                   "#75715E",
			"heading.marker":            "#90908a",
			"keyword":                   "#F92672",
			"operator":                  "#f8f8f2",
			"repeat":                    "#F92672",
			"exception":                 "#F92672",
			"include":                   "#F92672",
			"keyword.function":          "#F92672",
			"keyword.return":            "#F92672",
			"keyword.operator":          "#F92672",
			"conditional":               "#F92672",
			"number":                    "#AE81FF",
			"float":                     "#AE81FF",
			"class":                     "#A6E22E",
			"type":                      "#A6E22E",
			"type.class":                "#A6E22E",
			"type.builtin":              "#F92672",
			"variable.builtin":          "#f8f8f2",
			"function":                  "#A6E22E",
			"function.call":             "#A6E22E",
			"method":                    "#A6E22E",
			"method.call":               "#A6E22E",
			"boolean":                   "#66D9EF italic",
			"constant.builtin":          "#66D9EF italic",
			"json.null":                 "#66D9EF italic",
			"regex.punctuation.bracket": "#F92672",
			"regex.operator":            "#F92672",
			"html.end_tag_error":        "red underline",
			"tag":                       "#F92672",
			"yaml.field":                "#F92672 bold",
			"json.label":                "#F92672 bold",
			"toml.type":                 "#F92672",
			"toml.datetime":             "#AE81FF",
			"css.property":              "#AE81FF",
			"heading":                   "#F92672 bold",
			"bold":                      "bold",
			"italic":                    "italic",
			"strikethrough":             "strike",
			"link.label":                "#F92672",
			"link.uri":                  "#66D9EF underline",
			"list.marker":               "#90908a",
			"inline_code":               "#E6DB74",
			"punctuation.bracket":       "#f8f8f2",
			"punctuation.delimiter":     "#f8f8f2",
			"punctuation.special":       "#f8f8f2",
		})),
	)

	dracula := NewTextAreaTheme("dracula",
		WithTextAreaThemeBaseStyle(*taRichStyle("#f8f8f2 on #1E1F35")),
		WithTextAreaThemeGutterStyle(*taRichStyle("#6272a4")),
		WithTextAreaThemeCursorStyle(*taRichStyle("#282a36 on #f8f8f0")),
		WithTextAreaThemeCursorLineStyle(*taRichStyle("on #282b45")),
		WithTextAreaThemeCursorLineGutterStyle(*taRichStyle("#c2c2bf bold on #282b45")),
		WithTextAreaThemeBracketMatchingStyle(*taRichStyle("bold underline on #99999d")),
		WithTextAreaThemeSelectionStyle(*taRichStyle("on #44475A")),
		WithTextAreaThemeSyntaxStyles(taRichSyntaxStyles(map[string]string{
			"string":                    "#f1fa8c",
			"string.documentation":      "#f1fa8c",
			"comment":                   "#6272a4",
			"heading.marker":            "#6272a4",
			"keyword":                   "#ff79c6",
			"operator":                  "#f8f8f2",
			"repeat":                    "#ff79c6",
			"exception":                 "#ff79c6",
			"include":                   "#ff79c6",
			"keyword.function":          "#ff79c6",
			"keyword.return":            "#ff79c6",
			"keyword.operator":          "#ff79c6",
			"conditional":               "#ff79c6",
			"number":                    "#bd93f9",
			"float":                     "#bd93f9",
			"class":                     "#50fa7b",
			"type":                      "#ff79c6",
			"type.class":                "#50fa7b",
			"type.builtin":              "#bd93f9",
			"variable.builtin":          "#f8f8f2",
			"function":                  "#50fa7b",
			"function.call":             "#50fa7b",
			"method":                    "#50fa7b",
			"method.call":               "#50fa7b",
			"boolean":                   "#50fa7b",
			"constant.builtin":          "#bd93f9",
			"json.null":                 "#bd93f9",
			"regex.punctuation.bracket": "#ff79c6",
			"regex.operator":            "#ff79c6",
			"html.end_tag_error":        "#F83333 underline",
			"tag":                       "#ff79c6",
			"yaml.field":                "#ff79c6 bold",
			"json.label":                "#ff79c6 bold",
			"toml.type":                 "#ff79c6",
			"toml.datetime":             "#bd93f9",
			"css.property":              "#bd93f9",
			"heading":                   "#ff79c6 bold",
			"bold":                      "bold",
			"italic":                    "italic",
			"strikethrough":             "strike",
			"link.label":                "#ff79c6",
			"link.uri":                  "#bd93f9 underline",
			"list.marker":               "#6272a4",
			"inline_code":               "#f1fa8c",
			"punctuation.bracket":       "#f8f8f2",
			"punctuation.delimiter":     "#f8f8f2",
			"punctuation.special":       "#f8f8f2",
		})),
	)

	darkVS := NewTextAreaTheme("vscode_dark",
		WithTextAreaThemeBaseStyle(*taRichStyle("#CCCCCC on #1F1F1F")),
		WithTextAreaThemeGutterStyle(*taRichStyle("#6E7681 on #1F1F1F")),
		WithTextAreaThemeCursorStyle(*taRichStyle("#1e1e1e on #f0f0f0")),
		WithTextAreaThemeCursorLineStyle(*taRichStyle("on #2b2b2b")),
		WithTextAreaThemeBracketMatchingStyle(*taRichStyle("bold on #3a3a3a")),
		WithTextAreaThemeCursorLineGutterStyle(*taRichStyle("#CCCCCC on #2b2b2b")),
		WithTextAreaThemeSelectionStyle(*taRichStyle("on #264F78")),
		WithTextAreaThemeSyntaxStyles(taRichSyntaxStyles(map[string]string{
			"string":                "#ce9178",
			"string.documentation":  "#ce9178",
			"comment":               "#6A9955",
			"heading.marker":        "#6E7681",
			"keyword":               "#C586C0",
			"operator":              "#CCCCCC",
			"conditional":           "#569cd6",
			"keyword.function":      "#569cd6",
			"keyword.return":        "#569cd6",
			"keyword.operator":      "#569cd6",
			"repeat":                "#569cd6",
			"exception":             "#569cd6",
			"include":               "#569cd6",
			"number":                "#b5cea8",
			"float":                 "#b5cea8",
			"class":                 "#4EC9B0",
			"type":                  "#EFCB43",
			"type.class":            "#4EC9B0",
			"type.builtin":          "#9CDCFE",
			"function":              "#DCDCAA",
			"function.call":         "#DCDCAA",
			"method":                "#4EC9B0",
			"method.call":           "#4EC9B0",
			"constructor":           "#4EC9B0",
			"boolean":               "#7DAF9C",
			"constant.builtin":      "#7DAF9C",
			"json.null":             "#7DAF9C",
			"tag":                   "#EFCB43",
			"yaml.field":            "#569cd6 bold",
			"json.label":            "#569cd6 bold",
			"toml.type":             "#569cd6",
			"toml.datetime":         "#C586C0 italic",
			"css.property":          "#569cd6",
			"heading":               "#569cd6 bold",
			"bold":                  "bold",
			"italic":                "italic",
			"strikethrough":         "strike",
			"link.uri":              "#40A6FF underline",
			"link.label":            "#569cd6",
			"list.marker":           "#6E7681",
			"inline_code":           "#ce9178",
			"info_string":           "#ce9178 bold italic",
			"punctuation.bracket":   "#CCCCCC",
			"punctuation.delimiter": "#CCCCCC",
			"punctuation.special":   "#CCCCCC",
		})),
	)

	githubLight := NewTextAreaTheme("github_light",
		WithTextAreaThemeBaseStyle(*taRichStyle("#24292e on #f0f0f0")),
		WithTextAreaThemeGutterStyle(*taRichStyle("#BBBBBB on #f0f0f0")),
		WithTextAreaThemeCursorStyle(*taRichStyle("#fafbfc on #24292e")),
		WithTextAreaThemeCursorLineStyle(*taRichStyle("on #ebebeb")),
		WithTextAreaThemeBracketMatchingStyle(*taRichStyle("#24292e underline")),
		WithTextAreaThemeCursorLineGutterStyle(*taRichStyle("#A4A4A4 on #ebebeb")),
		WithTextAreaThemeSelectionStyle(*taRichStyle("on #c8c8fa")),
		WithTextAreaThemeSyntaxStyles(taRichSyntaxStyles(map[string]string{
			"string":                "#093069",
			"string.documentation":  "#093069",
			"comment":               "#6a737d",
			"heading.marker":        "#A4A4A4",
			"type":                  "#A4A4A4",
			"type.class":            "#A4A4A4",
			"type.builtin":          "#7DAF9C",
			"keyword":               "#d73a49",
			"operator":              "#0450AE",
			"conditional":           "#CF222E",
			"keyword.function":      "#CF222E",
			"keyword.return":        "#CF222E",
			"keyword.operator":      "#CF222E",
			"repeat":                "#CF222E",
			"exception":             "#CF222E",
			"include":               "#CF222E",
			"number":                "#d73a49",
			"float":                 "#d73a49",
			"parameter":             "#24292e",
			"class":                 "#963800",
			"variable":              "#e36209",
			"function":              "#6639BB",
			"method":                "#6639BB",
			"boolean":               "#7DAF9C",
			"constant.builtin":      "#7DAF9C",
			"tag":                   "#6639BB",
			"yaml.field":            "#6639BB",
			"json.label":            "#6639BB",
			"toml.type":             "#6639BB",
			"css.property":          "#6639BB",
			"heading":               "#24292e bold",
			"bold":                  "bold",
			"italic":                "italic",
			"strikethrough":         "strike",
			"link.uri":              "#40A6FF underline",
			"link.label":            "#6639BB",
			"list.marker":           "#A4A4A4",
			"inline_code":           "#093069",
			"punctuation.bracket":   "#24292e",
			"punctuation.delimiter": "#24292e",
			"punctuation.special":   "#24292e",
		})),
	)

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

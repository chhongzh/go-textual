package textual

import (
	txdesign "github.com/chhongzh/go-textualize/design"
)

import (
	txselection "github.com/chhongzh/go-textualize/selection"
)

// theme.go is a faithful Go port of textual/theme.py.
//
// It defines the Theme dataclass (an application theme) and the builtin
// themes. Python's ThemeProvider (a command palette provider) is defined in
// It also defines ThemeProvider, a command palette provider for themes.

import (
	"reflect"
	"sort"
)

// Theme defines a theme for the application.
//
// Optional colors are represented by empty strings (Python's None).
type Theme struct {
	// Name is the name of the theme.
	Name string
	// Primary is the primary theme color.
	Primary string
	// Secondary is the secondary theme color, or "".
	Secondary string
	// Warning is the warning theme color, or "".
	Warning string
	// Error is the error theme color, or "".
	Error string
	// Success is the success theme color, or "".
	Success string
	// Accent is the accent theme color, or "".
	Accent string
	// Foreground is the foreground theme color, or "".
	Foreground string
	// Background is the background theme color, or "".
	Background string
	// Surface is the surface theme color, or "".
	Surface string
	// Panel is the panel theme color, or "".
	Panel string
	// Boost is the boost theme color, or "".
	Boost string
	// Dark selects a dark theme when true.
	Dark bool
	// LuminositySpread controls the luminosity delta of generated shades.
	LuminositySpread float64
	// TextAlpha is the default text alpha.
	TextAlpha float64
	// Variables are overrides for specific theme variables.
	Variables map[string]string
	// ANSI enables native ANSI colors when true.
	ANSI bool
}

type themeConfig struct {
	secondary        string
	warning          string
	error            string
	success          string
	accent           string
	foreground       string
	background       string
	surface          string
	panel            string
	boost            string
	dark             bool
	luminositySpread float64
	textAlpha        float64
	variables        map[string]string
	ansi             bool
}

// ThemeOption configures a Theme created with NewTheme.
type ThemeOption func(*themeConfig)

// WithThemeSecondary sets the secondary color.
func WithThemeSecondary(color string) ThemeOption {
	return func(config *themeConfig) { config.secondary = color }
}

// WithThemeWarning sets the warning color.
func WithThemeWarning(color string) ThemeOption {
	return func(config *themeConfig) { config.warning = color }
}

// WithThemeError sets the error color.
func WithThemeError(color string) ThemeOption {
	return func(config *themeConfig) { config.error = color }
}

// WithThemeSuccess sets the success color.
func WithThemeSuccess(color string) ThemeOption {
	return func(config *themeConfig) { config.success = color }
}

// WithThemeAccent sets the accent color.
func WithThemeAccent(color string) ThemeOption {
	return func(config *themeConfig) { config.accent = color }
}

// WithThemeForeground sets the foreground color.
func WithThemeForeground(color string) ThemeOption {
	return func(config *themeConfig) { config.foreground = color }
}

// WithThemeBackground sets the background color.
func WithThemeBackground(color string) ThemeOption {
	return func(config *themeConfig) { config.background = color }
}

// WithThemeSurface sets the surface color.
func WithThemeSurface(color string) ThemeOption {
	return func(config *themeConfig) { config.surface = color }
}

// WithThemePanel sets the panel color.
func WithThemePanel(color string) ThemeOption {
	return func(config *themeConfig) { config.panel = color }
}

// WithThemeBoost sets the boost color.
func WithThemeBoost(color string) ThemeOption {
	return func(config *themeConfig) { config.boost = color }
}

// WithThemeDark sets whether the theme is dark.
func WithThemeDark(dark bool) ThemeOption {
	return func(config *themeConfig) { config.dark = dark }
}

// WithThemeLuminositySpread sets the luminosity spread.
func WithThemeLuminositySpread(spread float64) ThemeOption {
	return func(config *themeConfig) { config.luminositySpread = spread }
}

// WithThemeTextAlpha sets the text alpha.
func WithThemeTextAlpha(alpha float64) ThemeOption {
	return func(config *themeConfig) { config.textAlpha = alpha }
}

// WithThemeVariables sets the theme variable overrides.
func WithThemeVariables(variables map[string]string) ThemeOption {
	return func(config *themeConfig) { config.variables = variables }
}

// WithThemeANSI enables or disables native ANSI colors.
func WithThemeANSI(ansi bool) ThemeOption {
	return func(config *themeConfig) { config.ansi = ansi }
}

// NewTheme creates a Theme with the same defaults as Python's Theme dataclass:
// Dark is true, LuminositySpread is 0.15, TextAlpha is 0.95 and ANSI is false.
func NewTheme(name, primary string, options ...ThemeOption) *Theme {
	config := themeConfig{
		dark:             true,
		luminositySpread: 0.15,
		textAlpha:        0.95,
	}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	variables := map[string]string{}
	for key, value := range config.variables {
		variables[key] = value
	}
	return &Theme{
		Name:             name,
		Primary:          primary,
		Secondary:        config.secondary,
		Warning:          config.warning,
		Error:            config.error,
		Success:          config.success,
		Accent:           config.accent,
		Foreground:       config.foreground,
		Background:       config.background,
		Surface:          config.surface,
		Panel:            config.panel,
		Boost:            config.boost,
		Dark:             config.dark,
		LuminositySpread: config.luminositySpread,
		TextAlpha:        config.textAlpha,
		Variables:        variables,
		ANSI:             config.ansi,
	}
}

// ToColorSystem creates a ColorSystem instance from this Theme (Python's
// Theme.to_color_system).
func (t *Theme) ToColorSystem() (*txdesign.DesignColorSystem, error) {
	options := []txdesign.ColorSystemOption{
		txdesign.WithColorSystemDark(t.Dark),
		txdesign.WithColorSystemLuminositySpread(t.LuminositySpread),
		txdesign.WithColorSystemTextAlpha(t.TextAlpha),
		txdesign.WithColorSystemVariables(t.Variables),
		txdesign.WithColorSystemANSI(t.ANSI),
	}
	if t.Secondary != "" {
		options = append(options, txdesign.WithColorSystemSecondary(t.Secondary))
	}
	if t.Warning != "" {
		options = append(options, txdesign.WithColorSystemWarning(t.Warning))
	}
	if t.Error != "" {
		options = append(options, txdesign.WithColorSystemError(t.Error))
	}
	if t.Success != "" {
		options = append(options, txdesign.WithColorSystemSuccess(t.Success))
	}
	if t.Accent != "" {
		options = append(options, txdesign.WithColorSystemAccent(t.Accent))
	}
	if t.Foreground != "" {
		options = append(options, txdesign.WithColorSystemForeground(t.Foreground))
	}
	if t.Background != "" {
		options = append(options, txdesign.WithColorSystemBackground(t.Background))
	}
	if t.Surface != "" {
		options = append(options, txdesign.WithColorSystemSurface(t.Surface))
	}
	if t.Panel != "" {
		options = append(options, txdesign.WithColorSystemPanel(t.Panel))
	}
	if t.Boost != "" {
		options = append(options, txdesign.WithColorSystemBoost(t.Boost))
	}
	return txdesign.NewColorSystem(t.Primary, options...)
}

// BuiltinThemeNames lists the names of the builtin themes in the insertion
// order of Python's BUILTIN_THEMES dict.
var BuiltinThemeNames = []string{
	"textual-dark",
	"textual-light",
	"nord",
	"gruvbox",
	"catppuccin-mocha",
	"dracula",
	"tokyo-night",
	"monokai",
	"flexoki",
	"catppuccin-latte",
	"catppuccin-frappe",
	"catppuccin-macchiato",
	"solarized-light",
	"solarized-dark",
	"rose-pine",
	"rose-pine-moon",
	"rose-pine-dawn",
	"atom-one-dark",
	"atom-one-light",
	"ansi-dark",
	"ansi-light",
}

// BuiltinThemes holds the builtin themes (Python's BUILTIN_THEMES).
var BuiltinThemes = map[string]*Theme{
	"textual-dark": NewTheme(
		"textual-dark",
		"#0178D4",
		WithThemeSecondary("#004578"),
		WithThemeAccent("#ffa62b"),
		WithThemeWarning("#ffa62b"),
		WithThemeError("#ba3c5b"),
		WithThemeSuccess("#4EBF71"),
		WithThemeForeground("#e0e0e0"),
	),
	"textual-light": NewTheme(
		"textual-light",
		"#004578",
		WithThemeSecondary("#0178D4"),
		WithThemeAccent("#ffa62b"),
		WithThemeWarning("#ffa62b"),
		WithThemeError("#ba3c5b"),
		WithThemeSuccess("#4EBF71"),
		WithThemeSurface("#D8D8D8"),
		WithThemePanel("#D0D0D0"),
		WithThemeBackground("#E0E0E0"),
		WithThemeDark(false),
		WithThemeVariables(map[string]string{
			"footer-key-foreground": "#0178D4",
		}),
	),
	"nord": NewTheme(
		"nord",
		"#88C0D0",
		WithThemeSecondary("#81A1C1"),
		WithThemeAccent("#B48EAD"),
		WithThemeForeground("#D8DEE9"),
		WithThemeBackground("#2E3440"),
		WithThemeSuccess("#A3BE8C"),
		WithThemeWarning("#EBCB8B"),
		WithThemeError("#BF616A"),
		WithThemeSurface("#3B4252"),
		WithThemePanel("#434C5E"),
		WithThemeVariables(map[string]string{
			"block-cursor-background":    "#88C0D0",
			"block-cursor-foreground":    "#2E3440",
			"block-cursor-text-style":    "none",
			"footer-key-foreground":      "#88C0D0",
			"input-selection-background": "#81a1c1 35%",
			"button-color-foreground":    "#2E3440",
			"button-focus-text-style":    "reverse",
		}),
	),
	"gruvbox": NewTheme(
		"gruvbox",
		"#85A598",
		WithThemeSecondary("#A89A85"),
		WithThemeWarning("#fe8019"),
		WithThemeError("#fb4934"),
		WithThemeSuccess("#b8bb26"),
		WithThemeAccent("#fabd2f"),
		WithThemeForeground("#fbf1c7"),
		WithThemeBackground("#282828"),
		WithThemeSurface("#3c3836"),
		WithThemePanel("#504945"),
		WithThemeVariables(map[string]string{
			"block-cursor-foreground":    "#fbf1c7",
			"input-selection-background": "#689d6a40",
			"button-color-foreground":    "#282828",
		}),
	),
	"catppuccin-mocha": NewTheme(
		"catppuccin-mocha",
		"#F5C2E7",
		WithThemeSecondary("#cba6f7"),
		WithThemeWarning("#FAE3B0"),
		WithThemeError("#F28FAD"),
		WithThemeSuccess("#ABE9B3"),
		WithThemeAccent("#fab387"),
		WithThemeForeground("#cdd6f4"),
		WithThemeBackground("#181825"),
		WithThemeSurface("#313244"),
		WithThemePanel("#45475a"),
		WithThemeVariables(map[string]string{
			"input-cursor-foreground":    "#11111b",
			"input-cursor-background":    "#f5e0dc",
			"input-selection-background": "#9399b2 30%",
			"border":                     "#b4befe",
			"border-blurred":             "#585b70",
			"footer-background":          "#45475a",
			"block-cursor-foreground":    "#1e1e2e",
			"block-cursor-text-style":    "none",
			"button-color-foreground":    "#181825",
		}),
	),
	"dracula": NewTheme(
		"dracula",
		"#BD93F9",
		WithThemeSecondary("#6272A4"),
		WithThemeWarning("#FFB86C"),
		WithThemeError("#FF5555"),
		WithThemeSuccess("#50FA7B"),
		WithThemeAccent("#FF79C6"),
		WithThemeBackground("#282A36"),
		WithThemeSurface("#2B2E3B"),
		WithThemePanel("#313442"),
		WithThemeForeground("#F8F8F2"),
		WithThemeVariables(map[string]string{
			"button-color-foreground": "#282A36",
		}),
	),
	"tokyo-night": NewTheme(
		"tokyo-night",
		"#BB9AF7",
		WithThemeSecondary("#7AA2F7"),
		WithThemeWarning("#E0AF68"),
		WithThemeError("#F7768E"),
		WithThemeSuccess("#9ECE6A"),
		WithThemeAccent("#FF9E64"),
		WithThemeForeground("#a9b1d6"),
		WithThemeBackground("#1A1B26"),
		WithThemeSurface("#24283B"),
		WithThemePanel("#414868"),
		WithThemeVariables(map[string]string{
			"button-color-foreground": "#24283B",
		}),
	),
	"monokai": NewTheme(
		"monokai",
		"#AE81FF",
		WithThemeSecondary("#F92672"),
		WithThemeAccent("#66D9EF"),
		WithThemeWarning("#FD971F"),
		WithThemeError("#F92672"),
		WithThemeSuccess("#A6E22E"),
		WithThemeForeground("#d6d6d6"),
		WithThemeBackground("#272822"),
		WithThemeSurface("#2e2e2e"),
		WithThemePanel("#3E3D32"),
		WithThemeVariables(map[string]string{
			"foreground-muted":           "#797979",
			"input-selection-background": "#575b6190",
			"button-color-foreground":    "#272822",
		}),
	),
	"flexoki": NewTheme(
		"flexoki",
		"#205EA6",
		WithThemeSecondary("#24837B"),
		WithThemeWarning("#AD8301"),
		WithThemeError("#AF3029"),
		WithThemeSuccess("#66800B"),
		WithThemeAccent("#9B76C8"),
		WithThemeBackground("#100F0F"),
		WithThemeSurface("#1C1B1A"),
		WithThemePanel("#282726"),
		WithThemeForeground("#FFFCF0"),
		WithThemeVariables(map[string]string{
			"input-cursor-foreground":    "#5E409D",
			"input-cursor-background":    "#FFFCF0",
			"input-selection-background": "#6F6E69 35%",
			"button-color-foreground":    "#FFFCF0",
		}),
	),
	"catppuccin-latte": NewTheme(
		"catppuccin-latte",
		"#8839EF",
		WithThemeSecondary("#DC8A78"),
		WithThemeWarning("#DF8E1D"),
		WithThemeError("#D20F39"),
		WithThemeSuccess("#40A02B"),
		WithThemeAccent("#FE640B"),
		WithThemeForeground("#4C4F69"),
		WithThemeBackground("#EFF1F5"),
		WithThemeSurface("#E6E9EF"),
		WithThemePanel("#CCD0DA"),
		WithThemeDark(false),
		WithThemeVariables(map[string]string{
			"button-color-foreground": "#EFF1F5",
		}),
	),
	"catppuccin-frappe": NewTheme(
		"catppuccin-frappe",
		"#CA9EE6",
		WithThemeSecondary("#EF9F76"),
		WithThemeWarning("#E5C890"),
		WithThemeError("#E78284"),
		WithThemeSuccess("#A6D189"),
		WithThemeAccent("#F4B8E4"),
		WithThemeForeground("#C6D0F5"),
		WithThemeBackground("#303446"),
		WithThemeSurface("#414559"),
		WithThemePanel("#51576D"),
		WithThemeDark(true),
		WithThemeVariables(map[string]string{
			"input-cursor-foreground":    "#232634",
			"input-cursor-background":    "#F2D5CF",
			"input-selection-background": "#949CBB 30%",
			"border":                     "#BABBF1",
			"border-blurred":             "#838BA7",
			"footer-background":          "#51576D",
			"block-cursor-foreground":    "#292C3C",
			"block-cursor-text-style":    "none",
			"button-color-foreground":    "#303446",
		}),
	),
	"catppuccin-macchiato": NewTheme(
		"catppuccin-macchiato",
		"#C6A0F6",
		WithThemeSecondary("#F5A97F"),
		WithThemeWarning("#EED49F"),
		WithThemeError("#ED8796"),
		WithThemeSuccess("#A6DA95"),
		WithThemeAccent("#F5BDE6"),
		WithThemeForeground("#CAD3F5"),
		WithThemeBackground("#24273A"),
		WithThemeSurface("#363A4F"),
		WithThemePanel("#494D64"),
		WithThemeDark(true),
		WithThemeVariables(map[string]string{
			"input-cursor-foreground":    "#181926",
			"input-cursor-background":    "#F4DBD6",
			"input-selection-background": "#838BA7 30%",
			"border":                     "#B7BDF8",
			"border-blurred":             "#737994",
			"footer-background":          "#494D64",
			"block-cursor-foreground":    "#1E2030",
			"block-cursor-text-style":    "none",
			"button-color-foreground":    "#24273A",
		}),
	),
	"solarized-light": NewTheme(
		"solarized-light",
		"#268bd2",
		WithThemeSecondary("#2aa198"),
		WithThemeWarning("#cb4b16"),
		WithThemeError("#dc322f"),
		WithThemeSuccess("#859900"),
		WithThemeAccent("#6c71c4"),
		WithThemeForeground("#586e75"),
		WithThemeBackground("#fdf6e3"),
		WithThemeSurface("#eee8d5"),
		WithThemePanel("#eee8d5"),
		WithThemeDark(false),
		WithThemeVariables(map[string]string{
			"button-color-foreground":       "#fdf6e3",
			"footer-background":             "#268bd2",
			"footer-key-foreground":         "#fdf6e3",
			"footer-description-foreground": "#fdf6e3",
		}),
	),
	"solarized-dark": NewTheme(
		"solarized-dark",
		"#268bd2",
		WithThemeSecondary("#2aa198"),
		WithThemeWarning("#cb4b16"),
		WithThemeError("#dc322f"),
		WithThemeSuccess("#859900"),
		WithThemeAccent("#6c71c4"),
		WithThemeBackground("#002b36"),
		WithThemeSurface("#073642"),
		WithThemePanel("#073642"),
		WithThemeForeground("#839496"),
		WithThemeDark(true),
		WithThemeVariables(map[string]string{
			"button-color-foreground":       "#fdf6e3",
			"footer-background":             "#268bd2",
			"footer-key-foreground":         "#fdf6e3",
			"footer-description-foreground": "#fdf6e3",
			"input-selection-background":    "#073642",
		}),
	),
	"rose-pine": NewTheme(
		"rose-pine",
		"#c4a7e7",
		WithThemeSecondary("#31748f"),
		WithThemeWarning("#f6c177"),
		WithThemeError("#eb6f92"),
		WithThemeSuccess("#9ccfd8"),
		WithThemeAccent("#ebbcba"),
		WithThemeForeground("#e0def4"),
		WithThemeBackground("#191724"),
		WithThemeSurface("#1f1d2e"),
		WithThemePanel("#26233a"),
		WithThemeDark(true),
		WithThemeVariables(map[string]string{
			"input-cursor-background":    "#f4ede8",
			"input-selection-background": "#403d52",
			"border":                     "#524f67",
			"border-blurred":             "#6e6a86",
			"footer-background":          "#26233a",
			"block-cursor-foreground":    "#191724",
			"block-cursor-text-style":    "none",
			"block-cursor-background":    "#c4a7e7",
		}),
	),
	"rose-pine-moon": NewTheme(
		"rose-pine-moon",
		"#c4a7e7",
		WithThemeSecondary("#3e8fb0"),
		WithThemeWarning("#f6c177"),
		WithThemeError("#eb6f92"),
		WithThemeSuccess("#9ccfd8"),
		WithThemeAccent("#ea9a97"),
		WithThemeForeground("#e0def4"),
		WithThemeBackground("#232136"),
		WithThemeSurface("#2a273f"),
		WithThemePanel("#393552"),
		WithThemeDark(true),
		WithThemeVariables(map[string]string{
			"input-cursor-background":    "#f4ede8",
			"input-selection-background": "#44415a",
			"border":                     "#56526e",
			"border-blurred":             "#6e6a86",
			"footer-background":          "#393552",
			"block-cursor-foreground":    "#232136",
			"block-cursor-text-style":    "none",
			"block-cursor-background":    "#c4a7e7",
		}),
	),
	"rose-pine-dawn": NewTheme(
		"rose-pine-dawn",
		"#907aa9",
		WithThemeSecondary("#286983"),
		WithThemeWarning("#ea9d34"),
		WithThemeError("#b4637a"),
		WithThemeSuccess("#56949f"),
		WithThemeAccent("#d7827e"),
		WithThemeForeground("#575279"),
		WithThemeBackground("#faf4ed"),
		WithThemeSurface("#fffaf3"),
		WithThemePanel("#f2e9e1"),
		WithThemeDark(false),
		WithThemeVariables(map[string]string{
			"input-cursor-background":    "#575279",
			"input-selection-background": "#dfdad9",
			"border":                     "#cecacd",
			"border-blurred":             "#9893a5",
			"footer-background":          "#f2e9e1",
			"block-cursor-foreground":    "#faf4ed",
			"block-cursor-text-style":    "none",
			"block-cursor-background":    "#575279",
		}),
	),
	"atom-one-dark": NewTheme(
		"atom-one-dark",
		"#61AFEF",
		WithThemeSecondary("#C678DD"),
		WithThemeWarning("#DEB25B"),
		WithThemeError("#F06262"),
		WithThemeSuccess("#62F062"),
		WithThemeAccent("#A378C2"),
		WithThemeForeground("#ABB2BF"),
		WithThemeBackground("#282C34"),
		WithThemeSurface("#3B414D"),
		WithThemePanel("#4F5666"),
		WithThemeDark(true),
		WithThemeLuminositySpread(0.15),
		WithThemeTextAlpha(0.95),
	),
	"atom-one-light": NewTheme(
		"atom-one-light",
		"#4078F2",
		WithThemeSecondary("#A626A4"),
		WithThemeWarning("#D8D938"),
		WithThemeError("#F23F3F"),
		WithThemeSuccess("#6CF23F"),
		WithThemeAccent("#bf9232"),
		WithThemeForeground("#383A42"),
		WithThemeBackground("#FAFAFA"),
		WithThemeSurface("#E0E0E0"),
		WithThemePanel("#CCCCCC"),
		WithThemeDark(false),
		WithThemeLuminositySpread(0.15),
		WithThemeTextAlpha(0.95),
	),
	"ansi-dark": NewTheme(
		"ansi-dark",
		"ansi_blue",
		WithThemeANSI(true),
		WithThemeSecondary("ansi_cyan"),
		WithThemeWarning("ansi_yellow"),
		WithThemeError("ansi_red"),
		WithThemeSuccess("ansi_green"),
		WithThemeAccent("ansi_green"),
		WithThemeForeground("ansi_default"),
		WithThemeBackground("ansi_default"),
		WithThemeSurface("ansi_default"),
		WithThemePanel("ansi_default"),
		WithThemeBoost("ansi_default"),
		WithThemeDark(true),
		WithThemeVariables(map[string]string{
			"ansi-background":             "ansi_black",
			"ansi-foreground":             "ansi_white",
			"border-blurred":              "ansi_black",
			"block-cursor-foreground":     "ansi_black",
			"block-cursor-background":     "ansi_white",
			"input-cursor-background":     "ansi_black",
			"input-cursor-foreground":     "ansi_bright_white",
			"input-cursor-text-style":     "none",
			"input-selection-background":  "ansi_bright_blue",
			"input-selection-foreground":  "ansi_black",
			"screen-selection-background": "ansi_bright_blue",
			"screen-selection-foreground": "ansi_black",
		}),
	),
	"ansi-light": NewTheme(
		"ansi-light",
		"ansi_blue",
		WithThemeANSI(true),
		WithThemeSecondary("ansi_cyan"),
		WithThemeWarning("ansi_bright_red"),
		WithThemeError("ansi_red"),
		WithThemeSuccess("ansi_green"),
		WithThemeAccent("ansi_magenta"),
		WithThemeForeground("ansi_default"),
		WithThemeBackground("ansi_default"),
		WithThemeSurface("ansi_default"),
		WithThemePanel("ansi_default"),
		WithThemeBoost("ansi_default"),
		WithThemeDark(false),
		WithThemeVariables(map[string]string{
			"border":                      "ansi_blue",
			"border-blurred":              "ansi_white",
			"block-cursor-foreground":     "ansi_bright_white",
			"block-cursor-background":     "ansi_blue",
			"ansi-background":             "ansi_white",
			"ansi-foreground":             "ansi_black",
			"input-cursor-background":     "ansi_bright_white",
			"input-cursor-foreground":     "ansi_black",
			"input-cursor-text-style":     "reverse",
			"input-selection-background":  "ansi_cyan",
			"input-selection-foreground":  "ansi_white",
			"scrollbar":                   "ansi_bright_blue",
			"scrollbar-hover":             "ansi_blue",
			"scrollbar-active":            "ansi_blue",
			"scrollbar-background":        "ansi_white",
			"scrollbar-corner-color":      "ansi_default",
			"scrollbar-background-hover":  "ansi_white",
			"scrollbar-background-active": "ansi_white",
			"block-hover-background":      "ansi_white",
			"screen-selection-background": "ansi_cyan",
			"screen-selection-foreground": "ansi_bright_white",
		}),
	),
}

// ---------------------------------------------------------------------------
// ThemeProvider
// ---------------------------------------------------------------------------

// ThemeCommandEntry is a theme command: the theme name and a callback that
// applies it (Python's ThemeProvider.commands returns (name, callback) tuples).
type ThemeCommandEntry struct {
	// Name is the theme name.
	Name string
	// Callback applies the theme to the app.
	Callback func()
}

// ThemeDiscoveryHit is a discovered theme command (mirrors Python's
// command.DiscoveryHit).
type ThemeDiscoveryHit struct {
	// Display is the theme name shown to the user.
	Display string
	// Command applies the theme to the app.
	Command func()
}

// ThemeHit is a theme command matching a search query (mirrors Python's
// command.Hit).
type ThemeHit struct {
	// Score is the fuzzy match score.
	Score float64
	// MatchDisplay is the highlighted theme name.
	MatchDisplay *Content
	// Command applies the theme to the app.
	Command func()
}

// ThemeProviderOption configures a ThemeProvider.
type ThemeProviderOption func(*ThemeProvider)

// WithThemeProviderMatchStyle sets the style used to highlight matched
// characters.
func WithThemeProviderMatchStyle(style Style) ThemeProviderOption {
	return func(provider *ThemeProvider) {
		value := style
		provider.MatchStyle = &value
	}
}

// ThemeProvider is a provider of themes for the command palette (Python's
// ThemeProvider).
type ThemeProvider struct {
	// App is the application whose available themes are listed.
	App any
	// MatchStyle is the style used to highlight matches, or nil for the
	// default.
	MatchStyle *Style
}

// NewThemeProvider creates a ThemeProvider for the given app.
func NewThemeProvider(app any, options ...ThemeProviderOption) *ThemeProvider {
	provider := &ThemeProvider{App: app}
	for _, option := range options {
		if option != nil {
			option(provider)
		}
	}
	return provider
}

// Matcher creates a fuzzy Matcher for the query (Python's Provider.matcher).
func (p *ThemeProvider) Matcher(query string, caseSensitive ...bool) *Matcher {
	sensitive := false
	if len(caseSensitive) > 0 {
		sensitive = caseSensitive[0]
	}
	options := []MatcherOption{WithMatcherCaseSensitive(sensitive)}
	if p != nil && p.MatchStyle != nil {
		options = append(options, WithMatcherMatchStyle(*p.MatchStyle))
	}
	return NewMatcher(query, options...)
}

// Commands returns the theme commands, sorted by theme name (Python's
// ThemeProvider.commands).
func (p *ThemeProvider) Commands() []ThemeCommandEntry {
	if p == nil {
		return nil
	}
	themes := themeProviderAvailableThemes(p.App)
	entries := make([]ThemeCommandEntry, 0, len(themes))
	for _, theme := range themes {
		name := theme.Name
		app := p.App
		entries = append(entries, ThemeCommandEntry{
			Name: name,
			Callback: func() {
				themeProviderSetTheme(app, name)
			},
		})
	}
	sort.SliceStable(entries, func(left, right int) bool {
		return entries[left].Name < entries[right].Name
	})
	return entries
}

// Discover returns the discovery hits for all themes (Python's
// ThemeProvider.discover).
func (p *ThemeProvider) Discover() []ThemeDiscoveryHit {
	if p == nil {
		return nil
	}
	commands := p.Commands()
	hits := make([]ThemeDiscoveryHit, 0, len(commands))
	for _, command := range commands {
		hits = append(hits, ThemeDiscoveryHit{Display: command.Name, Command: command.Callback})
	}
	return hits
}

// Search returns the theme hits matching query (Python's
// ThemeProvider.search).
func (p *ThemeProvider) Search(query string) []ThemeHit {
	if p == nil {
		return nil
	}
	matcher := p.Matcher(query)
	hits := make([]ThemeHit, 0)
	for _, command := range p.Commands() {
		score := matcher.Match(command.Name)
		if score > 0 {
			hits = append(hits, ThemeHit{
				Score:        score,
				MatchDisplay: matcher.Highlight(command.Name),
				Command:      command.Callback,
			})
		}
	}
	return hits
}

// themeProviderAvailableThemes extracts the available themes from an app,
// accepting a method or field (Python's App.available_themes).
func themeProviderAvailableThemes(app any) []*Theme {
	if app == nil {
		return nil
	}
	switch provider := app.(type) {
	case interface{ AvailableThemes() map[string]*Theme }:
		return themeProviderMapValues(provider.AvailableThemes())
	case interface{ AvailableThemes() map[string]Theme }:
		values := provider.AvailableThemes()
		themes := make([]*Theme, 0, len(values))
		for _, theme := range values {
			copied := theme
			themes = append(themes, &copied)
		}
		return themes
	}
	var value reflect.Value
	if method, ok := txselection.SelectionMethod(app, "AvailableThemes"); ok && method.Type().NumIn() == 0 {
		results, ok := txselection.SelectionSafeCall(method, nil)
		if ok && len(results) > 0 {
			value = results[0]
		}
	}
	if !value.IsValid() {
		if field, ok := txselection.SelectionField(app, "AvailableThemes"); ok {
			value = field
		}
	}
	if !value.IsValid() {
		return nil
	}
	for value.Kind() == reflect.Interface || value.Kind() == reflect.Ptr {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	themes := make([]*Theme, 0)
	switch value.Kind() {
	case reflect.Map:
		iter := value.MapRange()
		for iter.Next() {
			themes = append(themes, themeProviderThemeFromValue(iter.Value()))
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < value.Len(); i++ {
			themes = append(themes, themeProviderThemeFromValue(value.Index(i)))
		}
	}
	filtered := themes[:0]
	for _, theme := range themes {
		if theme != nil {
			filtered = append(filtered, theme)
		}
	}
	return filtered
}

func themeProviderMapValues(themes map[string]*Theme) []*Theme {
	result := make([]*Theme, 0, len(themes))
	for _, theme := range themes {
		if theme != nil {
			result = append(result, theme)
		}
	}
	return result
}

func themeProviderThemeFromValue(value reflect.Value) *Theme {
	for value.IsValid() && (value.Kind() == reflect.Interface || value.Kind() == reflect.Ptr) {
		if value.IsNil() {
			return nil
		}
		if theme, ok := value.Interface().(*Theme); ok {
			return theme
		}
		if theme, ok := value.Interface().(Theme); ok {
			copied := theme
			return &copied
		}
		value = value.Elem()
	}
	if !value.IsValid() {
		return nil
	}
	if value.CanInterface() {
		if theme, ok := value.Interface().(Theme); ok {
			copied := theme
			return &copied
		}
	}
	// Fall back to reading a Name field.
	if value.Kind() == reflect.Struct {
		if field := value.FieldByName("Name"); field.IsValid() && field.Kind() == reflect.String {
			return &Theme{Name: field.String()}
		}
	}
	return nil
}

// themeProviderSetTheme applies the named theme to the app, accepting a
// SetTheme method or a Theme field (Python's `app.theme = name`).
func themeProviderSetTheme(app any, name string) {
	if app == nil {
		return
	}
	switch setter := app.(type) {
	case interface{ SetTheme(string) }:
		setter.SetTheme(name)
		return
	case interface{ SetTheme(string) error }:
		_ = setter.SetTheme(name)
		return
	}
	if method, ok := txselection.SelectionMethod(app, "SetTheme"); ok && method.Type().NumIn() == 1 {
		argType := method.Type().In(0)
		arg := reflect.ValueOf(name)
		if arg.Type().AssignableTo(argType) {
			_, _ = txselection.SelectionSafeCall(method, []reflect.Value{arg})
			return
		}
	}
	if field, ok := txselection.SelectionField(app, "Theme"); ok && field.CanSet() && field.Kind() == reflect.String {
		field.SetString(name)
	}
}

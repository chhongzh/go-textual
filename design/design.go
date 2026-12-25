package design

import (
	"fmt"
	"strings"

	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richpadding "github.com/chhongzh/go-rich/padding"
	richtable "github.com/chhongzh/go-rich/table"
	txcolor "github.com/chhongzh/go-textualize/color"
)

// NumberOfShades is the number of lighten/darken shades generated for each
// color (Python: NUMBER_OF_SHADES).
const NumberOfShades = 3

// Default dark and light background and surface colors.
const (
	// DefaultDarkBackground is where no content exists.
	DefaultDarkBackground = "#121212"
	// DefaultDarkSurface is what text usually goes on top of.
	DefaultDarkSurface = "#1e1e1e"
	// DefaultLightSurface is the default light surface color.
	DefaultLightSurface = "#f5f5f5"
	// DefaultLightBackground is the default light background color.
	DefaultLightBackground = "#efefef"
)

const (
	// colorSystemPrimaryBackground is the primary background color name.
	colorSystemPrimaryBackground = "primary-background"
	// colorSystemSecondaryBackground is the secondary background color name.
	colorSystemSecondaryBackground = "secondary-background"
	// colorSystemANSIDefault is the CSS value for the terminal default color.
	colorSystemANSIDefault = "ansi_default"
	// colorSystemTransparent is the CSS value for a transparent color.
	colorSystemTransparent = "transparent"
	// colorSystemANSIBlack is the CSS value for ANSI black.
	colorSystemANSIBlack = "ansi_black"
	// colorSystemANSICyan is the CSS value for ANSI cyan.
	colorSystemANSICyan = "ansi_cyan"
)

// ColorSystemColorNames are the names of the base colors of a ColorSystem
// (Python's ColorSystem.COLOR_NAMES).
var ColorSystemColorNames = []string{
	"primary",
	"secondary",
	"background",
	colorSystemPrimaryBackground,
	colorSystemSecondaryBackground,
	"surface",
	"panel",
	"boost",
	"warning",
	"error",
	"success",
	"accent",
}

// ColorSystem defines a standard set of colors and variations for building a
// UI.
//
// Primary is the main theme color; Secondary is a second theme color.
//
//nolint:revive // legacy exported name
type DesignColorSystem struct {
	// Primary is the main theme color. It is always set when constructed with
	// NewColorSystem.
	Primary *txcolor.Color
	// Secondary is a second theme color, or nil.
	Secondary *txcolor.Color
	// Warning is the warning color, or nil.
	Warning *txcolor.Color
	// Error is the error color, or nil.
	Error *txcolor.Color
	// Success is the success color, or nil.
	Success *txcolor.Color
	// Accent is the accent color, or nil.
	Accent *txcolor.Color
	// Foreground is the text color, or nil.
	Foreground *txcolor.Color
	// Background is the background color, or nil.
	Background *txcolor.Color
	// Surface is the surface color, or nil.
	Surface *txcolor.Color
	// Panel is the panel color, or nil.
	Panel *txcolor.Color
	// Boost is the boost color, or nil.
	Boost *txcolor.Color
	// Dark selects a dark color scheme when true.
	Dark bool
	// LuminositySpread controls the luminosity delta of generated shades.
	LuminositySpread float64
	// TextAlpha is the default text alpha.
	TextAlpha float64
	// Variables are overrides for specific generated variables.
	Variables map[string]string
	// ANSI generates an ANSI theme when true.
	ANSI bool
}

type colorSystemConfig struct {
	secondary        *string
	warning          *string
	error            *string
	success          *string
	accent           *string
	foreground       *string
	background       *string
	surface          *string
	panel            *string
	boost            *string
	dark             bool
	luminositySpread float64
	textAlpha        float64
	variables        map[string]string
	ansi             bool
}

// ColorSystemOption configures a ColorSystem created with NewColorSystem.
type ColorSystemOption func(*colorSystemConfig)

// WithColorSystemSecondary sets the secondary color.
func WithColorSystemSecondary(color string) ColorSystemOption {
	return func(config *colorSystemConfig) { config.secondary = &color }
}

// WithColorSystemWarning sets the warning color.
func WithColorSystemWarning(color string) ColorSystemOption {
	return func(config *colorSystemConfig) { config.warning = &color }
}

// WithColorSystemError sets the error color.
func WithColorSystemError(color string) ColorSystemOption {
	return func(config *colorSystemConfig) { config.error = &color }
}

// WithColorSystemSuccess sets the success color.
func WithColorSystemSuccess(color string) ColorSystemOption {
	return func(config *colorSystemConfig) { config.success = &color }
}

// WithColorSystemAccent sets the accent color.
func WithColorSystemAccent(color string) ColorSystemOption {
	return func(config *colorSystemConfig) { config.accent = &color }
}

// WithColorSystemForeground sets the foreground color.
func WithColorSystemForeground(color string) ColorSystemOption {
	return func(config *colorSystemConfig) { config.foreground = &color }
}

// WithColorSystemBackground sets the background color.
func WithColorSystemBackground(color string) ColorSystemOption {
	return func(config *colorSystemConfig) { config.background = &color }
}

// WithColorSystemSurface sets the surface color.
func WithColorSystemSurface(color string) ColorSystemOption {
	return func(config *colorSystemConfig) { config.surface = &color }
}

// WithColorSystemPanel sets the panel color.
func WithColorSystemPanel(color string) ColorSystemOption {
	return func(config *colorSystemConfig) { config.panel = &color }
}

// WithColorSystemBoost sets the boost color.
func WithColorSystemBoost(color string) ColorSystemOption {
	return func(config *colorSystemConfig) { config.boost = &color }
}

// WithColorSystemDark sets whether the color system is dark.
func WithColorSystemDark(dark bool) ColorSystemOption {
	return func(config *colorSystemConfig) { config.dark = dark }
}

// WithColorSystemLuminositySpread sets the luminosity spread.
func WithColorSystemLuminositySpread(spread float64) ColorSystemOption {
	return func(config *colorSystemConfig) { config.luminositySpread = spread }
}

// WithColorSystemTextAlpha sets the text alpha.
func WithColorSystemTextAlpha(alpha float64) ColorSystemOption {
	return func(config *colorSystemConfig) { config.textAlpha = alpha }
}

// WithColorSystemVariables sets the variable overrides.
func WithColorSystemVariables(variables map[string]string) ColorSystemOption {
	return func(config *colorSystemConfig) { config.variables = variables }
}

// WithColorSystemANSI sets whether to generate an ANSI theme.
func WithColorSystemANSI(ansi bool) ColorSystemOption {
	return func(config *colorSystemConfig) { config.ansi = ansi }
}

func parseOptionalColor(text *string) (*txcolor.Color, error) {
	if text == nil {
		return nil, nil //nolint:nilnil // an omitted optional color is represented by nil
	}
	color, err := txcolor.ParseColor(*text)
	if err != nil {
		return nil, err
	}
	return &color, nil
}

// NewColorSystem creates a ColorSystem (Python's ColorSystem.__init__).
//
// primary is required. Optional colors may be supplied with options such as
// WithColorSystemSecondary. The default values match Python: Dark is false,
// LuminositySpread is 0.15, TextAlpha is 0.95 and ANSI is false.
func NewColorSystem(primary string, options ...ColorSystemOption) (*DesignColorSystem, error) {
	config := colorSystemConfig{
		luminositySpread: 0.15,
		textAlpha:        0.95,
	}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	primaryColor, err := txcolor.ParseColor(primary)
	if err != nil {
		return nil, err
	}
	system := &DesignColorSystem{
		Primary:          &primaryColor,
		Dark:             config.dark,
		LuminositySpread: config.luminositySpread,
		TextAlpha:        config.textAlpha,
		ANSI:             config.ansi,
	}
	if config.variables != nil {
		system.Variables = make(map[string]string, len(config.variables))
		for key, value := range config.variables {
			system.Variables[key] = value
		}
	} else {
		system.Variables = map[string]string{}
	}
	for _, target := range []struct {
		text *string
		dest **txcolor.Color
	}{
		{config.secondary, &system.Secondary},
		{config.warning, &system.Warning},
		{config.error, &system.Error},
		{config.success, &system.Success},
		{config.accent, &system.Accent},
		{config.foreground, &system.Foreground},
		{config.background, &system.Background},
		{config.surface, &system.Surface},
		{config.panel, &system.Panel},
		{config.boost, &system.Boost},
	} {
		color, err := parseOptionalColor(target.text)
		if err != nil {
			return nil, err
		}
		*target.dest = color
	}
	return system, nil
}

// Shades returns the names of the colors and derived shades (Python's
// ColorSystem.shades property).
func (c *DesignColorSystem) Shades() []string {
	shades := make([]string, 0, len(ColorSystemColorNames)*(2*NumberOfShades+1))
	for _, color := range ColorSystemColorNames {
		for shadeNumber := -NumberOfShades; shadeNumber <= NumberOfShades; shadeNumber++ {
			switch {
			case shadeNumber < 0:
				shades = append(shades, fmt.Sprintf("%s-darken-%d", color, -shadeNumber))
			case shadeNumber > 0:
				shades = append(shades, fmt.Sprintf("%s-lighten-%d", color, shadeNumber))
			default:
				shades = append(shades, color)
			}
		}
	}
	return shades
}

// GetOrDefault gets the value of a color variable, or the default value if not
// set.
func (c *DesignColorSystem) GetOrDefault(name, defaultValue string) string {
	if c.Variables != nil {
		if value, ok := c.Variables[name]; ok {
			return value
		}
	}
	return defaultValue
}

// Generate generates a mapping of color name on to a CSS color
// (Python's ColorSystem.generate).
func (c *DesignColorSystem) Generate() map[string]string {
	if c.ANSI {
		return c.generateANSI()
	}
	return c.generate()
}

// colorSystemPrimary returns the primary color, or a zero color if a
// ColorSystem was constructed without NewColorSystem.
func (c *DesignColorSystem) colorSystemPrimary() txcolor.Color {
	if c.Primary == nil {
		return txcolor.Color{}
	}
	return *c.Primary
}

// colorSystemOr returns *value if set, otherwise fallback.
func colorSystemOr(value *txcolor.Color, fallback txcolor.Color) txcolor.Color {
	if value == nil {
		return fallback
	}
	return *value
}

// colorSystemMustParse parses a color known to be valid.
func colorSystemMustParse(text string) txcolor.Color {
	color, err := txcolor.ParseColor(text)
	if err != nil {
		return txcolor.Color{}
	}
	return color
}

func (c *DesignColorSystem) generateANSI() map[string]string {
	primary := c.colorSystemPrimary()
	secondary := colorSystemOr(c.Secondary, primary)
	warning := colorSystemOr(c.Warning, primary)
	errorColor := colorSystemOr(c.Error, secondary)
	success := colorSystemOr(c.Success, secondary)
	accent := colorSystemOr(c.Accent, primary)

	background := colorSystemANSIDefault
	if c.Background != nil {
		background = c.Background.Hex()
	}
	foreground := colorSystemANSIDefault
	if c.Foreground != nil {
		foreground = c.Foreground.Hex()
	}

	colors := map[string]string{
		"primary":                         primary.Hex(),
		"secondary":                       secondary.Hex(),
		"warning":                         warning.Hex(),
		"error":                           errorColor.Hex(),
		"success":                         success.Hex(),
		"accent":                          accent.Hex(),
		"background":                      background,
		"foreground":                      foreground,
		colorSystemPrimaryBackground:      background,
		colorSystemSecondaryBackground:    background,
		"boost":                           colorSystemTransparent,
		"surface":                         colorSystemTransparent,
		"text":                            colorSystemANSIDefault,
		"text-muted":                      "ansi_default 50%",
		"text-disabled":                   "ansi_default 50%",
		"text-primary":                    primary.Hex(),
		"text-secondary":                  secondary.Hex(),
		"text-warning":                    warning.Hex(),
		"text-error":                      errorColor.Hex(),
		"text-success":                    success.Hex(),
		"text-accent":                     accent.Hex(),
		"panel":                           colorSystemTransparent,
		"primary-muted":                   primary.Hex() + " 50%",
		"secondary-muted":                 secondary.Hex() + " 50%",
		"warning-muted":                   warning.Hex() + " 50%",
		"error-muted":                     errorColor.Hex() + " 50%",
		"success-muted":                   success.Hex() + " 50%",
		"accent-muted":                    accent.Hex() + " 50%",
		"foreground-muted":                "ansi_default 50%",
		"background-muted":                "ansi_default 50%",
		"block-cursor-foreground":         colorSystemANSIDefault,
		"block-cursor-background":         "ansi_magenta",
		"block-cursor-text-style":         "bold",
		"block-cursor-blurred-foreground": colorSystemANSIDefault,
		"block-cursor-blurred-background": colorSystemANSIDefault,
		"block-cursor-blurred-text-style": "none",
		"block-hover-background":          colorSystemANSIDefault,
		"border":                          "ansi_magenta",
		"border-blurred":                  colorSystemANSIBlack,
		"surface-actrive":                 colorSystemTransparent,
		"scrollbar":                       "ansi_blue",
		"scrollbar-hover":                 "ansi_blue",
		"scrollbar-active":                "ansi_bright_blue",
		"scrollbar-background":            colorSystemANSIBlack,
		"scrollbar-corner-color":          colorSystemANSIDefault,
		"scrollbar-background-hover":      colorSystemANSIBlack,
		"scrollbar-background-active":     colorSystemANSIBlack,
		"link-style":                      "underline",
		"link-background":                 colorSystemTransparent,
		"link-background-hover":           "ansi_bright_blue",
		"link-color":                      "ansi_blue",
		"link-color-hover":                "ansi_bright_white",
		"link-style-hover":                "not underline",
		"footer-foreground":               colorSystemANSIDefault,
		"footer-background":               colorSystemANSIDefault,
		"footer-key-foreground":           "ansi_magenta",
		"footer-key-background":           colorSystemTransparent,
		"footer-description-foreground":   colorSystemANSIDefault,
		"footer-description-background":   colorSystemANSIDefault,
		"footer-item-background":          colorSystemANSIDefault,
		"input-cursor-background":         colorSystemANSIDefault,
		"input-cursor-foreground":         colorSystemANSIDefault,
		"input-cursor-text-style":         "reverse",
		"input-selection-background":      colorSystemANSICyan,
		"input-selection-foreground":      colorSystemANSIDefault,
		"markdown-h1-color":               "ansi_magenta",
		"markdown-h1-background":          colorSystemTransparent,
		"markdown-h1-text-style":          "bold",
		"markdown-h2-color":               "ansi_bright_blue",
		"markdown-h2-background":          colorSystemTransparent,
		"markdown-h2-text-style":          "underline",
		"markdown-h3-color":               "ansi_blue",
		"markdown-h3-background":          colorSystemTransparent,
		"markdown-h3-text-style":          "none",
		"markdown-h4-color":               colorSystemANSICyan,
		"markdown-h4-background":          colorSystemTransparent,
		"markdown-h4-text-style":          "bold",
		"markdown-h5-color":               colorSystemANSICyan,
		"markdown-h5-background":          colorSystemTransparent,
		"markdown-h5-text-style":          "none",
		"markdown-h6-color":               colorSystemANSICyan,
		"markdown-h6-background":          colorSystemTransparent,
		"markdown-h6-text-style":          "underline",
		"button-foreground":               colorSystemANSIDefault,
		"button-color-foreground":         colorSystemANSIDefault,
		"button-focus-text-style":         "b reverse",
		"screen-selection-background":     colorSystemANSICyan,
		"screen-selection-foreground":     colorSystemANSIBlack,
	}

	shadeColors := []string{
		"primary",
		"secondary",
		colorSystemPrimaryBackground,
		colorSystemSecondaryBackground,
		"background",
		"foreground",
		"panel",
		"boost",
		"surface",
		"warning",
		"error",
		"success",
		"accent",
	}
	for shade := 1; shade <= NumberOfShades; shade++ {
		for _, colorName := range shadeColors {
			colors[fmt.Sprintf("%s-lighten-%d", colorName, shade)] = colors[colorName]
			colors[fmt.Sprintf("%s-darken-%d", colorName, shade)] = colors[colorName]
		}
	}
	for key, value := range c.Variables {
		colors[key] = value
	}
	return colors
}

// colorSystemShade is a single shade suffix and its luminosity delta.
type colorSystemShade struct {
	suffix string
	delta  float64
}

// colorSystemLuminosityRange yields shade suffixes and luminosity deltas from
// darken to lighten (Python's luminosity_range).
func colorSystemLuminosityRange(spread float64) []colorSystemShade {
	step := spread / 2
	ranges := make([]colorSystemShade, 0, 2*NumberOfShades+1)
	for n := -NumberOfShades; n <= NumberOfShades; n++ {
		var label string
		switch {
		case n < 0:
			label = "-darken"
		case n > 0:
			label = "-lighten"
		}
		suffix := label
		if n != 0 {
			abs := n
			if n < 0 {
				abs = -n
			}
			suffix = label + "-" + fmt.Sprint(abs)
		}
		ranges = append(ranges, colorSystemShade{suffix: suffix, delta: float64(n) * step})
	}
	return ranges
}

// colorSystemBase holds the six named colors derived from a DesignColorSystem.
type colorSystemBase struct {
	primary   txcolor.Color
	secondary txcolor.Color
	warning   txcolor.Color
	error     txcolor.Color
	success   txcolor.Color
	accent    txcolor.Color
}

// baseColors derives the named base colors, falling back to primary and
// secondary exactly like Python's ColorSystem.__init__.
func (c *DesignColorSystem) baseColors() *colorSystemBase {
	primary := c.colorSystemPrimary()
	secondary := colorSystemOr(c.Secondary, primary)
	return &colorSystemBase{
		primary:   primary,
		secondary: secondary,
		warning:   colorSystemOr(c.Warning, primary),
		error:     colorSystemOr(c.Error, secondary),
		success:   colorSystemOr(c.Success, secondary),
		accent:    colorSystemOr(c.Accent, primary),
	}
}

// colorSystemState carries the derived colors used while assembling the
// generated color map.
type colorSystemState struct {
	background       txcolor.Color
	surface          txcolor.Color
	foreground       txcolor.Color
	panel            txcolor.Color
	boost            txcolor.Color
	dark             bool
	luminositySpread float64
	base             *colorSystemBase
}

// namedColor pairs a generated color name with its value.
type namedColor struct {
	name  string
	color txcolor.Color
}

func (c *DesignColorSystem) generate() map[string]string {
	get := c.GetOrDefault
	colors := map[string]string{}

	state := c.generateBaseState(colors)
	base := state.base

	if !state.foreground.ANSI.Set {
		colors["text"] = get("text", "auto 87%")
		colors["text-muted"] = get("text-muted", "auto 60%")
		colors["text-disabled"] = get("text-disabled", "auto 38%")
	} else {
		colors["text"] = colorSystemANSIDefault
		colors["text-muted"] = colorSystemANSIDefault
		colors["text-disabled"] = colorSystemANSIDefault
	}

	colors["primary-muted"] = get("primary-muted", base.primary.Blend(state.background, 0.7).Hex())
	colors["secondary-muted"] = get("secondary-muted", base.secondary.Blend(state.background, 0.7).Hex())
	colors["accent-muted"] = get("accent-muted", base.accent.Blend(state.background, 0.7).Hex())
	colors["warning-muted"] = get("warning-muted", base.warning.Blend(state.background, 0.7).Hex())
	colors["error-muted"] = get("error-muted", base.error.Blend(state.background, 0.7).Hex())
	colors["success-muted"] = get("success-muted", base.success.Blend(state.background, 0.7).Hex())

	colors["foreground-muted"] = get("foreground-muted", state.foreground.WithAlpha(0.6).Hex())
	colors["foreground-disabled"] = get("foreground-disabled", state.foreground.WithAlpha(0.38).Hex())

	c.generateChromeColors(colors, state)
	c.generateMarkdownColors(colors, state)

	colors["button-foreground"] = get("button-foreground", state.foreground.Hex())
	colors["button-color-foreground"] = get("button-color-foreground", colors["text"])
	colors["button-focus-text-style"] = get("button-focus-text-style", "b reverse")

	colors["ansi-background"] = colorSystemTransparent
	colors["ansi-foreground"] = colorSystemTransparent

	colors["screen-selection-background"] = get("screen-selection-background", base.primary.WithAlpha(0.5).Hex())
	colors["screen-selection-foreground"] = get("screen-selection-foreground", colorSystemTransparent)

	return colors
}

// generateBaseState populates colors with the text and shade entries and
// returns the derived colors used by the remaining generation steps.
func (c *DesignColorSystem) generateBaseState(colors map[string]string) *colorSystemState {
	base := c.baseColors()
	dark := c.Dark

	var background, surface txcolor.Color
	if dark {
		background = colorSystemOr(c.Background, colorSystemMustParse(DefaultDarkBackground))
		surface = colorSystemOr(c.Surface, colorSystemMustParse(DefaultDarkSurface))
	} else {
		background = colorSystemOr(c.Background, colorSystemMustParse(DefaultLightBackground))
		surface = colorSystemOr(c.Surface, colorSystemMustParse(DefaultLightSurface))
	}

	foreground := background.Inverse()
	if c.Foreground != nil {
		foreground = *c.Foreground
	}

	panel, boost := c.generatePanelColors(colors, background, surface, dark, base)
	state := &colorSystemState{
		background:       background,
		surface:          surface,
		foreground:       foreground,
		panel:            panel,
		boost:            boost,
		dark:             dark,
		luminositySpread: c.LuminositySpread,
		base:             base,
	}
	c.generateShadeColors(colors, state)
	return state
}

// generatePanelColors sets the text-* colors and computes the panel and boost
// colors for the given background.
func (c *DesignColorSystem) generatePanelColors(
	colors map[string]string,
	background, surface txcolor.Color,
	dark bool,
	base *colorSystemBase,
) (panel, boost txcolor.Color) {
	if background.ANSI.Set {
		colors["text-primary"] = base.primary.Hex()
		colors["text-secondary"] = base.secondary.Hex()
		colors["text-warning"] = base.warning.Hex()
		colors["text-error"] = base.error.Hex()
		colors["text-success"] = base.success.Hex()
		colors["text-accent"] = base.accent.Hex()
		if c.Panel != nil {
			return *c.Panel, txcolor.Transparent
		}
		return txcolor.Transparent, txcolor.Transparent
	}
	contrastText := background.GetContrastText(1.0)
	colors["text-primary"] = contrastText.Tint(base.primary.WithAlpha(0.66)).Hex()
	colors["text-secondary"] = contrastText.Tint(base.secondary.WithAlpha(0.66)).Hex()
	colors["text-warning"] = contrastText.Tint(base.warning.WithAlpha(0.66)).Hex()
	colors["text-error"] = contrastText.Tint(base.error.WithAlpha(0.66)).Hex()
	colors["text-success"] = contrastText.Tint(base.success.WithAlpha(0.66)).Hex()
	colors["text-accent"] = contrastText.Tint(base.accent.WithAlpha(0.66)).Hex()
	if c.Panel != nil {
		return *c.Panel, txcolor.Transparent
	}
	panel = surface.Blend(base.primary, 0.1, 1)
	if dark {
		if c.Boost != nil {
			boost = *c.Boost
		} else {
			boost = contrastText.WithAlpha(0.04)
		}
		panel = panel.Add(boost)
	}
	return panel, boost
}

// generateShadeColors fills the base colors and their lighten/darken shades.
func (c *DesignColorSystem) generateShadeColors(colors map[string]string, state *colorSystemState) {
	get := c.GetOrDefault
	base := state.base
	baseColors := []namedColor{
		{"primary", base.primary},
		{"secondary", base.secondary},
		{colorSystemPrimaryBackground, base.primary},
		{colorSystemSecondaryBackground, base.secondary},
		{"background", state.background},
		{"foreground", state.foreground},
		{"panel", state.panel},
		{"boost", state.boost},
		{"surface", state.surface},
		{"warning", base.warning},
		{"error", base.error},
		{"success", base.success},
		{"accent", base.accent},
	}
	darkShades := map[string]bool{
		colorSystemPrimaryBackground:   true,
		colorSystemSecondaryBackground: true,
	}
	shadeRange := colorSystemLuminosityRange(state.luminositySpread)
	for _, named := range baseColors {
		isDarkShade := state.dark && darkShades[named.name]
		for _, shade := range shadeRange {
			key := named.name + shade.suffix
			switch {
			case named.color.ANSI.Set:
				colors[key] = named.color.Hex()
			case isDarkShade:
				darkBackground := state.background.Blend(named.color, 0.15, 1.0)
				if _, ok := c.Variables[key]; !ok {
					shadeColor := darkBackground.Blend(txcolor.White, state.luminositySpread+shade.delta, 1.0).Clamped()
					colors[key] = shadeColor.Hex()
				} else {
					colors[key] = c.Variables[key]
				}
			default:
				colors[key] = get(key, named.color.Lighten(shade.delta).Hex())
			}
		}
	}
}

// generateChromeColors sets the block cursor, border, scrollbar, link, footer,
// and input colors.
func (c *DesignColorSystem) generateChromeColors(colors map[string]string, state *colorSystemState) {
	get := c.GetOrDefault
	base := state.base

	colors["block-cursor-foreground"] = get("block-cursor-foreground", colors["text"])
	colors["block-cursor-background"] = get("block-cursor-background", base.primary.Hex())
	colors["block-cursor-text-style"] = get("block-cursor-text-style", "bold")
	colors["block-cursor-blurred-foreground"] = get("block-cursor-blurred-foreground", state.foreground.Hex())
	colors["block-cursor-blurred-background"] = get("block-cursor-blurred-background", base.primary.WithAlpha(0.3).Hex())
	colors["block-cursor-blurred-text-style"] = get("block-cursor-blurred-text-style", "none")
	colors["block-hover-background"] = get("block-hover-background", state.boost.WithAlpha(0.1).Hex())

	colors["border"] = get("border", base.primary.Hex())
	colors["border-blurred"] = get("border-blurred", state.surface.Darken(0.025).Hex())

	colors["surface-active"] = get("surface-active", state.surface.Lighten(c.LuminositySpread/2.5).Hex())

	colors["scrollbar"] = get("scrollbar",
		colorSystemMustParse(colors["background-darken-1"]).Add(base.primary.WithAlpha(0.4)).Hex())
	colors["scrollbar-hover"] = get("scrollbar-hover",
		colorSystemMustParse(colors["background-darken-1"]).Add(base.primary.WithAlpha(0.5)).Hex())
	colors["scrollbar-active"] = get("scrollbar-active", base.primary.Hex())
	colors["scrollbar-background"] = get("scrollbar-background", colors["background-darken-1"])
	colors["scrollbar-corner-color"] = get("scrollbar-corner-color", colors["scrollbar-background"])
	colors["scrollbar-background-hover"] = get("scrollbar-background-hover", colors["scrollbar-background"])
	colors["scrollbar-background-active"] = get("scrollbar-background-active", colors["scrollbar-background"])

	colors["link-background"] = get("link-background", "initial")
	colors["link-background-hover"] = get("link-background-hover", base.primary.Hex())
	colors["link-color"] = get("link-color", colors["text"])
	colors["link-style"] = get("link-style", "underline")
	colors["link-color-hover"] = get("link-color-hover", colors["text"])
	colors["link-style-hover"] = get("link-style-hover", "bold not underline")

	colors["footer-foreground"] = get("footer-foreground", state.foreground.Hex())
	colors["footer-background"] = get("footer-background", state.panel.Hex())

	colors["footer-key-foreground"] = get("footer-key-foreground", base.accent.Hex())
	colors["footer-key-background"] = get("footer-key-background", colorSystemTransparent)

	colors["footer-description-foreground"] = get("footer-description-foreground", state.foreground.Hex())
	colors["footer-description-background"] = get("footer-description-background", colorSystemTransparent)

	colors["footer-item-background"] = get("footer-item-background", colorSystemTransparent)

	colors["input-cursor-background"] = get("input-cursor-background", state.foreground.Hex())
	colors["input-cursor-foreground"] = get("input-cursor-foreground", state.background.Hex())
	colors["input-cursor-text-style"] = get("input-cursor-text-style", "none")
	colors["input-selection-background"] = get("input-selection-background",
		colorSystemMustParse(colors["primary-lighten-1"]).WithAlpha(0.4).Hex())
	colors["input-selection-foreground"] = get("input-selection-foreground", state.foreground.Hex())
}

// generateMarkdownColors sets the markdown heading colors.
func (c *DesignColorSystem) generateMarkdownColors(colors map[string]string, state *colorSystemState) {
	get := c.GetOrDefault
	base := state.base

	colors["markdown-h1-color"] = get("markdown-h1-color", base.primary.Hex())
	colors["markdown-h1-background"] = get("markdown-h1-background", colorSystemTransparent)
	colors["markdown-h1-text-style"] = get("markdown-h1-text-style", "bold")

	colors["markdown-h2-color"] = get("markdown-h2-color", base.primary.Hex())
	colors["markdown-h2-background"] = get("markdown-h2-background", colorSystemTransparent)
	colors["markdown-h2-text-style"] = get("markdown-h2-text-style", "underline")

	colors["markdown-h3-color"] = get("markdown-h3-color", base.primary.Hex())
	colors["markdown-h3-background"] = get("markdown-h3-background", colorSystemTransparent)
	colors["markdown-h3-text-style"] = get("markdown-h3-text-style", "bold")

	colors["markdown-h4-color"] = get("markdown-h4-color", state.foreground.Hex())
	colors["markdown-h4-background"] = get("markdown-h4-background", colorSystemTransparent)
	colors["markdown-h4-text-style"] = get("markdown-h4-text-style", "bold underline")

	colors["markdown-h5-color"] = get("markdown-h5-color", state.foreground.Hex())
	colors["markdown-h5-background"] = get("markdown-h5-background", colorSystemTransparent)
	colors["markdown-h5-text-style"] = get("markdown-h5-text-style", "bold")

	colors["markdown-h6-color"] = get("markdown-h6-color", colors["foreground-muted"])
	colors["markdown-h6-background"] = get("markdown-h6-background", colorSystemTransparent)
	colors["markdown-h6-text-style"] = get("markdown-h6-text-style", "bold")
}

// ShowDesign generates a renderable to show color systems (Python's
// show_design).
func ShowDesign(light, dark *DesignColorSystem) *richtable.Table {
	makeShades := func(system *DesignColorSystem) richgeometry.RenderableType {
		colors := system.Generate()
		items := make([]richgeometry.RenderableType, 0, len(system.Shades()))
		for _, name := range system.Shades() {
			background := colorSystemMustParse(colors[name]).WithAlpha(1.0)
			foreground := background.Add(background.GetContrastText(0.9))
			text := richcore.NewText("$" + name)
			style := strings.Join([]string{foreground.Hex6(), "on", background.Hex6()}, " ")
			items = append(items, richpadding.NewPadding(text, 1, richpadding.WithPaddingStyle(style)))
		}
		return richcore.NewGroup(items...)
	}
	table := richtable.NewTable(richtable.WithTableNoBox(), richtable.WithTableExpand(true))
	table.AddColumn("Light", richtable.WithColumnJustify(richgeometry.JustifyCenter))
	table.AddColumn("Dark", richtable.WithColumnJustify(richgeometry.JustifyCenter))
	table.AddRow(makeShades(light), makeShades(dark))
	return table
}

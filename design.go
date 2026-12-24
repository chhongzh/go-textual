package textual

import (
	txcolor "github.com/chhongzh/go-textualize/color"
)

// design.go is a faithful Go port of textual/design.py.
//
// It defines the ColorSystem, a standard set of colors and derived shades for
// building a UI, and ShowDesign, a renderable showing all generated colors.

import (
	"fmt"
	"strings"

	rich "github.com/chhongzh/go-rich"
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

// ColorSystemColorNames are the names of the base colors of a ColorSystem
// (Python's ColorSystem.COLOR_NAMES).
var ColorSystemColorNames = []string{
	"primary",
	"secondary",
	"background",
	"primary-background",
	"secondary-background",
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
		return nil, nil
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

	background := "ansi_default"
	if c.Background != nil {
		background = c.Background.Hex()
	}
	foreground := "ansi_default"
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
		"primary-background":              background,
		"secondary-background":            background,
		"boost":                           "transparent",
		"surface":                         "transparent",
		"text":                            "ansi_default",
		"text-muted":                      "ansi_default 50%",
		"text-disabled":                   "ansi_default 50%",
		"text-primary":                    primary.Hex(),
		"text-secondary":                  secondary.Hex(),
		"text-warning":                    warning.Hex(),
		"text-error":                      errorColor.Hex(),
		"text-success":                    success.Hex(),
		"text-accent":                     accent.Hex(),
		"panel":                           "transparent",
		"primary-muted":                   primary.Hex() + " 50%",
		"secondary-muted":                 secondary.Hex() + " 50%",
		"warning-muted":                   warning.Hex() + " 50%",
		"error-muted":                     errorColor.Hex() + " 50%",
		"success-muted":                   success.Hex() + " 50%",
		"accent-muted":                    accent.Hex() + " 50%",
		"foreground-muted":                "ansi_default 50%",
		"background-muted":                "ansi_default 50%",
		"block-cursor-foreground":         "ansi_default",
		"block-cursor-background":         "ansi_magenta",
		"block-cursor-text-style":         "bold",
		"block-cursor-blurred-foreground": "ansi_default",
		"block-cursor-blurred-background": "ansi_default",
		"block-cursor-blurred-text-style": "none",
		"block-hover-background":          "ansi_default",
		"border":                          "ansi_magenta",
		"border-blurred":                  "ansi_black",
		"surface-actrive":                 "transparent",
		"scrollbar":                       "ansi_blue",
		"scrollbar-hover":                 "ansi_blue",
		"scrollbar-active":                "ansi_bright_blue",
		"scrollbar-background":            "ansi_black",
		"scrollbar-corner-color":          "ansi_default",
		"scrollbar-background-hover":      "ansi_black",
		"scrollbar-background-active":     "ansi_black",
		"link-style":                      "underline",
		"link-background":                 "transparent",
		"link-background-hover":           "ansi_bright_blue",
		"link-color":                      "ansi_blue",
		"link-color-hover":                "ansi_bright_white",
		"link-style-hover":                "not underline",
		"footer-foreground":               "ansi_default",
		"footer-background":               "ansi_default",
		"footer-key-foreground":           "ansi_magenta",
		"footer-key-background":           "transparent",
		"footer-description-foreground":   "ansi_default",
		"footer-description-background":   "ansi_default",
		"footer-item-background":          "ansi_default",
		"input-cursor-background":         "ansi_default",
		"input-cursor-foreground":         "ansi_default",
		"input-cursor-text-style":         "reverse",
		"input-selection-background":      "ansi_cyan",
		"input-selection-foreground":      "ansi_default",
		"markdown-h1-color":               "ansi_magenta",
		"markdown-h1-background":          "transparent",
		"markdown-h1-text-style":          "bold",
		"markdown-h2-color":               "ansi_bright_blue",
		"markdown-h2-background":          "transparent",
		"markdown-h2-text-style":          "underline",
		"markdown-h3-color":               "ansi_blue",
		"markdown-h3-background":          "transparent",
		"markdown-h3-text-style":          "none",
		"markdown-h4-color":               "ansi_cyan",
		"markdown-h4-background":          "transparent",
		"markdown-h4-text-style":          "bold",
		"markdown-h5-color":               "ansi_cyan",
		"markdown-h5-background":          "transparent",
		"markdown-h5-text-style":          "none",
		"markdown-h6-color":               "ansi_cyan",
		"markdown-h6-background":          "transparent",
		"markdown-h6-text-style":          "underline",
		"button-foreground":               "ansi_default",
		"button-color-foreground":         "ansi_default",
		"button-focus-text-style":         "b reverse",
		"screen-selection-background":     "ansi_cyan",
		"screen-selection-foreground":     "ansi_black",
	}

	shadeColors := []string{
		"primary",
		"secondary",
		"primary-background",
		"secondary-background",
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

// colorSystemLuminosityRange yields (shade suffix, luminosity delta) pairs from
// darken to lighten (Python's luminosity_range).
func colorSystemLuminosityRange(spread float64) [][2]any {
	step := spread / 2
	ranges := make([][2]any, 0, 2*NumberOfShades+1)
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
			sign := "-"
			abs := n
			if n < 0 {
				abs = -n
			}
			suffix = label + sign + fmt.Sprint(abs)
		}
		ranges = append(ranges, [2]any{suffix, float64(n) * step})
	}
	return ranges
}

func (c *DesignColorSystem) generate() map[string]string {
	get := c.GetOrDefault
	primary := c.colorSystemPrimary()
	secondary := colorSystemOr(c.Secondary, primary)
	warning := colorSystemOr(c.Warning, primary)
	errorColor := colorSystemOr(c.Error, secondary)
	success := colorSystemOr(c.Success, secondary)
	accent := colorSystemOr(c.Accent, primary)

	dark := c.Dark
	luminositySpread := c.LuminositySpread

	colors := map[string]string{}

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

	boost := txcolor.Transparent
	var panel txcolor.Color
	if background.ANSI.Set {
		colors["text-primary"] = primary.Hex()
		colors["text-secondary"] = secondary.Hex()
		colors["text-warning"] = warning.Hex()
		colors["text-error"] = errorColor.Hex()
		colors["text-success"] = success.Hex()
		colors["text-accent"] = accent.Hex()
		panel = txcolor.Transparent
		if c.Panel != nil {
			panel = *c.Panel
		}
	} else {
		contrastText := background.GetContrastText(1.0)
		colors["text-primary"] = contrastText.Tint(primary.WithAlpha(0.66)).Hex()
		colors["text-secondary"] = contrastText.Tint(secondary.WithAlpha(0.66)).Hex()
		colors["text-warning"] = contrastText.Tint(warning.WithAlpha(0.66)).Hex()
		colors["text-error"] = contrastText.Tint(errorColor.WithAlpha(0.66)).Hex()
		colors["text-success"] = contrastText.Tint(success.WithAlpha(0.66)).Hex()
		colors["text-accent"] = contrastText.Tint(accent.WithAlpha(0.66)).Hex()
		if c.Panel == nil {
			panel = surface.Blend(primary, 0.1, 1)
			if dark {
				if c.Boost != nil {
					boost = *c.Boost
				} else {
					boost = contrastText.WithAlpha(0.04)
				}
				panel = panel.Add(boost)
			}
		} else {
			panel = *c.Panel
		}
	}

	type namedColor struct {
		name  string
		color txcolor.Color
	}
	baseColors := []namedColor{
		{"primary", primary},
		{"secondary", secondary},
		{"primary-background", primary},
		{"secondary-background", secondary},
		{"background", background},
		{"foreground", foreground},
		{"panel", panel},
		{"boost", boost},
		{"surface", surface},
		{"warning", warning},
		{"error", errorColor},
		{"success", success},
		{"accent", accent},
	}
	darkShades := map[string]bool{
		"primary-background":   true,
		"secondary-background": true,
	}
	shadeRange := colorSystemLuminosityRange(luminositySpread)
	for _, named := range baseColors {
		isDarkShade := dark && darkShades[named.name]
		spread := luminositySpread
		for _, entry := range shadeRange {
			shadeName := entry[0].(string)
			luminosityDelta := entry[1].(float64)
			key := named.name + shadeName
			switch {
			case named.color.ANSI.Set:
				colors[key] = named.color.Hex()
			case isDarkShade:
				darkBackground := background.Blend(named.color, 0.15, 1.0)
				if _, ok := c.Variables[key]; !ok {
					shadeColor := darkBackground.Blend(txcolor.White, spread+luminosityDelta, 1.0).Clamped()
					colors[key] = shadeColor.Hex()
				} else {
					colors[key] = c.Variables[key]
				}
			default:
				colors[key] = get(key, named.color.Lighten(luminosityDelta).Hex())
			}
		}
	}

	if !foreground.ANSI.Set {
		colors["text"] = get("text", "auto 87%")
		colors["text-muted"] = get("text-muted", "auto 60%")
		colors["text-disabled"] = get("text-disabled", "auto 38%")
	} else {
		colors["text"] = "ansi_default"
		colors["text-muted"] = "ansi_default"
		colors["text-disabled"] = "ansi_default"
	}

	colors["primary-muted"] = get("primary-muted", primary.Blend(background, 0.7).Hex())
	colors["secondary-muted"] = get("secondary-muted", secondary.Blend(background, 0.7).Hex())
	colors["accent-muted"] = get("accent-muted", accent.Blend(background, 0.7).Hex())
	colors["warning-muted"] = get("warning-muted", warning.Blend(background, 0.7).Hex())
	colors["error-muted"] = get("error-muted", errorColor.Blend(background, 0.7).Hex())
	colors["success-muted"] = get("success-muted", success.Blend(background, 0.7).Hex())

	colors["foreground-muted"] = get("foreground-muted", foreground.WithAlpha(0.6).Hex())
	colors["foreground-disabled"] = get("foreground-disabled", foreground.WithAlpha(0.38).Hex())

	colors["block-cursor-foreground"] = get("block-cursor-foreground", colors["text"])
	colors["block-cursor-background"] = get("block-cursor-background", primary.Hex())
	colors["block-cursor-text-style"] = get("block-cursor-text-style", "bold")
	colors["block-cursor-blurred-foreground"] = get("block-cursor-blurred-foreground", foreground.Hex())
	colors["block-cursor-blurred-background"] = get("block-cursor-blurred-background", primary.WithAlpha(0.3).Hex())
	colors["block-cursor-blurred-text-style"] = get("block-cursor-blurred-text-style", "none")
	colors["block-hover-background"] = get("block-hover-background", boost.WithAlpha(0.1).Hex())

	colors["border"] = get("border", primary.Hex())
	colors["border-blurred"] = get("border-blurred", surface.Darken(0.025).Hex())

	colors["surface-active"] = get("surface-active", surface.Lighten(c.LuminositySpread/2.5).Hex())

	colors["scrollbar"] = get("scrollbar",
		colorSystemMustParse(colors["background-darken-1"]).Add(primary.WithAlpha(0.4)).Hex())
	colors["scrollbar-hover"] = get("scrollbar-hover",
		colorSystemMustParse(colors["background-darken-1"]).Add(primary.WithAlpha(0.5)).Hex())
	colors["scrollbar-active"] = get("scrollbar-active", primary.Hex())
	colors["scrollbar-background"] = get("scrollbar-background", colors["background-darken-1"])
	colors["scrollbar-corner-color"] = get("scrollbar-corner-color", colors["scrollbar-background"])
	colors["scrollbar-background-hover"] = get("scrollbar-background-hover", colors["scrollbar-background"])
	colors["scrollbar-background-active"] = get("scrollbar-background-active", colors["scrollbar-background"])

	colors["link-background"] = get("link-background", "initial")
	colors["link-background-hover"] = get("link-background-hover", primary.Hex())
	colors["link-color"] = get("link-color", colors["text"])
	colors["link-style"] = get("link-style", "underline")
	colors["link-color-hover"] = get("link-color-hover", colors["text"])
	colors["link-style-hover"] = get("link-style-hover", "bold not underline")

	colors["footer-foreground"] = get("footer-foreground", foreground.Hex())
	colors["footer-background"] = get("footer-background", panel.Hex())

	colors["footer-key-foreground"] = get("footer-key-foreground", accent.Hex())
	colors["footer-key-background"] = get("footer-key-background", "transparent")

	colors["footer-description-foreground"] = get("footer-description-foreground", foreground.Hex())
	colors["footer-description-background"] = get("footer-description-background", "transparent")

	colors["footer-item-background"] = get("footer-item-background", "transparent")

	colors["input-cursor-background"] = get("input-cursor-background", foreground.Hex())
	colors["input-cursor-foreground"] = get("input-cursor-foreground", background.Hex())
	colors["input-cursor-text-style"] = get("input-cursor-text-style", "none")
	colors["input-selection-background"] = get("input-selection-background",
		colorSystemMustParse(colors["primary-lighten-1"]).WithAlpha(0.4).Hex())
	colors["input-selection-foreground"] = get("input-selection-foreground", foreground.Hex())

	colors["markdown-h1-color"] = get("markdown-h1-color", primary.Hex())
	colors["markdown-h1-background"] = get("markdown-h1-background", "transparent")
	colors["markdown-h1-text-style"] = get("markdown-h1-text-style", "bold")

	colors["markdown-h2-color"] = get("markdown-h2-color", primary.Hex())
	colors["markdown-h2-background"] = get("markdown-h2-background", "transparent")
	colors["markdown-h2-text-style"] = get("markdown-h2-text-style", "underline")

	colors["markdown-h3-color"] = get("markdown-h3-color", primary.Hex())
	colors["markdown-h3-background"] = get("markdown-h3-background", "transparent")
	colors["markdown-h3-text-style"] = get("markdown-h3-text-style", "bold")

	colors["markdown-h4-color"] = get("markdown-h4-color", foreground.Hex())
	colors["markdown-h4-background"] = get("markdown-h4-background", "transparent")
	colors["markdown-h4-text-style"] = get("markdown-h4-text-style", "bold underline")

	colors["markdown-h5-color"] = get("markdown-h5-color", foreground.Hex())
	colors["markdown-h5-background"] = get("markdown-h5-background", "transparent")
	colors["markdown-h5-text-style"] = get("markdown-h5-text-style", "bold")

	colors["markdown-h6-color"] = get("markdown-h6-color", colors["foreground-muted"])
	colors["markdown-h6-background"] = get("markdown-h6-background", "transparent")
	colors["markdown-h6-text-style"] = get("markdown-h6-text-style", "bold")

	colors["button-foreground"] = get("button-foreground", foreground.Hex())
	colors["button-color-foreground"] = get("button-color-foreground", colors["text"])
	colors["button-focus-text-style"] = get("button-focus-text-style", "b reverse")

	colors["ansi-background"] = "transparent"
	colors["ansi-foreground"] = "transparent"

	colors["screen-selection-background"] = get("screen-selection-background", primary.WithAlpha(0.5).Hex())
	colors["screen-selection-foreground"] = get("screen-selection-foreground", "transparent")

	return colors
}

// ShowDesign generates a renderable to show color systems (Python's
// show_design).
func ShowDesign(light, dark *DesignColorSystem) *rich.Table {
	makeShades := func(system *DesignColorSystem) rich.RenderableType {
		colors := system.Generate()
		items := make([]rich.RenderableType, 0, len(system.Shades()))
		for _, name := range system.Shades() {
			background := colorSystemMustParse(colors[name]).WithAlpha(1.0)
			foreground := background.Add(background.GetContrastText(0.9))
			text := rich.NewText("$" + name)
			style := strings.Join([]string{foreground.Hex6(), "on", background.Hex6()}, " ")
			items = append(items, rich.NewPadding(text, 1, rich.WithPaddingStyle(style)))
		}
		return rich.NewGroup(items...)
	}
	table := rich.NewTable(rich.WithTableNoBox(), rich.WithTableExpand(true))
	table.AddColumn("Light", rich.WithColumnJustify(rich.JustifyCenter))
	table.AddColumn("Dark", rich.WithColumnJustify(rich.JustifyCenter))
	table.AddRow(makeShades(light), makeShades(dark))
	return table
}

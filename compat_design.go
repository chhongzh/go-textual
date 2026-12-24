package textual

// Compatibility facade for package design.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txdesign "github.com/chhongzh/go-textualize/design"
)

// ColorSystemColorNames are the names of the base colors of a ColorSystem
// (Python's ColorSystem.COLOR_NAMES).
var ColorSystemColorNames = txdesign.ColorSystemColorNames

// ColorSystemOption configures a ColorSystem created with NewColorSystem.
type ColorSystemOption = txdesign.ColorSystemOption

// DefaultDarkBackground is where no content exists.
const DefaultDarkBackground = txdesign.DefaultDarkBackground

// DefaultDarkSurface is what text usually goes on top of.
const DefaultDarkSurface = txdesign.DefaultDarkSurface

// DefaultLightBackground is the default light background color.
const DefaultLightBackground = txdesign.DefaultLightBackground

// DefaultLightSurface is the default light surface color.
const DefaultLightSurface = txdesign.DefaultLightSurface

// ColorSystem defines a standard set of colors and variations for building a
// UI.
//
// Primary is the main theme color; Secondary is a second theme color.
type DesignColorSystem = txdesign.DesignColorSystem

// NewColorSystem creates a ColorSystem (Python's ColorSystem.__init__).
//
// primary is required. Optional colors may be supplied with options such as
// WithColorSystemSecondary. The default values match Python: Dark is false,
// LuminositySpread is 0.15, TextAlpha is 0.95 and ANSI is false.
var NewColorSystem = txdesign.NewColorSystem

// NumberOfShades is the number of lighten/darken shades generated for each
// color (Python: NUMBER_OF_SHADES).
const NumberOfShades = txdesign.NumberOfShades

// ShowDesign generates a renderable to show color systems (Python's
// show_design).
var ShowDesign = txdesign.ShowDesign

// WithColorSystemANSI sets whether to generate an ANSI theme.
var WithColorSystemANSI = txdesign.WithColorSystemANSI

// WithColorSystemAccent sets the accent color.
var WithColorSystemAccent = txdesign.WithColorSystemAccent

// WithColorSystemBackground sets the background color.
var WithColorSystemBackground = txdesign.WithColorSystemBackground

// WithColorSystemBoost sets the boost color.
var WithColorSystemBoost = txdesign.WithColorSystemBoost

// WithColorSystemDark sets whether the color system is dark.
var WithColorSystemDark = txdesign.WithColorSystemDark

// WithColorSystemError sets the error color.
var WithColorSystemError = txdesign.WithColorSystemError

// WithColorSystemForeground sets the foreground color.
var WithColorSystemForeground = txdesign.WithColorSystemForeground

// WithColorSystemLuminositySpread sets the luminosity spread.
var WithColorSystemLuminositySpread = txdesign.WithColorSystemLuminositySpread

// WithColorSystemPanel sets the panel color.
var WithColorSystemPanel = txdesign.WithColorSystemPanel

// WithColorSystemSecondary sets the secondary color.
var WithColorSystemSecondary = txdesign.WithColorSystemSecondary

// WithColorSystemSuccess sets the success color.
var WithColorSystemSuccess = txdesign.WithColorSystemSuccess

// WithColorSystemSurface sets the surface color.
var WithColorSystemSurface = txdesign.WithColorSystemSurface

// WithColorSystemTextAlpha sets the text alpha.
var WithColorSystemTextAlpha = txdesign.WithColorSystemTextAlpha

// WithColorSystemVariables sets the variable overrides.
var WithColorSystemVariables = txdesign.WithColorSystemVariables

// WithColorSystemWarning sets the warning color.
var WithColorSystemWarning = txdesign.WithColorSystemWarning

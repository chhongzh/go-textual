// Package textual is a Go port of Python textual (Textualize/textual).
//
// The root package hosts the runtime core (App, Screen, DOMNode, Widget,
// MessagePump, layout, compositor, stylesheet and built-in widgets). The
// remaining APIs live in dedicated subpackages (ansi, binding, cells, color,
// css, geometry, keys, reactive, render, ...) that root code imports directly;
// there is no compatibility facade at the root. Panics and errors are
// reported with Go-native rich tracebacks (see package texterrors and
// go-rich/traceback). See PACKAGES.md for the package layout.
package textual

import (
	"crypto/md5" //nolint:gosec // md5 mirrors Python's get_cache_key cache keys.
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	richcolor "github.com/chhongzh/go-rich/color"
	richconsole "github.com/chhongzh/go-rich/console"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

// ScreenshotCache is the directory where screenshots are cached (Python's
// SCREENSHOT_CACHE).
const ScreenshotCache = ".screenshot_cache"

// ScreenshotPilot is the subset of *Pilot used to drive the app before a
// screenshot is taken: waiting, pressing keys and hovering.
type ScreenshotPilot interface {
	Pause(seconds ...float64) error
	Press(keys ...string) error
	Hover(selector string) error
	WaitForScheduledAnimations() error
}

// ScreenshotRunner is implemented by an App that supports the headless run
// used by TakeSVGScreenshot. autoPilot receives the pilot and performs key
// presses / hover / waits before the screenshot is exported.
type ScreenshotRunner interface {
	RunScreenshot(size txgeom.Size, autoPilot func(pilot ScreenshotPilot) error) (string, error)
}

// ScreenshotExporter is optionally implemented by an app to export the
// current screen as SVG.
type ScreenshotExporter interface {
	ExportScreenshot(title string, simplify bool) string
}

// ScreenshotExiter is optionally implemented by an app to exit with a result
// (used to return the SVG string from a headless run).
type ScreenshotExiter interface {
	Exit(result any)
}

// SVGScreenshotConfig holds the arguments of TakeSVGScreenshot.
type SVGScreenshotConfig struct {
	// Press is the key presses to run before taking the screenshot. "_" is a
	// short pause.
	Press []string
	// Hover is the selector of the widget to hover, if any.
	Hover string
	// Title is the terminal title in the output image. When nil, the app's
	// title is used.
	Title *string
	// TerminalSize is the size of the terminal (Width=columns, Height=rows).
	TerminalSize txgeom.Size
	// RunBefore runs before taking the screenshot.
	RunBefore func(app any, pilot ScreenshotPilot) error
	// WaitForAnimation waits for animations to complete before taking the
	// screenshot.
	WaitForAnimation bool
	// Simplify combines contiguous segments with the same style.
	Simplify bool
}

// ScreenshotOption configures TakeSVGScreenshot.
type ScreenshotOption func(*SVGScreenshotConfig)

// DefaultSVGScreenshotConfig returns the defaults of Python's
// take_svg_screenshot: empty press, hover "", nil title, terminal size 80x24,
// wait_for_animation true, simplify true.
func DefaultSVGScreenshotConfig() SVGScreenshotConfig {
	return SVGScreenshotConfig{
		TerminalSize:     txgeom.Size{Width: 80, Height: 24},
		WaitForAnimation: true,
		Simplify:         true,
	}
}

// WithScreenshotPress sets the key presses to run before the screenshot.
func WithScreenshotPress(press ...string) ScreenshotOption {
	return func(config *SVGScreenshotConfig) { config.Press = append([]string(nil), press...) }
}

// WithScreenshotHover sets the widget to hover before the screenshot.
func WithScreenshotHover(hover string) ScreenshotOption {
	return func(config *SVGScreenshotConfig) { config.Hover = hover }
}

// WithScreenshotTitle sets the title of the screenshot.
func WithScreenshotTitle(title string) ScreenshotOption {
	return func(config *SVGScreenshotConfig) {
		value := title
		config.Title = &value
	}
}

// WithScreenshotTerminalSize sets the terminal size (columns, rows).
func WithScreenshotTerminalSize(columns, rows int) ScreenshotOption {
	return func(config *SVGScreenshotConfig) {
		config.TerminalSize = txgeom.Size{Width: columns, Height: rows}
	}
}

// WithScreenshotRunBefore sets a callable that runs before taking the
// screenshot.
func WithScreenshotRunBefore(runBefore func(app any, pilot ScreenshotPilot) error) ScreenshotOption {
	return func(config *SVGScreenshotConfig) { config.RunBefore = runBefore }
}

// WithScreenshotWaitForAnimation sets whether to wait for animations.
func WithScreenshotWaitForAnimation(wait bool) ScreenshotOption {
	return func(config *SVGScreenshotConfig) { config.WaitForAnimation = wait }
}

// WithScreenshotSimplify sets whether to simplify recorded segments.
func WithScreenshotSimplify(simplify bool) ScreenshotOption {
	return func(config *SVGScreenshotConfig) { config.Simplify = simplify }
}

// TakeSVGScreenshot returns an SVG string showing the content of the
// terminal window at the time the screenshot was taken (Python's
// take_svg_screenshot).
//
// Either app or appPath must be supplied. When appPath is given and RunBefore
// is nil, the screenshot is cached in the .screenshot_cache directory.
func TakeSVGScreenshot(app any, appPath string, options ...ScreenshotOption) (string, error) {
	config := DefaultSVGScreenshotConfig()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	if app == nil {
		if appPath == "" {
			return "", fmt.Errorf("take_svg_screenshot requires an app or app_path")
		}
		imported, err := ImportApp(appPath)
		if err != nil {
			return "", err
		}
		app = imported
	}
	if app == nil {
		return "", fmt.Errorf("take_svg_screenshot requires an app")
	}

	title := screenshotAppTitle(app)
	if config.Title != nil {
		title = *config.Title
	}

	if appPath != "" && config.RunBefore == nil {
		cacheKey, err := screenshotCacheKey(appPath, screenshotAppCSSPaths(app), config.Press, config.Hover, title, config.TerminalSize)
		if err != nil {
			return "", err
		}
		if mkdirErr := os.MkdirAll(ScreenshotCache, 0o755); mkdirErr != nil {
			return "", fmt.Errorf("create screenshot cache directory: %w", mkdirErr)
		}
		cachePath := filepath.Join(ScreenshotCache, cacheKey)
		if data, readErr := os.ReadFile(cachePath); readErr == nil {
			return string(data), nil
		}
		svg, err := runSVGScreenshot(app, config, title)
		if err != nil {
			return "", err
		}
		if writeErr := os.WriteFile(cachePath, []byte(svg), 0o600); writeErr != nil {
			return "", fmt.Errorf("write screenshot cache: %w", writeErr)
		}
		return svg, nil
	}
	return runSVGScreenshot(app, config, title)
}

// runSVGScreenshot runs a ScreenshotRunner with an auto-pilot.
func runSVGScreenshot(app any, config SVGScreenshotConfig, title string) (string, error) {
	runner, ok := app.(ScreenshotRunner)
	if !ok {
		return "", fmt.Errorf("app %T does not implement ScreenshotRunner", app)
	}
	autoPilot := func(pilot ScreenshotPilot) error {
		if config.RunBefore != nil {
			if err := config.RunBefore(app, pilot); err != nil {
				return err
			}
		}
		if err := runScreenshotPilot(pilot, config); err != nil {
			return err
		}
		exportScreenshot(app, title, config.Simplify)
		return nil
	}
	return runner.RunScreenshot(config.TerminalSize, autoPilot)
}

// runScreenshotPilot runs the configured presses, hovers and waits on the
// auto-pilot before a screenshot is taken.
func runScreenshotPilot(pilot ScreenshotPilot, config SVGScreenshotConfig) error {
	if pilot == nil {
		return nil
	}
	if err := pilotPause(pilot); err != nil {
		return err
	}
	if err := pilotPress(pilot, config.Press...); err != nil {
		return err
	}
	if config.Hover != "" {
		if err := pilotHover(pilot, config.Hover); err != nil {
			return err
		}
		if err := pilotPause(pilot, 0.5); err != nil {
			return err
		}
	}
	if config.WaitForAnimation {
		if err := pilotWaitForScheduledAnimations(pilot); err != nil {
			return err
		}
		if err := pilotPause(pilot); err != nil {
			return err
		}
	}
	if err := pilotPause(pilot); err != nil {
		return err
	}
	return pilotWaitForScheduledAnimations(pilot)
}

// exportScreenshot exports the app screenshot, if supported, and optionally
// exits the app with the exported SVG.
func exportScreenshot(app any, title string, simplify bool) {
	exporter, ok := app.(ScreenshotExporter)
	if !ok {
		return
	}
	svg := exporter.ExportScreenshot(title, simplify)
	if exiter, ok := app.(ScreenshotExiter); ok {
		exiter.Exit(svg)
	}
}

// screenshotAppTitle returns the app's title.
func screenshotAppTitle(app any) string {
	if provider, ok := app.(interface{ Title() string }); ok {
		return provider.Title()
	}
	if provider, ok := app.(interface{ ScreenshotTitle() string }); ok {
		return provider.ScreenshotTitle()
	}
	return ""
}

// screenshotAppCSSPaths returns the app's css_path entries as strings.
func screenshotAppCSSPaths(app any) []string {
	if provider, ok := app.(interface{ CSSPaths() []string }); ok {
		return provider.CSSPaths()
	}
	if provider, ok := app.(interface{ CSSPath() []string }); ok {
		return provider.CSSPath()
	}
	return nil
}

// pilotPause pauses the pilot for the given number of seconds (default 0).
func pilotPause(pilot ScreenshotPilot, seconds ...float64) error {
	if pilot == nil {
		return nil
	}
	return pilot.Pause(seconds...)
}

// pilotPress presses the given keys on the pilot.
func pilotPress(pilot ScreenshotPilot, keys ...string) error {
	if pilot == nil || len(keys) == 0 {
		return nil
	}
	return pilot.Press(keys...)
}

// pilotHover hovers over the given selector.
func pilotHover(pilot ScreenshotPilot, selector string) error {
	if pilot == nil {
		return nil
	}
	return pilot.Hover(selector)
}

// pilotWaitForScheduledAnimations waits for scheduled animations.
func pilotWaitForScheduledAnimations(pilot ScreenshotPilot) error {
	if pilot == nil {
		return nil
	}
	return pilot.WaitForScheduledAnimations()
}

// screenshotCacheKey computes the cache file name for a screenshot (Python's
// get_cache_key).
func screenshotCacheKey(appPath string, cssPaths []string, press []string, hover, title string, size txgeom.Size) (string, error) {
	hash := md5.New() //nolint:gosec // md5 mirrors Python's get_cache_key cache key.
	paths := append([]string{appPath}, cssPaths...)
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read screenshot source %s: %w", path, err)
		}
		hash.Write(data)
	}
	pressRepr := "[" + strings.Join(screenshotQuoteAll(press), ", ") + "]"
	fmt.Fprintf(hash, "%s-%s-%s-(%d, %d)", pressRepr, hover, title, size.Width, size.Height)
	return hex.EncodeToString(hash.Sum(nil)) + ".svg", nil
}

// screenshotQuoteAll formats strings using Python repr.
func screenshotQuoteAll(values []string) []string {
	result := make([]string, len(values))
	for index, value := range values {
		result[index] = txpycompat.StrRepr(value)
	}
	return result
}

// FormatSVG is a Markdown custom fence formatter that inserts an SVG
// screenshot (Python's format_svg).
//
// attrs is the mapping of fence attributes: "path" (required, may include
// arguments), "press", "type", "title", "lines", "columns" and "hover". On
// error it returns the empty string, mirroring Python.
func FormatSVG(attrs map[string]string) (svg string) {
	defer func() {
		if recover() != nil {
			svg = ""
		}
	}()
	rawPath := attrs["path"]
	cmd, err := shlexSplit(rawPath, true)
	if err != nil || len(cmd) == 0 {
		return ""
	}
	path := cmd[0]
	press := make([]string, 0)
	if rawPress := attrs["press"]; rawPress != "" {
		press = append(press, strings.Split(rawPress, ",")...)
	}
	if typeText, ok := attrs["type"]; ok {
		replaced := strings.ReplaceAll(typeText, `\t`, "\t")
		for _, character := range replaced {
			press = append(press, string(character))
		}
	}
	var title *string
	if rawTitle, ok := attrs["title"]; ok {
		value := rawTitle
		title = &value
	}
	fmt.Printf("screenshotting %s\n", txpycompat.StrRepr(path))

	rows := 24
	if rawLines := attrs["lines"]; rawLines != "" {
		if parsed, parseErr := strconv.Atoi(rawLines); parseErr == nil {
			rows = parsed
		}
	}
	columns := 80
	if rawColumns := attrs["columns"]; rawColumns != "" {
		if parsed, parseErr := strconv.Atoi(rawColumns); parseErr == nil {
			columns = parsed
		}
	}
	hover := attrs["hover"]
	options := []ScreenshotOption{
		WithScreenshotPress(press...),
		WithScreenshotHover(hover),
		WithScreenshotTerminalSize(columns, rows),
		WithScreenshotWaitForAnimation(false),
		WithScreenshotSimplify(false),
	}
	if title != nil {
		options = append(options, WithScreenshotTitle(*title))
	}
	cwd, cwdErr := os.Getwd()
	if cwdErr == nil {
		defer func() { _ = os.Chdir(cwd) }()
	}
	result, err := TakeSVGScreenshot(nil, path, options...)
	if err != nil {
		return ""
	}
	return result
}

// Rich is a Markdown custom fence formatter that prints a rich renderable
// and exports an SVG (Python's _doc.rich).
//
// attrs may contain "title" (default "Rich"), "lines" (default 24) and
// "columns" (default 80).
func Rich(renderable any, attrs map[string]string) string {
	title := "Rich"
	if rawTitle, ok := attrs["title"]; ok {
		title = rawTitle
	}
	rows := 24
	if rawLines := attrs["lines"]; rawLines != "" {
		if parsed, err := strconv.Atoi(rawLines); err == nil {
			rows = parsed
		}
	}
	columns := 80
	if rawColumns := attrs["columns"]; rawColumns != "" {
		if parsed, err := strconv.Atoi(rawColumns); err == nil {
			columns = parsed
		}
	}
	console := richconsole.NewConsole(
		richconsole.WithRecord(true),
		richconsole.WithForceTerminal(true),
		richconsole.WithColorSystem(richcolor.ColorSystemTruecolor),
		richconsole.WithWidth(columns),
		richconsole.WithHeight(rows),
	)
	if renderable != nil {
		console.Print(renderable)
	}
	return console.ExportSVG(richconsole.WithExportSVGTitle(title))
}

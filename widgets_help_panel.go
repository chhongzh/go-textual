package textual

// widgets_help_panel.go is a faithful Go port of
// textual/widgets/_help_panel.py (and the re-export shim
// textual/widgets/help_panel.py).
//
// HelpPanel shows context sensitive help for the currently focused widget: a
// Markdown block displaying the focused widget's HELP text and a KeyPanel
// listing the active key bindings.
//
// Python's HelpPanel.on_mount watches the screen's `focused` reactive. The Go
// Screen keeps `Focused` as a plain field whose changes call watchFocused ->
// RefreshBindings, which publishes BindingsUpdatedSignal; this port therefore
// subscribes to that signal to refresh the help (and refreshes once on mount).

import (
	"reflect"
	"strings"
	"unicode"
)

// helpPanelDefaultCSS is HelpPanel's DEFAULT_CSS (Python: HelpPanel.DEFAULT_CSS).
const helpPanelDefaultCSS = `

    HelpPanel {
        split: right;
        width: 33%;
        min-width: 30;
        max-width: 60;
        border-left: vkey $foreground 30%;
        padding: 0 1;
        height: 1fr;
        padding-right: 1;
        layout: vertical;
        height: 100%;

        &:ansi {
            background: ansi_default;
            border-left: vkey ansi_black;

            Markdown, KeyPanel {
                background: ansi_default;
            }
            .bindings-table--divide {
                color: transparent;
            }
        }

        #widget-help {
            height: auto;
            max-height: 50%;
            width: 1fr;
            padding: 0;
            margin: 0;
            padding: 1 0;
            margin-top: 1;
            display: none;
            background: $panel;

            &:ansi {
                background: ansi_default;
            }

            MarkdownBlock {
                padding-left: 2;
                padding-right: 2;
            }
        }

        &.-show-help #widget-help {
            display: block;
        }

        KeyPanel#keys-help {
            width: 1fr;
            height: 1fr;
            min-width: initial;
            split: initial;
            border-left: none;
            padding: 0;
        }
    }

    `

func init() {
	// App.action_show_help_panel mounts HelpPanel() when the factory is set.
	appHelpPanelFactory = func() any { return NewHelpPanel() }
}

// HelpPanel shows context sensitive help for the currently focused widget
// (Python's HelpPanel).
type HelpPanel struct {
	Widget
}

// DOMCSSTypeName returns the CSS type name of the widget ("HelpPanel").
func (h *HelpPanel) DOMCSSTypeName() string { return "HelpPanel" }

// Init initializes the embedded HelpPanel for a type that embeds it
// (Python's HelpPanel.__init__ hook for subclasses).
func (h *HelpPanel) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = h
	}
	h.Widget.Init(owner, options...)
}

// NewHelpPanel creates a HelpPanel.
//
// Options may be WidgetOption values (id, name, classes, ...).
func NewHelpPanel(options ...any) *HelpPanel {
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		if value, ok := option.(WidgetOption); ok && value != nil {
			widgetOptions = append(widgetOptions, value)
		}
	}
	panel := &HelpPanel{}
	panel.Widget.Init(panel, widgetOptions...)
	return panel
}

// Compose composes the help panel's children: a Markdown widget displaying the
// widget help and a KeyPanel showing the bindings (Python's HelpPanel.compose).
func (h *HelpPanel) Compose() []any {
	markdown := NewMarkdown("", WithID("widget-help"))
	keys := NewKeyPanel(WithID("keys-help"))
	return []any{markdown, keys}
}

// OnMount subscribes to focus changes and refreshes the help (Python's
// HelpPanel.on_mount, which watches the screen's focused reactive).
func (h *HelpPanel) OnMount(_ *Mount) {
	screen := h.Screen()
	if screen == nil {
		return
	}
	if signal := keyPanelBindingsSignal(screen); signal != nil {
		// The screen's focused change publishes this signal on the screen's
		// message pump; immediate delivery keeps the DOM and Markdown updates
		// serialized with the screen's layout and render work.
		_ = signal.Subscribe(h, func(changed any) {
			h.UpdateHelp(helpPanelFocusedWidget(changed))
		}, true)
	}
	initial := func() { h.UpdateHelp(helpPanelFocusedWidget(screen)) }
	if pump := screenPumpOf(screen); pump != nil {
		if pump.CallLater(initial) {
			return
		}
	}
	initial()
}

// helpPanelSetShowHelp sets or clears the -show-help class and schedules the
// stylesheet update on the screen's message pump. Running the update through a
// message on the screen pump keeps the stylesheet mutation serialized with the
// screen's layout and render work (and marks the screen pump as active).
func helpPanelSetShowHelp(h *HelpPanel, show bool) {
	if h == nil || show == h.HasClass("-show-help") {
		return
	}
	_ = h.SetClassWithUpdate(show, false, "-show-help")
	update := func() { h.UpdateNodeStyles() }
	if screen := h.Screen(); screen != nil {
		if pump := screenPumpOf(screen); pump != nil {
			if pump.CallLater(update) {
				return
			}
		}
	}
	update()
}

// helpPanelFocusedWidget returns the screen's focused widget, or nil.
func helpPanelFocusedWidget(screen any) any {
	if screen == nil {
		return nil
	}
	if provider, ok := screen.(interface{ Focused() any }); ok {
		return provider.Focused()
	}
	if base := screenOf(screen); base != nil {
		return base.Focused
	}
	// Fall back to an exported Focused field, matching Python's attribute
	// lookup on screen-like objects.
	value := reflect.ValueOf(screen)
	if value.Kind() == reflect.Pointer && !value.IsNil() {
		value = value.Elem()
	}
	if value.Kind() == reflect.Struct {
		if field := value.FieldByName("Focused"); field.IsValid() && field.CanInterface() {
			return field.Interface()
		}
	}
	return nil
}

// helpPanelScreenActive reports screen.is_active.
func helpPanelScreenActive(screen any) bool {
	if screen == nil {
		return false
	}
	if provider, ok := screen.(interface{ IsActive() bool }); ok {
		return provider.IsActive()
	}
	return false
}

// helpPanelLineIsSpace reports whether every rune in line is whitespace
// (Python's str.isspace). The empty string is not whitespace.
func helpPanelLineIsSpace(line string) bool {
	if line == "" {
		return false
	}
	for _, r := range line {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

// textwrapDedent is a port of CPython's textwrap.dedent: it removes any common
// leading whitespace from every line in text. Tabs and spaces are both
// treated as whitespace but are not considered equal; entirely blank lines are
// normalised to empty lines.
func textwrapDedent(text string) string {
	lines := strings.Split(text, "\n")
	nonBlank := make([]string, 0, len(lines))
	for _, line := range lines {
		if line != "" && !helpPanelLineIsSpace(line) {
			nonBlank = append(nonBlank, line)
		}
	}
	minLine, maxLine := "", ""
	if len(nonBlank) > 0 {
		minLine, maxLine = nonBlank[0], nonBlank[0]
		for _, line := range nonBlank[1:] {
			if line < minLine {
				minLine = line
			}
			if line > maxLine {
				maxLine = line
			}
		}
	}
	margin := 0
	for margin < len(minLine) && margin < len(maxLine) {
		c := minLine[margin]
		if c != maxLine[margin] || (c != ' ' && c != '\t') {
			break
		}
		margin++
	}
	dedented := make([]string, len(lines))
	for index, line := range lines {
		if helpPanelLineIsSpace(line) {
			dedented[index] = ""
			continue
		}
		if margin < len(line) {
			dedented[index] = line[margin:]
		} else {
			dedented[index] = ""
		}
	}
	return strings.Join(dedented, "\n")
}

// UpdateHelp updates the help for the focused widget (Python's
// HelpPanel.update_help).
func (h *HelpPanel) UpdateHelp(focusedWidget any) {
	if !keyPanelAppFocus(h.App()) {
		return
	}
	screen := h.Screen()
	if !helpPanelScreenActive(screen) {
		return
	}
	helpPanelSetShowHelp(h, focusedWidget != nil)
	if focusedWidget == nil {
		return
	}
	help := helpPanelWidgetHelp(focusedWidget)
	if help == "" {
		helpPanelSetShowHelp(h, false)
	}
	h.updateHelpMarkdown(help)
}

// helpPanelWidgetHelp returns the help text of the focused widget or its
// nearest ancestor with help text.
func helpPanelWidgetHelp(focusedWidget any) string {
	focused := widgetOf(focusedWidget)
	if focused == nil {
		return ""
	}
	for _, node := range focused.AncestorsWithSelf() {
		if widget := widgetOf(node); widget != nil {
			if text := widget.Help(); text != "" {
				return text
			}
		}
	}
	return ""
}

// updateHelpMarkdown renders help into the panel's Markdown child.
func (h *HelpPanel) updateHelpMarkdown(help string) {
	found, err := h.QueryOne("Markdown")
	if err != nil || found == nil {
		return
	}
	updater, ok := domOuterOf(domNodeOf(found)).(interface{ Update(string) *AwaitComplete })
	if !ok {
		return
	}
	_ = updater.Update(textwrapDedent(
		strings.TrimRightFunc(help, unicode.IsSpace),
	)).Await()
}

func builtinWidgetConfigHelpPanel() *WidgetClassConfig {
	css := helpPanelDefaultCSS
	defaultClasses := ScrollBarDefaultClasses
	return &WidgetClassConfig{
		DefaultCSS:     &css,
		DefaultClasses: &defaultClasses,
	}
}

func builtinDOMConfigHelpPanel() *DOMNodeClassConfig {
	css := helpPanelDefaultCSS
	return &DOMNodeClassConfig{
		DefaultCSS: &css,
	}
}

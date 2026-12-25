package textual

import (
	"reflect"
	"strings"

	richcore "github.com/chhongzh/go-rich/core"
	richstyle "github.com/chhongzh/go-rich/style"
	txbinding "github.com/chhongzh/go-textual/binding"
	txgeom "github.com/chhongzh/go-textual/geometry"
	txreactive "github.com/chhongzh/go-textual/reactive"
)

// ---------------------------------------------------------------------------
// App / Screen lookup helpers
// ---------------------------------------------------------------------------

// widgetUnderlyingApp returns the embedded *App of an app object (which may be
// a user type embedding App), or nil.
func widgetUnderlyingApp(app any) *App {
	return appOf(app)
}

// widgetUnderlyingScreen returns the embedded *Screen of a screen object
// (which may be a user type embedding Screen), or nil.
func widgetUnderlyingScreen(screen any) *Screen {
	return screenOf(screen)
}

// widgetAppCommandPaletteEnabled reports whether the app enables the command
// palette (Python: app.ENABLE_COMMAND_PALETTE).
func widgetAppCommandPaletteEnabled(app any) bool {
	if app == nil {
		return false
	}
	if base := widgetUnderlyingApp(app); base != nil {
		return base.useCommandPalette
	}
	if provider, ok := app.(interface{ DOMEnableCommandPalette() bool }); ok {
		return provider.DOMEnableCommandPalette()
	}
	if provider, ok := app.(interface{ EnableCommandPalette() bool }); ok {
		return provider.EnableCommandPalette()
	}
	return false
}

// widgetAppCommandPaletteBinding returns the app's command palette key (Python:
// app.COMMAND_PALETTE_BINDING).
func widgetAppCommandPaletteBinding(app any) string {
	key := "ctrl+p"
	if base := widgetUnderlyingApp(app); base != nil {
		if base.config.commandPaletteBind != nil && *base.config.commandPaletteBind != "" {
			key = *base.config.commandPaletteBind
		}
	}
	if provider, ok := app.(interface{ CommandPaletteBinding() string }); ok {
		if binding := provider.CommandPaletteBinding(); binding != "" {
			key = binding
		}
	}
	if provider, ok := app.(interface{ DOMCommandPaletteBinding() string }); ok {
		if binding := provider.DOMCommandPaletteBinding(); binding != "" {
			key = binding
		}
	}
	return key
}

// widgetAppGetKeyDisplay formats a binding's key for display using the app's
// GetKeyDisplay method (Python: app.get_key_display(binding)).
func widgetAppGetKeyDisplay(app any, binding txbinding.Binding) string {
	if app != nil {
		if provider, ok := app.(interface {
			GetKeyDisplay(txbinding.Binding) string
		}); ok {
			return provider.GetKeyDisplay(binding)
		}
	}
	return binding.Key
}

// widgetAppFocus reports whether the app has focus (Python: app.app_focus).
func widgetAppFocus(app any) bool {
	if app == nil {
		return true
	}
	if provider, ok := app.(interface{ AppFocus() bool }); ok {
		return provider.AppFocus()
	}
	if provider, ok := app.(interface{ AppFocus() *bool }); ok {
		if focused := provider.AppFocus(); focused != nil {
			return *focused
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// KeyGroup
// ---------------------------------------------------------------------------

// KeyGroupDefaultCSS is the DEFAULT_CSS of KeyGroup.
const KeyGroupDefaultCSS = `
    KeyGroup {
        width: auto;
    }
    `

// KeyGroup is a HorizontalGroup grouping keys that share a binding group
// (Python's KeyGroup).
type KeyGroup struct {
	HorizontalGroup
}

// Init initializes the embedded KeyGroup for a type that embeds it (Python's
// KeyGroup.__init__ hook for subclasses).
func (g *KeyGroup) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = g
	}
	g.initKeyGroup(owner, widgetOptionsAny(options)...)
}

// NewKeyGroup creates a KeyGroup container.
func NewKeyGroup(options ...any) *KeyGroup {
	group := &KeyGroup{}
	group.initKeyGroup(group, options...)
	return group
}

// initKeyGroup initialises a KeyGroup (or a type embedding it).
func (g *KeyGroup) initKeyGroup(owner any, options ...any) {
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		if value, ok := option.(WidgetOption); ok && value != nil {
			widgetOptions = append(widgetOptions, value)
		}
	}
	g.HorizontalGroup.Init(owner, widgetOptions...)
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (g *KeyGroup) DOMCSSTypeName() string { return "KeyGroup" }

// DOMDefaultCSS returns the DEFAULT_CSS of KeyGroup.
func (g *KeyGroup) DOMDefaultCSS() string { return KeyGroupDefaultCSS }

// ---------------------------------------------------------------------------
// FooterKey
// ---------------------------------------------------------------------------

// FooterKeyDefaultCSS is the DEFAULT_CSS of FooterKey.
const FooterKeyDefaultCSS = `
    FooterKey {
        width: auto;
        height: 1;
        text-wrap: nowrap;
        background: $footer-item-background;
        .footer-key--key {
            color: $footer-key-foreground;
            background: $footer-key-background;
            text-style: bold;
            padding: 0 1;
        }

        .footer-key--description {
            padding: 0 1 0 0;
            color: $footer-description-foreground;
            background: $footer-description-background;
        }

        &:hover {
            pointer: pointer;
            color: $footer-key-foreground;
            background: $block-hover-background;
        }

        &.-disabled {
            text-style: dim;
        }

        &.-compact {
            .footer-key--key {
                padding: 0;
            }
            .footer-key--description {
                padding: 0 0 0 1;
            }
        }
    }
    `

// footerKeyComponentClasses is the COMPONENT_CLASSES of FooterKey.
func footerKeyComponentClasses() []string {
	return []string{"footer-key--key", "footer-key--description"}
}

// footerConfig holds the keyword arguments of Footer.__init__.
type footerConfig struct {
	showCommandPalette bool
	compact            bool
}

// FooterOption configures a Footer created with NewFooter.
type FooterOption func(*footerConfig)

// WithFooterShowCommandPalette sets whether the command palette key is shown
// on the right of the footer.
func WithFooterShowCommandPalette(show bool) FooterOption {
	return func(config *footerConfig) { config.showCommandPalette = show }
}

// WithFooterCompact enables or disables the compact footer style.
func WithFooterCompact(compact bool) FooterOption {
	return func(config *footerConfig) { config.compact = compact }
}

// footerKeyConfig holds the keyword arguments of FooterKey.__init__.
type footerKeyConfig struct {
	disabled bool
	tooltip  string
}

// FooterKeyOption configures a FooterKey created with NewFooterKey.
type FooterKeyOption func(*footerKeyConfig)

// WithFooterKeyDisabled sets whether the key is displayed as disabled.
func WithFooterKeyDisabled(disabled bool) FooterKeyOption {
	return func(config *footerKeyConfig) { config.disabled = disabled }
}

// WithFooterKeyTooltip sets the tooltip of the key.
func WithFooterKeyTooltip(tooltip string) FooterKeyOption {
	return func(config *footerKeyConfig) { config.tooltip = tooltip }
}

// FooterKey displays a single key binding (Python's FooterKey).
type FooterKey struct {
	Widget

	// Key is the key that triggers the binding.
	Key string
	// KeyDisplay is the key formatted for display.
	KeyDisplay string
	// Description is the description of the binding.
	Description string
	// Action is the action of the binding.
	Action string

	disabledFlag    bool
	compactReactive *txreactive.Reactive[bool]
}

// Init initializes the embedded FooterKey for a type that embeds it (Python's
// FooterKey.__init__ hook for subclasses).
func (k *FooterKey) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = k
	}
	k.initFooterKey(owner, "", "", "", "", widgetOptionsAny(options)...)
}

// NewFooterKey creates a FooterKey.
//
// options may be WidgetOption values, FooterKeyOption values or a FooterKey
// config.
func NewFooterKey(key, keyDisplay, description, action string, options ...any) *FooterKey {
	footerKey := &FooterKey{}
	footerKey.initFooterKey(footerKey, key, keyDisplay, description, action, options...)
	return footerKey
}

// initFooterKey initialises a FooterKey (or a type embedding it).
func (k *FooterKey) initFooterKey(owner any, key, keyDisplay, description, action string, options ...any) {
	config := footerKeyConfig{}
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case FooterKeyOption:
			if value != nil {
				value(&config)
			}
		}
	}
	k.Key = key
	k.KeyDisplay = keyDisplay
	k.Description = description
	k.Action = action
	k.disabledFlag = config.disabled
	if config.disabled {
		widgetOptions = append(widgetOptions, WithClasses("-disabled"))
	}
	k.Widget.Init(owner, widgetOptions...)
	// Python: self.set_reactive(Widget.shrink, False)
	_ = k.SetReactive(k.ShrinkReactive(), false)
	if config.tooltip != "" {
		k.SetTooltip(config.tooltip)
	}

	k.compactReactive = txreactive.NewReactive(true, txreactive.WithReactiveInit(true))
	_ = k.compactReactive.PrivateWatch(func(value bool) {
		k.dispatchWatchCompact(value)
	})
	if host, ok := owner.(txreactive.ReactiveHost); ok {
		_ = k.compactReactive.Bind(host, "compact")
	}
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (k *FooterKey) DOMCSSTypeName() string { return "FooterKey" }

// DOMDefaultCSS returns the DEFAULT_CSS of FooterKey.
func (k *FooterKey) DOMDefaultCSS() string { return FooterKeyDefaultCSS }

// DOMComponentClasses returns the COMPONENT_CLASSES of FooterKey.
func (k *FooterKey) DOMComponentClasses() []string { return footerKeyComponentClasses() }

// DOMAllowSelect returns ALLOW_SELECT=False.
func (k *FooterKey) DOMAllowSelect() bool { return false }

// Compact reports whether compact style is displayed (Python's compact
// reactive).
func (k *FooterKey) Compact() bool {
	if k == nil || k.compactReactive == nil {
		return true
	}
	return k.compactReactive.Get()
}

// SetCompact enables or disables the compact style.
func (k *FooterKey) SetCompact(compact bool) error {
	if k == nil || k.compactReactive == nil {
		return nil
	}
	return k.compactReactive.Set(compact)
}

// CompactReactive returns the bound compact reactive descriptor.
func (k *FooterKey) CompactReactive() *txreactive.Reactive[bool] { return k.compactReactive }

// Disabled reports whether the key is displayed as disabled.
func (k *FooterKey) Disabled() bool { return k.disabledFlag }

// dispatchWatchCompact calls a subclass WatchCompact override when present,
// otherwise the base WatchCompact.
func (k *FooterKey) dispatchWatchCompact(compact bool) {
	if override, ok := domOverride[interface{ WatchCompact(bool) }](k.outerSelf()); ok {
		override.WatchCompact(compact)
		return
	}
	k.WatchCompact(compact)
}

// WatchCompact toggles the -compact class (Python's FooterKey._watch_compact).
func (k *FooterKey) WatchCompact(compact bool) {
	_ = k.SetClass(compact, "-compact")
}

// Render renders the key and description (Python's FooterKey.render).
func (k *FooterKey) Render() any {
	keyStyle := k.GetComponentRichStyle("footer-key--key", richstyle.NullStyle())
	descriptionStyle := k.GetComponentRichStyle("footer-key--description", richstyle.NullStyle())
	keyDisplay := k.KeyDisplay

	keyPadding := txgeom.Spacing{}
	if styles, err := k.GetComponentStyles("footer-key--key"); err == nil && styles != nil {
		keyPadding = styles.Padding()
	}
	descriptionPadding := txgeom.Spacing{}
	if styles, err := k.GetComponentStyles("footer-key--description"); err == nil && styles != nil {
		descriptionPadding = styles.Padding()
	}

	var labelText *richcore.Text
	if k.Description != "" {
		keyText := strings.Repeat(" ", keyPadding.Left) + keyDisplay + strings.Repeat(" ", keyPadding.Right)
		descriptionText := strings.Repeat(" ", descriptionPadding.Left) + k.Description + strings.Repeat(" ", descriptionPadding.Right)
		labelText = richcore.TextAssemble([]any{
			richcore.TextPart{Text: keyText, Style: keyStyle},
			richcore.TextPart{Text: descriptionText, Style: descriptionStyle},
		})
	} else {
		labelText = richcore.TextAssemble([]any{
			richcore.TextPart{Text: keyDisplay, Style: keyStyle},
		})
	}
	labelText.StylizeBefore(k.RichStyle())
	return labelText
}

// OnMouseDown rings the bell when disabled or simulates the key otherwise
// (Python's FooterKey.on_mouse_down).
func (k *FooterKey) OnMouseDown() {
	app := k.App()
	if app == nil {
		return
	}
	if k.disabledFlag {
		if bell, ok := app.(interface{ Bell() }); ok {
			bell.Bell()
		}
		return
	}
	if simulator, ok := app.(interface{ SimulateKey(string) }); ok {
		simulator.SimulateKey(k.Key)
	}
}

// ---------------------------------------------------------------------------
// FooterLabel
// ---------------------------------------------------------------------------

// FooterLabel is the text displayed in the footer for binding groups (Python's
// FooterLabel).
type FooterLabel struct {
	Label
}

// Init initializes the embedded FooterLabel for a type that embeds it
// (Python's FooterLabel.__init__ hook for subclasses).
func (l *FooterLabel) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = l
	}
	l.initFooterLabel(owner, "", widgetOptionsAny(options)...)
}

// NewFooterLabel creates a FooterLabel showing content.
func NewFooterLabel(content any, options ...any) *FooterLabel {
	config, static, widgetOptions := applyLabelOptions(options)
	label := &FooterLabel{}
	initStaticWidget(label, &label.Static, content, static, widgetOptions)
	if config.variant != "" {
		_ = label.AddClass(config.variant)
	}
	return label
}

// initFooterLabel initialises a FooterLabel (or a type embedding it).
func (l *FooterLabel) initFooterLabel(owner any, content any, options ...any) {
	config, static, widgetOptions := applyLabelOptions(options)
	initStaticWidget(owner, &l.Static, content, static, widgetOptions)
	if config.variant != "" {
		_ = l.AddClass(config.variant)
	}
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (l *FooterLabel) DOMCSSTypeName() string { return "FooterLabel" }

// ---------------------------------------------------------------------------
// Footer
// ---------------------------------------------------------------------------

// FooterDefaultCSS is the DEFAULT_CSS of Footer.
const FooterDefaultCSS = `
    Footer {
        layout: horizontal;
        color: $footer-foreground;
        background: $footer-background;
        dock: bottom;
        height: 1;
        scrollbar-size: 0 0;
        &.-compact {
            FooterLabel {
                margin: 0;
            }
            FooterKey {
                margin-right: 1;
            }
            FooterKey.-grouped {
                margin: 0 1;
            }
            FooterKey.-command-palette  {
                padding-right: 0;
            }
        }
        FooterKey.-command-palette  {
            dock: right;
            padding-right: 1;
            border-left: vkey $foreground 20%;
        }
        HorizontalGroup.binding-group {
            width: auto;
            height: 1;
            layout: horizontal;
        }
        KeyGroup.-compact {
            FooterKey.-grouped {
                margin: 0;
            }
            margin: 0 1 0 0;
            padding-left: 1;
        }

        FooterKey.-grouped {
            margin: 0 1;
        }
        FooterLabel {
            margin: 0 1 0 0;
            color: $footer-description-foreground;
            background: $footer-description-background;
        }


    }
    `

// Footer is a footer widget showing the active key bindings (Python's Footer).
type Footer struct {
	ScrollableContainer

	compactReactive            *txreactive.Reactive[bool]
	bindingsReadyReactive      *txreactive.Reactive[bool]
	showCommandPaletteReactive *txreactive.Reactive[bool]
	combineGroupsReactive      *txreactive.Reactive[bool]

	mountScreen any
}

// Init initializes the embedded Footer for a type that embeds it (Python's
// Footer.__init__ hook for subclasses).
func (f *Footer) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = f
	}
	f.initFooter(owner, widgetOptionsAny(options)...)
}

// NewFooter creates a footer widget.
//
// Options may be FooterOption values, WidgetOption values, or child widgets.
func NewFooter(options ...any) *Footer {
	footer := &Footer{}
	footer.initFooter(footer, options...)
	return footer
}

// initFooter initialises a Footer (or a type embedding it).
func (f *Footer) initFooter(owner any, options ...any) {
	config := footerConfig{showCommandPalette: true}
	widgetOptions := make([]WidgetOption, 0, len(options))
	children := make([]any, 0)
	for _, option := range options {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case FooterOption:
			if value != nil {
				value(&config)
			}
		case nil:
			// Ignore nil arguments.
		default:
			if widgetOf(value) != nil {
				children = append(children, value)
			} else if _, isSlice := value.([]any); isSlice {
				children = appendWidgetChildren(children, value)
			} else if _, isWidgetSlice := value.([]*Widget); isWidgetSlice {
				children = appendWidgetChildren(children, value)
			}
		}
	}
	if len(children) > 0 {
		widgetOptions = append(widgetOptions, WithChildren(children...))
	}
	f.Widget.Init(owner, widgetOptions...)

	f.compactReactive = txreactive.NewReactive(false, txreactive.WithReactiveInit(true), txreactive.WithReactiveToggleClass("-compact"))
	_ = f.compactReactive.PrivateWatch(func(compact bool) {
		f.dispatchCompactChanged(compact)
	})
	f.bindingsReadyReactive = txreactive.NewReactive(false, txreactive.WithReactiveInit(true), txreactive.WithReactiveRepaint(false))
	f.showCommandPaletteReactive = txreactive.NewReactive(true, txreactive.WithReactiveInit(true))
	f.combineGroupsReactive = txreactive.NewReactive(true, txreactive.WithReactiveInit(true))
	if host, ok := owner.(txreactive.ReactiveHost); ok {
		_ = f.compactReactive.Bind(host, "compact")
		_ = f.bindingsReadyReactive.Bind(host, "_bindings_ready")
		_ = f.showCommandPaletteReactive.Bind(host, "show_command_palette")
		_ = f.combineGroupsReactive.Bind(host, "combine_groups")
	}
	_ = f.SetShowCommandPalette(config.showCommandPalette)
	_ = f.SetCompact(config.compact)
	// Python: self.set_class(compact, "-compact", update=False)
	_ = f.SetClassWithUpdate(config.compact, false, "-compact")
}

// DOMCSSTypeName returns the Python class name used for CSS selectors.
func (f *Footer) DOMCSSTypeName() string { return "Footer" }

// DOMDefaultCSS returns the DEFAULT_CSS of Footer.
func (f *Footer) DOMDefaultCSS() string { return FooterDefaultCSS }

// DOMCanFocus returns can_focus=False.
func (f *Footer) DOMCanFocus() bool { return false }

// DOMCanFocusChildren returns can_focus_children=False.
func (f *Footer) DOMCanFocusChildren() bool { return false }

// DOMAllowSelect returns ALLOW_SELECT=False.
func (f *Footer) DOMAllowSelect() bool { return false }

// Compact reports whether the compact style is displayed (Python's compact
// reactive).
func (f *Footer) Compact() bool {
	if f == nil || f.compactReactive == nil {
		return false
	}
	return f.compactReactive.Get()
}

// SetCompact enables or disables the compact style.
func (f *Footer) SetCompact(compact bool) error {
	if f == nil || f.compactReactive == nil {
		return nil
	}
	return f.compactReactive.Set(compact)
}

// CompactReactive returns the bound compact reactive descriptor.
func (f *Footer) CompactReactive() *txreactive.Reactive[bool] { return f.compactReactive }

// dispatchCompactChanged propagates the compact state to the footer's keys and
// calls a subclass WatchCompact override when present (Python's FooterKey
// widgets are data-bound to Footer.compact).
func (f *Footer) dispatchCompactChanged(compact bool) {
	f.syncCompactChildren(f.Children(), compact)
	if override, ok := domOverride[interface{ WatchCompact(bool) }](f.outerSelf()); ok {
		override.WatchCompact(compact)
	}
}

// syncCompactChildren updates compact on the FooterKey descendants. The
// command palette key is not data-bound in Python, so it keeps its own compact
// setting.
func (f *Footer) syncCompactChildren(nodes []any, compact bool) {
	for _, node := range nodes {
		if key := footerKeyFromNode(node); key != nil {
			if !key.HasClass("-command-palette") {
				_ = key.SetCompact(compact)
			}
			continue
		}
		if wd := widgetOf(node); wd != nil {
			f.syncCompactChildren(wd.Children(), compact)
		}
	}
}

// footerKeyFromNode returns the *FooterKey view of node (including subclasses
// embedding FooterKey), or nil.
var footerKeyPtrType = reflect.TypeOf((*FooterKey)(nil))

func footerKeyFromNode(node any) *FooterKey {
	if node == nil {
		return nil
	}
	if key, ok := node.(*FooterKey); ok {
		return key
	}
	for _, typeNode := range buildTypeChain(node) {
		if typeNode.typ != footerKeyPtrType {
			continue
		}
		if typeNode.val.IsValid() && typeNode.val.CanInterface() {
			if key, ok := typeNode.val.Interface().(*FooterKey); ok {
				return key
			}
		}
	}
	return nil
}

// BindingsReady reports whether the bindings are ready to be displayed
// (Python's _bindings_ready reactive).
func (f *Footer) BindingsReady() bool {
	if f == nil || f.bindingsReadyReactive == nil {
		return false
	}
	return f.bindingsReadyReactive.Get()
}

// SetBindingsReady sets whether the bindings are ready to be displayed.
func (f *Footer) SetBindingsReady(ready bool) error {
	if f == nil || f.bindingsReadyReactive == nil {
		return nil
	}
	return f.bindingsReadyReactive.Set(ready)
}

// BindingsReadyReactive returns the bound _bindings_ready reactive descriptor.
func (f *Footer) BindingsReadyReactive() *txreactive.Reactive[bool] { return f.bindingsReadyReactive }

// ShowCommandPalette reports whether the command palette key is shown
// (Python's show_command_palette reactive).
func (f *Footer) ShowCommandPalette() bool {
	if f == nil || f.showCommandPaletteReactive == nil {
		return false
	}
	return f.showCommandPaletteReactive.Get()
}

// SetShowCommandPalette sets whether the command palette key is shown.
func (f *Footer) SetShowCommandPalette(show bool) error {
	if f == nil || f.showCommandPaletteReactive == nil {
		return nil
	}
	return f.showCommandPaletteReactive.Set(show)
}

// ShowCommandPaletteReactive returns the bound show_command_palette reactive
// descriptor.
func (f *Footer) ShowCommandPaletteReactive() *txreactive.Reactive[bool] {
	return f.showCommandPaletteReactive
}

// CombineGroups reports whether bindings in the same group are combined
// (Python's combine_groups reactive).
func (f *Footer) CombineGroups() bool {
	if f == nil || f.combineGroupsReactive == nil {
		return false
	}
	return f.combineGroupsReactive.Get()
}

// SetCombineGroups sets whether bindings in the same group are combined.
func (f *Footer) SetCombineGroups(combine bool) error {
	if f == nil || f.combineGroupsReactive == nil {
		return nil
	}
	return f.combineGroupsReactive.Set(combine)
}

// CombineGroupsReactive returns the bound combine_groups reactive descriptor.
func (f *Footer) CombineGroupsReactive() *txreactive.Reactive[bool] { return f.combineGroupsReactive }

// footerBindingEntry is a displayed binding: binding, enabled and tooltip.
type footerBindingEntry struct {
	binding txbinding.Binding
	enabled bool
	tooltip string
}

// footerActionGroup groups consecutive actions that share a binding group.
type footerActionGroup struct {
	actions [][]footerBindingEntry
	group   *txbinding.BindingGroup
}

// footerActiveBindingsMap returns the screen's active bindings map, or nil.
func footerActiveBindingsMap(screen any) map[string]txbinding.ActiveBinding {
	if screen == nil {
		return nil
	}
	if provider, ok := screen.(interface {
		ActiveBindings() map[string]txbinding.ActiveBinding
	}); ok {
		return provider.ActiveBindings()
	}
	if base := widgetUnderlyingScreen(screen); base != nil {
		return base.ActiveBindings()
	}
	return nil
}

// footerOrderedActiveBindings returns the screen's active bindings in Python's
// insertion order (the order keys are first encountered walking the screen's
// modal binding chain).
func footerOrderedActiveBindings(screen any) []txbinding.ActiveBinding {
	activeMap := footerActiveBindingsMap(screen)
	if len(activeMap) == 0 {
		return nil
	}
	var chain []ScreenBinding
	if provider, ok := screen.(interface {
		ModalBindingChain() []ScreenBinding
	}); ok {
		chain = provider.ModalBindingChain()
	} else if base := widgetUnderlyingScreen(screen); base != nil {
		chain = base.ModalBindingChain()
	}
	seen := make(map[string]bool, len(activeMap))
	result := make([]txbinding.ActiveBinding, 0, len(activeMap))
	for _, namespace := range chain {
		if namespace.Bindings == nil {
			continue
		}
		for _, pair := range namespace.Bindings.Iter() {
			if seen[pair.Key] {
				continue
			}
			active, ok := activeMap[pair.Key]
			if !ok {
				continue
			}
			seen[pair.Key] = true
			result = append(result, active)
		}
	}
	return result
}

// footerShowBindings returns the displayed bindings of screen in order.
func footerShowBindings(screen any) []footerBindingEntry {
	ordered := footerOrderedActiveBindings(screen)
	bindings := make([]footerBindingEntry, 0, len(ordered))
	for _, active := range ordered {
		binding := active.Binding
		if binding.Show {
			bindings = append(bindings, footerBindingEntry{
				binding: binding,
				enabled: active.Enabled,
				tooltip: active.Tooltip,
			})
		}
	}
	return bindings
}

// footerGroupBindings groups bindings by action, preserving insertion order
// (Python's defaultdict(list)).
func footerGroupBindings(bindings []footerBindingEntry) ([]string, map[string][]footerBindingEntry) {
	actionOrder := make([]string, 0, len(bindings))
	actionToBindings := make(map[string][]footerBindingEntry, len(bindings))
	for _, entry := range bindings {
		action := entry.binding.Action
		if _, exists := actionToBindings[action]; !exists {
			actionOrder = append(actionOrder, action)
		}
		actionToBindings[action] = append(actionToBindings[action], entry)
	}
	return actionOrder, actionToBindings
}

// footerMergeActionGroups groups consecutive actions by binding group
// (Python's itertools.groupby over the per-action binding lists).
func footerMergeActionGroups(actionOrder []string, actionToBindings map[string][]footerBindingEntry) []footerActionGroup {
	actionGroups := make([]footerActionGroup, 0, len(actionOrder))
	for _, action := range actionOrder {
		entries := actionToBindings[action]
		group := entries[0].binding.Group
		merged := false
		if len(actionGroups) > 0 {
			last := &actionGroups[len(actionGroups)-1]
			same := last.group == nil && group == nil
			if last.group != nil && group != nil {
				same = *last.group == *group
			}
			if same {
				last.actions = append(last.actions, entries)
				merged = true
			}
		}
		if !merged {
			actionGroups = append(actionGroups, footerActionGroup{actions: [][]footerBindingEntry{entries}, group: group})
		}
	}
	return actionGroups
}

// footerEntryKeyOptions builds the FooterKey options for a binding entry.
func footerEntryKeyOptions(enabled bool, tooltip string, grouped bool) []any {
	keyOptions := make([]any, 0, 2)
	if grouped {
		keyOptions = append(keyOptions, WithClasses("-grouped"))
	}
	if !enabled {
		keyOptions = append(keyOptions, WithFooterKeyDisabled(true))
	}
	if tooltip != "" {
		keyOptions = append(keyOptions, WithFooterKeyTooltip(tooltip))
	}
	return keyOptions
}

// footerBindingsSignal returns the screen's BindingsUpdatedSignal, or nil.
func footerBindingsSignal(screen any) *txreactive.Signal[any] {
	if screen == nil {
		return nil
	}
	if provider, ok := screen.(interface {
		BindingsUpdatedSignal() *txreactive.Signal[any]
	}); ok {
		return provider.BindingsUpdatedSignal()
	}
	if base := screenOf(screen); base != nil {
		return base.BindingsUpdatedSignal
	}
	return nil
}

// footerGroupedKeyGroup builds a KeyGroup for a multi-action binding group
// (Python's key_group) and its label child.
func (f *Footer) footerGroupedKeyGroup(app any, group *txbinding.BindingGroup, multiBindings [][]footerBindingEntry) []any {
	groupOptions := make([]any, 0, 1)
	if group.Compact {
		groupOptions = append(groupOptions, WithClasses("-compact"))
	}
	keyGroup := NewKeyGroup(groupOptions...)
	groupChildren := make([]any, 0, len(multiBindings))
	for _, actionEntries := range multiBindings {
		entry := actionEntries[0]
		binding := entry.binding
		tooltip := entry.tooltip
		if tooltip == "" {
			tooltip = binding.Description
		}
		key := NewFooterKey(
			binding.Key,
			widgetAppGetKeyDisplay(app, binding),
			"",
			binding.Action,
			footerEntryKeyOptions(entry.enabled, tooltip, true)...,
		)
		_ = key.SetCompact(f.Compact())
		groupChildren = append(groupChildren, key)
	}
	return []any{ComposeWith(keyGroup, groupChildren...), NewFooterLabel(group.Description)}
}

// footerPlainKeys builds the FooterKey children for actions without a shared
// group.
func (f *Footer) footerPlainKeys(app any, multiBindings [][]footerBindingEntry) []any {
	children := make([]any, 0, len(multiBindings))
	for _, actionEntries := range multiBindings {
		entry := actionEntries[0]
		binding := entry.binding
		key := NewFooterKey(
			binding.Key,
			widgetAppGetKeyDisplay(app, binding),
			binding.Description,
			binding.Action,
			footerEntryKeyOptions(entry.enabled, entry.tooltip, false)...,
		)
		_ = key.SetCompact(f.Compact())
		children = append(children, key)
	}
	return children
}

// footerCommandPaletteChildren builds the command palette FooterKey child, if
// the command palette is enabled and has a binding.
func (f *Footer) footerCommandPaletteChildren(app any, activeBindings map[string]txbinding.ActiveBinding) []any {
	if !f.ShowCommandPalette() || !widgetAppCommandPaletteEnabled(app) {
		return nil
	}
	active, ok := activeBindings[widgetAppCommandPaletteBinding(app)]
	if !ok {
		return nil
	}
	binding := active.Binding
	tooltip := binding.Tooltip
	if tooltip == "" {
		tooltip = binding.Description
	}
	keyOptions := make([]any, 0, 3)
	keyOptions = append(keyOptions, WithClasses("-command-palette"))
	keyOptions = append(keyOptions, footerEntryKeyOptions(active.Enabled, tooltip, false)...)
	// Python does not data_bind compact for the command palette key;
	// its compact reactive keeps its default (True). Initialize it before
	// mounting so the -compact class is applied before the first render.
	key := NewFooterKey(
		binding.Key,
		widgetAppGetKeyDisplay(app, binding),
		binding.Description,
		binding.Action,
		keyOptions...,
	)
	_ = key.SetCompact(true)
	return []any{key}
}

// Compose composes the footer keys from the screen's active bindings (Python's
// Footer.compose).
func (f *Footer) Compose() []any {
	if !f.BindingsReady() {
		return nil
	}
	screen := f.Screen()
	app := f.App()
	activeBindings := footerActiveBindingsMap(screen)
	bindings := footerShowBindings(screen)
	actionOrder, actionToBindings := footerGroupBindings(bindings)
	if f.Styles() != nil {
		_ = f.Styles().SetGridSizeColumns(len(actionToBindings))
	}
	actionGroups := footerMergeActionGroups(actionOrder, actionToBindings)

	children := make([]any, 0)
	for _, actionGroup := range actionGroups {
		group := actionGroup.group
		multiBindings := actionGroup.actions
		if group != nil && len(multiBindings) > 1 {
			children = append(children, f.footerGroupedKeyGroup(app, group, multiBindings)...)
		} else {
			children = append(children, f.footerPlainKeys(app, multiBindings)...)
		}
	}
	children = append(children, f.footerCommandPaletteChildren(app, activeBindings)...)
	return children
}

// Recompose removes the footer's children and mounts the result of Compose
// again (Python's Widget.recompose). The Go Widget.Recompose relies on
// DOMQuery.Remove, which cannot remove nodes when the app implements the
// variadic App.Prune signature, so the Footer performs the removal directly.
func (f *Footer) Recompose() error {
	if !f.IsAttached() || f.IsPruning() {
		return nil
	}
	for _, child := range f.Children() {
		dn := domNodeOf(child)
		if dn == nil {
			continue
		}
		if dn.HasClass("-textual-system") {
			continue
		}
		if f.nodes != nil {
			f.nodes.Remove(domOuterOf(dn))
		}
		dn.PostMessage(NewPrune())
	}
	nodes, err := ComposeWidgets(f.outerSelf())
	if err != nil {
		return err
	}
	started, appBase, _ := widgetDeferredStartScope(f, f.App())
	if err := widgetDirectMount(f.outerSelf(), nodes); err != nil {
		if started && appBase != nil {
			appBase.endDeferredStarts()
		}
		return err
	}
	// Newly mounted children need to be marked dirty so they render.
	for _, child := range f.Children() {
		if wd := widgetOf(child); wd != nil {
			wd.Refresh()
		}
	}
	f.Refresh(WithDOMRefreshLayout(true))
	if started && appBase != nil {
		appBase.endDeferredStarts()
	}
	return nil
}

// PostRegister defers the Footer pump until the screen pump has processed its
// startup messages.
func (f *Footer) PostRegister(app any) {
	f.Widget.PostRegister(app)
	_, _ = listViewPostRegisterMount(f, app)
}

// OnCompose composes and mounts any children of the Footer.
func (f *Footer) OnCompose(event *Compose) {
	widgetComposeDirect(f, event)
}

// BindingsChanged handles a bindings_updated_signal publication (Python's
// Footer.bindings_changed).
func (f *Footer) BindingsChanged(screen any) {
	_ = f.SetBindingsReady(true)
	if screen == nil {
		return
	}
	if !widgetAppFocus(f.App()) {
		return
	}
	if f.IsAttached() && screenSameWidget(screen, f.Screen()) {
		f.CallAfterRefresh(func() { _ = f.Recompose() })
	}
}

// OnMouseScrollDown scrolls the footer right if horizontal scrolling is
// allowed (Python's Footer._on_mouse_scroll_down).
func (f *Footer) OnMouseScrollDown(event *MouseScrollDown) {
	if f.AllowHorizontalScroll() {
		f.ReleaseAnchor()
		if f.scrollRightForPointer(defaultScrollConfig()) {
			if event != nil {
				event.Stop()
				event.PreventDefault()
			}
		}
	}
}

// OnMouseScrollUp scrolls the footer left if horizontal scrolling is allowed
// (Python's Footer._on_mouse_scroll_up).
func (f *Footer) OnMouseScrollUp(event *MouseScrollUp) {
	if f.AllowHorizontalScroll() {
		f.ReleaseAnchor()
		if f.scrollLeftForPointer(defaultScrollConfig()) {
			if event != nil {
				event.Stop()
				event.PreventDefault()
			}
		}
	}
}

// OnMount subscribes to the screen's bindings_updated_signal (Python's
// Footer.on_mount).
func (f *Footer) OnMount(_ *Mount) {
	f.mountScreen = f.Screen()
	if f.mountScreen == nil {
		return
	}
	if signal := footerBindingsSignal(f.mountScreen); signal != nil {
		_ = signal.Subscribe(f, func(_ any) {
			screen := f.Screen()
			if screen == nil {
				screen = f.mountScreen
			}
			f.BindingsChanged(screen)
		})
	}
	// The screen may have published bindings_updated before the footer
	// subscribed (the mounts are asynchronous). If no publication arrives, fall
	// back to refreshing the bindings after the next refresh so the footer is
	// never left uncomposed.
	mountScreen := f.mountScreen
	f.CallAfterRefresh(func() {
		if f.BindingsReady() {
			return
		}
		screen := f.Screen()
		if screen == nil {
			screen = mountScreen
		}
		f.BindingsChanged(screen)
	})
}

// OnUnmount unsubscribes from the screen's bindings_updated_signal (Python's
// Footer.on_unmount).
func (f *Footer) OnUnmount(_ *Unmount) {
	screen := f.Screen()
	if screen == nil {
		screen = f.mountScreen
	}
	if signal := footerBindingsSignal(screen); signal != nil {
		signal.Unsubscribe(f)
	}
}

// OnCompose composes and mounts any children of the KeyGroup.
func (g *KeyGroup) OnCompose(event *Compose) { widgetComposeDirect(g, event) }

// OnCompose composes and mounts any children of the FooterKey.
func (k *FooterKey) OnCompose(event *Compose) { widgetComposeDirect(k, event) }

// OnCompose composes and mounts any children of the FooterLabel.
func (l *FooterLabel) OnCompose(event *Compose) { widgetComposeDirect(l, event) }

func builtinWidgetConfigKeyGroup() *WidgetClassConfig {
	css := KeyGroupDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &css}
}

func builtinWidgetConfigFooterLabel() *WidgetClassConfig {
	return &WidgetClassConfig{}
}

func builtinWidgetConfigFooterKey() *WidgetClassConfig {
	css := FooterKeyDefaultCSS
	allowSelect := false
	return &WidgetClassConfig{
		DefaultCSS:       &css,
		ComponentClasses: footerKeyComponentClasses(),
		AllowSelect:      &allowSelect,
	}
}

func builtinWidgetConfigFooter() *WidgetClassConfig {
	css := FooterDefaultCSS
	canFocus := false
	canFocusChildren := false
	allowSelect := false
	return &WidgetClassConfig{
		DefaultCSS:       &css,
		CanFocus:         &canFocus,
		CanFocusChildren: &canFocusChildren,
		AllowSelect:      &allowSelect,
	}
}

package textual

import (
	"reflect"
	"strings"

	richbox "github.com/chhongzh/go-rich/box"
	richcore "github.com/chhongzh/go-rich/core"
	richgeometry "github.com/chhongzh/go-rich/geometry"
	richstyle "github.com/chhongzh/go-rich/style"
	richtable "github.com/chhongzh/go-rich/table"
	txbinding "github.com/chhongzh/go-textual/binding"
	txreactive "github.com/chhongzh/go-textual/reactive"
)

// bindingsTableDefaultCSS is BindingsTable's DEFAULT_CSS (Python:
// BindingsTable.DEFAULT_CSS).
const bindingsTableDefaultCSS = `
    BindingsTable {
        width: auto;
        height: auto;
    }
    `

// bindingsTableComponentClasses returns the COMPONENT_CLASSES of
// BindingsTable.
func bindingsTableComponentClasses() []string {
	return []string{
		"bindings-table--key",
		"bindings-table--description",
		"bindings-table--divider",
		"bindings-table--header",
	}
}

// keyPanelDefaultCSS is KeyPanel's DEFAULT_CSS (Python: KeyPanel.DEFAULT_CSS).
const keyPanelDefaultCSS = `
    KeyPanel {
        split: right;
        width: 33%;
        min-width: 30;
        max-width: 60;
        border-left: vkey $foreground 30%;
        padding: 0 1;
        height: 1fr;
        padding-right: 1;
        align: center top;

        &> BindingsTable > .bindings-table--key {
            color: $text-accent;
            text-style: bold;
            padding: 0 1;
        }

        &> BindingsTable > .bindings-table--description {
            color: $foreground;
        }

        &> BindingsTable > .bindings-table--divider {
            color: transparent;
        }

        &> BindingsTable > .bindings-table--header {
            color: $text-primary;
            text-style: underline;
        }

        #bindings-table {
            width: auto;
            height: auto;
        }
    }
    `

// ---------------------------------------------------------------------------
// BindingsTable
// ---------------------------------------------------------------------------

// BindingsTable is a widget to display bindings (Python's BindingsTable).
type BindingsTable struct {
	Static
}

// DOMCSSTypeName returns the CSS type name of the widget ("BindingsTable").
func (b *BindingsTable) DOMCSSTypeName() string { return "BindingsTable" }

// Init initializes the embedded BindingsTable for a type that embeds it
// (Python's BindingsTable.__init__ hook for subclasses).
func (b *BindingsTable) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = b
	}
	initStaticWidget(owner, &b.Static, "", staticConfig{}, options)
}

// NewBindingsTable creates a BindingsTable.
//
// Options may be WidgetOption values or StaticOption values (shrink, expand).
func NewBindingsTable(options ...any) *BindingsTable {
	config, widgetOptions := applyStaticOptions(options)
	table := &BindingsTable{}
	initStaticWidget(table, &table.Static, "", config, widgetOptions)
	return table
}

// bindingsTableSameNode reports whether two namespace nodes are the same node.
func bindingsTableSameNode(first, second any) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	if firstNode, secondNode := domNodeOf(first), domNodeOf(second); firstNode != nil && secondNode != nil {
		return firstNode == secondNode
	}
	firstType := reflect.TypeOf(first)
	if firstType == reflect.TypeOf(second) && firstType.Comparable() {
		return first == second
	}
	return false
}

// bindingsTableGroupTitle returns the BINDING_GROUP_TITLE for a namespace
// node.
func bindingsTableGroupTitle(node any) string {
	if node == nil {
		return ""
	}
	if provider, ok := node.(interface{ BindingGroupTitle() string }); ok {
		return provider.BindingGroupTitle()
	}
	return ""
}

// bindingsTableKeyDisplay returns the key display for a binding using the
// app's get_key_display method (Python: self.app.get_key_display(binding)).
func bindingsTableKeyDisplay(app any, binding txbinding.Binding) string {
	if app != nil {
		if provider, ok := app.(interface {
			GetKeyDisplay(txbinding.Binding) string
		}); ok {
			return provider.GetKeyDisplay(binding)
		}
	}
	return binding.Key
}

// activeBindingsOrdered returns the screen's active bindings in Python's
// insertion order: the order in which keys are first encountered walking the
// screen's modal binding chain, with the values from Screen.ActiveBindings.
func (b *BindingsTable) activeBindingsOrdered() []txbinding.ActiveBinding {
	screen := b.Screen()
	if screen == nil {
		return nil
	}
	chainProvider, ok := screen.(interface{ ModalBindingChain() []ScreenBinding })
	if !ok {
		return nil
	}
	activeProvider, ok := screen.(interface {
		ActiveBindings() map[string]txbinding.ActiveBinding
	})
	if !ok {
		return nil
	}
	activeMap := activeProvider.ActiveBindings()
	seen := make(map[string]bool, len(activeMap))
	result := make([]txbinding.ActiveBinding, 0, len(activeMap))
	for _, namespace := range chainProvider.ModalBindingChain() {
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

// bindingsTableRenderDescription renders the description text for a binding
// (Python's BindingsTable.render_bindings_table.render_description).
func bindingsTableRenderDescription(binding txbinding.Binding, descriptionStyle richstyle.Style) *richcore.Text {
	text, err := richcore.TextFromMarkup(
		binding.Description,
		richcore.WithTextEnd(""),
		richcore.WithTextStyle(descriptionStyle),
	)
	if err != nil || text == nil {
		text = richcore.NewText(
			binding.Description,
			richcore.WithTextEnd(""),
			richcore.WithTextStyle(descriptionStyle),
		)
	}
	if binding.Tooltip != "" {
		if binding.Description != "" {
			text.Append(" ")
		}
		text.Append(binding.Tooltip, "dim")
	}
	return text
}

// RenderBindingsTable renders a table with all the key bindings (Python's
// BindingsTable.render_bindings_table).
func (b *BindingsTable) RenderBindingsTable() *richtable.Table {
	bindings := b.activeBindingsOrdered()
	keyStyle := b.GetComponentRichStyle("bindings-table--key", richstyle.NullStyle())
	dividerStyle := b.GetComponentRichStyle("bindings-table--divider", richstyle.NullStyle())

	dividerStyles, dividerErr := b.GetComponentStyles("bindings-table--divider")
	dividerTransparent := dividerErr != nil || dividerStyles == nil || dividerStyles.Color().A == 0

	box := richbox.HORIZONTALS
	if dividerTransparent {
		box = richbox.SIMPLE
	}
	table := richtable.NewTable(
		richtable.WithTablePadding([2]int{0, 0}),
		richtable.WithTableShowHeader(false),
		richtable.WithTableBox(box),
		richtable.WithTableBorderStyle(dividerStyle),
	)
	table.AddColumn("", richtable.WithColumnJustify(richgeometry.JustifyRight))

	headerStyle := b.GetComponentRichStyle("bindings-table--header", richstyle.NullStyle())
	descriptionStyle := b.GetComponentRichStyle("bindings-table--description", richstyle.NullStyle())
	app := b.App()

	hasPreviousNamespace := false
	var previousNamespace any
	index := 0
	for index < len(bindings) {
		namespace := bindings[index].Node
		end := index
		for end < len(bindings) && bindingsTableSameNode(bindings[end].Node, namespace) {
			end++
		}
		group := bindings[index:end]
		index = end
		if len(group) == 0 {
			continue
		}

		if title := bindingsTableGroupTitle(namespace); title != "" {
			titleText := richcore.NewText(title, richcore.WithTextEnd(""))
			titleText.Stylize(headerStyle)
			table.AddRow("", titleText)
		}

		// Group bindings by action, preserving first-seen order
		// (Python: defaultdict(list)).
		actionOrder := make([]string, 0, len(group))
		actionToBindings := make(map[string][]txbinding.ActiveBinding)
		for _, active := range group {
			if active.Binding.System {
				continue
			}
			action := active.Binding.Action
			if _, exists := actionToBindings[action]; !exists {
				actionOrder = append(actionOrder, action)
			}
			actionToBindings[action] = append(actionToBindings[action], active)
		}

		for _, action := range actionOrder {
			multiBindings := actionToBindings[action]
			binding := multiBindings[0].Binding
			// Remove duplicate key displays while preserving order.
			keyDisplays := make([]string, 0, len(multiBindings))
			seenKeys := make(map[string]bool, len(multiBindings))
			for _, active := range multiBindings {
				display := bindingsTableKeyDisplay(app, active.Binding)
				if seenKeys[display] {
					continue
				}
				seenKeys[display] = true
				keyDisplays = append(keyDisplays, display)
			}
			keysDisplay := strings.Join(keyDisplays, " ")
			table.AddRow(
				richcore.NewText(keysDisplay, richcore.WithTextStyle(keyStyle)),
				bindingsTableRenderDescription(binding, descriptionStyle),
			)
		}

		if !hasPreviousNamespace || !bindingsTableSameNode(namespace, previousNamespace) {
			table.AddSection()
		}
		hasPreviousNamespace = true
		previousNamespace = namespace
	}
	return table
}

// Render returns the table of bindings (Python's BindingsTable.render).
func (b *BindingsTable) Render() any {
	return b.RenderBindingsTable()
}

// ---------------------------------------------------------------------------
// KeyPanel
// ---------------------------------------------------------------------------

// KeyPanel shows bindings for the currently focused widget (Python's
// KeyPanel).
type KeyPanel struct {
	VerticalScroll

	mountScreen any
}

// DOMCSSTypeName returns the CSS type name of the widget ("KeyPanel").
func (k *KeyPanel) DOMCSSTypeName() string { return "KeyPanel" }

// Init initializes the embedded KeyPanel for a type that embeds it (Python's
// KeyPanel.__init__ hook for subclasses).
func (k *KeyPanel) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = k
	}
	k.Widget.Init(owner, options...)
}

// NewKeyPanel creates a KeyPanel.
//
// Options may be WidgetOption values (id, name, classes, ...).
func NewKeyPanel(options ...any) *KeyPanel {
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		if value, ok := option.(WidgetOption); ok && value != nil {
			widgetOptions = append(widgetOptions, value)
		}
	}
	panel := &KeyPanel{}
	panel.Widget.Init(panel, widgetOptions...)
	return panel
}

// Compose composes the BindingsTable child (Python's KeyPanel.compose).
func (k *KeyPanel) Compose() []any {
	return []any{
		NewBindingsTable(WithStaticShrink(true), WithStaticExpand(false)),
	}
}

// keyPanelBindingsSignal returns the BindingsUpdatedSignal of a screen, or
// nil.
func keyPanelBindingsSignal(screen any) *txreactive.Signal[any] {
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

// keyPanelAppFocus reports whether the app has focus (Python: app.app_focus).
func keyPanelAppFocus(app any) bool {
	if app == nil {
		return false
	}
	if provider, ok := app.(interface{ AppFocus() bool }); ok {
		return provider.AppFocus()
	}
	return false
}

// keyPanelAnsiColor reports app.ansi_color as a bool (nil counts as false for
// set_class).
func keyPanelAnsiColor(app any) bool {
	if app == nil {
		return false
	}
	if provider, ok := app.(interface{ AnsiColor() bool }); ok {
		return provider.AnsiColor()
	}
	if provider, ok := app.(interface{ AnsiColor() *bool }); ok {
		if value := provider.AnsiColor(); value != nil {
			return *value
		}
	}
	return false
}

// Recompose removes the panel's children and mounts the result of Compose again
// (Python's Widget.recompose).
//
// The Go Widget.Recompose relies on DOMQuery.Remove, which cannot remove nodes
// when the app implements the variadic App.Prune signature, and Widget.Mount
// schedules an AwaitMount refresh on the widget's own pump (which would race
// with the screen's render work). The KeyPanel therefore performs the removal
// directly and registers freshly composed children itself, scheduling the
// resulting refresh on the screen's message pump.
func (k *KeyPanel) Recompose() error {
	if !k.IsAttached() || k.IsPruning() {
		return nil
	}
	for _, child := range k.Children() {
		dn := domNodeOf(child)
		if dn == nil {
			continue
		}
		if dn.HasClass("-textual-system") {
			continue
		}
		if k.nodes != nil {
			k.nodes.Remove(domOuterOf(dn))
		}
		dn.PostMessage(NewPrune())
	}
	nodes, err := ComposeWidgets(k.outerSelf())
	if err != nil {
		return err
	}
	if len(nodes) > 0 {
		if _, err := k.registerWidgets(k.outerSelf(), nodes, nil, nil); err != nil {
			return err
		}
	}
	refresh := func() {
		// Newly mounted children need to be marked dirty so they render.
		for _, child := range k.Children() {
			if wd := widgetOf(child); wd != nil {
				wd.Refresh()
			}
		}
		k.Refresh(WithDOMRefreshLayout(true))
	}
	if screen := k.Screen(); screen != nil {
		if pump := screenPumpOf(screen); pump != nil {
			if pump.CallLater(refresh) {
				return nil
			}
		}
	}
	refresh()
	return nil
}

// callBindingsChanged handles a bindings_updated_signal publication: it
// schedules the check after the refresh (Python's _bindings_changed).
//
// The callback is scheduled on the screen's message pump so that the recompose
// is serialized with the screen's layout and render work.
func (k *KeyPanel) callBindingsChanged(screen any) {
	run := func() {
		if !keyPanelAppFocus(k.App()) {
			return
		}
		if k.IsAttached() && screenSameWidget(screen, k.mountScreen) {
			_ = k.Recompose()
		}
	}
	keyPanelCallAfterRefresh(screen, run)
}

// keyPanelCallAfterRefresh schedules run after the next refresh of screen's
// message pump. When called from a different pump, a message is first posted
// to the screen pump so the after-refresh callback is attributed to (and runs
// with) the screen pump as the active pump.
func keyPanelCallAfterRefresh(screen any, run func()) {
	if screen == nil || run == nil {
		if run != nil {
			run()
		}
		return
	}
	post := func() {
		if refresher, ok := screen.(interface {
			CallAfterRefresh(func()) bool
		}); ok {
			if refresher.CallAfterRefresh(run) {
				return
			}
		}
		run()
	}
	pump := screenPumpOf(screen)
	if pump == nil {
		post()
		return
	}
	active := currentActiveMessagePump()
	if active == nil || active == pump {
		post()
		return
	}
	if !pump.CallLater(post) {
		post()
	}
}

// OnMount subscribes to the screen's bindings_updated_signal (Python's
// KeyPanel.on_mount).
func (k *KeyPanel) OnMount(_ *Mount) {
	k.mountScreen = k.Screen()
	if k.mountScreen != nil {
		if signal := keyPanelBindingsSignal(k.mountScreen); signal != nil {
			// Deliver immediately on the screen's message pump; the callback
			// then schedules the recompose on that same pump.
			_ = signal.Subscribe(k, func(screen any) {
				k.callBindingsChanged(screen)
			}, true)
		}
	}
	// Python: self.set_class(self.app.ansi_color, "-ansi-scrollbar").
	// OnMount runs on the widget's message pump while the screen may still be
	// mounting, so the class is set immediately and the stylesheet update is
	// scheduled on the screen's pump to stay serialized with layout/render.
	ansi := keyPanelAnsiColor(k.App())
	changed := ansi != k.HasClass("-ansi-scrollbar")
	_ = k.SetClassWithUpdate(ansi, false, "-ansi-scrollbar")
	if changed {
		update := func() { k.UpdateNodeStyles() }
		if k.mountScreen != nil {
			if pump := screenPumpOf(k.mountScreen); pump != nil {
				if pump.CallLater(update) {
					return
				}
			}
		}
		update()
	}
}

// OnUnmount unsubscribes from the screen's bindings_updated_signal (Python's
// KeyPanel.on_unmount).
func (k *KeyPanel) OnUnmount(_ *Unmount) {
	screen := k.Screen()
	if screen == nil {
		screen = k.mountScreen
	}
	if signal := keyPanelBindingsSignal(screen); signal != nil {
		signal.Unsubscribe(k)
	}
}

func builtinWidgetConfigBindingsTable() *WidgetClassConfig {
	tableCSS := bindingsTableDefaultCSS
	tableComponents := bindingsTableComponentClasses()
	return &WidgetClassConfig{
		DefaultCSS:       &tableCSS,
		ComponentClasses: tableComponents,
	}
}

func builtinDOMConfigBindingsTable() *DOMNodeClassConfig {
	tableCSS := bindingsTableDefaultCSS
	tableComponents := bindingsTableComponentClasses()
	return &DOMNodeClassConfig{
		DefaultCSS:       &tableCSS,
		ComponentClasses: tableComponents,
	}
}

func builtinWidgetConfigKeyPanel() *WidgetClassConfig {
	panelCSS := keyPanelDefaultCSS
	defaultClasses := ScrollBarDefaultClasses
	canFocus := false
	return &WidgetClassConfig{
		DefaultCSS:     &panelCSS,
		DefaultClasses: &defaultClasses,
		CanFocus:       &canFocus,
	}
}

func builtinDOMConfigKeyPanel() *DOMNodeClassConfig {
	panelCSS := keyPanelDefaultCSS
	return &DOMNodeClassConfig{
		DefaultCSS: &panelCSS,
	}
}

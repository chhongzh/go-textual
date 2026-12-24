package textual

import (
	txbinding "github.com/chhongzh/go-textualize/binding"
	txkeys "github.com/chhongzh/go-textualize/keys"
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

// containers.go is a faithful Go port of textual/containers.py.
//
// Container widgets for quick styling. With the exception of Center and
// Middle, containers fill all of the space in the parent widget.

// ---------------------------------------------------------------------------
// Container
// ---------------------------------------------------------------------------

const containerDefaultCSS = `
    Container {
        width: 1fr;
        height: 1fr;
        layout: vertical;
        overflow: hidden hidden;
    }
    `

// Container is a simple container widget with vertical layout.
type Container struct {
	Widget
}

// DOMDefaultCSS returns the Container DEFAULT_CSS.
func (c *Container) DOMDefaultCSS() string { return containerDefaultCSS }

// NewContainer creates a Container.
func NewContainer(options ...WidgetOption) *Container {
	container := &Container{}
	container.Init(container, options...)
	return container
}

// ---------------------------------------------------------------------------
// ScrollableContainer
// ---------------------------------------------------------------------------

const scrollableContainerDefaultCSS = `
    ScrollableContainer {
        width: 1fr;
        height: 1fr;
        layout: vertical;
        overflow: auto auto;
    }
    `

// ScrollableContainer is a scrollable container with vertical layout and auto
// scrollbars on both axes.
type ScrollableContainer struct {
	Widget
}

// DOMDefaultCSS returns the ScrollableContainer DEFAULT_CSS.
func (s *ScrollableContainer) DOMDefaultCSS() string { return scrollableContainerDefaultCSS }

// DOMCanFocus returns can_focus=True.
func (s *ScrollableContainer) DOMCanFocus() bool { return true }

// DOMAllowMaximize returns ALLOW_MAXIMIZE=False.
func (s *ScrollableContainer) DOMAllowMaximize() bool { return false }

// DOMBindings returns the keyboard bindings for scrollable containers.
func (s *ScrollableContainer) DOMBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.Binding{Key: string(txkeys.KeysUp), Action: "scroll_up", Description: "Scroll Up", Show: false},
		txbinding.Binding{Key: string(txkeys.KeysDown), Action: "scroll_down", Description: "Scroll Down", Show: false},
		txbinding.Binding{Key: string(txkeys.KeysLeft), Action: "scroll_left", Description: "Scroll Left", Show: false},
		txbinding.Binding{Key: string(txkeys.KeysRight), Action: "scroll_right", Description: "Scroll Right", Show: false},
		txbinding.Binding{Key: string(txkeys.KeysHome), Action: "scroll_home", Description: "Scroll Home", Show: false},
		txbinding.Binding{Key: string(txkeys.KeysEnd), Action: "scroll_end", Description: "Scroll End", Show: false},
		txbinding.Binding{Key: string(txkeys.KeysPageUp), Action: "page_up", Description: "Page Up", Show: false},
		txbinding.Binding{Key: string(txkeys.KeysPageDown), Action: "page_down", Description: "Page Down", Show: false},
		txbinding.Binding{Key: "ctrl+pageup", Action: "page_left", Description: "Page Left", Show: false},
		txbinding.Binding{Key: "ctrl+pagedown", Action: "page_right", Description: "Page Right", Show: false},
	}
}

// NewScrollableContainer creates a ScrollableContainer.
func NewScrollableContainer(options ...WidgetOption) *ScrollableContainer {
	container := &ScrollableContainer{}
	container.Init(container, options...)
	return container
}

// ---------------------------------------------------------------------------
// Vertical containers
// ---------------------------------------------------------------------------

const verticalDefaultCSS = `
    Vertical {
        width: 1fr;
        height: 1fr;
        layout: vertical;
        overflow: hidden hidden;
    }
    `

// Vertical is an expanding container with vertical layout and no scrollbars.
type Vertical struct {
	Widget
}

// DOMDefaultCSS returns the Vertical DEFAULT_CSS.
func (v *Vertical) DOMDefaultCSS() string { return verticalDefaultCSS }

// NewVertical creates a Vertical container.
func NewVertical(options ...WidgetOption) *Vertical {
	container := &Vertical{}
	container.Init(container, options...)
	return container
}

const verticalGroupDefaultCSS = `
    VerticalGroup {
        width: 1fr;
        height: auto;
        layout: vertical;
        overflow: hidden hidden;
    }
    `

// VerticalGroup is a non-expanding container with vertical layout and no
// scrollbars.
type VerticalGroup struct {
	Widget
}

// DOMDefaultCSS returns the VerticalGroup DEFAULT_CSS.
func (v *VerticalGroup) DOMDefaultCSS() string { return verticalGroupDefaultCSS }

// NewVerticalGroup creates a VerticalGroup container.
func NewVerticalGroup(options ...WidgetOption) *VerticalGroup {
	container := &VerticalGroup{}
	container.Init(container, options...)
	return container
}

const verticalScrollDefaultCSS = `
    VerticalScroll {
        layout: vertical;
        overflow-x: hidden;
        overflow-y: auto;
    }
    `

// VerticalScroll is a container with vertical layout and an automatic
// scrollbar on the Y axis.
type VerticalScroll struct {
	ScrollableContainer
}

// DOMDefaultCSS returns the VerticalScroll DEFAULT_CSS.
func (v *VerticalScroll) DOMDefaultCSS() string { return verticalScrollDefaultCSS }

// NewVerticalScroll creates a VerticalScroll container.
func NewVerticalScroll(options ...WidgetOption) *VerticalScroll {
	container := &VerticalScroll{}
	container.Init(container, options...)
	return container
}

// ---------------------------------------------------------------------------
// Horizontal containers
// ---------------------------------------------------------------------------

const horizontalDefaultCSS = `
    Horizontal {
        width: 1fr;
        height: 1fr;
        layout: horizontal;
        overflow: hidden hidden;
    }
    `

// Horizontal is an expanding container with horizontal layout and no
// scrollbars.
type Horizontal struct {
	Widget
}

// DOMDefaultCSS returns the Horizontal DEFAULT_CSS.
func (h *Horizontal) DOMDefaultCSS() string { return horizontalDefaultCSS }

// NewHorizontal creates a Horizontal container.
func NewHorizontal(options ...WidgetOption) *Horizontal {
	container := &Horizontal{}
	container.Init(container, options...)
	return container
}

const horizontalGroupDefaultCSS = `
    HorizontalGroup {
        width: 1fr;
        height: auto;
        layout: horizontal;
        overflow: hidden hidden;
    }
    `

// HorizontalGroup is a non-expanding container with horizontal layout and no
// scrollbars.
type HorizontalGroup struct {
	Widget
}

// DOMDefaultCSS returns the HorizontalGroup DEFAULT_CSS.
func (h *HorizontalGroup) DOMDefaultCSS() string { return horizontalGroupDefaultCSS }

// NewHorizontalGroup creates a HorizontalGroup container.
func NewHorizontalGroup(options ...WidgetOption) *HorizontalGroup {
	container := &HorizontalGroup{}
	container.Init(container, options...)
	return container
}

const horizontalScrollDefaultCSS = `
    HorizontalScroll {
        layout: horizontal;
        overflow-y: hidden;
        overflow-x: auto;
    }
    `

// HorizontalScroll is a container with horizontal layout and an automatic
// scrollbar on the X axis.
type HorizontalScroll struct {
	ScrollableContainer
}

// DOMDefaultCSS returns the HorizontalScroll DEFAULT_CSS.
func (h *HorizontalScroll) DOMDefaultCSS() string { return horizontalScrollDefaultCSS }

// NewHorizontalScroll creates a HorizontalScroll container.
func NewHorizontalScroll(options ...WidgetOption) *HorizontalScroll {
	container := &HorizontalScroll{}
	container.Init(container, options...)
	return container
}

// ---------------------------------------------------------------------------
// Alignment containers
// ---------------------------------------------------------------------------

const centerDefaultCSS = `
    Center {
        align-horizontal: center;
        width: 1fr;
        height: auto;
    }
    `

// Center is a container which aligns children on the X axis.
type Center struct {
	Widget
}

// DOMDefaultCSS returns the Center DEFAULT_CSS.
func (c *Center) DOMDefaultCSS() string { return centerDefaultCSS }

// NewCenter creates a Center container.
func NewCenter(options ...WidgetOption) *Center {
	container := &Center{}
	container.Init(container, options...)
	return container
}

const rightDefaultCSS = `
    Right {
        align-horizontal: right;
        width: 1fr;
        height: auto;
    }
    `

// Right is a container which aligns children on the X axis (right).
type Right struct {
	Widget
}

// DOMDefaultCSS returns the Right DEFAULT_CSS.
func (r *Right) DOMDefaultCSS() string { return rightDefaultCSS }

// NewRight creates a Right container.
func NewRight(options ...WidgetOption) *Right {
	container := &Right{}
	container.Init(container, options...)
	return container
}

const middleDefaultCSS = `
    Middle {
        align-vertical: middle;
        width: auto;
        height: 1fr;
    }
    `

// Middle is a container which aligns children on the Y axis.
type Middle struct {
	Widget
}

// DOMDefaultCSS returns the Middle DEFAULT_CSS.
func (m *Middle) DOMDefaultCSS() string { return middleDefaultCSS }

// NewMiddle creates a Middle container.
func NewMiddle(options ...WidgetOption) *Middle {
	container := &Middle{}
	container.Init(container, options...)
	return container
}

const centerMiddleDefaultCSS = `
    CenterMiddle {
        align: center middle;
        width: 1fr;
        height: 1fr;
    }
    `

// CenterMiddle is a container which aligns its children on both axes.
type CenterMiddle struct {
	Widget
}

// DOMDefaultCSS returns the CenterMiddle DEFAULT_CSS.
func (c *CenterMiddle) DOMDefaultCSS() string { return centerMiddleDefaultCSS }

// NewCenterMiddle creates a CenterMiddle container.
func NewCenterMiddle(options ...WidgetOption) *CenterMiddle {
	container := &CenterMiddle{}
	container.Init(container, options...)
	return container
}

// ---------------------------------------------------------------------------
// Grid containers
// ---------------------------------------------------------------------------

const gridDefaultCSS = `
    Grid {
        width: 1fr;
        height: 1fr;
        layout: grid;
    }
    `

// Grid is a container with grid layout.
type Grid struct {
	Widget
}

// DOMDefaultCSS returns the Grid DEFAULT_CSS.
func (g *Grid) DOMDefaultCSS() string { return gridDefaultCSS }

// NewGrid creates a Grid container.
func NewGrid(options ...WidgetOption) *Grid {
	container := &Grid{}
	container.Init(container, options...)
	return container
}

const itemGridDefaultCSS = `
    ItemGrid {
        width: 1fr;
        height: auto;
        layout: grid;
    }
    `

// ItemGrid is a container with grid layout and automatic columns.
type ItemGrid struct {
	Widget

	stretchHeightReactive  *txreactive.Reactive[bool]
	minColumnWidthReactive *txreactive.Reactive[*int]
	maxColumnWidthReactive *txreactive.Reactive[*int]
	regularReactive        *txreactive.Reactive[bool]
}

// DOMDefaultCSS returns the ItemGrid DEFAULT_CSS.
func (g *ItemGrid) DOMDefaultCSS() string { return itemGridDefaultCSS }

// itemGridConfig holds the keyword arguments of ItemGrid.__init__.
type itemGridConfig struct {
	minColumnWidth *int
	maxColumnWidth *int
	stretchHeight  bool
	regular        bool
}

// ItemGridOption configures NewItemGrid (Python's ItemGrid keyword arguments).
type ItemGridOption func(*itemGridConfig)

// WithItemGridMinColumnWidth sets the smallest permitted column width.
func WithItemGridMinColumnWidth(width int) ItemGridOption {
	return func(config *itemGridConfig) { value := width; config.minColumnWidth = &value }
}

// WithItemGridMinColumnWidthPtr sets the smallest permitted column width from
// a pointer (nil for no minimum).
func WithItemGridMinColumnWidthPtr(width *int) ItemGridOption {
	return func(config *itemGridConfig) { config.minColumnWidth = width }
}

// WithItemGridMaxColumnWidth sets the largest permitted column width.
func WithItemGridMaxColumnWidth(width int) ItemGridOption {
	return func(config *itemGridConfig) { value := width; config.maxColumnWidth = &value }
}

// WithItemGridMaxColumnWidthPtr sets the largest permitted column width from a
// pointer (nil for no maximum).
func WithItemGridMaxColumnWidthPtr(width *int) ItemGridOption {
	return func(config *itemGridConfig) { config.maxColumnWidth = width }
}

// WithItemGridStretchHeight sets whether widgets expand to the row height.
func WithItemGridStretchHeight(stretch bool) ItemGridOption {
	return func(config *itemGridConfig) { config.stretchHeight = stretch }
}

// WithItemGridRegular sets whether all rows should have the same number of
// items.
func WithItemGridRegular(regular bool) ItemGridOption {
	return func(config *itemGridConfig) { config.regular = regular }
}

// NewItemGrid creates an ItemGrid. Options may be WidgetOption (name, id,
// classes, children, ...) or ItemGridOption (min/max column width,
// stretch_height, regular).
func NewItemGrid(options ...any) *ItemGrid {
	config := itemGridConfig{stretchHeight: true}
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case ItemGridOption:
			if value != nil {
				value(&config)
			}
		}
	}
	grid := &ItemGrid{}
	grid.Init(grid, widgetOptions...)

	grid.stretchHeightReactive = txreactive.NewReactive(true)
	grid.minColumnWidthReactive = txreactive.NewReactive[*int](nil, txreactive.WithReactiveLayout(true))
	grid.maxColumnWidthReactive = txreactive.NewReactive[*int](nil, txreactive.WithReactiveLayout(true))
	grid.regularReactive = txreactive.NewReactive(false)
	_ = grid.stretchHeightReactive.Bind(grid, "stretch_height")
	_ = grid.minColumnWidthReactive.Bind(grid, "min_column_width")
	_ = grid.maxColumnWidthReactive.Bind(grid, "max_column_width")
	_ = grid.regularReactive.Bind(grid, "regular")
	_ = grid.stretchHeightReactive.SetRaw(config.stretchHeight)
	_ = grid.minColumnWidthReactive.SetRaw(config.minColumnWidth)
	_ = grid.maxColumnWidthReactive.SetRaw(config.maxColumnWidth)
	_ = grid.regularReactive.SetRaw(config.regular)
	return grid
}

// StretchHeight returns whether widgets stretch to the row height.
func (g *ItemGrid) StretchHeight() bool { return g.stretchHeightReactive.Get() }

// SetStretchHeight sets whether widgets stretch to the row height.
func (g *ItemGrid) SetStretchHeight(value bool) error {
	return g.stretchHeightReactive.Set(value)
}

// StretchHeightReactive returns the bound stretch_height reactive.
func (g *ItemGrid) StretchHeightReactive() *txreactive.Reactive[bool] { return g.stretchHeightReactive }

// MinColumnWidth returns the smallest permitted column width, or nil.
func (g *ItemGrid) MinColumnWidth() *int { return g.minColumnWidthReactive.Get() }

// SetMinColumnWidth sets the smallest permitted column width.
func (g *ItemGrid) SetMinColumnWidth(value *int) error {
	return g.minColumnWidthReactive.Set(value)
}

// MinColumnWidthReactive returns the bound min_column_width reactive.
func (g *ItemGrid) MinColumnWidthReactive() *txreactive.Reactive[*int] {
	return g.minColumnWidthReactive
}

// MaxColumnWidth returns the largest permitted column width, or nil.
func (g *ItemGrid) MaxColumnWidth() *int { return g.maxColumnWidthReactive.Get() }

// SetMaxColumnWidth sets the largest permitted column width.
func (g *ItemGrid) SetMaxColumnWidth(value *int) error {
	return g.maxColumnWidthReactive.Set(value)
}

// MaxColumnWidthReactive returns the bound max_column_width reactive.
func (g *ItemGrid) MaxColumnWidthReactive() *txreactive.Reactive[*int] {
	return g.maxColumnWidthReactive
}

// Regular returns whether all rows should have the same number of items.
func (g *ItemGrid) Regular() bool { return g.regularReactive.Get() }

// SetRegular sets whether all rows should have the same number of items.
func (g *ItemGrid) SetRegular(value bool) error { return g.regularReactive.Set(value) }

// RegularReactive returns the bound regular reactive.
func (g *ItemGrid) RegularReactive() *txreactive.Reactive[bool] { return g.regularReactive }

// PreLayout applies ItemGrid's reactive values to a GridLayout (Python's
// ItemGrid.pre_layout).
func (g *ItemGrid) PreLayout(layout Layout) {
	grid, ok := layout.(*GridLayout)
	if !ok || grid == nil {
		return
	}
	grid.StretchHeight = g.StretchHeight()
	grid.MinColumnWidth = g.MinColumnWidth()
	grid.MaxColumnWidth = g.MaxColumnWidth()
	grid.Regular = g.Regular()
}

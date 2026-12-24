package textual

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// scroll_view.go is a faithful Go port of textual/scroll_view.py.
//
// ScrollView is a base class for a Widget that handles its own scrolling (i.e.
// doesn't rely on the compositor to render children). This is typically the
// wrong class for making something scrollable; use a scrolling container such
// as VerticalScroll, or set the overflow style to auto or scroll.

import (
	"fmt"
	"math"

	rich "github.com/chhongzh/go-rich"
)

const scrollViewDefaultCSS = `
    ScrollView {
        overflow-y: auto;
        overflow-x: auto;
    }
    `

// ScrollView is a base class for a line API widget that handles its own
// scrolling.
type ScrollView struct {
	ScrollableContainer
}

// DOMDefaultCSS returns the ScrollView DEFAULT_CSS.
func (s *ScrollView) DOMDefaultCSS() string { return scrollViewDefaultCSS }

// DOMAllowMaximize returns ALLOW_MAXIMIZE=True.
func (s *ScrollView) DOMAllowMaximize() bool { return true }

// NewScrollView creates a ScrollView.
func NewScrollView(options ...WidgetOption) *ScrollView {
	view := &ScrollView{}
	view.Init(view, options...)
	return view
}

// IsScrollable reports that a ScrollView is always scrollable (Python's
// is_scrollable).
func (s *ScrollView) IsScrollable() bool { return true }

// IsContainer reports that a ScrollView is not a container (Python's
// is_container).
func (s *ScrollView) IsContainer() bool { return false }

// WatchScrollX updates the horizontal scrollbar and refreshes on whole-line
// changes (Python's watch_scroll_x).
func (s *ScrollView) WatchScrollX(oldValue, newValue float64) {
	if s.ShowHorizontalScrollbar() {
		widgetSetScrollbarPosition(s.HorizontalScrollbar(), newValue)
	}
	if math.Round(oldValue) != math.Round(newValue) {
		s.RefreshRegions([]txgeom.Region{s.Size().Region()})
	}
}

// WatchScrollY updates the vertical scrollbar and refreshes on whole-line
// changes (Python's watch_scroll_y).
func (s *ScrollView) WatchScrollY(oldValue, newValue float64) {
	if s.ShowVerticalScrollbar() {
		widgetSetScrollbarPosition(s.VerticalScrollbar(), newValue)
	}
	if math.Round(oldValue) != math.Round(newValue) {
		s.RefreshRegions([]txgeom.Region{s.Size().Region()})
	}
}

// OnMount refreshes the scrollbars (Python's on_mount).
func (s *ScrollView) OnMount(event *Mount) {
	s.RefreshScrollbars()
}

// GetContentWidth returns the width of the content area (Python's
// get_content_width).
func (s *ScrollView) GetContentWidth(container txgeom.Size, viewport txgeom.Size) int {
	return s.VirtualSize().Width
}

// GetContentHeight returns the number of lines in the content area (Python's
// get_content_height).
func (s *ScrollView) GetContentHeight(container txgeom.Size, viewport txgeom.Size, width int) int {
	return s.VirtualSize().Height
}

// SizeUpdated is called when the size is updated (Python's _size_updated).
func (s *ScrollView) SizeUpdated(size txgeom.Size, virtualSize txgeom.Size, containerSize txgeom.Size, layout ...bool) bool {
	sizeChanged := s.size != size
	if sizeChanged {
		s.SetDirty()
	}
	if sizeChanged || virtualSize != s.VirtualSize() || containerSize != s.containerSize {
		clear(s.scrollbarChanges)
		s.size = size
		virtualSize = s.VirtualSize()
		gutterWidth, gutterHeight := s.Styles().Gutter().Totals()
		s.containerSize = txgeom.Size{Width: size.Width - gutterWidth, Height: size.Height - gutterHeight}
		s.ScrollUpdate(virtualSize)
	}
	return sizeChanged || s.containerSize != containerSize
}

// Render returns the default placeholder panel (Python's render, used when
// render_lines is not implemented).
func (s *ScrollView) Render() any {
	showVertical := "False"
	if s.ShowVerticalScrollbar() {
		showVertical = "True"
	}
	text := fmt.Sprintf("%v %s", s.ScrollOffset(), showVertical)
	return rich.NewPanel(text)
}

// ScrollTo scrolls to a given absolute coordinate without deferring until
// after a refresh (Python's ScrollView.scroll_to).
func (s *ScrollView) ScrollTo(x *float64, y *float64, options ...ScrollOption) {
	config := applyScrollOptions(options)
	s.scrollToInternal(x, y, config)
}

// RefreshLine refreshes a single line (Python's refresh_line).
func (s *ScrollView) RefreshLine(y int) {
	width := s.VirtualSize().Width
	if sizeWidth := s.Size().Width; sizeWidth > width {
		width = sizeWidth
	}
	s.RefreshRegions([]txgeom.Region{{
		X:      0,
		Y:      y - s.ScrollOffset().Y,
		Width:  width,
		Height: 1,
	}})
}

// RefreshLines refreshes one or more lines (Python's refresh_lines).
func (s *ScrollView) RefreshLines(yStart int, lineCount ...int) {
	count := 1
	if len(lineCount) > 0 {
		count = lineCount[0]
	}
	width := s.VirtualSize().Width
	if sizeWidth := s.Size().Width; sizeWidth > width {
		width = sizeWidth
	}
	s.RefreshRegions([]txgeom.Region{{
		X:      0,
		Y:      yStart - s.ScrollOffset().Y,
		Width:  width,
		Height: count,
	}})
}

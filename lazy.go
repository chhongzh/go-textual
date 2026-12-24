package textual

// lazy.go is a Go port of textual/lazy.py.
//
// Lazy and Reveal wrap a widget so that it is mounted after the first
// refresh, which lets an app display the most important parts of its UI
// quickly. Mounting is delegated to the parent through LazyMountHost, since
// the Widget mount/remove implementation lives in a separate module.

// LazyMountHost is implemented by a parent widget that supports the mount and
// remove operations used by Lazy and Reveal.
type LazyMountHost interface {
	// MountNode mounts node, optionally after an existing sibling.
	MountNode(node any, after any) error
	// RemoveNode removes node.
	RemoveNode(node any) error
}

// Lazy wraps a widget so that it is mounted lazily (Python's Lazy).
//
// Lazy widgets are mounted after the first refresh. Making a widget lazy is
// beneficial for widgets which start out invisible, such as tab panes.
type Lazy struct {
	DOMNode
	// ReplaceWidget is the widget that should be mounted after a refresh.
	ReplaceWidget any
}

// NewLazy creates a Lazy widget wrapping widget.
func NewLazy(widget any) *Lazy {
	lazy := &Lazy{ReplaceWidget: widget}
	lazy.DOMNode.Init(lazy, nil)
	return lazy
}

// DOMDefaultCSS returns the DEFAULT_CSS for Lazy.
func (l *Lazy) DOMDefaultCSS() string {
	return "Lazy {\n    display: none;\n}"
}

// ComposeAddChild delegates composition to the wrapped widget (Python's
// Lazy.compose_add_child).
func (l *Lazy) ComposeAddChild(widget any) error {
	if l == nil {
		return nil
	}
	if l.ReplaceWidget != nil {
		if provider, ok := l.ReplaceWidget.(interface{ ComposeAddChild(any) error }); ok {
			return provider.ComposeAddChild(widget)
		}
	}
	return l.DOMNode.ComposeAddChild(widget)
}

// MountComposedWidgets mounts the wrapped widget after this one and removes
// this lazy widget (Python's Lazy.mount_composed_widgets).
func (l *Lazy) MountComposedWidgets(widgets []any) {
	if l == nil {
		return
	}
	parent := l.ParentNode()
	if parent == nil {
		return
	}
	l.CallAfterRefresh(func() {
		host := lazyMountHostOf(parent)
		if host == nil {
			return
		}
		if err := host.MountNode(l.ReplaceWidget, l); err != nil {
			return
		}
		_ = host.RemoveNode(l)
	})
}

// Reveal is similar to Lazy, but mounts children sequentially (Python's
// Reveal).
type Reveal struct {
	DOMNode
	// ReplaceWidget is the widget to mount.
	ReplaceWidget any
	widgets       []any
}

// NewReveal creates a Reveal wrapping widget.
func NewReveal(widget any) *Reveal {
	reveal := &Reveal{ReplaceWidget: widget}
	reveal.DOMNode.Init(reveal, nil)
	return reveal
}

// DOMDefaultCSS returns the DEFAULT_CSS for Reveal.
func (r *Reveal) DOMDefaultCSS() string {
	return "Reveal {\n    display: none;\n}"
}

// RevealChildren reveals children lazily, mounting one child every 20ms
// (Python's Reveal._reveal).
func (r *Reveal) RevealChildren(parent any, widgets []any) {
	if parent == nil {
		return
	}
	pending := append([]any(nil), widgets...)
	var revealChild func()
	revealChild = func() {
		if len(pending) == 0 {
			return
		}
		widget := pending[0]
		pending = pending[1:]
		host := lazyMountHostOf(parent)
		if host == nil {
			return
		}
		if err := host.MountNode(widget, nil); err != nil {
			// Could occur if the parent is removed before all children are added.
			return
		}
		if len(pending) > 0 {
			if pump := lazyMessagePumpOf(parent); pump != nil {
				pump.SetTimer(0.02, revealChild)
			}
		}
	}
	if pump := lazyMessagePumpOf(parent); pump != nil {
		pump.CallNext(revealChild)
	}
}

// WrapRevealChildren is the class-level helper Python exposes as
// Reveal._reveal(parent, widgets).
func RevealChildren(parent any, widgets []any) {
	reveal := &Reveal{}
	reveal.RevealChildren(parent, widgets)
}

// ComposeAddChild collects composed children instead of adding them
// immediately (Python's Reveal.compose_add_child).
func (r *Reveal) ComposeAddChild(widget any) error {
	if r == nil {
		return nil
	}
	r.widgets = append(r.widgets, widget)
	return nil
}

// MountComposedWidgets mounts the wrapped widget, removes this reveal widget
// and reveals the collected children sequentially (Python's
// Reveal.mount_composed_widgets).
func (r *Reveal) MountComposedWidgets(widgets []any) {
	if r == nil {
		return
	}
	parent := r.ParentNode()
	if parent == nil {
		return
	}
	r.CallAfterRefresh(func() {
		host := lazyMountHostOf(parent)
		if host == nil {
			return
		}
		if err := host.MountNode(r.ReplaceWidget, r); err != nil {
			return
		}
		_ = host.RemoveNode(r)
		children := append([]any(nil), r.widgets...)
		r.widgets = nil
		r.RevealChildren(r.ReplaceWidget, children)
	})
}

// Widgets returns the pending composed children (for inspection and tests).
func (r *Reveal) Widgets() []any {
	if r == nil {
		return nil
	}
	return append([]any(nil), r.widgets...)
}

// lazyMountHostOf returns a LazyMountHost for the given parent or its owner.
func lazyMountHostOf(parent any) LazyMountHost {
	if host, ok := parent.(LazyMountHost); ok {
		return host
	}
	if dom := domNodeOf(parent); dom != nil {
		if owner := dom.Owner(); owner != nil {
			if host, ok := owner.(LazyMountHost); ok {
				return host
			}
		}
	}
	if pump, ok := parent.(*MessagePump); ok {
		if owner := pump.Owner(); owner != nil {
			if host, ok := owner.(LazyMountHost); ok {
				return host
			}
		}
	}
	return nil
}

// lazyMessagePumpOf returns the *MessagePump associated with a node.
func lazyMessagePumpOf(node any) *MessagePump {
	if node == nil {
		return nil
	}
	if pump, ok := node.(*MessagePump); ok {
		return pump
	}
	if dom := domNodeOf(node); dom != nil {
		return &dom.MessagePump
	}
	return nil
}

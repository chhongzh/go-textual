package textual

import (
	"errors"
	"sync/atomic"
	"time"

	txpycompat "github.com/chhongzh/go-textual/internal/pycompat"
	txreactive "github.com/chhongzh/go-textual/reactive"
	txtexterrors "github.com/chhongzh/go-textual/texterrors"
)

// widgets_content_switcher.go is a faithful Go port of
// textual/widgets/_content_switcher.py (and the re-export shim
// textual/widgets/content_switcher.py).
//
// ContentSwitcher is a Container that switches between the display of its
// immediate children. Each child that may be shown needs a unique ID; the ID
// of the currently displayed child is held in the `current` reactive.

// contentSwitcherDefaultCSS is ContentSwitcher's DEFAULT_CSS (Python:
// ContentSwitcher.DEFAULT_CSS).
const contentSwitcherDefaultCSS = `
    ContentSwitcher {
        height: auto;
    }
`

// contentSwitcherCloneStringPtr returns a copy of a *string (nil stays nil).
func contentSwitcherCloneStringPtr(value *string) *string {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

// contentSwitcherConfig holds the ContentSwitcher-specific keyword arguments of
// ContentSwitcher.__init__.
type contentSwitcherConfig struct {
	initial *string
}

// ContentSwitcherOption configures a ContentSwitcher created with
// NewContentSwitcher.
type ContentSwitcherOption func(*contentSwitcherConfig)

// WithContentSwitcherInitial sets the ID of the initial widget to show
// (Python's initial= keyword argument). When not supplied (or nil) no children
// are shown to start with; an empty string likewise shows nothing.
func WithContentSwitcherInitial(initial string) ContentSwitcherOption {
	return func(config *contentSwitcherConfig) {
		value := initial
		config.initial = &value
	}
}

// ContentSwitcher is a widget for switching between different children
// (Python's ContentSwitcher).
type ContentSwitcher struct {
	Container

	initial         *string
	currentReactive *txreactive.Reactive[*string]
}

// DOMCSSTypeName returns the CSS type name of the widget ("ContentSwitcher").
func (c *ContentSwitcher) DOMCSSTypeName() string { return "ContentSwitcher" }

// Init initializes the embedded ContentSwitcher for a type that embeds it
// (Python's ContentSwitcher.__init__ hook for subclasses).
func (c *ContentSwitcher) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = c
	}
	c.initContentSwitcher(owner, contentSwitcherConfig{}, options)
}

func (c *ContentSwitcher) initContentSwitcher(owner any, config contentSwitcherConfig, widgetOptions []WidgetOption) {
	c.initial = contentSwitcherCloneStringPtr(config.initial)
	c.Widget.Init(owner, widgetOptions...)

	c.currentReactive = txreactive.NewReactive[*string](nil, txreactive.WithReactiveInit(false))
	_ = c.currentReactive.Watch(func(oldValue, newValue *string) {
		c.dispatchWatchCurrent(oldValue, newValue)
	})
	if err := c.currentReactive.Bind(c, "current"); err != nil {
		panic(err)
	}
}

// NewContentSwitcher creates a ContentSwitcher.
//
// Options may be WidgetOption values (name, id, classes, disabled, children,
// ...), ContentSwitcherOption values (initial), or child widgets (treated as
// Python's *children positional arguments).
func NewContentSwitcher(options ...any) *ContentSwitcher {
	config := contentSwitcherConfig{}
	widgetOptions := make([]WidgetOption, 0, len(options))
	children := make([]any, 0)
	for _, option := range options {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case ContentSwitcherOption:
			if value != nil {
				value(&config)
			}
		default:
			if option == nil {
				continue
			}
			if widgetOf(option) != nil {
				children = append(children, option)
			}
		}
	}
	if len(children) > 0 {
		widgetOptions = append(widgetOptions, WithChildren(children...))
	}

	switcher := &ContentSwitcher{}
	switcher.initContentSwitcher(switcher, config, widgetOptions)
	return switcher
}

// Initial returns the initial widget ID configured for the switcher
// (Python's _initial).
func (c *ContentSwitcher) Initial() *string {
	return contentSwitcherCloneStringPtr(c.initial)
}

// SetInitial sets the initial widget ID used when the switcher mounts.
func (c *ContentSwitcher) SetInitial(initial *string) {
	c.initial = contentSwitcherCloneStringPtr(initial)
}

// Current returns the ID of the currently-displayed widget, or nil (Python's
// ContentSwitcher.current).
func (c *ContentSwitcher) Current() *string {
	if c == nil || c.currentReactive == nil {
		return nil
	}
	return c.currentReactive.Get()
}

// SetCurrent sets the ID of the currently-displayed widget (Python's
// ContentSwitcher.current assignment). When current is not nil it must match
// the ID of a child widget, otherwise a *NoMatches error is returned.
func (c *ContentSwitcher) SetCurrent(current *string) error {
	if current != nil && *current != "" {
		if _, err := c.GetChildByID(*current); err != nil {
			return err
		}
	}
	return c.currentReactive.Set(contentSwitcherCloneStringPtr(current))
}

// CurrentReactive returns the bound current reactive.
func (c *ContentSwitcher) CurrentReactive() *txreactive.Reactive[*string] {
	return c.currentReactive
}

// VisibleContent returns a reference to the currently-visible widget, or nil
// if nothing is visible (Python's ContentSwitcher.visible_content property).
func (c *ContentSwitcher) VisibleContent() any {
	if c == nil {
		return nil
	}
	current := c.Current()
	if current == nil {
		return nil
	}
	child, err := c.GetChildByID(*current)
	if err != nil {
		return nil
	}
	return child
}

// OnMount performs the initial setup of the widget once the DOM is ready
// (Python's ContentSwitcher._on_mount).
func (c *ContentSwitcher) OnMount(_ *Mount) {
	initial := c.initial
	c.Batch(func() {
		for _, child := range c.Children() {
			dn := domNodeOf(child)
			if dn == nil {
				continue
			}
			shown := initial != nil && *initial != "" && dn.ID() == *initial
			dn.SetDisplay(shown)
		}
	})
	_ = c.currentReactive.SetRaw(contentSwitcherCloneStringPtr(initial))
}

// dispatchWatchCurrent dispatches a current change to WatchCurrent (allowing
// subclasses to override it).
func (c *ContentSwitcher) dispatchWatchCurrent(oldValue, newValue *string) {
	if override, ok := domOverride[interface{ WatchCurrent(*string, *string) }](c.outerSelf()); ok {
		override.WatchCurrent(oldValue, newValue)
		return
	}
	c.WatchCurrent(oldValue, newValue)
}

// WatchCurrent reacts to the current visible child choice being changed
// (Python's ContentSwitcher.watch_current).
func (c *ContentSwitcher) WatchCurrent(oldValue, newValue *string) {
	c.Batch(func() {
		if oldValue != nil && *oldValue != "" {
			if child, err := c.GetChildByID(*oldValue); err == nil && child != nil {
				if dn := domNodeOf(child); dn != nil {
					dn.SetDisplay(false)
				}
			}
		}
		if newValue != nil && *newValue != "" {
			child, err := c.GetChildByID(*newValue)
			if err != nil || child == nil {
				// Python: self.get_child_by_id(new).display = True raises
				// NoMatches when the ID is unknown.
				if err != nil {
					panic(err)
				}
				panic(NewNoMatches("No child with id " + txpycompat.StrRepr(*newValue)))
			}
			if dn := domNodeOf(child); dn != nil {
				dn.SetDisplay(true)
			}
		}
	})
}

// ContentSwitcherAddOptions holds the keyword arguments of
// ContentSwitcher.add_content.
type ContentSwitcherAddOptions struct {
	// ID is the ID for the widget, or nil when the widget already has an ID
	// (Python's id= keyword argument).
	ID *string
	// SetCurrent sets the new widget as current, which causes it to display
	// (Python's set_current= keyword argument).
	SetCurrent bool
}

// ContentSwitcherAddOption configures ContentSwitcher.AddContent.
type ContentSwitcherAddOption func(*ContentSwitcherAddOptions)

// WithContentSwitcherAddID sets the ID for the widget being added (Python's
// id= keyword argument).
func WithContentSwitcherAddID(id string) ContentSwitcherAddOption {
	return func(options *ContentSwitcherAddOptions) {
		value := id
		options.ID = &value
	}
}

// WithContentSwitcherAddSetCurrent sets whether the new widget becomes the
// current (displayed) widget (Python's set_current= keyword argument).
func WithContentSwitcherAddSetCurrent(setCurrent bool) ContentSwitcherAddOption {
	return func(options *ContentSwitcherAddOptions) { options.SetCurrent = setCurrent }
}

// contentSwitcherRunOnScreenPump runs fn on the screen's message pump when
// that pump is running (and the caller is on another goroutine). This keeps
// DOM and stylesheet mutations serialized with the screen's layout and render
// work.
func contentSwitcherRunOnScreenPump(screen any, fn func() error) error {
	if fn == nil {
		return nil
	}
	pump := screenPumpOf(screen)
	if pump == nil || !pump.IsRunning() || !pump.IsMounted() || currentActiveMessagePump() == pump {
		return fn()
	}
	done := make(chan error, 1)
	var ran atomic.Bool
	callback := func() {
		ran.Store(true)
		done <- fn()
	}
	if !pump.CallLater(callback) {
		return fn()
	}
	select {
	case err := <-done:
		return err
	case <-pump.Done():
		if ran.Load() {
			return <-done
		}
		return fn()
	case <-time.After(10 * time.Second):
		return errors.New("content switcher update timed out waiting for the screen message pump")
	}
}

// AddContent adds new content to the ContentSwitcher (Python's add_content).
//
// It returns an *AwaitComplete to wait for the new content to be mounted, and
// a *DOMValueError when widget has no ID and none was supplied.
func (c *ContentSwitcher) AddContent(widget any, options ...ContentSwitcherAddOption) (*AwaitComplete, error) {
	config := ContentSwitcherAddOptions{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	dn := domNodeOf(widget)
	if dn == nil {
		return nil, NewMountError("Can't mount widget; expected a Widget instance.")
	}
	if config.ID != nil && dn.ID() != *config.ID {
		if err := dn.SetID(*config.ID); err != nil {
			return nil, err
		}
	}
	if dn.ID() == "" {
		return nil, txtexterrors.NewDOMValueError(
			"Widget must have an ID (or set id parameter when calling add_content)",
		)
	}
	complete := NewAwaitComplete(func() error {
		return contentSwitcherRunOnScreenPump(c.Screen(), func() error {
			dn.SetDisplay(false)
			var result error
			c.Batch(func() {
				// Mount the widget directly (like Widget.Mount's registration
				// step) so that Widget.Mount's CallNext AwaitMount refresh does
				// not run concurrently on the switcher's own message pump.
				if _, err := c.registerWidgets(c.outerSelf(), []any{widget}, nil, nil); err != nil {
					result = err
					return
				}
				awaitMount := NewAwaitMount(&c.Widget, []any{widget})
				_ = awaitMount.Await()
				if config.SetCurrent {
					id := dn.ID()
					if id != "" {
						result = c.SetCurrent(&id)
					}
				}
			})
			return result
		})
	})
	return complete, nil
}

func builtinWidgetConfigContentSwitcher() *WidgetClassConfig {
	css := contentSwitcherDefaultCSS
	return &WidgetClassConfig{DefaultCSS: &css}
}

func builtinDOMConfigContentSwitcher() *DOMNodeClassConfig {
	css := contentSwitcherDefaultCSS
	return &DOMNodeClassConfig{DefaultCSS: &css}
}

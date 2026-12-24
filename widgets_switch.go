package textual

import (
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

import (
	txbinding "github.com/chhongzh/go-textualize/binding"
)

import (
	txcss "github.com/chhongzh/go-textualize/css"
)

import (
	txcontracts "github.com/chhongzh/go-textualize/contracts"
)

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// widgets_switch.go is a faithful Go port of textual/widgets/_switch.py.

import "reflect"

var switchDefaultCSS = `
    Switch {
        border: tall $border-blurred;
        background: $surface;
        height: auto;
        width: auto;
        pointer: pointer;
        
        &:ansi {
            & .switch--slider {
                color: ansi_red;
            }
            &:hover {
                & > .switch--slider {
                    color: ansi_bright_red;
                }
                &.-on > .switch--slider {
                    color: ansi_bright_green;
                }
            }
        }

        padding: 0 2;
        &.-on .switch--slider {
            color: $success;
        }
        & .switch--slider {
            color: $panel;
            background: $panel-darken-2;
        }
        &:hover {
            & > .switch--slider {
                color: $panel-lighten-1
            }
            &.-on > .switch--slider {
                color: $success-lighten-1;
            }
        }
        &:focus {
            border: tall $border;
            background-tint: $foreground 5%;
        }

        &:light {
            &.-on .switch--slider {
                color: $success;
            }
            & .switch--slider {
                color: $primary 15%;
                background: $panel-darken-2;
            }
            &:hover {
                & > .switch--slider {
                    color: $primary 25%;
                }
                &.-on > .switch--slider {
                    color: $success-lighten-1;
                }
            }
        }
    }

    `

// SwitchOption configures a Switch created by NewSwitch.
type SwitchOption func(*switchConfig)

type switchConfig struct {
	value      bool
	animate    bool
	tooltip    any
	hasTooltip bool
}

// WithSwitchValue sets the initial value of the switch (Python's value=
// positional/keyword argument).
func WithSwitchValue(value bool) SwitchOption {
	return func(config *switchConfig) { config.value = value }
}

// WithSwitchAnimate sets whether the switch animates when toggled (Python's
// animate= keyword argument, default true).
func WithSwitchAnimate(animate bool) SwitchOption {
	return func(config *switchConfig) { config.animate = animate }
}

// WithSwitchTooltip sets the switch's tooltip (Python's tooltip= keyword
// argument).
func WithSwitchTooltip(tooltip any) SwitchOption {
	return func(config *switchConfig) {
		config.tooltip = tooltip
		config.hasTooltip = true
	}
}

// Switch is a switch widget that represents a boolean value (Python's Switch).
//
// Can be toggled by clicking on it or through its bindings. The switch widget
// also contains component classes that enable more customization.
type Switch struct {
	Widget

	valueReactive          *txreactive.Reactive[bool]
	sliderPositionReactive *txreactive.Reactive[float64]

	shouldAnimate  bool
	changedFactory func(value bool) any
}

// DOMCSSTypeName returns the CSS type name.
func (s *Switch) DOMCSSTypeName() string { return "Switch" }

// DOMBindings returns the keyboard bindings for Switch.
func (s *Switch) DOMBindings() []txbinding.BindingType { return switchBindings() }

func switchBindings() []txbinding.BindingType {
	return []txbinding.BindingType{
		txbinding.NewBinding("enter,space", "toggle_switch", txbinding.WithBindingDescription("Toggle"), txbinding.WithBindingShow(false)),
	}
}

// DOMComponentClasses returns the component classes for Switch (Python's
// COMPONENT_CLASSES).
func (s *Switch) DOMComponentClasses() []string { return []string{"switch--slider"} }

func init() {
	RegisterWidgetClass(&Switch{}, WidgetClassConfig{
		DefaultCSS:       &switchDefaultCSS,
		Bindings:         switchBindings(),
		ComponentClasses: []string{"switch--slider"},
		CanFocus:         controlsBoolPtr(true),
		AllowSelect:      controlsBoolPtr(false),
	})
}

// NewSwitch creates a Switch (Python's Switch(value=False, *, animate=True,
// ...)).
//
// Options may be a bool (the initial value), SwitchOption values, or
// WidgetOption values (name, id, classes, disabled, ...).
func NewSwitch(options ...any) *Switch {
	config := switchConfig{animate: true}
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case bool:
			config.value = value
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case SwitchOption:
			if value != nil {
				value(&config)
			}
		}
	}
	switchWidget := &Switch{}
	switchWidget.initSwitch(switchWidget, config, widgetOptions)
	return switchWidget
}

// Init initializes the embedded Switch for a type that embeds it (Python's
// Switch.__init__ hook for subclasses). The value defaults to false with
// animation enabled.
func (s *Switch) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = s
	}
	s.initSwitch(owner, switchConfig{animate: true}, options)
}

// initSwitch initialises the embedded Widget and Switch state for owner.
func (s *Switch) initSwitch(owner any, config switchConfig, options []WidgetOption) {
	s.Widget.Init(owner, options...)

	s.valueReactive = txreactive.NewReactive(false, txreactive.WithReactiveInit(false))
	s.sliderPositionReactive = txreactive.NewReactive(0.0)
	s.valueReactive.Watch(func(value bool) { s.WatchValue(value) })
	s.sliderPositionReactive.Watch(func(position float64) { s.WatchSliderPosition(position) })

	_ = s.valueReactive.Bind(s, "value")
	_ = s.sliderPositionReactive.Bind(s, "_slider_position")

	s.changedFactory = func(value bool) any { return NewSwitchChanged(s, value) }
	if provider, ok := owner.(interface{ SwitchChangedMessage(value bool) any }); ok {
		s.changedFactory = provider.SwitchChangedMessage
	}

	if config.value {
		// Python: self._slider_position = 1.0
		_ = s.sliderPositionReactive.Set(1.0)
		// Python: self.set_reactive(Switch.value, value)
		_ = s.valueReactive.SetRaw(config.value)
	}
	s.shouldAnimate = config.animate
	if config.hasTooltip {
		s.SetTooltip(config.tooltip)
	}
}

// Value returns the value of the switch; true for on and false for off
// (Python's Switch.value reactive).
func (s *Switch) Value() bool { return s.valueReactive.Get() }

// SetValue sets the value of the switch.
func (s *Switch) SetValue(value bool) error { return s.valueReactive.Set(value) }

// ValueReactive returns the bound value reactive.
func (s *Switch) ValueReactive() *txreactive.Reactive[bool] { return s.valueReactive }

// controlsAppAnimator resolves the Animator from an app value, including the
// common Go pattern of a user App type embedding App (where the app exposed by
// Widget.App is the outer type rather than *App).
func controlsAppAnimator(app any) *Animator {
	if app == nil {
		return nil
	}
	if appImpl, ok := app.(*App); ok && appImpl != nil {
		return appImpl.animator
	}
	value := reflect.ValueOf(app)
	for value.IsValid() && (value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface) {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if value.IsValid() && value.Kind() == reflect.Struct {
		if field := value.FieldByName("App"); field.IsValid() && field.CanAddr() {
			if appImpl, ok := field.Addr().Interface().(*App); ok && appImpl != nil {
				return appImpl.animator
			}
		}
		if field := value.FieldByName("App"); field.IsValid() && field.Kind() == reflect.Pointer && !field.IsNil() {
			if appImpl, ok := field.Interface().(*App); ok && appImpl != nil {
				return appImpl.animator
			}
		}
	}
	if provider, ok := app.(interface{ Animator() *Animator }); ok {
		return provider.Animator()
	}
	return nil
}

// controlsWidgetAnimate starts an animation on widget using the app animator,
// falling back to the embedded App animator for user app types.
func controlsWidgetAnimate(w *Widget, attribute string, value any, options ...txcss.AnimateOption) {
	if w == nil {
		return
	}
	animator := w.widgetAnimator()
	if animator == nil {
		animator = controlsAppAnimator(w.App())
	}
	if animator == nil {
		return
	}
	config := txcss.DefaultAnimateOptions()
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	if binding := w.animatorBinding(animator); binding != nil {
		binding.Animate(attribute, value, config)
	}
}

// WatchValue animates the slider and posts SwitchChanged (Python's
// watch_value).
func (s *Switch) WatchValue(value bool) {
	targetSliderPosition := 0.0
	if value {
		targetSliderPosition = 1.0
	}
	if s.shouldAnimate {
		controlsWidgetAnimate(&s.Widget, "_slider_position", targetSliderPosition,
			txcss.WithAnimateDuration(0.3),
			txcss.WithAnimateLevel(txcontracts.AnimationLevelBasic),
		)
	} else {
		_ = s.sliderPositionReactive.Set(targetSliderPosition)
	}
	s.PostMessage(s.changedFactory(s.Value()))
}

// GetSliderPosition returns the position of the slider (0.0 to 1.0). It is the
// getter used by the animator for Python's `_slider_position`.
func (s *Switch) GetSliderPosition() float64 { return s.sliderPositionReactive.Get() }

// SliderPosition returns the position of the slider (Python's private
// `_slider_position` reactive).
func (s *Switch) SliderPosition() float64 { return s.sliderPositionReactive.Get() }

// SetSliderPosition sets the position of the slider.
func (s *Switch) SetSliderPosition(value float64) error {
	return s.sliderPositionReactive.Set(value)
}

// SliderPositionReactive returns the bound `_slider_position` reactive.
func (s *Switch) SliderPositionReactive() *txreactive.Reactive[float64] {
	return s.sliderPositionReactive
}

// WatchSliderPosition applies the `-on` class when the slider is fully on
// (Python's watch__slider_position).
func (s *Switch) WatchSliderPosition(sliderPosition float64) {
	_ = s.SetClass(sliderPosition == 1, "-on")
}

// Render renders the switch slider (Python's Switch.render).
func (s *Switch) Render() any {
	style := s.GetComponentRichStyle("switch--slider")
	return NewScrollBarRender(
		WithScrollBarRenderVirtualSize(100),
		WithScrollBarRenderWindowSize(50),
		WithScrollBarRenderPosition(s.SliderPosition()*50),
		WithScrollBarRenderStyle(style),
		WithScrollBarRenderVertical(false),
	)
}

// GetContentWidth returns the content width of the switch (Python's
// Switch.get_content_width).
func (s *Switch) GetContentWidth(container txgeom.Size, viewport txgeom.Size) int { return 4 }

// GetContentHeight returns the content height of the switch (Python's
// Switch.get_content_height).
func (s *Switch) GetContentHeight(container txgeom.Size, viewport txgeom.Size, width int) int {
	return 1
}

// OnClick toggles the state of the switch and stops the click event (Python's
// _on_click).
func (s *Switch) OnClick(event *Click) {
	if event != nil {
		event.Stop()
	}
	s.Toggle()
}

// ActionToggleSwitch toggles the state of the switch (Python's
// action_toggle_switch).
func (s *Switch) ActionToggleSwitch() { s.Toggle() }

// Toggle toggles the switch value (Python's Switch.toggle). A SwitchChanged
// message is posted as a result of the value changing.
func (s *Switch) Toggle() *Switch {
	_ = s.SetValue(!s.Value())
	return s
}

// SwitchChanged is posted when the status of the switch changes (Python's
// Switch.Changed).
type SwitchChanged struct {
	Message
	// Value is the value that the switch was changed to.
	Value bool
	// Switch is the Switch widget that was changed.
	Switch *Switch
}

// NewSwitchChanged constructs a SwitchChanged message.
func NewSwitchChanged(switchWidget *Switch, value bool) *SwitchChanged {
	message := &SwitchChanged{Switch: switchWidget, Value: value}
	InitMessage(message)
	return message
}

// Control returns the switch that was changed (an alias for Switch). It
// returns an untyped nil when there is no switch, matching Python None.
func (m *SwitchChanged) Control() any {
	if m == nil || m.Switch == nil {
		return nil
	}
	return m.Switch
}

// Compile time check that SwitchChanged implements MessageItem.
var _ MessageItem = (*SwitchChanged)(nil)

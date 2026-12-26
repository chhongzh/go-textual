package textual

import (
	"fmt"

	txcolor "github.com/chhongzh/go-textual/color"
	txreactive "github.com/chhongzh/go-textual/reactive"
)

// widgets_sparkline.go is a faithful Go port of textual/widgets/_sparkline.py
// (and the re-export shim textual/widgets/sparkline.py).
//
// Sparkline is a widget that displays a sequence of numbers as a sparkline.
// The actual rendering is performed by the Sparkline renderable in
// renderables_sparkline.go; this widget reads its data and component styles
// and builds that renderable.
//
// NAMING NOTE: the renderable type in renderables_sparkline.go is already
// called Sparkline (with constructor NewSparkline), matching
// textual.renderables.sparkline.Sparkline. Go has a single package namespace,
// so the widget class (Python: textual.widgets._sparkline.Sparkline) is named
// SparklineWidget here. Its CSS type name is still "Sparkline".

// sparklineWidgetDefaultCSS is Sparkline's DEFAULT_CSS (Python:
// Sparkline.DEFAULT_CSS).
const sparklineWidgetDefaultCSS = `
    Sparkline {
        height: 1;
    }
    Sparkline > .sparkline--max-color {
        color: $primary;
    }
    Sparkline > .sparkline--min-color {
        color: $primary 30%;
    }
    `

// sparklineWidgetComponentClasses returns the COMPONENT_CLASSES of Sparkline.
func sparklineWidgetComponentClasses() []string {
	return []string{"sparkline--max-color", "sparkline--min-color"}
}

// sparklineWidgetMax is the default summary function: the maximum value in a
// bucket (Python's built-in max, used by _max_factory).
func sparklineWidgetMax(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	maximum := values[0]
	for _, value := range values[1:] {
		if value > maximum {
			maximum = value
		}
	}
	return maximum
}

// sparklineWidgetParseColor parses a min_color/max_color value: nil, a Color,
// a *Color, or a color definition string.
func sparklineWidgetParseColor(value any) (*txcolor.Color, error) {
	switch typed := value.(type) {
	case nil:
		return nil, nil //nolint:nilnil // mirrors Python returning None for no color.
	case txcolor.Color:
		copied := typed
		return &copied, nil
	case *txcolor.Color:
		if typed == nil {
			return nil, nil //nolint:nilnil // mirrors Python returning None for a nil color.
		}
		copied := *typed
		return &copied, nil
	case string:
		parsed, err := txcolor.ParseColor(typed)
		if err != nil {
			return nil, err
		}
		return &parsed, nil
	default:
		return nil, fmt.Errorf("textual: invalid color value %v", value)
	}
}

// sparklineWidgetConfig holds the Sparkline-specific keyword arguments of
// Sparkline.__init__.
type sparklineWidgetConfig struct {
	minColor           any
	maxColor           any
	summaryFunction    func([]float64) float64
	hasSummaryFunction bool
}

// SparklineWidgetOption configures a SparklineWidget created with
// NewSparklineWidget.
type SparklineWidgetOption func(*sparklineWidgetConfig)

// WithSparklineWidgetMinColor sets the color of the minimum value, or nil to
// take it from the "sparkline--min-color" component class (Python's min_color=
// keyword argument).
func WithSparklineWidgetMinColor(color any) SparklineWidgetOption {
	return func(config *sparklineWidgetConfig) { config.minColor = color }
}

// WithSparklineWidgetMaxColor sets the color of the maximum value, or nil to
// take it from the "sparkline--max-color" component class (Python's max_color=
// keyword argument).
func WithSparklineWidgetMaxColor(color any) SparklineWidgetOption {
	return func(config *sparklineWidgetConfig) { config.maxColor = color }
}

// WithSparklineWidgetSummaryFunction sets the function that summarizes a
// bucket of values into the single value representing each bar (Python's
// summary_function= keyword argument, default max).
func WithSparklineWidgetSummaryFunction(summaryFunction func([]float64) float64) SparklineWidgetOption {
	return func(config *sparklineWidgetConfig) {
		config.summaryFunction = summaryFunction
		config.hasSummaryFunction = true
	}
}

// SparklineWidget is a sparkline widget to display numerical data (Python's
// Sparkline).
type SparklineWidget struct {
	Widget

	dataReactive            *txreactive.Reactive[[]float64]
	summaryFunctionReactive *txreactive.Reactive[func([]float64) float64]

	minColor *txcolor.Color
	maxColor *txcolor.Color
}

// DOMCSSTypeName returns the CSS type name of the widget ("Sparkline").
func (s *SparklineWidget) DOMCSSTypeName() string { return "Sparkline" }

// Init initializes the embedded SparklineWidget for a type that embeds it
// (Python's Sparkline.__init__ hook for subclasses). Data defaults to nil.
func (s *SparklineWidget) Init(owner any, options ...WidgetOption) {
	if owner == nil {
		owner = s
	}
	s.initSparklineWidget(owner, sparklineWidgetConfig{}, nil, options)
}

func (s *SparklineWidget) initSparklineWidget(owner any, config sparklineWidgetConfig, data []float64, widgetOptions []WidgetOption) {
	minColor, err := sparklineWidgetParseColor(config.minColor)
	if err != nil {
		panic(err)
	}
	maxColor, err := sparklineWidgetParseColor(config.maxColor)
	if err != nil {
		panic(err)
	}
	s.minColor = minColor
	s.maxColor = maxColor
	s.Widget.Init(owner, widgetOptions...)

	host := widgetReactiveHost(owner, &s.Widget)
	s.dataReactive = txreactive.NewReactive[[]float64](nil)
	s.summaryFunctionReactive = txreactive.NewReactive[func([]float64) float64](sparklineWidgetMax)
	if err := s.dataReactive.Bind(host, "data"); err != nil {
		panic(err)
	}
	if err := s.summaryFunctionReactive.Bind(host, "summary_function"); err != nil {
		panic(err)
	}
	// Python: self.data = data
	_ = s.dataReactive.Set(data)
	// Python: if summary_function is not None: self.summary_function = summary_function
	if config.hasSummaryFunction {
		_ = s.summaryFunctionReactive.Set(config.summaryFunction)
	}
}

// NewSparklineWidget creates a Sparkline widget.
//
// data is the initial data to populate the sparkline with and may be nil.
// Options may be WidgetOption values (name, id, classes, disabled) or
// SparklineWidgetOption values (min/max color, summary function).
func NewSparklineWidget(data []float64, options ...any) *SparklineWidget {
	config := sparklineWidgetConfig{}
	widgetOptions := make([]WidgetOption, 0, len(options))
	for _, option := range options {
		switch value := option.(type) {
		case WidgetOption:
			if value != nil {
				widgetOptions = append(widgetOptions, value)
			}
		case SparklineWidgetOption:
			if value != nil {
				value(&config)
			}
		}
	}
	sparkline := &SparklineWidget{}
	sparkline.initSparklineWidget(sparkline, config, data, widgetOptions)
	return sparkline
}

// Data returns the data that populates the sparkline, or nil (Python's
// Sparkline.data).
func (s *SparklineWidget) Data() []float64 { return s.dataReactive.Get() }

// SetData sets the data that populates the sparkline (Python's Sparkline.data
// assignment).
func (s *SparklineWidget) SetData(data []float64) error { return s.dataReactive.Set(data) }

// DataReactive returns the bound data reactive.
func (s *SparklineWidget) DataReactive() *txreactive.Reactive[[]float64] { return s.dataReactive }

// SummaryFunction returns the function that computes the value that represents
// each bar (Python's Sparkline.summary_function).
func (s *SparklineWidget) SummaryFunction() func([]float64) float64 {
	return s.summaryFunctionReactive.Get()
}

// SetSummaryFunction sets the bucket summary function (Python's
// Sparkline.summary_function assignment).
func (s *SparklineWidget) SetSummaryFunction(summaryFunction func([]float64) float64) error {
	return s.summaryFunctionReactive.Set(summaryFunction)
}

// SummaryFunctionReactive returns the bound summary_function reactive.
func (s *SparklineWidget) SummaryFunctionReactive() *txreactive.Reactive[func([]float64) float64] {
	return s.summaryFunctionReactive
}

// MinColor returns the explicit minimum color, or nil to take it from CSS
// (Python's Sparkline.min_color).
func (s *SparklineWidget) MinColor() *txcolor.Color { return s.minColor }

// SetMinColor sets the explicit minimum color, or nil to take it from CSS.
func (s *SparklineWidget) SetMinColor(color any) error {
	parsed, err := sparklineWidgetParseColor(color)
	if err != nil {
		return err
	}
	s.minColor = parsed
	return nil
}

// MaxColor returns the explicit maximum color, or nil to take it from CSS
// (Python's Sparkline.max_color).
func (s *SparklineWidget) MaxColor() *txcolor.Color { return s.maxColor }

// SetMaxColor sets the explicit maximum color, or nil to take it from CSS.
func (s *SparklineWidget) SetMaxColor(color any) error {
	parsed, err := sparklineWidgetParseColor(color)
	if err != nil {
		return err
	}
	s.maxColor = parsed
	return nil
}

// sparklineColor blends base with an explicit color, or with the color of
// componentClass when no explicit color is set.
func (s *SparklineWidget) sparklineColor(base txcolor.Color, explicit *txcolor.Color, componentClass string) txcolor.Color {
	if explicit != nil {
		return base.Add(*explicit)
	}
	if styles, err := s.GetComponentStyles(componentClass); err == nil && styles != nil {
		return base.Add(styles.Color())
	}
	return base
}

// Render renders the sparkline when there is data available (Python's
// Sparkline.render).
func (s *SparklineWidget) Render() any {
	data := s.Data()
	if data == nil {
		data = []float64{}
	}
	_, base := s.BackgroundColors()
	minColor := s.sparklineColor(base, s.minColor, "sparkline--min-color")
	maxColor := s.sparklineColor(base, s.maxColor, "sparkline--max-color")
	size := s.Size()
	options := []SparklineOption[float64]{
		WithSparklineHeight[float64](size.Height),
		WithSparklineMinColor[float64](*richColorFromTextual(minColor)),
		WithSparklineMaxColor[float64](*richColorFromTextual(maxColor)),
		WithSparklineSummaryFunction[float64](s.SummaryFunction()),
	}
	return NewSparkline[float64](data, size.Width, options...)
}

func builtinWidgetConfigSparklineWidget() *WidgetClassConfig {
	css := sparklineWidgetDefaultCSS
	components := sparklineWidgetComponentClasses()
	return &WidgetClassConfig{
		DefaultCSS:       &css,
		ComponentClasses: components,
	}
}

func builtinDOMConfigSparklineWidget() *DOMNodeClassConfig {
	css := sparklineWidgetDefaultCSS
	components := sparklineWidgetComponentClasses()
	return &DOMNodeClassConfig{
		DefaultCSS:       &css,
		ComponentClasses: components,
	}
}

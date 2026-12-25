// Port of ref/textual/examples/calculator.py
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"strings"
	"unicode"

	textual "github.com/chhongzh/go-textualize"
	txreactive "github.com/chhongzh/go-textualize/reactive"
)

//go:embed calculator.tcss
var calculatorCSS string

// calculatorNameMap maps button IDs on to the corresponding key name.
var calculatorNameMap = map[string]string{
	"asterisk":        "multiply",
	"slash":           "divide",
	"underscore":      "plus-minus",
	"full_stop":       "point",
	"plus_minus_sign": "plus-minus",
	"percent_sign":    "percent",
	"equals_sign":     "equals",
	"minus":           "minus",
	"plus":            "plus",
}

// CalculatorApp is a working "desktop" calculator (Python: CalculatorApp).
type CalculatorApp struct {
	textual.App

	numbers *txreactive.Reactive[string]
	showAC  *txreactive.Reactive[bool]
	value   *txreactive.Reactive[string]

	left     decimal
	right    decimal
	operator string
}

// NewCalculatorApp creates the calculator app.
func NewCalculatorApp() *CalculatorApp {
	app := &CalculatorApp{}
	app.Init(app, textual.WithAppCSS(calculatorCSS))

	app.left = decimalZero
	app.right = decimalZero
	app.operator = "plus"

	app.numbers = txreactive.NewVar("0")
	if err := app.numbers.Bind(app, "numbers"); err != nil {
		panic(err)
	}
	_ = app.numbers.Watch(func(value string) { app.watchNumbers(value) })

	app.value = txreactive.NewVar("")
	if err := app.value.Bind(app, "value"); err != nil {
		panic(err)
	}

	app.showAC = txreactive.NewVar(true)
	if err := app.showAC.Compute(func() bool { return app.computeShowAC() }); err != nil {
		panic(err)
	}
	if err := app.showAC.Bind(app, "show_ac"); err != nil {
		panic(err)
	}
	_ = app.showAC.Watch(func(showAC bool) { app.watchShowAC(showAC) })

	return app
}

// watchNumbers is called when numbers is updated (Python: watch_numbers).
func (a *CalculatorApp) watchNumbers(value string) {
	node, err := a.QueryOne("#numbers")
	if err != nil {
		return
	}
	if digits, ok := node.(*textual.DigitsWidget); ok {
		digits.Update(value)
	}
}

// computeShowAC computes whether to show the AC or C button (Python:
// compute_show_ac).
func (a *CalculatorApp) computeShowAC() bool {
	value := ""
	if a.value != nil && a.value.IsInitialized() {
		value = a.value.Get()
	}
	numbers := ""
	if a.numbers != nil && a.numbers.IsInitialized() {
		numbers = a.numbers.Get()
	}
	return (value == "" || value == "0") && numbers == "0"
}

// watchShowAC toggles the AC and C buttons (Python: watch_show_ac).
func (a *CalculatorApp) watchShowAC(showAC bool) {
	if node, err := a.QueryOne("#c"); err == nil {
		if setter, ok := node.(interface{ SetDisplay(bool) }); ok {
			setter.SetDisplay(!showAC)
		}
	}
	if node, err := a.QueryOne("#ac"); err == nil {
		if setter, ok := node.(interface{ SetDisplay(bool) }); ok {
			setter.SetDisplay(showAC)
		}
	}
}

// Compose adds the calculator's buttons (Python: compose).
func (a *CalculatorApp) Compose() []any {
	button := func(label, id, variant, classes string) *textual.Button {
		options := []any{textual.WithID(id)}
		if variant != "" {
			options = append(options, textual.WithButtonVariant(variant))
		}
		if classes != "" {
			options = append(options, textual.WithClasses(classes))
		}
		return textual.NewButton(label, options...)
	}
	// Python: with Container(id="calculator"): ...
	return []any{
		textual.ComposeWith(textual.NewContainer(textual.WithID("calculator")),
			textual.NewDigitsWidget("0", textual.WithID("numbers")),
			button("AC", "ac", textual.ButtonVariantPrimary, ""),
			button("C", "c", textual.ButtonVariantPrimary, ""),
			button("+/-", "plus-minus", textual.ButtonVariantPrimary, ""),
			button("%", "percent", textual.ButtonVariantPrimary, ""),
			button("÷", "divide", textual.ButtonVariantWarning, ""),
			button("7", "number-7", "", "number"),
			button("8", "number-8", "", "number"),
			button("9", "number-9", "", "number"),
			button("×", "multiply", textual.ButtonVariantWarning, ""),
			button("4", "number-4", "", "number"),
			button("5", "number-5", "", "number"),
			button("6", "number-6", "", "number"),
			button("-", "minus", textual.ButtonVariantWarning, ""),
			button("1", "number-1", "", "number"),
			button("2", "number-2", "", "number"),
			button("3", "number-3", "", "number"),
			button("+", "plus", textual.ButtonVariantWarning, ""),
			button("0", "number-0", "", "number"),
			button(".", "point", "", ""),
			button("=", "equals", textual.ButtonVariantWarning, ""),
		),
	}
}

// OnKey is called when the user presses a key (Python: on_key).
func (a *CalculatorApp) OnKey(event *textual.Key) {
	press := func(buttonID string) {
		node, err := a.QueryOne("#" + buttonID)
		if err != nil {
			return
		}
		if button, ok := node.(*textual.Button); ok {
			button.Press()
		}
	}

	key := event.Key
	if isDecimal(key) {
		press("number-" + key)
	} else if key == "c" {
		press("c")
		press("ac")
	} else if buttonID, ok := calculatorNameMap[key]; ok {
		press(buttonID)
	}
}

// isDecimal reports whether every rune in text is a decimal digit (Python's
// str.isdecimal).
func isDecimal(text string) bool {
	if text == "" {
		return false
	}
	for _, r := range text {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// OnButtonPressed handles presses of the calculator buttons (Python: the
// @on(Button.Pressed, ...) handlers).
func (a *CalculatorApp) OnButtonPressed(event *textual.ButtonPressed) {
	button := event.Button
	if button == nil {
		return
	}
	id := button.ID()
	switch {
	case button.HasClass("number"):
		number := id
		if _, after, found := strings.Cut(id, "-"); found {
			number = after
		}
		a.numberPressed(number)
	case id == "plus-minus":
		a.plusMinusPressed()
	case id == "percent":
		a.percentPressed()
	case id == "point":
		a.pointPressed()
	case id == "ac":
		a.pressedAC()
	case id == "c":
		a.pressedC()
	case id == "plus" || id == "minus" || id == "divide" || id == "multiply":
		a.pressedOp(id)
	case id == "equals":
		a.pressedEquals()
	}
}

// setNumbersAndValue assigns numbers then value (Python:
// `self.numbers = self.value = x`).
func (a *CalculatorApp) setNumbersAndValue(value string) {
	_ = a.numbers.Set(value)
	_ = a.value.Set(value)
}

// numberPressed handles a digit button (Python: number_pressed).
func (a *CalculatorApp) numberPressed(number string) {
	a.setNumbersAndValue(strings.TrimLeft(a.value.Get(), "0") + number)
}

// plusMinusPressed handles +/- (Python: plus_minus_pressed).
func (a *CalculatorApp) plusMinusPressed() {
	value := a.value.Get()
	if value == "" {
		value = "0"
	}
	result := mustParseDecimal(value).mul(decimalNeg1)
	a.setNumbersAndValue(result.String())
}

// percentPressed handles % (Python: percent_pressed).
func (a *CalculatorApp) percentPressed() {
	value := a.value.Get()
	if value == "" {
		value = "0"
	}
	result, err := mustParseDecimal(value).div(mustParseDecimal("100"))
	if err != nil {
		return
	}
	a.setNumbersAndValue(result.String())
}

// pointPressed handles . (Python: pressed_point).
func (a *CalculatorApp) pointPressed() {
	value := a.value.Get()
	if strings.Contains(value, ".") {
		return
	}
	if value == "" {
		value = "0"
	}
	a.setNumbersAndValue(value + ".")
}

// pressedAC handles AC (Python: pressed_ac).
func (a *CalculatorApp) pressedAC() {
	_ = a.value.Set("")
	a.left = decimalZero
	a.right = decimalZero
	a.operator = "plus"
	_ = a.numbers.Set("0")
}

// pressedC handles C (Python: pressed_c).
func (a *CalculatorApp) pressedC() {
	_ = a.value.Set("")
	_ = a.numbers.Set("0")
}

// doMath does the math: LEFT OPERATOR RIGHT (Python: _do_math).
func (a *CalculatorApp) doMath() {
	var result decimal
	var err error
	switch a.operator {
	case "plus":
		result = a.left.add(a.right)
	case "minus":
		result = a.left.sub(a.right)
	case "divide":
		result, err = a.left.div(a.right)
	case "multiply":
		result = a.left.mul(a.right)
	default:
		result = a.left
	}
	if err != nil {
		_ = a.numbers.Set("Error")
		return
	}
	a.left = result
	_ = a.numbers.Set(result.String())
	_ = a.value.Set("")
}

// pressedOp handles one of the arithmetic operations (Python: pressed_op).
func (a *CalculatorApp) pressedOp(operator string) {
	value := a.value.Get()
	if value == "" {
		value = "0"
	}
	a.right = mustParseDecimal(value)
	a.doMath()
	a.operator = operator
}

// pressedEquals handles = (Python: pressed_equals).
func (a *CalculatorApp) pressedEquals() {
	if value := a.value.Get(); value != "" {
		a.right = mustParseDecimal(value)
	}
	a.doMath()
}

func main() {
	testMode := flag.Bool("test", false, "run headlessly, print the rendered screen and exit")
	flag.Parse()

	app := NewCalculatorApp()
	if *testMode {
		if err := app.RunTest(func(pilot *textual.Pilot) error {
			if err := pilot.Pause(0.2); err != nil {
				return err
			}
			fmt.Print(app.ExportText())
			return nil
		}, textual.WithRunTestSize(80, 24)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := app.Run(textual.WithRunInline(true)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

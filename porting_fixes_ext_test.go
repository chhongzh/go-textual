package textual_test

import (
	"testing"

	textual "github.com/chhongzh/go-textualize"
)

type pfExtButton struct {
	textual.Button
}

func TestPortingFixesExternalWidgetEmbedding(t *testing.T) {
	button := &pfExtButton{}
	button.Button.Init(button, textual.WithID("ext-button"))
	if button.ID() != "ext-button" {
		t.Errorf("button ID = %q", button.ID())
	}
	if button.Variant() != textual.ButtonVariantDefault {
		t.Errorf("button variant = %q", button.Variant())
	}
	if err := button.SetLabel("Press"); err != nil {
		t.Errorf("SetLabel: %v", err)
	}
	if button.Label() == nil {
		t.Errorf("label not initialized")
	}

	checkbox := &struct{ textual.Checkbox }{}
	checkbox.Checkbox.Init(checkbox)
	if err := checkbox.SetValue(true); err != nil || !checkbox.Value() {
		t.Errorf("checkbox value = %v err %v", checkbox.Value(), err)
	}

	tree := &struct{ textual.Tree }{}
	tree.Tree.Init(tree)
	if tree.Root == nil {
		t.Errorf("tree root not created")
	}

	viewer := &struct{ textual.MarkdownViewer }{}
	viewer.MarkdownViewer.Init(viewer)
	selectWidget := &struct{ textual.Select }{}
	selectWidget.Select.Init(selectWidget)
	if selectWidget.Prompt() != "Select" {
		t.Errorf("select prompt = %q", selectWidget.Prompt())
	}
}

type pfExtBreakpointApp struct {
	textual.App
}

func TestPortingFixesExternalBreakpoints(t *testing.T) {
	app := &pfExtBreakpointApp{}
	app.App.Init(app, textual.WithAppBreakpoints(
		[]textual.AppBreakpoint{textual.NewAppBreakpoint(90, "wide")},
		[]textual.AppBreakpoint{{Minimum: 30, Class: "tall"}},
	))
	horizontal := app.HorizontalBreakpoints()
	if len(horizontal) != 1 || horizontal[0].Dimension != 90 || horizontal[0].ClassName != "wide" {
		t.Errorf("horizontal breakpoints = %+v", horizontal)
	}
	vertical := app.VerticalBreakpoints()
	if len(vertical) != 1 || vertical[0].Dimension != 30 || vertical[0].ClassName != "tall" {
		t.Errorf("vertical breakpoints = %+v", vertical)
	}
}

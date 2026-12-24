package textual

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

// pfComposeWithApp exercises App.Compose flattening of ComposeWith.
type pfComposeWithApp struct {
	App
	onMountLabels int
	onMountGridOK bool
}

func (a *pfComposeWithApp) Compose() []any {
	return []any{
		ComposeWith(NewGrid(WithID("pf-grid")),
			NewLabel("one", WithID("pf-one")),
			NewLabel("two", WithID("pf-two")),
		),
	}
}

func (a *pfComposeWithApp) OnMount(event *Mount) {
	labels, labelErr := a.Query("Label")
	if labelErr == nil {
		a.onMountLabels = len(labels.Nodes())
	}
	if grid, gridErr := a.QueryOne("#pf-grid"); gridErr == nil && grid != nil {
		a.onMountGridOK = true
	}
}

func TestPortingFixesAppComposeFlattensComposeWith(t *testing.T) {
	app := &pfComposeWithApp{}
	app.App.Init(app)
	var labels int
	err := app.RunTest(func(pilot *Pilot) error {
		if !app.onMountGridOK {
			t.Errorf("App.OnMount did not see the composed grid")
		}
		if app.onMountLabels != 2 {
			t.Errorf("App.OnMount saw %d labels, want 2", app.onMountLabels)
		}
		query, err := app.Query("Label")
		if err != nil {
			return err
		}
		labels = len(query.Nodes())
		if _, err := app.QueryOne("#pf-one"); err != nil {
			t.Errorf("first child of ComposeWith not mounted: %v", err)
		}
		if _, err := app.QueryOne("#pf-two"); err != nil {
			t.Errorf("second child of ComposeWith not mounted: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
	if labels != 2 {
		t.Errorf("label count = %d, want 2", labels)
	}
}

// pfMountOrderApp verifies that App.OnMount sees children composed by nested
// widgets (MarkdownViewer composes its document in OnCompose).
type pfMountOrderApp struct {
	App
	markdownSeen bool
	tocSeen      bool
}

func (a *pfMountOrderApp) Compose() []any {
	return []any{NewMarkdownViewer("# Hello\n", WithID("pf-viewer"))}
}

func (a *pfMountOrderApp) OnMount(event *Mount) {
	if node, err := a.QueryOne("Markdown"); err == nil && node != nil {
		a.markdownSeen = true
	}
	if node, err := a.QueryOne("MarkdownTableOfContents"); err == nil && node != nil {
		a.tocSeen = true
	}
}

func TestPortingFixesAppOnMountSeesNestedComposedWidgets(t *testing.T) {
	app := &pfMountOrderApp{}
	app.App.Init(app)
	if err := app.RunTest(func(pilot *Pilot) error {
		if !app.markdownSeen {
			t.Errorf("App.OnMount did not see MarkdownViewer's Markdown child")
		}
		if !app.tocSeen {
			t.Errorf("App.OnMount did not see MarkdownViewer's table of contents")
		}
		return nil
	}); err != nil {
		t.Fatalf("RunTest: %v", err)
	}
}

func TestPortingFixesStylesheetConcurrentAddSource(t *testing.T) {
	sheet := NewStylesheet()
	var wg sync.WaitGroup
	for worker := 0; worker < 6; worker++ {
		worker := worker
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := 0; index < 30; index++ {
				path := fmt.Sprintf("concurrent-%d-%d.tcss", worker, index)
				sheet.AddSource(fmt.Sprintf(".c%d_%d { color: red; }", worker, index),
					WithSourceReadFrom(CSSLocation{Path: path}))
				_ = sheet.HasSource(path)
				if _, err := sheet.RulesMap(); err != nil {
					t.Errorf("RulesMap: %v", err)
					return
				}
				_, _ = sheet.Rules()
			}
		}()
	}
	wg.Wait()
	sheet.SetVariables(map[string]string{"accent": "blue"})
	if err := sheet.Reparse(); err != nil {
		t.Fatalf("Reparse: %v", err)
	}
	if _, err := sheet.RulesMap(); err != nil {
		t.Fatalf("RulesMap after Reparse: %v", err)
	}
}

func TestPortingFixesFooterCommandPaletteDescription(t *testing.T) {
	app := &App{}
	app.Init(app)
	bindings := app.Bindings()
	if bindings == nil {
		t.Fatal("app bindings are nil")
	}
	found := false
	for _, key := range bindings.Keys() {
		for _, binding := range bindings.KeyToBindings[key] {
			if binding.Action != "command_palette" && binding.Action != "app.command_palette" {
				continue
			}
			found = true
			if binding.Description != "palette" {
				t.Errorf("command palette description = %q, want %q", binding.Description, "palette")
			}
		}
	}
	if !found {
		t.Fatal("command palette binding not registered")
	}
}

func TestPortingFixesVisibleCommandPaletteDescription(t *testing.T) {
	app := &App{}
	app.Init(app, WithAppEnableCommandPalette(true))
	bindings := app.Bindings()
	found := false
	for _, key := range bindings.Keys() {
		for _, binding := range bindings.KeyToBindings[key] {
			if binding.Action == "command_palette" {
				found = true
				if !strings.EqualFold(binding.Description, "palette") {
					t.Errorf("description = %q", binding.Description)
				}
			}
		}
	}
	if !found {
		t.Fatal("missing")
	}
}

func TestPortingFixesAppBreakpointsExported(t *testing.T) {
	app := &App{}
	app.Init(app, WithAppBreakpoints(
		[]AppBreakpoint{NewAppBreakpoint(80, "wide"), {Minimum: 40, Class: "narrow"}},
		[]AppBreakpoint{{Minimum: 20, Class: "short"}},
	))
	horizontal := app.HorizontalBreakpoints()
	if len(horizontal) != 2 || horizontal[0].Dimension != 80 || horizontal[0].ClassName != "wide" ||
		horizontal[1].Dimension != 40 || horizontal[1].ClassName != "narrow" {
		t.Errorf("horizontal breakpoints = %+v", horizontal)
	}
	vertical := app.VerticalBreakpoints()
	if len(vertical) != 1 || vertical[0].Dimension != 20 || vertical[0].ClassName != "short" {
		t.Errorf("vertical breakpoints = %+v", vertical)
	}

	screenApp := &App{}
	screenApp.Init(screenApp, WithAppScreenBreakpoints(
		[]ScreenBreakpoint{{Dimension: 100, ClassName: "huge"}},
		nil,
	))
	if got := screenApp.HorizontalBreakpoints(); len(got) != 1 || got[0].Dimension != 100 || got[0].ClassName != "huge" {
		t.Errorf("screen breakpoints = %+v", got)
	}
}

// pfEmbedButton exercises the exported Init methods on embedded widgets from
// inside the package (the external API is covered by the _test package).
type pfEmbedButton struct {
	Button
}

func TestPortingFixesWidgetInitEmbedded(t *testing.T) {
	button := &pfEmbedButton{}
	button.Button.Init(button, WithID("pf-button"))
	if button.ID() != "pf-button" {
		t.Errorf("button ID = %q", button.ID())
	}
	if button.Variant() != ButtonVariantDefault {
		t.Errorf("button variant = %q", button.Variant())
	}
	if err := button.SetVariant(ButtonVariantPrimary); err != nil {
		t.Errorf("SetVariant: %v", err)
	}
	if button.Label() == nil {
		t.Errorf("button label was not initialized")
	}

	label := &struct{ Label }{}
	label.Label.Init(label)
	if err := label.Update("hello"); err != nil {
		t.Errorf("label Update: %v", err)
	}

	checkbox := &struct{ Checkbox }{}
	checkbox.Checkbox.Init(checkbox)
	if err := checkbox.SetValue(true); err != nil || !checkbox.Value() {
		t.Errorf("checkbox Value = %v err %v", checkbox.Value(), err)
	}

	sw := &struct{ Switch }{}
	sw.Switch.Init(sw)
	if err := sw.SetValue(true); err != nil || !sw.Value() {
		t.Errorf("switch Value = %v err %v", sw.Value(), err)
	}

	tree := &struct{ Tree }{}
	tree.Tree.Init(tree, WithID("pf-tree"))
	if tree.Root == nil {
		t.Errorf("tree root was not created")
	}

	optionList := &struct{ OptionList }{}
	optionList.OptionList.Init(optionList)
	if optionList.Highlighted() != nil {
		t.Errorf("new option list highlighted = %v", optionList.Highlighted())
	}

	md := &struct{ Markdown }{}
	md.Markdown.Init(md)
	viewer := &struct{ MarkdownViewer }{}
	viewer.MarkdownViewer.Init(viewer)
	rule := &struct{ Rule }{}
	rule.Rule.Init(rule)
	if rule.Orientation() != RuleOrientationHorizontal {
		t.Errorf("rule orientation = %v", rule.Orientation())
	}
}

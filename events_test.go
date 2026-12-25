package textual

import (
	"errors"
	"reflect"
	"testing"

	richstyle "github.com/chhongzh/go-rich/style"
	txbinding "github.com/chhongzh/go-textualize/binding"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

func TestSimpleEventConstructorsAndFields(t *testing.T) {
	if NewEvent() == nil || NewInputEvent() == nil || NewCompose() == nil || NewMount() == nil ||
		NewUnmount() == nil || NewShow() == nil || NewHide() == nil || NewReady() == nil ||
		NewBlur() == nil || NewAppFocus() == nil || NewAppBlur() == nil || NewScreenSuspend() == nil ||
		NewTextSelected() == nil || NewLoad() == nil || NewIdle() == nil {
		t.Fatal("constructor returned nil")
	}

	action := NewAction("foo.bar")
	if action.Action != "foo.bar" {
		t.Errorf("Action.Action = %q", action.Action)
	}

	callbackFn := func() error { return nil }
	callback := NewCallback(callbackFn)
	if callback.Callback == nil {
		t.Error("Callback.Callback = nil")
	}
	// A func value is not comparable, so compare the reflect pointer.
	if reflect.ValueOf(callback.Callback).Pointer() != reflect.ValueOf(callbackFn).Pointer() {
		t.Error("Callback.Callback mismatch")
	}

	cursor := NewCursorPosition(3, 4)
	if cursor.X != 3 || cursor.Y != 4 {
		t.Errorf("CursorPosition = (%d,%d)", cursor.X, cursor.Y)
	}

	capture := NewMouseCapture(txgeom.Offset{X: 5, Y: 6})
	if capture.MousePosition != (txgeom.Offset{X: 5, Y: 6}) {
		t.Errorf("MouseCapture = %+v", capture.MousePosition)
	}
	release := NewMouseRelease(txgeom.Offset{X: 7, Y: 8})
	if release.MousePosition != (txgeom.Offset{X: 7, Y: 8}) {
		t.Errorf("MouseRelease = %+v", release.MousePosition)
	}

	node := &struct{ name string }{name: "node"}
	enter := NewEnter(node)
	if enter.Node != node || enter.Control() != node {
		t.Error("Enter node/control mismatch")
	}
	leave := NewLeave(node)
	if leave.Node != node || leave.Control() != node {
		t.Error("Leave node/control mismatch")
	}

	if focus := NewFocus(); focus.FromAppFocus {
		t.Error("Focus default FromAppFocus should be false")
	}
	if focus := NewFocus(true); !focus.FromAppFocus {
		t.Error("Focus(true) FromAppFocus should be true")
	}

	widget := &struct{ name string }{name: "widget"}
	df := NewDescendantFocus(widget)
	if df.Widget != widget || df.Control() != widget {
		t.Error("DescendantFocus widget/control mismatch")
	}
	db := NewDescendantBlur(widget)
	if db.Widget != widget || db.Control() != widget {
		t.Error("DescendantBlur widget/control mismatch")
	}

	paste := NewPaste("hello")
	if paste.Text != "hello" {
		t.Errorf("Paste.Text = %q", paste.Text)
	}

	if printEvent := NewPrint("out"); printEvent.Text != "out" || printEvent.Stderr {
		t.Errorf("Print default = %+v", printEvent)
	}
	if printEvent := NewPrint("err", true); !printEvent.Stderr {
		t.Error("Print(stderr=true) Stderr = false")
	}

	if resume := NewScreenResume(); !resume.RefreshStyles {
		t.Error("ScreenResume default RefreshStyles should be true")
	}
	if resume := NewScreenResume(false); resume.RefreshStyles {
		t.Error("ScreenResume(false) RefreshStyles should be false")
	}
}

func TestDeliveryEvents(t *testing.T) {
	path := "/tmp/file.txt"
	name := "file"
	complete := NewDeliveryComplete("key1", &path, &name)
	if complete.Key != "key1" {
		t.Errorf("Key = %q", complete.Key)
	}
	if complete.Path == nil || *complete.Path != path {
		t.Errorf("Path = %v", complete.Path)
	}
	if complete.Name == nil || *complete.Name != name {
		t.Errorf("Name = %v", complete.Name)
	}
	// Paths and names are copied.
	path = "changed"
	name = "changed"
	if *complete.Path != "/tmp/file.txt" || *complete.Name != "file" {
		t.Error("DeliveryComplete did not copy optional strings")
	}
	completeNil := NewDeliveryComplete("key2", nil, nil)
	if completeNil.Path != nil || completeNil.Name != nil {
		t.Error("nil optional strings should stay nil")
	}

	err := errors.New("delivery failed")
	failed := NewDeliveryFailed("key3", err, &name)
	if failed.Key != "key3" || !errors.Is(failed.Exception, err) {
		t.Errorf("DeliveryFailed = %+v", failed)
	}
	if failed.Name == nil || *failed.Name != "changed" {
		t.Errorf("DeliveryFailed.Name = %v", failed.Name)
	}
	if failedNil := NewDeliveryFailed("key4", nil, nil); failedNil.Exception != nil || failedNil.Name != nil {
		t.Error("DeliveryFailed nil fields")
	}
}

func TestResizeEvent(t *testing.T) {
	cells := txgeom.Size{Width: 80, Height: 24}
	pixels := txgeom.Size{Width: 800, Height: 480}
	resize := ResizeFromDimensions(cells, &pixels)
	if resize.Size != cells || resize.VirtualSize != cells || resize.ContainerSize != cells {
		t.Errorf("ResizeFromDimensions sizes = %+v %+v %+v", resize.Size, resize.VirtualSize, resize.ContainerSize)
	}
	if resize.PixelSize == nil || *resize.PixelSize != pixels {
		t.Errorf("PixelSize = %v", resize.PixelSize)
	}
	// Pixel size is copied.
	pixels.Width = 1
	if *resize.PixelSize == pixels {
		t.Error("ResizeFromDimensions did not copy pixel size")
	}
	noPixels := ResizeFromDimensions(cells, nil)
	if noPixels.PixelSize != nil {
		t.Error("nil pixels should produce nil PixelSize")
	}

	customSize := txgeom.Size{Width: 100, Height: 40}
	virtual := txgeom.Size{Width: 200, Height: 80}
	container := txgeom.Size{Width: 100, Height: 50}
	custom := NewResize(customSize, virtual, &container, &pixels)
	if custom.Size != customSize || custom.VirtualSize != virtual || custom.ContainerSize != container {
		t.Errorf("NewResize fields = %+v", custom)
	}
	defaultContainer := NewResize(customSize, virtual, nil, nil)
	if defaultContainer.ContainerSize != customSize {
		t.Errorf("nil container should default to size, got %+v", defaultContainer.ContainerSize)
	}
	if defaultContainer.PixelSize != nil {
		t.Error("nil pixel size should stay nil")
	}

	// CanReplace accepts Resize and types embedding Resize.
	if !resize.CanReplace(NewResize(cells, virtual, nil, nil)) {
		t.Error("Resize should replace Resize")
	}
	if !resize.CanReplace(&struct {
		Resize
	}{}) {
		t.Error("Resize should replace a type embedding Resize")
	}
	if resize.CanReplace(NewKey("a", nil)) || resize.CanReplace(nil) {
		t.Error("Resize should not replace other messages")
	}
}

func TestKeyConstructorAndHelpers(t *testing.T) {
	// Single-character key defaults character to the key.
	key := NewKey("a", nil)
	if key.Key != "a" || key.Character == nil || *key.Character != "a" {
		t.Fatalf("NewKey(a, nil) = %#v", key)
	}
	// Non single-character key defaults character to nil.
	if key := NewKey("enter", nil); key.Character != nil {
		t.Errorf("NewKey(enter, nil).Character = %q, want nil", *key.Character)
	}
	// Unicode single rune.
	if key := NewKey("é", nil); key.Character == nil || *key.Character != "é" {
		t.Errorf("NewKey(é, nil) = %#v", key)
	}
	// Explicit character is copied.
	character := "x"
	explicit := NewKey("enter", &character)
	character = "y"
	if explicit.Character == nil || *explicit.Character != "x" {
		t.Errorf("explicit character = %v", explicit.Character)
	}
	// Explicit empty character is retained.
	empty := ""
	if key := NewKey("enter", &empty); key.Character == nil || *key.Character != "" {
		t.Errorf("empty character not retained: %v", key.Character)
	}

	copied := explicit.Copy()
	if copied == explicit || copied.Key != explicit.Key || copied.Character == explicit.Character {
		t.Error("Copy did not make an independent copy")
	}
	*copied.Character = "z"
	if *explicit.Character != "x" {
		t.Error("mutating copy changed original")
	}
	nilCharCopy := NewKey("enter", nil).Copy()
	if nilCharCopy.Character != nil || nilCharCopy.Key != "enter" {
		t.Errorf("Copy with nil character = %#v", nilCharCopy)
	}
}

func TestKeyNameAndAliases(t *testing.T) {
	nameTests := []struct {
		key  string
		name string
	}{
		{"a", "a"},
		{"A", "upper_a"},
		{"ctrl+a", "ctrl_a"},
		{"ctrl+A", "ctrl_upper_a"},
		{"ctrl+i", "ctrl_i"},
		{"up", "up"},
		{"escape", "escape"},
		{"f1", "f1"},
		{"ctrl+left", "ctrl_left"},
		{"ctrl+shift+left", "ctrl_shift_left"},
		{"ctrl+space", "ctrl_space"},
	}
	for _, test := range nameTests {
		key := NewKey(test.key, nil)
		if got := key.Name(); got != test.name {
			t.Errorf("Key(%q).Name() = %q, want %q", test.key, got, test.name)
		}
	}

	aliasesTests := []struct {
		key         string
		aliases     []string
		nameAliases []string
	}{
		{"tab", []string{"tab", "ctrl+i"}, []string{"tab", "ctrl_i"}},
		{"enter", []string{"enter", "ctrl+m"}, []string{"enter", "ctrl_m"}},
		{"escape", []string{"escape", "ctrl+left_square_brace"}, []string{"escape", "ctrl_left_square_brace"}},
		{"ctrl+at", []string{"ctrl+at", "ctrl+space"}, []string{"ctrl_at", "ctrl_space"}},
		{"ctrl+j", []string{"ctrl+j", "newline"}, []string{"ctrl_j", "newline"}},
		{"f1", []string{"f1"}, []string{"f1"}},
	}
	for _, test := range aliasesTests {
		key := NewKey(test.key, nil)
		if got := key.Aliases(); !reflect.DeepEqual(got, test.aliases) {
			t.Errorf("Key(%q).Aliases() = %v, want %v", test.key, got, test.aliases)
		}
		if got := key.NameAliases(); !reflect.DeepEqual(got, test.nameAliases) {
			t.Errorf("Key(%q).NameAliases() = %v, want %v", test.key, got, test.nameAliases)
		}
	}
	// Aliases returns a fresh slice each call.
	key := NewKey("tab", nil)
	first := key.Aliases()
	first[0] = "mutated"
	if got := key.Aliases(); got[0] != "tab" {
		t.Error("Aliases did not return a fresh slice")
	}
}

func TestKeyIsPrintable(t *testing.T) {
	tests := []struct {
		name      string
		character *string
		want      bool
	}{
		{"nil", nil, false},
		{"letter", strPtr("a"), true},
		{"space", strPtr(" "), true},
		{"digit", strPtr("1"), true},
		{"unicode", strPtr("é"), true},
		{"emoji", strPtr("😀"), true},
		{"empty", strPtr(""), true},
		{"tab", strPtr("\t"), false},
		{"newline", strPtr("\n"), false},
		{"escape", strPtr("\x1b"), false},
		{"delete", strPtr("\x7f"), false},
		{"nbsp", strPtr("\u00a0"), false},
		{"zwsp", strPtr("\u200b"), false},
	}
	for _, test := range tests {
		key := NewKey("enter", test.character)
		if got := key.IsPrintable(); got != test.want {
			t.Errorf("%s: IsPrintable = %t, want %t", test.name, got, test.want)
		}
	}
	// A single-character key with no explicit character is printable.
	if !NewKey("a", nil).IsPrintable() {
		t.Error("NewKey(a, nil) should be printable")
	}
	if NewKey("escape", nil).IsPrintable() {
		t.Error("escape should not be printable")
	}
}

func TestKeyImplementsKeyDispatchEvent(t *testing.T) {
	var event txbinding.KeyDispatchEvent = NewKey("ctrl+i", nil)
	if event.Name() != "ctrl_i" {
		t.Errorf("Name = %q", event.Name())
	}
	want := []string{"ctrl_i"}
	if got := event.NameAliases(); !reflect.DeepEqual(got, want) {
		t.Errorf("NameAliases = %v, want %v", got, want)
	}
}

func TestMouseEventConstructorAndCoordinates(t *testing.T) {
	widget := &struct{ name string }{name: "w"}
	style := richstyle.NewStyle(richstyle.WithBold(true))
	event := NewMouseEvent(widget, 1.5, 2.5, 3, 4, 2, true, false, true, nil, nil, &style)
	if event.Widget != widget || event.Control() != widget {
		t.Error("widget/control mismatch")
	}
	if event.X != 1 || event.Y != 2 {
		t.Errorf("X,Y = %d,%d, want 1,2", event.X, event.Y)
	}
	if event.PointerX != 1.5 || event.PointerY != 2.5 {
		t.Errorf("Pointer = %v,%v", event.PointerX, event.PointerY)
	}
	if event.ScreenX != 1 || event.ScreenY != 2 || event.PointerScreenX != 1.5 || event.PointerScreenY != 2.5 {
		t.Errorf("screen coords = %d,%d %v,%v", event.ScreenX, event.ScreenY, event.PointerScreenX, event.PointerScreenY)
	}
	if event.DeltaX != 3 || event.DeltaY != 4 {
		t.Errorf("Delta = %d,%d", event.DeltaX, event.DeltaY)
	}
	if event.Button != 2 || !event.Shift || event.Meta || !event.Ctrl {
		t.Errorf("button/modifiers = %d %t %t %t", event.Button, event.Shift, event.Meta, event.Ctrl)
	}
	if event.Offset() != (txgeom.Offset{X: 1, Y: 2}) {
		t.Errorf("Offset = %+v", event.Offset())
	}
	if event.ScreenOffset() != (txgeom.Offset{X: 1, Y: 2}) {
		t.Errorf("ScreenOffset = %+v", event.ScreenOffset())
	}
	if event.Delta() != (txgeom.Offset{X: 3, Y: 4}) {
		t.Errorf("Delta = %+v", event.Delta())
	}
	if !event.Style.Equal(style) {
		t.Errorf("Style = %v, want %v", event.Style, style)
	}
	if !event.IsMouseEvent() || !event.IsInputEvent() || !event.IsEvent() {
		t.Error("mouse event type predicates wrong")
	}

	screenX, screenY := 10.25, 20.75
	offsetEvent := NewMouseEvent(nil, -0.2, -2.9, 0, 0, 1, false, true, false, &screenX, &screenY, nil)
	if offsetEvent.X != 0 || offsetEvent.Y != -2 {
		t.Errorf("truncation: X,Y = %d,%d, want 0,-2", offsetEvent.X, offsetEvent.Y)
	}
	if offsetEvent.PointerX != -0.2 || offsetEvent.PointerY != -2.9 {
		t.Errorf("Pointer = %v,%v", offsetEvent.PointerX, offsetEvent.PointerY)
	}
	if offsetEvent.ScreenX != 10 || offsetEvent.ScreenY != 20 {
		t.Errorf("Screen = %d,%d, want 10,20", offsetEvent.ScreenX, offsetEvent.ScreenY)
	}
	if offsetEvent.PointerScreenX != 10.25 || offsetEvent.PointerScreenY != 20.75 {
		t.Errorf("PointerScreen = %v,%v", offsetEvent.PointerScreenX, offsetEvent.PointerScreenY)
	}
	if offsetEvent.Meta != true {
		t.Error("Meta should be true")
	}
	if !offsetEvent.Style.IsNull() {
		t.Error("nil style should yield null Style")
	}
}

func TestMouseEventFromEventAndApplyOffset(t *testing.T) {
	widgetA := &struct{ name string }{name: "a"}
	widgetB := &struct{ name string }{name: "b"}
	style := richstyle.NewStyle(richstyle.WithItalic(true))
	screenX, screenY := 10.5, 20.5
	original := NewMouseEvent(widgetA, 1.5, 2.5, 3, 4, 2, true, true, false, &screenX, &screenY, &style)

	fromEvent := MouseEventFromEvent(widgetB, original)
	if fromEvent.Widget != widgetB {
		t.Error("from_event should replace widget")
	}
	if fromEvent.PointerX != 1.5 || fromEvent.PointerY != 2.5 || fromEvent.X != 1 || fromEvent.Y != 2 {
		t.Errorf("from_event coordinates = %+v", fromEvent)
	}
	if fromEvent.PointerScreenX != 10.5 || fromEvent.PointerScreenY != 20.5 {
		t.Errorf("from_event screen = %v,%v", fromEvent.PointerScreenX, fromEvent.PointerScreenY)
	}
	if fromEvent.DeltaX != 3 || fromEvent.DeltaY != 4 || fromEvent.Button != 2 || !fromEvent.Shift || !fromEvent.Meta || fromEvent.Ctrl {
		t.Errorf("from_event fields = %+v", fromEvent)
	}
	if !fromEvent.Style.Equal(style) {
		t.Error("from_event style")
	}
	// Method form works too.
	methodEvent := original.FromEvent(widgetB, original)
	if methodEvent.Widget != widgetB {
		t.Error("MouseEvent.FromEvent")
	}

	// ApplyOffset translates pointer coordinates and preserves screen coords.
	translated := original.ApplyOffset(-1, -2)
	if translated.PointerX != 0.5 || translated.PointerY != 0.5 {
		t.Errorf("translated pointer = %v,%v", translated.PointerX, translated.PointerY)
	}
	if translated.X != 0 || translated.Y != 0 {
		t.Errorf("translated X,Y = %d,%d", translated.X, translated.Y)
	}
	if translated.PointerScreenX != 10.5 || translated.PointerScreenY != 20.5 || translated.ScreenX != 10 || translated.ScreenY != 20 {
		t.Errorf("translated screen changed: %+v", translated)
	}
	if translated.DeltaX != 3 || translated.DeltaY != 4 || translated.Button != 2 || !translated.Shift {
		t.Error("ApplyOffset altered non-coordinate fields")
	}
	if translated.Widget != widgetA {
		t.Error("ApplyOffset altered widget")
	}
	// Original unchanged.
	if original.PointerX != 1.5 || original.PointerY != 2.5 {
		t.Error("ApplyOffset mutated original")
	}
}

func TestMouseSubtypeApplyOffsetPreservesType(t *testing.T) {
	tests := []struct {
		name string
		make func() MessageItem
		kind func(MessageItem) bool
	}{
		{"MouseMove", func() MessageItem {
			return NewMouseMove("w", 3.5, 4.5, 1, 2, 1, true, false, false, floatPtr(5), floatPtr(6), nil)
		}, func(m MessageItem) bool { _, ok := m.(*MouseMove); return ok }},
		{"MouseDown", func() MessageItem {
			return NewMouseDown("w", 3.5, 4.5, 1, 2, 1, true, false, false, floatPtr(5), floatPtr(6), nil)
		}, func(m MessageItem) bool { _, ok := m.(*MouseDown); return ok }},
		{"MouseUp", func() MessageItem {
			return NewMouseUp("w", 3.5, 4.5, 1, 2, 1, true, false, false, floatPtr(5), floatPtr(6), nil)
		}, func(m MessageItem) bool { _, ok := m.(*MouseUp); return ok }},
		{"MouseScrollDown", func() MessageItem {
			return NewMouseScrollDown("w", 3.5, 4.5, 1, 2, 0, false, true, false, floatPtr(5), floatPtr(6), nil)
		}, func(m MessageItem) bool { _, ok := m.(*MouseScrollDown); return ok }},
		{"MouseScrollUp", func() MessageItem {
			return NewMouseScrollUp("w", 3.5, 4.5, 1, 2, 0, false, true, false, floatPtr(5), floatPtr(6), nil)
		}, func(m MessageItem) bool { _, ok := m.(*MouseScrollUp); return ok }},
		{"MouseScrollRight", func() MessageItem {
			return NewMouseScrollRight("w", 3.5, 4.5, 1, 2, 0, false, true, false, floatPtr(5), floatPtr(6), nil)
		}, func(m MessageItem) bool { _, ok := m.(*MouseScrollRight); return ok }},
		{"MouseScrollLeft", func() MessageItem {
			return NewMouseScrollLeft("w", 3.5, 4.5, 1, 2, 0, false, true, false, floatPtr(5), floatPtr(6), nil)
		}, func(m MessageItem) bool { _, ok := m.(*MouseScrollLeft); return ok }},
		{"Click", func() MessageItem {
			return NewClick("w", 3.5, 4.5, 1, 2, 1, true, false, false, floatPtr(5), floatPtr(6), nil, 2)
		}, func(m MessageItem) bool { _, ok := m.(*Click); return ok }},
	}
	for _, test := range tests {
		original := test.make()
		translated := ApplyMouseOffsetEvent(original, 10, 20)
		if !test.kind(translated) {
			t.Errorf("%s: ApplyMouseOffsetEvent changed type to %T", test.name, translated)
		}
		var mouse *MouseEvent
		switch typed := translated.(type) {
		case *MouseMove:
			mouse = &typed.MouseEvent
		case *MouseDown:
			mouse = &typed.MouseEvent
		case *MouseUp:
			mouse = &typed.MouseEvent
		case *MouseScrollDown:
			mouse = &typed.MouseEvent
		case *MouseScrollUp:
			mouse = &typed.MouseEvent
		case *MouseScrollRight:
			mouse = &typed.MouseEvent
		case *MouseScrollLeft:
			mouse = &typed.MouseEvent
		case *Click:
			mouse = &typed.MouseEvent
		}
		if mouse == nil {
			t.Fatalf("%s: could not extract MouseEvent", test.name)
		}
		if mouse.X != 13 || mouse.Y != 24 {
			t.Errorf("%s: translated X,Y = %d,%d, want 13,24", test.name, mouse.X, mouse.Y)
		}
		if mouse.ScreenX != 5 || mouse.ScreenY != 6 {
			t.Errorf("%s: screen coords changed: %d,%d", test.name, mouse.ScreenX, mouse.ScreenY)
		}
		if mouse.Widget != "w" {
			t.Errorf("%s: widget changed", test.name)
		}
	}
	// Subtype method form returns the subtype.
	move := NewMouseMove(nil, 1, 2, 0, 0, 0, false, false, false, nil, nil, nil)
	if move.ApplyOffset(-1, -1) == nil {
		t.Error("MouseMove.ApplyOffset returned nil")
	}
}

func TestClickChainAndFromEvent(t *testing.T) {
	defaultClick := NewClick(nil, 1, 2, 0, 0, 1, false, false, false, nil, nil, nil)
	if defaultClick.Chain != 1 {
		t.Errorf("default Chain = %d, want 1", defaultClick.Chain)
	}
	triple := NewClick(nil, 1, 2, 0, 0, 1, false, false, false, nil, nil, nil, 3)
	if triple.Chain != 3 {
		t.Errorf("Chain = %d, want 3", triple.Chain)
	}

	// Click.from_event passes event.x / event.y (integers) as the x/y
	// coordinates, losing the fractional pointer component.
	screenX, screenY := 30.0, 40.0
	style := richstyle.NewStyle(richstyle.WithBold(true))
	event := NewMouseEvent("w", 1.9, 2.9, 5, 6, 2, true, true, true, &screenX, &screenY, &style)
	click := ClickFromEvent("target", event, 2)
	if click.Widget != "target" || click.Chain != 2 {
		t.Errorf("ClickFromEvent widget/chain = %v/%d", click.Widget, click.Chain)
	}
	if click.X != 1 || click.Y != 2 || click.PointerX != 1 || click.PointerY != 2 {
		t.Errorf("ClickFromEvent coords = X%d Y%d P%v,%v", click.X, click.Y, click.PointerX, click.PointerY)
	}
	if click.ScreenX != 30 || click.ScreenY != 40 {
		t.Errorf("ClickFromEvent screen = %d,%d", click.ScreenX, click.ScreenY)
	}
	if click.DeltaX != 5 || click.DeltaY != 6 || click.Button != 2 || !click.Shift || !click.Meta || !click.Ctrl {
		t.Errorf("ClickFromEvent fields = %+v", click)
	}
	if !click.Style.Equal(style) {
		t.Error("ClickFromEvent style")
	}
	if methodClick := (&Click{}).FromEvent("target", event); methodClick.Chain != 1 || methodClick.Widget != "target" {
		t.Errorf("Click.FromEvent method = %+v", methodClick)
	}

	// Click._apply_offset adds to the integer x / y and preserves chain and
	// screen coordinates.
	translated := click.ApplyOffset(-1, -2)
	if translated.X != 0 || translated.Y != 0 {
		t.Errorf("Click.ApplyOffset X,Y = %d,%d, want 0,0", translated.X, translated.Y)
	}
	if translated.PointerX != 0 || translated.PointerY != 0 {
		t.Errorf("Click.ApplyOffset pointer = %v,%v, want 0,0", translated.PointerX, translated.PointerY)
	}
	if translated.ScreenX != 30 || translated.ScreenY != 40 || translated.Chain != 2 {
		t.Errorf("Click.ApplyOffset screen/chain = %d,%d/%d", translated.ScreenX, translated.ScreenY, translated.Chain)
	}
	if translated.DeltaX != 5 || translated.DeltaY != 6 || translated.Button != 2 {
		t.Error("Click.ApplyOffset changed delta/button")
	}
	if _, ok := ApplyMouseOffsetEvent(click, 1, 1).(*Click); !ok {
		t.Error("ApplyMouseOffsetEvent did not preserve Click")
	}
	if ClickFromEvent("w", nil) != nil {
		t.Error("ClickFromEvent(nil) should return nil")
	}
}

type fakeMouseWidget struct {
	region txgeom.Region
	gutter txgeom.Spacing
}

func (w fakeMouseWidget) ContentRegion() txgeom.Region { return w.region }
func (w fakeMouseWidget) Gutter() txgeom.Spacing       { return w.gutter }

type fakeContentOffsetWidget struct {
	region txgeom.Region
	offset txgeom.Offset
}

func (w fakeContentOffsetWidget) ContentRegion() txgeom.Region { return w.region }
func (w fakeContentOffsetWidget) ContentOffset() txgeom.Offset { return w.offset }

type fakeGutterWidget struct {
	region txgeom.Region
	gutter txgeom.Offset
}

func (w fakeGutterWidget) ContentRegion() txgeom.Region { return w.region }
func (w fakeGutterWidget) GutterTopLeft() txgeom.Offset { return w.gutter }

func TestMouseEventGetContentOffset(t *testing.T) {
	// Region x=5..25, y=10..30. Gutter top=1, left=2.
	widget := fakeMouseWidget{
		region: txgeom.Region{X: 5, Y: 10, Width: 20, Height: 20},
		gutter: txgeom.Spacing{Top: 1, Right: 0, Bottom: 0, Left: 2},
	}
	// Relative coords x=5, y=8; screen coords 10,20 (inside region).
	event := NewMouseEvent(widget, 5, 8, 0, 0, 1, false, false, false, floatPtr(10), floatPtr(20), nil)
	offset := event.GetContentOffset(widget)
	if offset == nil || *offset != (txgeom.Offset{X: 3, Y: 7}) {
		t.Errorf("GetContentOffset = %v, want {3,7}", offset)
	}
	if got := event.GetContentOffsetCapture(widget); got != (txgeom.Offset{X: 3, Y: 7}) {
		t.Errorf("GetContentOffsetCapture = %+v", got)
	}
	// Outside the content region (screen 2,2).
	outside := NewMouseEvent(widget, 5, 8, 0, 0, 1, false, false, false, floatPtr(2), floatPtr(2), nil)
	if got := outside.GetContentOffset(widget); got != nil {
		t.Errorf("outside GetContentOffset = %v, want nil", got)
	}
	// Capture still works outside.
	if got := outside.GetContentOffsetCapture(widget); got != (txgeom.Offset{X: 3, Y: 7}) {
		t.Errorf("outside GetContentOffsetCapture = %+v", got)
	}

	// ContentOffset provider: used when no Gutter provider is implemented.
	fieldWidget := fakeContentOffsetWidget{
		region: txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10},
		offset: txgeom.Offset{X: 3, Y: 2},
	}
	fieldEvent := NewMouseEvent(fieldWidget, 4, 5, 0, 0, 1, false, false, false, floatPtr(6), floatPtr(7), nil)
	if got := fieldEvent.GetContentOffset(fieldWidget); got == nil || *got != (txgeom.Offset{X: 1, Y: 3}) {
		t.Errorf("content offset widget GetContentOffset = %v, want {1,3}", got)
	}

	// GutterTopLeft provider.
	gutterWidget := fakeGutterWidget{
		region: txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10},
		gutter: txgeom.Offset{X: 1, Y: 2},
	}
	gutterEvent := NewMouseEvent(gutterWidget, 3, 4, 0, 0, 1, false, false, false, floatPtr(5), floatPtr(6), nil)
	if got := gutterEvent.GetContentOffsetCapture(gutterWidget); got != (txgeom.Offset{X: 2, Y: 2}) {
		t.Errorf("GutterTopLeft capture = %+v, want {2,2}", got)
	}
	// Unknown widget: GetContentOffset returns nil; capture returns offset.
	unknownEvent := NewMouseEvent(nil, 3, 4, 0, 0, 1, false, false, false, nil, nil, nil)
	if got := unknownEvent.GetContentOffset("not a widget"); got != nil {
		t.Errorf("unknown widget GetContentOffset = %v, want nil", got)
	}
	if got := unknownEvent.GetContentOffsetCapture("not a widget"); got != (txgeom.Offset{X: 3, Y: 4}) {
		t.Errorf("unknown widget capture = %+v", got)
	}
	// Pointer widget support.
	ptrWidget := &fakeMouseWidget{
		region: txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10},
		gutter: txgeom.Spacing{Top: 0, Left: 0},
	}
	ptrEvent := NewMouseEvent(ptrWidget, 1, 2, 0, 0, 1, false, false, false, floatPtr(1), floatPtr(2), nil)
	if got := ptrEvent.GetContentOffset(ptrWidget); got == nil || *got != (txgeom.Offset{X: 1, Y: 2}) {
		t.Errorf("pointer widget offset = %v", got)
	}
}

func TestInBandWindowResizeMessage(t *testing.T) {
	tests := []struct {
		parameter int
		supported bool
		enabled   bool
	}{
		{0, false, false},
		{1, true, true},
		{2, true, false},
		{3, true, true},
		{4, false, false},
		{5, true, false},
		{9, true, false},
	}
	for _, test := range tests {
		message := InBandWindowResizeFromSettingParameter(test.parameter)
		if message.Supported != test.supported || message.Enabled != test.enabled {
			t.Errorf("parameter %d: supported=%t enabled=%t, want %t %t",
				test.parameter, message.Supported, message.Enabled, test.supported, test.enabled)
		}
		if got := message.FromSettingParameter(test.parameter); got.Supported != test.supported || got.Enabled != test.enabled {
			t.Errorf("method FromSettingParameter mismatch for %d", test.parameter)
		}
	}
	if msg := NewInBandWindowResize(true, true); !msg.Supported || !msg.Enabled {
		t.Error("NewInBandWindowResize")
	}
}

func TestTimerEventPayloadAndAdapter(t *testing.T) {
	timer := &Timer{Name: "Timer#1"}
	callbackFired := false
	payload := NewTimerEvent(timer, 12.5, 3, func() { callbackFired = true })
	if payload.Timer != timer || payload.Time != 12.5 || payload.Count != 3 || payload.Callback == nil {
		t.Fatalf("NewTimerEvent = %+v", payload)
	}
	payload.Callback()
	if !callbackFired {
		t.Error("Callback was not invocable")
	}

	adapter := newTimerEventMessage(payload)
	if got := adapter.HandlerName(); got != "on_timer" {
		t.Errorf("adapter HandlerName = %q, want on_timer", got)
	}
	if adapter.Bubble() || !adapter.Verbose() {
		t.Errorf("adapter flags: bubble=%t verbose=%t", adapter.Bubble(), adapter.Verbose())
	}
	if adapter.Payload != payload {
		t.Error("adapter payload mismatch")
	}
	if adapter.MessageBase().Time != 12.5 {
		t.Errorf("adapter Time = %v, want 12.5", adapter.MessageBase().Time)
	}
	if !adapter.IsEvent() {
		t.Error("adapter should be an event")
	}
	if nilAdapter := newTimerEventMessage(nil); nilAdapter.Payload == nil {
		t.Error("nil payload should be replaced by an empty TimerEvent")
	}

	// TimerEvent from timer.go adapts when posted to a pump.
	host := newTimerHost()
	if !host.pump().PostMessage(payload) {
		t.Fatal("PostMessage(timer payload) = false")
	}
	message, err := host.pump().getMessage()
	if err != nil {
		t.Fatalf("getMessage: %v", err)
	}
	if _, ok := message.(*timerEventMessage); !ok {
		t.Fatalf("queued message = %T, want *timerEventMessage", message)
	}
	if err := host.pump().DispatchMessage(message); err != nil {
		t.Fatalf("DispatchMessage: %v", err)
	}
	if host.received != payload {
		t.Error("typed OnTimer handler did not receive the timer payload")
	}
}

type timerHost struct {
	MessagePump
	received *TimerEvent
}

func newTimerHost() *timerHost {
	host := &timerHost{}
	host.Init(host, nil)
	return host
}

func (h *timerHost) pump() *MessagePump { return &h.MessagePump }

func (h *timerHost) OnTimer(event *TimerEvent) {
	h.received = event
}

func TestMouseEventStyleSetterAndValues(t *testing.T) {
	event := NewMouseEvent(nil, 1, 1, 0, 0, 0, false, false, false, nil, nil, nil)
	if !event.Style.IsNull() {
		t.Error("expected null style by default")
	}
	style := richstyle.NewStyle(richstyle.WithBold(true))
	event.Style = style
	if !event.Style.Equal(style) {
		t.Error("Style field assignment failed")
	}
}

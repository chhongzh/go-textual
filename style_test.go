package textual

import (
	"reflect"
	"testing"

	richstyle "github.com/chhongzh/go-rich/style"
	txansi "github.com/chhongzh/go-textualize/ansi"
	txcolor "github.com/chhongzh/go-textualize/color"
	txcss "github.com/chhongzh/go-textualize/css"
	txdesign "github.com/chhongzh/go-textualize/design"
	txgeom "github.com/chhongzh/go-textualize/geometry"
	txselection "github.com/chhongzh/go-textualize/selection"
)

// ---------------------------------------------------------------------------
// Style
// ---------------------------------------------------------------------------

func styleTestBool(value bool) *bool { return &value }

func styleTestColor(value txcolor.Color) *txcolor.Color { return &value }

func styleTestString(value string) *string { return &value }

func TestStyleParse(t *testing.T) {
	bold := true
	falseValue := false
	tests := []struct {
		text string
		want Style
	}{
		{"", Style{}},
		{"bold", Style{Bold: &bold}},
		{"italic", Style{Italic: &bold}},
		{"not italic", Style{Italic: &falseValue}},
		{"bold italic", Style{Bold: &bold, Italic: &bold}},
		{"underline", Style{Underline: &bold}},
		{"underline2", Style{Underline2: &bold}},
		{"reverse", Style{Reverse: &bold}},
		{"strike", Style{Strike: &bold}},
		{"blink", Style{Blink: &bold}},
		{"red", Style{Foreground: styleTestColor(txcolor.NewColor(255, 0, 0))}},
		{"on red", Style{Background: styleTestColor(txcolor.NewColor(255, 0, 0))}},
		{"red on blue", Style{
			Foreground: styleTestColor(txcolor.NewColor(255, 0, 0)),
			Background: styleTestColor(txcolor.NewColor(0, 0, 255)),
		}},
		{"link='http://x'", Style{Link: styleTestString("http://x")}},
	}
	for _, test := range tests {
		got, err := ParseStyle(test.text)
		if err != nil {
			t.Errorf("ParseStyle(%q) error: %v", test.text, err)
			continue
		}
		if !got.Equal(test.want) {
			t.Errorf("ParseStyle(%q) = %#v, want %#v", test.text, got, test.want)
		}
	}
	if _, err := ParseStyle("notacolor"); err == nil {
		t.Errorf("ParseStyle(notacolor) expected error")
	}
}

func TestStyleIsNullAndBool(t *testing.T) {
	if !NullStyle.IsNull() {
		t.Errorf("NullStyle.IsNull() = false")
	}
	if (Style{}).IsNull() != true {
		t.Errorf("zero Style.IsNull() = false")
	}
	if (Style{Bold: styleTestBool(false)}).IsNull() {
		t.Errorf("Style with bold=false should not be null")
	}
	if (Style{AutoColor: true}).IsNull() != true {
		// Python's _is_null ignores auto_color.
		t.Errorf("Style{AutoColor:true}.IsNull() = false, want true")
	}
	if (Style{Meta: map[string]any{}}).IsNull() {
		t.Errorf("Style with non-nil empty meta should not be null")
	}
	if !(Style{}).Null().IsNull() {
		t.Errorf("Style.Null() should return the null style")
	}
}

func TestStyleAdd(t *testing.T) {
	red := txcolor.NewColor(255, 0, 0)
	blue := txcolor.NewColor(0, 0, 255)
	green := txcolor.NewColor(0, 255, 0)
	halfRed := txcolor.NewColorAlpha(255, 0, 0, 0.5)

	// Null handling.
	base, _ := ParseStyle("bold")
	if got := NullStyle.Add(base); !got.Equal(base) {
		t.Errorf("NullStyle.Add(base) = %#v", got)
	}
	if got := base.Add(NullStyle); !got.Equal(base) {
		t.Errorf("base.Add(NullStyle) = %#v", got)
	}
	if got := base.AddOptional(nil); !got.Equal(base) {
		t.Errorf("base.AddOptional(nil) = %#v", got)
	}

	// Attributes override, background blends, foreground overrides.
	a := Style{
		Background: styleTestColor(blue),
		Foreground: styleTestColor(green),
		Bold:       styleTestBool(true),
		Italic:     styleTestBool(true),
	}
	b := Style{
		Background: styleTestColor(txcolor.NewColorAlpha(255, 0, 0, 0.5)),
		Foreground: styleTestColor(red),
		Bold:       styleTestBool(false),
		Reverse:    styleTestBool(true),
	}
	merged := a.Add(b)
	// background + (red 50%) = blue.blend(red, 0.5, 1.0) = (127, 0, 127)
	if merged.Background == nil || merged.Background.R != 127 || merged.Background.G != 0 || merged.Background.B != 127 || merged.Background.A != 1 {
		t.Errorf("merged background = %#v", merged.Background)
	}
	if merged.Foreground == nil || *merged.Foreground != red {
		t.Errorf("merged foreground = %#v", merged.Foreground)
	}
	if merged.Bold == nil || *merged.Bold != false {
		t.Errorf("merged bold = %v", merged.Bold)
	}
	if merged.Italic == nil || *merged.Italic != true {
		t.Errorf("merged italic = %v", merged.Italic)
	}
	if merged.Reverse == nil || *merged.Reverse != true {
		t.Errorf("merged reverse = %v", merged.Reverse)
	}

	// A transparent other foreground does not override.
	c := Style{Foreground: styleTestColor(green)}.Add(Style{Foreground: styleTestColor(txcolor.NewColorAlpha(0, 0, 0, 0))})
	if c.Foreground == nil || *c.Foreground != green {
		t.Errorf("transparent foreground override = %#v", c.Foreground)
	}
	// A transparent self background is replaced by the other background.
	d := Style{Background: styleTestColor(txcolor.NewColorAlpha(0, 0, 0, 0))}.Add(Style{Background: styleTestColor(red)})
	if d.Background == nil || *d.Background != red {
		t.Errorf("transparent self background = %#v", d.Background)
	}
	// A half-transparent foreground blends into the background for rich_style.
	e := Style{Background: styleTestColor(blue), Foreground: styleTestColor(halfRed)}
	rs := e.RichStyle()
	if rs.Color == nil || !rs.Color.HasTriplet || rs.Color.Triplet.Red != 127 || rs.Color.Triplet.Blue != 127 {
		t.Errorf("rich color = %#v", rs.Color)
	}

	// Meta merging.
	m1 := StyleFromMeta(map[string]any{"a": 1, "b": "one"})
	m2 := StyleFromMeta(map[string]any{"b": "two", "c": true})
	mergedMeta := m1.Add(m2)
	wantMeta := map[string]any{"a": 1, "b": "two", "c": true}
	if !reflect.DeepEqual(mergedMeta.Meta, wantMeta) {
		t.Errorf("merged meta = %#v, want %#v", mergedMeta.Meta, wantMeta)
	}
	if got := m1.Add(Style{Bold: styleTestBool(true)}); !reflect.DeepEqual(got.Meta, m1.Meta) {
		t.Errorf("meta not preserved: %#v", got.Meta)
	}
	// auto_color is not carried over by Add.
	autoStyle := Style{AutoColor: true, Bold: styleTestBool(true)}
	if autoStyle.Add(Style{Italic: styleTestBool(true)}).AutoColor {
		t.Errorf("Add should reset AutoColor (as in Python)")
	}
}

func TestStyleCombine(t *testing.T) {
	bold, _ := ParseStyle("bold")
	italic, _ := ParseStyle("italic")
	combined := CombineStyles([]Style{bold, italic})
	want := Style{Bold: styleTestBool(true), Italic: styleTestBool(true)}
	if !combined.Equal(want) {
		t.Errorf("CombineStyles = %#v, want %#v", combined, want)
	}
	if got := (Style{}).Combine([]Style{bold, italic}); !got.Equal(want) {
		t.Errorf("Style.Combine = %#v", got)
	}
	if !CombineStyles(nil).IsNull() {
		t.Errorf("CombineStyles(nil) should be null")
	}
}

func TestStyleStringAndMarkupTag(t *testing.T) {
	tests := []struct {
		text string
		str  string
		tag  string
	}{
		{"", "", ""},
		{"bold", "bold", "bold"},
		{"not bold", "not bold", "not bold"},
		{"bold red on blue", "rgb(255,0,0) on rgb(0,0,255) bold", "rgb(255,0,0) on rgb(0,0,255) bold"},
		{"reverse", "", ""}, // reverse is omitted by Python's style_definition
		{"link='http://x'", "link='http://x'", "link"},
		{"link", "link=''", "link"},
		{"@click=app.bell", "@click='app.bell'", "@click="},
		{"@click=app.bell bold", "bold @click='app.bell'", "bold @click="},
	}
	for _, test := range tests {
		style, err := ParseStyle(test.text)
		if err != nil {
			t.Errorf("ParseStyle(%q) error: %v", test.text, err)
			continue
		}
		if got := style.String(); got != test.str {
			t.Errorf("Style(%q).String() = %q, want %q", test.text, got, test.str)
		}
		if got := style.StyleDefinition(); got != test.str {
			t.Errorf("Style(%q).StyleDefinition() = %q, want %q", test.text, got, test.str)
		}
		if got := style.MarkupTag(); got != test.tag {
			t.Errorf("Style(%q).MarkupTag() = %q, want %q", test.text, got, test.tag)
		}
	}
}

func TestStyleNormalizeMarkupTag(t *testing.T) {
	tests := []struct{ input, want string }{
		{"bold red", "rgb(255,0,0) bold"},
		{"  bold  ", "bold"},
		{"notacolor", "notacolor"},
		{"$accent", "$accent"},
	}
	for _, test := range tests {
		if got := NormalizeMarkupTag(test.input); got != test.want {
			t.Errorf("NormalizeMarkupTag(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestStyleRichStyle(t *testing.T) {
	style, err := ParseStyle("bold red on blue @click=app.bell link='http://x'")
	if err != nil {
		t.Fatalf("ParseStyle error: %v", err)
	}
	rs := style.RichStyle()
	if rs.Color == nil || !rs.Color.HasTriplet || rs.Color.Triplet.Red != 255 || rs.Color.Triplet.Green != 0 || rs.Color.Triplet.Blue != 0 {
		t.Errorf("RichStyle color = %#v", rs.Color)
	}
	if rs.Bgcolor == nil || !rs.Bgcolor.HasTriplet || rs.Bgcolor.Triplet.Blue != 255 {
		t.Errorf("RichStyle bgcolor = %#v", rs.Bgcolor)
	}
	if rs.Bold == nil || !*rs.Bold {
		t.Errorf("RichStyle bold = %v", rs.Bold)
	}
	if rs.Link == nil || *rs.Link != "http://x" {
		t.Errorf("RichStyle link = %v", rs.Link)
	}
	if rs.Meta == nil || rs.Meta["@click"] != "app.bell" {
		t.Errorf("RichStyle meta = %#v", rs.Meta)
	}

	offsetStyle := style.RichStyleWithOffset(3, 4)
	if offsetStyle.Meta == nil || offsetStyle.Meta["offset"] != (txgeom.Offset{X: 3, Y: 4}) {
		t.Errorf("RichStyleWithOffset meta = %#v", offsetStyle.Meta)
	}
	if offsetStyle.Meta["@click"] != "app.bell" {
		t.Errorf("RichStyleWithOffset lost meta = %#v", offsetStyle.Meta)
	}
	// Offset meta is present even without meta data.
	plain, _ := ParseStyle("red")
	plainOffset := plain.RichStyleWithOffset(1, 2)
	if plainOffset.Meta == nil || plainOffset.Meta["offset"] != (txgeom.Offset{X: 1, Y: 2}) {
		t.Errorf("plain RichStyleWithOffset meta = %#v", plainOffset.Meta)
	}

	// auto on red resolves to a contrast color.
	auto, err := ParseStyle("auto on red")
	if err != nil {
		t.Fatalf("ParseStyle(auto on red) error: %v", err)
	}
	autoRich := auto.RichStyle()
	if autoRich.Color == nil || !autoRich.Color.HasTriplet || autoRich.Color.Triplet.Red != 255 || autoRich.Color.Triplet.Green != 255 || autoRich.Color.Triplet.Blue != 255 {
		t.Errorf("auto on red rich color = %#v", autoRich.Color)
	}
}

func TestStyleFromRichStyle(t *testing.T) {
	richStyle := richstyle.MustParseStyle("bold #ff0000 on #0000ff link http://x")
	style := StyleFromRichStyle(richStyle)
	if style.Bold == nil || !*style.Bold {
		t.Errorf("Bold = %v", style.Bold)
	}
	if style.Foreground == nil || style.Foreground.R != 255 || style.Foreground.G != 0 || style.Foreground.B != 0 {
		t.Errorf("Foreground = %#v", style.Foreground)
	}
	if style.Background == nil || style.Background.B != 255 {
		t.Errorf("Background = %#v", style.Background)
	}
	if style.Link == nil || *style.Link != "http://x" {
		t.Errorf("Link = %v", style.Link)
	}

	// Roundtrip of a textual style.
	original, err := ParseStyle("bold italic red on blue")
	if err != nil {
		t.Fatalf("ParseStyle error: %v", err)
	}
	roundtrip := StyleFromRichStyle(original.RichStyle())
	if !roundtrip.Equal(original) {
		t.Errorf("roundtrip = %#v, want %#v", roundtrip, original)
	}

	// ANSI colors are preserved.
	ansiStyle, err := ParseStyle("ansi_red")
	if err != nil {
		t.Fatalf("ParseStyle error: %v", err)
	}
	fromAnsi := StyleFromRichStyle(ansiStyle.RichStyle())
	if fromAnsi.Foreground == nil || !fromAnsi.Foreground.ANSI.Set || fromAnsi.Foreground.ANSI.Index != 1 {
		t.Errorf("ANSI roundtrip foreground = %#v", fromAnsi.Foreground)
	}
	if fromAnsi.Foreground.R != 0 || fromAnsi.Foreground.G != 0 || fromAnsi.Foreground.B != 0 {
		// Python's from_rich_color uses triplet=None -> (0, 0, 0).
		t.Errorf("ANSI roundtrip rgb = (%d,%d,%d)", fromAnsi.Foreground.R, fromAnsi.Foreground.G, fromAnsi.Foreground.B)
	}
}

func TestStyleFromStyles(t *testing.T) {
	styles := txcss.NewStyles(txcss.WithStylesRules(txcss.RulesMap{
		"background": txcolor.NewColor(1, 2, 3),
		"color":      txcolor.NewColor(4, 5, 6),
		"text_style": richstyle.MustParseStyle("bold italic"),
	}))
	style := StyleFromStyles(styles)
	if style.Background == nil || *style.Background != txcolor.NewColor(1, 2, 3) {
		t.Errorf("Background = %#v", style.Background)
	}
	if style.Foreground == nil || *style.Foreground != txcolor.NewColor(4, 5, 6) {
		t.Errorf("Foreground = %#v", style.Foreground)
	}
	if style.Bold == nil || !*style.Bold || style.Italic == nil || !*style.Italic {
		t.Errorf("text style not applied: bold=%v italic=%v", style.Bold, style.Italic)
	}
	if style.AutoColor {
		t.Errorf("AutoColor should be false")
	}

	autoStyles := txcss.NewStyles(txcss.WithStylesRules(txcss.RulesMap{
		"background": txcolor.NewColor(1, 2, 3),
		"color":      txcolor.NewColorAlpha(4, 5, 6, 0.5),
		"auto_color": true,
	}))
	autoStyle := StyleFromStyles(autoStyles)
	if !autoStyle.AutoColor {
		t.Errorf("AutoColor = false, want true")
	}
	if autoStyle.Foreground == nil || !autoStyle.Foreground.Auto || autoStyle.Foreground.A != 0.5 ||
		autoStyle.Foreground.R != 0 || autoStyle.Foreground.G != 0 || autoStyle.Foreground.B != 0 {
		t.Errorf("auto foreground = %#v", autoStyle.Foreground)
	}
}

func TestStyleDerived(t *testing.T) {
	style, err := ParseStyle("red on blue bold @click=x")
	if err != nil {
		t.Fatalf("ParseStyle error: %v", err)
	}
	withoutColor := style.WithoutColor()
	if withoutColor.Background != nil || withoutColor.Foreground != nil {
		t.Errorf("WithoutColor kept colors")
	}
	if withoutColor.Bold == nil || !*withoutColor.Bold || withoutColor.Meta["@click"] != "x" {
		t.Errorf("WithoutColor = %#v", withoutColor)
	}
	if withoutColor.AutoColor {
		t.Errorf("WithoutColor AutoColor should be false")
	}

	bgStyle := style.BackgroundStyle()
	if bgStyle.Background == nil || *bgStyle.Background != txcolor.NewColor(0, 0, 255) {
		t.Errorf("BackgroundStyle background = %#v", bgStyle.Background)
	}
	if bgStyle.Foreground != nil || bgStyle.Bold != nil || bgStyle.Meta["@click"] != "x" {
		t.Errorf("BackgroundStyle = %#v", bgStyle)
	}

	if style.HasTransparentForeground() {
		t.Errorf("HasTransparentForeground() = true")
	}
	if !(Style{}).HasTransparentForeground() {
		t.Errorf("null style HasTransparentForeground() = false")
	}
	if !(Style{Foreground: styleTestColor(txcolor.NewColorAlpha(1, 2, 3, 0))}).HasTransparentForeground() {
		t.Errorf("transparent foreground HasTransparentForeground() = false")
	}

	meta := style.MetaMap()
	if meta["@click"] != "x" {
		t.Errorf("MetaMap = %#v", meta)
	}
	meta["@click"] = "changed"
	if style.Meta["@click"] != "x" {
		t.Errorf("MetaMap did not return a copy")
	}
	if got := (Style{}).MetaMap(); len(got) != 0 {
		t.Errorf("empty MetaMap = %#v", got)
	}
}

func TestStyleHashEqual(t *testing.T) {
	a, _ := ParseStyle("bold red")
	b, _ := ParseStyle("red bold")
	c, _ := ParseStyle("bold blue")
	if !a.Equal(b) {
		t.Errorf("equal styles reported unequal")
	}
	if a.Hash() != b.Hash() {
		t.Errorf("equal styles have different hashes: %x != %x", a.Hash(), b.Hash())
	}
	if a.Equal(c) {
		t.Errorf("different styles reported equal")
	}
	if a.Equal(Style{AutoColor: true, Bold: a.Bold, Foreground: a.Foreground}) {
		t.Errorf("AutoColor difference not detected")
	}
	m1 := StyleFromMeta(map[string]any{"a": 1, "b": 2})
	m2 := StyleFromMeta(map[string]any{"b": 2, "a": 1})
	if !m1.Equal(m2) {
		t.Errorf("meta order should not matter for Equal")
	}
	if m1.Hash() != m2.Hash() {
		t.Errorf("meta order should not matter for Hash")
	}
}

func TestNewStyleOptions(t *testing.T) {
	style := NewStyle(
		WithStyleBackground(txcolor.NewColor(1, 2, 3)),
		WithStyleForeground(txcolor.NewColor(4, 5, 6)),
		WithStyleBold(true),
		WithStyleDim(false),
		WithStyleItalic(true),
		WithStyleUnderline(true),
		WithStyleUnderline2(true),
		WithStyleReverse(true),
		WithStyleStrike(true),
		WithStyleBlink(true),
		WithStyleLink("http://x"),
		WithStyleMeta(map[string]any{"@click": "x"}),
		WithStyleAutoColor(true),
	)
	if style.Background == nil || *style.Background != txcolor.NewColor(1, 2, 3) {
		t.Errorf("background = %#v", style.Background)
	}
	if style.Foreground == nil || *style.Foreground != txcolor.NewColor(4, 5, 6) {
		t.Errorf("foreground = %#v", style.Foreground)
	}
	if style.Bold == nil || !*style.Bold || style.Dim == nil || *style.Dim {
		t.Errorf("bold/dim = %v/%v", style.Bold, style.Dim)
	}
	if style.Link == nil || *style.Link != "http://x" {
		t.Errorf("link = %v", style.Link)
	}
	if !style.AutoColor || style.Meta["@click"] != "x" {
		t.Errorf("auto/meta = %v/%v", style.AutoColor, style.Meta)
	}
	// Nil options are ignored.
	if !NewStyle(nil, WithStyleBold(true)).Equal(Style{Bold: styleTestBool(true)}) {
		t.Errorf("NewStyle with nil option")
	}
}

// ---------------------------------------------------------------------------
// Selection
// ---------------------------------------------------------------------------

func TestSelectionExtract(t *testing.T) {
	tests := []struct {
		text      string
		selection txselection.Selection
		want      string
	}{
		{"Hello", txselection.SelectAll, "Hello"},
		{"Hello\nWorld", txselection.SelectAll, "Hello\nWorld"},
		{"Hello\nWorld", txselection.Selection{Start: &txgeom.Offset{X: 0, Y: 1}}, "World"},
		{"Hello\nWorld", txselection.Selection{End: &txgeom.Offset{X: 5, Y: 0}}, "Hello"},
		{"Foo", txselection.Selection{Start: &txgeom.Offset{X: 0, Y: 0}, End: &txgeom.Offset{X: 1, Y: 0}}, "F"},
		{"Foo", txselection.Selection{Start: &txgeom.Offset{X: 1, Y: 0}, End: &txgeom.Offset{X: 2, Y: 0}}, "o"},
		{"Foo", txselection.Selection{Start: &txgeom.Offset{X: 0, Y: 0}, End: &txgeom.Offset{X: 2, Y: 0}}, "Fo"},
		{"Foo", txselection.Selection{Start: &txgeom.Offset{X: 0, Y: 0}}, "Foo"},
		{"", txselection.SelectAll, ""},
		{"", txselection.Selection{Start: &txgeom.Offset{X: 0, Y: 0}}, ""},
		{"a\nb\nc", txselection.Selection{Start: &txgeom.Offset{X: 1, Y: 0}, End: &txgeom.Offset{X: 1, Y: 2}}, "\nb\nc"},
		{"a\nb\nc", txselection.Selection{Start: &txgeom.Offset{X: 0, Y: 1}, End: &txgeom.Offset{X: 1, Y: 1}}, "b"},
		{"héllo\nwörld", txselection.Selection{Start: &txgeom.Offset{X: 1, Y: 0}, End: &txgeom.Offset{X: 3, Y: 1}}, "éllo\nwör"},
		{"a\r\nb\rc", txselection.SelectAll, "a\nb\nc"},
	}
	for _, test := range tests {
		if got := test.selection.Extract(test.text); got != test.want {
			t.Errorf("Selection%v.Extract(%q) = %q, want %q", test.selection, test.text, got, test.want)
		}
	}
}

func TestSelectionGetSpan(t *testing.T) {
	tests := []struct {
		selection txselection.Selection
		y         int
		wantStart int
		wantEnd   int
		wantOK    bool
	}{
		{txselection.SelectAll, 0, 0, -1, true},
		{txselection.SelectAll, 5, 0, -1, true},
		{txselection.Selection{End: &txgeom.Offset{X: 5, Y: 0}}, 0, 0, 5, true},
		{txselection.Selection{End: &txgeom.Offset{X: 5, Y: 0}}, 1, 0, 0, false},
		{txselection.Selection{Start: &txgeom.Offset{X: 0, Y: 1}}, 0, 0, 0, false},
		{txselection.Selection{Start: &txgeom.Offset{X: 0, Y: 1}}, 1, 0, -1, true},
		{txselection.Selection{Start: &txgeom.Offset{X: 0, Y: 1}}, 2, 0, -1, true},
		{txselection.Selection{Start: &txgeom.Offset{X: 1, Y: 0}, End: &txgeom.Offset{X: 3, Y: 0}}, 0, 1, 3, true},
		{txselection.Selection{Start: &txgeom.Offset{X: 1, Y: 0}, End: &txgeom.Offset{X: 3, Y: 0}}, 1, 0, 0, false},
		{txselection.Selection{Start: &txgeom.Offset{X: 2, Y: 0}, End: &txgeom.Offset{X: 1, Y: 2}}, 0, 2, -1, true},
		{txselection.Selection{Start: &txgeom.Offset{X: 2, Y: 0}, End: &txgeom.Offset{X: 1, Y: 2}}, 1, 0, -1, true},
		{txselection.Selection{Start: &txgeom.Offset{X: 2, Y: 0}, End: &txgeom.Offset{X: 1, Y: 2}}, 2, 0, 1, true},
		{txselection.Selection{Start: &txgeom.Offset{X: 2, Y: 0}, End: &txgeom.Offset{X: 1, Y: 2}}, 3, 0, 0, false},
	}
	for _, test := range tests {
		start, end, ok := test.selection.GetSpan(test.y)
		if ok != test.wantOK || (ok && (start != test.wantStart || end != test.wantEnd)) {
			t.Errorf("Selection%v.GetSpan(%d) = (%d,%d,%v), want (%d,%d,%v)",
				test.selection, test.y, start, end, ok, test.wantStart, test.wantEnd, test.wantOK)
		}
	}
}

func TestSelectionFromOffsets(t *testing.T) {
	sel := txselection.SelectionFromOffsets(txgeom.Offset{X: 5, Y: 2}, txgeom.Offset{X: 1, Y: 1})
	if sel.Start == nil || sel.End == nil {
		t.Fatalf("SelectionFromOffsets returned nil offsets: %#v", sel)
	}
	if *sel.Start != (txgeom.Offset{X: 1, Y: 1}) || *sel.End != (txgeom.Offset{X: 5, Y: 2}) {
		t.Errorf("SelectionFromOffsets = %#v", sel)
	}
	same := txselection.SelectionFromOffsets(txgeom.Offset{X: 2, Y: 0}, txgeom.Offset{X: 2, Y: 0})
	if *same.Start != (txgeom.Offset{X: 2, Y: 0}) || *same.End != (txgeom.Offset{X: 2, Y: 0}) {
		t.Errorf("SelectionFromOffsets same = %#v", same)
	}
}

type selTestWidget struct {
	Region                      txgeom.Region
	ScrollOffset                txgeom.Offset
	IsAttached                  bool
	ContentRegion               txgeom.Region
	IsContainer                 bool
	AllowSelect                 bool
	IsScrollable                bool
	MaxScrollY                  int
	MaxScrollX                  int
	DisplayedAndVisibleChildren []any
	SelectionOrder              int
	CommonAncestor              any
}

func (w *selTestWidget) GetCommonAncestor(other any) any {
	if w.CommonAncestor != nil {
		return w.CommonAncestor
	}
	return w
}

func TestSelectStartPointerOffset(t *testing.T) {
	widget := &selTestWidget{
		Region:       txgeom.Region{X: 10, Y: 20, Width: 30, Height: 40},
		ScrollOffset: txgeom.Offset{X: 5, Y: 6},
		IsAttached:   true,
	}
	start := txselection.SelectStart{
		Container:                    widget,
		ContainerPointerDelta:        txgeom.Offset{X: 1, Y: 2},
		ContainerInitialOffset:       txgeom.Offset{X: 0, Y: 0},
		ContainerInitialScrollOffset: txgeom.Offset{X: 5, Y: 6},
	}
	if got := start.PointerStartOffset(); got != (txgeom.Offset{X: 11, Y: 22}) {
		t.Errorf("PointerStartOffset() = %v, want Offset(11,22)", got)
	}
}

func TestSelectStateBasics(t *testing.T) {
	widget := &selTestWidget{
		Region:        txgeom.Region{X: 10, Y: 20, Width: 30, Height: 40},
		ContentRegion: txgeom.Region{X: 10, Y: 20, Width: 30, Height: 40},
		ScrollOffset:  txgeom.Offset{X: 5, Y: 6},
		IsAttached:    true,
		AllowSelect:   true,
	}
	start := txselection.SelectStart{
		Container:                    widget,
		ContainerPointerDelta:        txgeom.Offset{X: 1, Y: 2},
		ContainerInitialScrollOffset: txgeom.Offset{X: 5, Y: 6},
	}
	state := txselection.SelectState{ScreenOffset: txgeom.Offset{X: 3, Y: 4}, Start: start}
	if !state.IsAttachedToDOM() {
		t.Errorf("IsAttachedToDOM() = false")
	}
	startOffset, endOffset := state.OrderedOffsets()
	if startOffset != (txgeom.Offset{X: 3, Y: 4}) || endOffset != (txgeom.Offset{X: 11, Y: 22}) {
		t.Errorf("OrderedOffsets() = (%v, %v)", startOffset, endOffset)
	}
	shape := state.SelectionBounds()
	wantRegions := []txgeom.Region{
		{X: 3, Y: 4, Width: 37, Height: 1},
		{X: 10, Y: 5, Width: 30, Height: 17},
		{X: 10, Y: 22, Width: 1, Height: 1},
	}
	if got := shape.Regions(); !reflect.DeepEqual(got, wantRegions) {
		t.Errorf("SelectionBounds().Regions() = %v, want %v", got, wantRegions)
	}

	// Detached container.
	detachedCopy := *widget
	detachedCopy.IsAttached = false
	state.Start.Container = &detachedCopy
	if state.IsAttachedToDOM() {
		t.Errorf("IsAttachedToDOM() = true for detached widget")
	}

	// Reverse ordered offsets.
	reverseStart := txselection.SelectStart{
		Container:                    widget,
		ContainerPointerDelta:        txgeom.Offset{X: 5, Y: 2},
		ContainerInitialScrollOffset: txgeom.Offset{X: 5, Y: 6},
	}
	reverseState := txselection.SelectState{ScreenOffset: txgeom.Offset{X: 25, Y: 60}, Start: reverseStart}
	startOffset, endOffset = reverseState.OrderedOffsets()
	if startOffset != (txgeom.Offset{X: 15, Y: 22}) || endOffset != (txgeom.Offset{X: 25, Y: 60}) {
		t.Errorf("reverse OrderedOffsets() = (%v, %v)", startOffset, endOffset)
	}
	wantReverse := []txgeom.Region{
		{X: 15, Y: 22, Width: 25, Height: 1},
		{X: 10, Y: 23, Width: 30, Height: 37},
		{X: 10, Y: 60, Width: 15, Height: 1},
	}
	if got := reverseState.SelectionBounds().Regions(); !reflect.DeepEqual(got, wantReverse) {
		t.Errorf("reverse SelectionBounds().Regions() = %v, want %v", got, wantReverse)
	}
}

func TestSelectStateContent(t *testing.T) {
	w1 := &selTestWidget{Region: txgeom.Region{X: 0, Y: 0, Width: 10, Height: 10}, IsAttached: true}
	w2 := &selTestWidget{Region: txgeom.Region{X: 0, Y: 10, Width: 10, Height: 10}, IsAttached: true}
	startContent := txgeom.Offset{X: 2, Y: 1}
	endContent := txgeom.Offset{X: 1, Y: 0}
	state := txselection.SelectState{
		ScreenOffset: txgeom.Offset{X: 3, Y: 4},
		Start: txselection.SelectStart{
			Container:     w1,
			ContentWidget: w1,
			ContentOffset: &startContent,
		},
		End: &txselection.SelectEnd{
			Container:     w2,
			ContentWidget: w2,
			ContentOffset: &endContent,
		},
	}
	first, second, ok := state.ContentOffsets()
	if !ok || first != (txgeom.Offset{X: 1, Y: 0}) || second != (txgeom.Offset{X: 2, Y: 1}) {
		t.Errorf("ContentOffsets() = (%v, %v, %v)", first, second, ok)
	}
	if state.IsSingleContentWidget() {
		t.Errorf("IsSingleContentWidget() = true for different widgets")
	}
	same := txselection.SelectState{
		Start: txselection.SelectStart{Container: w1, ContentWidget: w1, ContentOffset: &startContent},
		End:   &txselection.SelectEnd{Container: w1, ContentWidget: w1, ContentOffset: &endContent},
	}
	if !same.IsSingleContentWidget() {
		t.Errorf("IsSingleContentWidget() = false for same widget")
	}

	selections := map[any]txselection.Selection{}
	state.ApplyContentSelections(selections)
	// end offset (3,4) > start pointer (0,0): start -> w1 {start: 2,1}; end -> w2 {end: 1,0}.
	if len(selections) != 2 {
		t.Fatalf("ApplyContentSelections = %#v", selections)
	}
	if sel := selections[w1]; sel.Start == nil || *sel.Start != startContent || sel.End != nil {
		t.Errorf("w1 selection = %#v", sel)
	}
	if sel := selections[w2]; sel.Start != nil || sel.End == nil || *sel.End != endContent {
		t.Errorf("w2 selection = %#v", sel)
	}

	updated := state.UpdateEnd(txgeom.Offset{X: 9, Y: 9}, txselection.SelectEnd{Container: w2})
	if updated.ScreenOffset != (txgeom.Offset{X: 9, Y: 9}) || updated.End == nil || updated.End.Container != w2 {
		t.Errorf("UpdateEnd = %#v", updated)
	}
	if updated.Start.Container != w1 {
		t.Errorf("UpdateEnd changed start")
	}
}

func TestSelectStateWalkSelectedWidgets(t *testing.T) {
	// A simple screen-like container with two selectable children.
	child1 := &selTestWidget{
		Region:         txgeom.Region{X: 0, Y: 0, Width: 10, Height: 1},
		ContentRegion:  txgeom.Region{X: 0, Y: 0, Width: 10, Height: 1},
		AllowSelect:    true,
		SelectionOrder: 1,
	}
	child2 := &selTestWidget{
		Region:         txgeom.Region{X: 0, Y: 1, Width: 10, Height: 1},
		ContentRegion:  txgeom.Region{X: 0, Y: 1, Width: 10, Height: 1},
		AllowSelect:    true,
		SelectionOrder: 2,
	}
	child3 := &selTestWidget{
		Region:         txgeom.Region{X: 0, Y: 2, Width: 10, Height: 1},
		ContentRegion:  txgeom.Region{X: 0, Y: 2, Width: 10, Height: 1},
		AllowSelect:    true,
		SelectionOrder: 3,
	}
	container := &selTestWidget{
		Region:                      txgeom.Region{X: 0, Y: 0, Width: 10, Height: 3},
		ContentRegion:               txgeom.Region{X: 0, Y: 0, Width: 10, Height: 3},
		DisplayedAndVisibleChildren: []any{child1, child2, child3},
		IsAttached:                  true,
	}
	child1.CommonAncestor = container
	// Selection from child1 (0,0) to child2 (1,1): bounds cover rows 0 and 1.
	start := txselection.SelectStart{
		Container:     container,
		ContentWidget: child1,
		ContentOffset: &txgeom.Offset{X: 0, Y: 0},
	}
	end := &txselection.SelectEnd{
		Container:     container,
		ContentWidget: child2,
		ContentOffset: &txgeom.Offset{X: 1, Y: 1},
	}
	state := txselection.SelectState{ScreenOffset: txgeom.Offset{X: 1, Y: 1}, Start: start, End: end}
	selected := state.WalkSelectedWidgets()
	if len(selected) != 2 || selected[0] != child1 || selected[1] != child2 {
		t.Errorf("WalkSelectedWidgets() = %v, want [child1 child2]", selected)
	}
}

// ---------------------------------------------------------------------------
// Theme and ColorSystem
// ---------------------------------------------------------------------------

func styleTestCheckMapSubset(t *testing.T, name string, got, want map[string]string) {
	t.Helper()
	for key, wantValue := range want {
		if gotValue, ok := got[key]; !ok || gotValue != wantValue {
			t.Errorf("%s[%q] = %q (present=%v), want %q", name, key, gotValue, ok, wantValue)
		}
	}
}

func TestColorSystemShades(t *testing.T) {
	system, err := txdesign.NewColorSystem("#0178D4")
	if err != nil {
		t.Fatalf("NewColorSystem error: %v", err)
	}
	shades := system.Shades()
	if len(shades) != len(txdesign.ColorSystemColorNames)*7 {
		t.Fatalf("len(Shades()) = %d, want %d", len(shades), len(txdesign.ColorSystemColorNames)*7)
	}
	wantPrefix := []string{
		"primary-darken-3", "primary-darken-2", "primary-darken-1",
		"primary", "primary-lighten-1", "primary-lighten-2", "primary-lighten-3",
		"secondary-darken-3",
	}
	for i, want := range wantPrefix {
		if shades[i] != want {
			t.Errorf("Shades()[%d] = %q, want %q", i, shades[i], want)
		}
	}
	if got := shades[len(shades)-1]; got != "accent-lighten-3" {
		t.Errorf("last shade = %q", got)
	}
}

func TestColorSystemGenerateDark(t *testing.T) {
	system, err := txdesign.NewColorSystem("#0178D4", txdesign.WithColorSystemDark(true))
	if err != nil {
		t.Fatalf("NewColorSystem error: %v", err)
	}
	got := system.Generate()
	if len(got) != 168 {
		t.Errorf("len(Generate()) = %d, want 168", len(got))
	}
	want := map[string]string{
		"background":                    "#121212",
		"boost":                         "#FFFFFF0A",
		"border":                        "#0178D4",
		"foreground":                    "#EDEDED",
		"foreground-muted":              "#EDEDED99",
		"input-selection-background":    "#368AE966",
		"panel":                         "#242F38",
		"primary":                       "#0178D4",
		"primary-background-lighten-1":  "#45525D",
		"primary-darken-3":              "#004295",
		"primary-lighten-1":             "#368AE9",
		"screen-selection-background":   "#0178D47F",
		"scrollbar":                     "#003054",
		"secondary-background-darken-2": "#0F212F",
		"surface":                       "#1E1E1E",
		"text":                          "auto 87%",
	}
	styleTestCheckMapSubset(t, "dark", got, want)
	if _, ok := got["surface-active"]; !ok {
		t.Errorf("missing surface-active")
	}
	if _, ok := got["foreground-disabled"]; !ok {
		t.Errorf("missing foreground-disabled")
	}
}

func TestColorSystemGenerateFullTheme(t *testing.T) {
	system, err := txdesign.NewColorSystem("#0178D4",
		txdesign.WithColorSystemSecondary("#004578"),
		txdesign.WithColorSystemAccent("#ffa62b"),
		txdesign.WithColorSystemWarning("#ffa62b"),
		txdesign.WithColorSystemError("#ba3c5b"),
		txdesign.WithColorSystemSuccess("#4EBF71"),
		txdesign.WithColorSystemForeground("#e0e0e0"),
		txdesign.WithColorSystemDark(true),
	)
	if err != nil {
		t.Fatalf("NewColorSystem error: %v", err)
	}
	got := system.Generate()
	want := map[string]string{
		"background":                    "#121212",
		"boost":                         "#FFFFFF0A",
		"border":                        "#0178D4",
		"foreground":                    "#E0E0E0",
		"input-selection-background":    "#368AE966",
		"panel":                         "#242F38",
		"primary":                       "#0178D4",
		"primary-background-lighten-1":  "#45525D",
		"primary-darken-3":              "#004295",
		"primary-lighten-1":             "#368AE9",
		"screen-selection-background":   "#0178D47F",
		"scrollbar":                     "#003054",
		"secondary":                     "#004578",
		"secondary-background-darken-2": "#0F1921",
		"surface":                       "#1E1E1E",
		"text-error":                    "#D17E92",
		"text-primary":                  "#57A5E2",
		"text-secondary":                "#5684A5",
	}
	styleTestCheckMapSubset(t, "full", got, want)
}

func TestColorSystemGenerateLight(t *testing.T) {
	system, err := txdesign.NewColorSystem("#004578")
	if err != nil {
		t.Fatalf("NewColorSystem error: %v", err)
	}
	if system.Dark {
		t.Errorf("default Dark should be false")
	}
	got := system.Generate()
	want := map[string]string{
		"background":                    "#EFEFEF",
		"boost":                         "#00000000",
		"border":                        "#004578",
		"border-blurred":                "#EDEDED",
		"foreground":                    "#101010",
		"input-selection-background":    "#23568B66",
		"markdown-h6-color":             "#10101099",
		"panel":                         "#DCE3E8",
		"primary-background-lighten-1":  "#23568B",
		"primary-darken-1":              "#003465",
		"primary-lighten-2":             "#3B689F",
		"screen-selection-background":   "#0045787F",
		"scrollbar":                     "#829DB2",
		"secondary-background-darken-1": "#003465",
		"surface":                       "#F5F5F5",
		"text":                          "auto 87%",
		"text-primary":                  "#002D4F",
	}
	styleTestCheckMapSubset(t, "light", got, want)
}

func TestColorSystemGenerateVariables(t *testing.T) {
	system, err := txdesign.NewColorSystem("#0178D4",
		txdesign.WithColorSystemDark(true),
		txdesign.WithColorSystemVariables(map[string]string{
			"border":                       "#b4befe",
			"primary-background-lighten-1": "custom",
			"input-selection-background":   "#9399b2 30%",
		}),
	)
	if err != nil {
		t.Fatalf("NewColorSystem error: %v", err)
	}
	got := system.Generate()
	want := map[string]string{
		"border":                       "#b4befe",
		"input-selection-background":   "#9399b2 30%",
		"primary":                      "#0178D4",
		"primary-background-lighten-1": "custom",
		"primary-lighten-1":            "#368AE9",
	}
	styleTestCheckMapSubset(t, "variables", got, want)
	if got["border"] != system.GetOrDefault("border", "fallback") {
		t.Errorf("GetOrDefault failed")
	}
	if got := system.GetOrDefault("missing", "fallback"); got != "fallback" {
		t.Errorf("GetOrDefault(missing) = %q", got)
	}
}

func TestColorSystemGenerateANSI(t *testing.T) {
	theme := BuiltinThemes["ansi-dark"]
	system, err := theme.ToColorSystem()
	if err != nil {
		t.Fatalf("ToColorSystem error: %v", err)
	}
	got := system.Generate()
	if len(got) != 168 {
		t.Errorf("len(Generate()) = %d, want 168", len(got))
	}
	want := map[string]string{
		"ansi-background":             "ansi_black",
		"background":                  "ansi_default",
		"block-cursor-background":     "ansi_white",
		"boost":                       "transparent",
		"border":                      "ansi_magenta",
		"foreground":                  "ansi_default",
		"panel":                       "transparent",
		"primary":                     "ansi_blue",
		"primary-background":          "ansi_default",
		"primary-lighten-1":           "ansi_blue",
		"screen-selection-background": "ansi_bright_blue",
		"scrollbar":                   "ansi_blue",
		"surface":                     "transparent",
		"surface-actrive":             "transparent",
		"text":                        "ansi_default",
	}
	styleTestCheckMapSubset(t, "ansi", got, want)
	if _, ok := got["background-muted"]; !ok {
		t.Errorf("missing background-muted")
	}
	if _, ok := got["foreground-disabled"]; ok {
		t.Errorf("ANSI generation should not include foreground-disabled")
	}
}

func TestColorSystemInvalidPrimary(t *testing.T) {
	if _, err := txdesign.NewColorSystem("not-a-color"); err == nil {
		t.Errorf("NewColorSystem(invalid) expected error")
	}
	if _, err := txdesign.NewColorSystem("#fff", txdesign.WithColorSystemSecondary("bogus")); err == nil {
		t.Errorf("NewColorSystem(invalid secondary) expected error")
	}
}

func TestThemeDefaultsAndBuiltins(t *testing.T) {
	theme := NewTheme("custom", "#123456")
	if !theme.Dark || theme.LuminositySpread != 0.15 || theme.TextAlpha != 0.95 || theme.ANSI {
		t.Errorf("NewTheme defaults = %+v", theme)
	}
	if theme.Variables == nil || len(theme.Variables) != 0 {
		t.Errorf("NewTheme variables = %#v", theme.Variables)
	}
	if len(BuiltinThemes) != len(BuiltinThemeNames) || len(BuiltinThemeNames) != 21 {
		t.Fatalf("builtin themes = %d/%d", len(BuiltinThemes), len(BuiltinThemeNames))
	}
	for _, name := range BuiltinThemeNames {
		theme, ok := BuiltinThemes[name]
		if !ok {
			t.Errorf("BuiltinThemes missing %q", name)
			continue
		}
		if theme.Name != name {
			t.Errorf("BuiltinThemes[%q].Name = %q", name, theme.Name)
		}
	}

	light := BuiltinThemes["textual-light"]
	if light.Dark {
		t.Errorf("textual-light should not be dark")
	}
	if light.Background != "#E0E0E0" || light.Surface != "#D8D8D8" || light.Panel != "#D0D0D0" {
		t.Errorf("textual-light colors = %+v", light)
	}
	if light.Variables["footer-key-foreground"] != "#0178D4" {
		t.Errorf("textual-light variables = %#v", light.Variables)
	}
	if !BuiltinThemes["ansi-dark"].ANSI || BuiltinThemes["ansi-light"].Dark {
		t.Errorf("ansi theme flags incorrect")
	}
	if BuiltinThemes["nord"].Variables["input-selection-background"] != "#81a1c1 35%" {
		t.Errorf("nord variables = %#v", BuiltinThemes["nord"].Variables)
	}
	if BuiltinThemes["atom-one-dark"].Boost != "" {
		t.Errorf("atom-one-dark boost = %q", BuiltinThemes["atom-one-dark"].Boost)
	}
}

func TestThemeToColorSystem(t *testing.T) {
	tests := []struct {
		name string
		want map[string]string
	}{
		{
			"textual-dark",
			map[string]string{
				"background":                 "#121212",
				"block-cursor-background":    "#0178D4",
				"border":                     "#0178D4",
				"border-blurred":             "#191919",
				"button-color-foreground":    "auto 87%",
				"footer-key-foreground":      "#FFA62B",
				"input-selection-background": "#368AE966",
				"panel":                      "#242F38",
				"primary":                    "#0178D4",
				"surface":                    "#1E1E1E",
			},
		},
		{
			"textual-light",
			map[string]string{
				"background":                 "#E0E0E0",
				"block-cursor-background":    "#004578",
				"border":                     "#004578",
				"border-blurred":             "#D0D1D0",
				"button-color-foreground":    "auto 87%",
				"footer-key-foreground":      "#0178D4",
				"input-selection-background": "#23568B66",
				"panel":                      "#D0D0D0",
				"primary":                    "#004578",
				"surface":                    "#D8D8D8",
			},
		},
		{
			"nord",
			map[string]string{
				"background":                 "#2E3440",
				"block-cursor-background":    "#88C0D0",
				"border":                     "#88C0D0",
				"border-blurred":             "#353C4C",
				"button-color-foreground":    "#2E3440",
				"footer-key-foreground":      "#88C0D0",
				"input-selection-background": "#81a1c1 35%",
				"panel":                      "#434C5E",
				"primary":                    "#88C0D0",
				"surface":                    "#3B4252",
			},
		},
		{
			"ansi-dark",
			map[string]string{
				"background":                 "ansi_default",
				"block-cursor-background":    "ansi_white",
				"border":                     "ansi_magenta",
				"border-blurred":             "ansi_black",
				"button-color-foreground":    "ansi_default",
				"footer-key-foreground":      "ansi_magenta",
				"input-selection-background": "ansi_bright_blue",
				"panel":                      "transparent",
				"primary":                    "ansi_blue",
				"surface":                    "transparent",
			},
		},
	}
	for _, test := range tests {
		system, err := BuiltinThemes[test.name].ToColorSystem()
		if err != nil {
			t.Errorf("%s.ToColorSystem() error: %v", test.name, err)
			continue
		}
		got := system.Generate()
		if len(got) != 168 {
			t.Errorf("%s len(Generate()) = %d, want 168", test.name, len(got))
		}
		styleTestCheckMapSubset(t, test.name, got, test.want)
	}
}

func TestShowDesign(t *testing.T) {
	light, err := txdesign.NewColorSystem("#004578")
	if err != nil {
		t.Fatalf("NewColorSystem error: %v", err)
	}
	dark, err := txdesign.NewColorSystem("#0178D4", txdesign.WithColorSystemDark(true))
	if err != nil {
		t.Fatalf("NewColorSystem error: %v", err)
	}
	table := txdesign.ShowDesign(light, dark)
	if table == nil {
		t.Fatalf("ShowDesign returned nil")
	}
	if len(table.Columns) != 2 {
		t.Errorf("ShowDesign columns = %d, want 2", len(table.Columns))
	}
	if len(table.Rows) != 1 {
		t.Errorf("ShowDesign rows = %d, want 1", len(table.Rows))
	}
}

// ---------------------------------------------------------------------------
// Color constants and ANSI themes
// ---------------------------------------------------------------------------

func TestColorConstantsPort(t *testing.T) {
	if len(txcolor.ANSIColors) != 16 {
		t.Errorf("len(ANSIColors) = %d", len(txcolor.ANSIColors))
	}
	if txcolor.ANSIColors[0] != "black" || txcolor.ANSIColors[15] != "bright_white" {
		t.Errorf("ANSIColors = %v", txcolor.ANSIColors)
	}
	tests := []struct {
		name string
		want []int
	}{
		{"transparent", []int{0, 0, 0, 0}},
		{"ansi_black", []int{0, 0, 0}},
		{"ansi_red", []int{128, 0, 0}},
		{"ansi_bright_white", []int{255, 255, 255}},
		{"black", []int{0, 0, 0}},
		{"red", []int{255, 0, 0}},
		{"rebeccapurple", []int{102, 51, 153}},
		{"orange", []int{255, 165, 0}},
	}
	for _, test := range tests {
		got, ok := txcolor.ColorNameToRGB[test.name]
		if !ok {
			t.Errorf("ColorNameToRGB missing %q", test.name)
			continue
		}
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("ColorNameToRGB[%q] = %v, want %v", test.name, got, test.want)
		}
	}
	if len(txcolor.ColorNameToRGB) != len(txcolor.ColorNameTable) {
		t.Errorf("len(ColorNameToRGB) = %d, want %d", len(txcolor.ColorNameToRGB), len(txcolor.ColorNameTable))
	}
}

func TestANSIThemes(t *testing.T) {
	if txansi.DefaultTerminalTheme != txansi.Monokai {
		t.Errorf("DefaultTerminalTheme is not Monokai")
	}
	if txansi.Monokai.BackgroundColor != txansi.RGB(12, 12, 12) {
		t.Errorf("Monokai background = %v", txansi.Monokai.BackgroundColor)
	}
	if txansi.Monokai.ForegroundColor != txansi.RGB(217, 217, 217) {
		t.Errorf("Monokai foreground = %v", txansi.Monokai.ForegroundColor)
	}
	if len(txansi.Monokai.AnsiColors) != 16 {
		t.Errorf("Monokai ansi colors = %d", len(txansi.Monokai.AnsiColors))
	}
	if txansi.Monokai.AnsiColors[0] != txansi.RGB(26, 26, 26) || txansi.Monokai.AnsiColors[8] != txansi.RGB(98, 94, 76) || txansi.Monokai.AnsiColors[9] != txansi.RGB(244, 0, 95) {
		t.Errorf("Monokai ansi colors = %v", txansi.Monokai.AnsiColors)
	}
	if txansi.Alabaster.BackgroundColor != txansi.RGB(247, 247, 247) || txansi.Alabaster.ForegroundColor != txansi.RGB(0, 0, 0) {
		t.Errorf("Alabaster = %v/%v", txansi.Alabaster.BackgroundColor, txansi.Alabaster.ForegroundColor)
	}
	if len(txansi.Alabaster.AnsiColors) != 16 {
		t.Errorf("Alabaster ansi colors = %d", len(txansi.Alabaster.AnsiColors))
	}
	if txansi.Alabaster.AnsiColors[1] != txansi.RGB(170, 55, 49) || txansi.Alabaster.AnsiColors[15] != txansi.RGB(247, 247, 247) {
		t.Errorf("Alabaster ansi colors = %v", txansi.Alabaster.AnsiColors)
	}
}

// ---------------------------------------------------------------------------
// Highlight
// ---------------------------------------------------------------------------

func styleTestCheckSpans(t *testing.T, name string, content *Content, want []Span) {
	t.Helper()
	got := content.Spans()
	if len(got) != len(want) {
		t.Errorf("%s spans = %v, want %v", name, got, want)
		return
	}
	for i := range want {
		if got[i].Start != want[i].Start || got[i].End != want[i].End || got[i].Style != want[i].Style {
			t.Errorf("%s span[%d] = %+v, want %+v", name, i, got[i], want[i])
		}
	}
}

func TestHighlight(t *testing.T) {
	content := Highlight("import this", WithHighlightLanguage("python"))
	if content.Plain() != "import this" {
		t.Errorf("plain = %q", content.Plain())
	}
	styleTestCheckSpans(t, "python import", content, []Span{
		{Start: 0, End: 11, Style: "$text"},
		{Start: 0, End: 6, Style: "$text-error"},
		{Start: 7, End: 11, Style: "$text-primary"},
	})

	content = Highlight("def foo(x):\n    return 1", WithHighlightLanguage("python"))
	styleTestCheckSpans(t, "python def", content, []Span{
		{Start: 0, End: 24, Style: "$text"},
		{Start: 0, End: 3, Style: "$text-accent"},
		{Start: 4, End: 7, Style: "$text-warning underline"},
		{Start: 8, End: 9, Style: "$text-primary"},
		{Start: 16, End: 22, Style: "$text-accent"},
		{Start: 23, End: 24, Style: "$text-warning"},
	})

	content = Highlight("# hi\ndef f():\n    pass", WithHighlightLanguage("python"))
	styleTestCheckSpans(t, "python comment", content, []Span{
		{Start: 0, End: 22, Style: "$text"},
		{Start: 0, End: 4, Style: "$text 60%"},
		{Start: 5, End: 8, Style: "$text-accent"},
		{Start: 9, End: 10, Style: "$text-warning underline"},
		{Start: 18, End: 22, Style: "$text-accent"},
	})

	content = Highlight(`{"a": 1, "b": [true, null]}`, WithHighlightLanguage("json"))
	styleTestCheckSpans(t, "json", content, []Span{
		{Start: 0, End: 27, Style: "$text"},
		{Start: 1, End: 4, Style: "$text-primary bold"},
		{Start: 6, End: 7, Style: "$text-warning"},
		{Start: 9, End: 12, Style: "$text-primary bold"},
		{Start: 15, End: 19, Style: "bold $text-success 80%"},
		{Start: 21, End: 25, Style: "bold $text-success 80%"},
	})

	content = Highlight("hello", WithHighlightLanguage("nope"))
	styleTestCheckSpans(t, "unknown language", content, []Span{
		{Start: 0, End: 5, Style: "$text"},
	})

	content = Highlight("", WithHighlightLanguage("python"))
	if len(content.Spans()) != 0 || content.Plain() != "" {
		t.Errorf("empty highlight = %+v", content.Spans())
	}

	dark := Highlight("import this", WithHighlightLanguage("python"), WithHighlightTheme(ANSIDarkHighlightTheme))
	styleTestCheckSpans(t, "ansi dark", dark, []Span{
		{Start: 0, End: 11, Style: "$text"},
		{Start: 0, End: 6, Style: "ansi_magenta"},
		{Start: 7, End: 11, Style: "ansi_default"},
	})

	light := Highlight("import this", WithHighlightLanguage("python"), WithHighlightTheme(ANSILightHighlightTheme))
	styleTestCheckSpans(t, "ansi light", light, []Span{
		{Start: 0, End: 11, Style: "$text"},
		{Start: 0, End: 6, Style: "ansi_magenta"},
		{Start: 7, End: 11, Style: "ansi_default"},
	})

	// Language guessed from path.
	guessed := Highlight("import this", WithHighlightPath("foo.py"))
	styleTestCheckSpans(t, "guessed python", guessed, []Span{
		{Start: 0, End: 11, Style: "$text"},
		{Start: 0, End: 6, Style: "$text-error"},
		{Start: 7, End: 11, Style: "$text-primary"},
	})
}

func TestGuessLanguage(t *testing.T) {
	tests := []struct {
		code string
		path string
		want string
	}{
		{"", "", "default"},
		{"# Don't matter", "foo.tcss", "scss"},
		{"import this", "foo.py", "python"},
		{"<xml>", "foo.xml", "xml"},
		{"{}", "data.json", "json"},
		{"#! python", "", "python"},
		{"", "foo.py", "python"},
		{"", "foo.unknown", "default"},
		{"package main\nfunc main() {}", "", "go"},
	}
	for _, test := range tests {
		if got := GuessLanguage(test.code, test.path); got != test.want {
			t.Errorf("GuessLanguage(%q, %q) = %q, want %q", test.code, test.path, got, test.want)
		}
	}
	if got := GuessLanguage(""); got != "default" {
		t.Errorf("GuessLanguage without path = %q", got)
	}
}

func TestHighlightThemeStyles(t *testing.T) {
	if len(DefaultHighlightTheme.Styles) != 30 {
		t.Errorf("DefaultHighlightTheme styles = %d, want 30", len(DefaultHighlightTheme.Styles))
	}
	// Token.Literal.String is the same key as Token.String in Pygments, so the
	// later entry ("$text-success") wins.
	if got := DefaultHighlightTheme.Styles[HighlightTokenLiteralString]; got != "$text-success" {
		t.Errorf("Literal.String style = %q", got)
	}
	if got := DefaultHighlightTheme.Styles[HighlightTokenLiteralNumber]; got != "$text-warning" {
		t.Errorf("Literal.Number style = %q", got)
	}
	if got := ANSIDarkHighlightTheme.Styles[HighlightTokenNameAttribute]; got != "ansi_yelllow" {
		t.Errorf("ANSI dark Name.Attribute = %q (upstream typo should be preserved)", got)
	}
	if got := ANSILightHighlightTheme.Styles[HighlightTokenError]; got != "ans_red" {
		t.Errorf("ANSI light Error = %q (upstream typo should be preserved)", got)
	}
	if style, ok := DefaultHighlightTheme.StyleFor("Literal.Number.Integer"); !ok || style != "$text-warning" {
		t.Errorf("StyleFor(Literal.Number.Integer) = (%q, %v)", style, ok)
	}
	if style, ok := DefaultHighlightTheme.StyleFor("Whitespace"); ok {
		t.Errorf("StyleFor(Whitespace) = %q, want no style", style)
	}
	if style, ok := DefaultHighlightTheme.StyleFor("Text"); ok {
		t.Errorf("StyleFor(Text) = %q, want no style", style)
	}
	if parent, ok := HighlightTokenKeywordNamespace.Parent(); !ok || parent != HighlightTokenKeyword {
		t.Errorf("Parent(Keyword.Namespace) = (%q, %v)", parent, ok)
	}
	if _, ok := (TokenType("")).Parent(); ok {
		t.Errorf("root token should have no parent")
	}
}

type themeProviderTestApp struct {
	Themes       map[string]*Theme
	Theme        string
	SetThemeArgs []string
}

func (a *themeProviderTestApp) AvailableThemes() map[string]*Theme {
	return a.Themes
}

func (a *themeProviderTestApp) SetTheme(name string) {
	a.Theme = name
	a.SetThemeArgs = append(a.SetThemeArgs, name)
}

func TestThemeProviderCommands(t *testing.T) {
	app := &themeProviderTestApp{Themes: map[string]*Theme{
		"zeta":  {Name: "zeta"},
		"alpha": {Name: "alpha"},
		"mid":   {Name: "mid"},
	}}
	provider := NewThemeProvider(app)
	commands := provider.Commands()
	if len(commands) != 3 {
		t.Fatalf("expected 3 commands, got %d", len(commands))
	}
	want := []string{"alpha", "mid", "zeta"}
	for i, name := range want {
		if commands[i].Name != name {
			t.Errorf("command %d: want %q, got %q", i, name, commands[i].Name)
		}
	}
	commands[1].Callback()
	if app.Theme != "mid" {
		t.Errorf("expected theme %q, got %q", "mid", app.Theme)
	}
	if len(app.SetThemeArgs) != 1 || app.SetThemeArgs[0] != "mid" {
		t.Errorf("unexpected SetTheme args %v", app.SetThemeArgs)
	}
}

func TestThemeProviderDiscoverAndSearch(t *testing.T) {
	app := &themeProviderTestApp{Themes: map[string]*Theme{
		"dracula":       {Name: "dracula"},
		"nord":          {Name: "nord"},
		"textual-dark":  {Name: "textual-dark"},
		"textual-light": {Name: "textual-light"},
		"tokyo-night":   {Name: "tokyo-night"},
		"gruvbox":       {Name: "gruvbox"},
	}}
	provider := NewThemeProvider(app)

	discovered := provider.Discover()
	if len(discovered) != 6 {
		t.Fatalf("expected 6 discovery hits, got %d", len(discovered))
	}
	if discovered[0].Display != "dracula" {
		t.Errorf("unexpected first discovery hit %q", discovered[0].Display)
	}
	discovered[2].Command()
	if app.Theme != "nord" {
		t.Errorf("expected discovery command to set nord, got %q", app.Theme)
	}

	hits := provider.Search("text")
	if len(hits) != 2 {
		t.Fatalf("expected 2 hits for 'text', got %d", len(hits))
	}
	for _, hit := range hits {
		if hit.Score <= 0 {
			t.Errorf("expected positive score, got %v", hit.Score)
		}
		if hit.MatchDisplay == nil {
			t.Errorf("expected non-nil match display")
		}
	}
	if hits[0].MatchDisplay.Plain() != "textual-dark" || hits[1].MatchDisplay.Plain() != "textual-light" {
		t.Errorf("unexpected hit displays %q, %q", hits[0].MatchDisplay.Plain(), hits[1].MatchDisplay.Plain())
	}
	hits[0].Command()
	if app.Theme != "textual-dark" {
		t.Errorf("expected search command to set textual-dark, got %q", app.Theme)
	}

	if none := provider.Search("zzzzzz"); len(none) != 0 {
		t.Errorf("expected no hits, got %d", len(none))
	}

	var nilProvider *ThemeProvider
	if got := nilProvider.Commands(); got != nil {
		t.Errorf("expected nil commands from nil provider, got %v", got)
	}
	if got := nilProvider.Discover(); got != nil {
		t.Errorf("expected nil discovery from nil provider, got %v", got)
	}
	if got := nilProvider.Search("x"); got != nil {
		t.Errorf("expected nil search from nil provider, got %v", got)
	}
}

func TestThemeProviderOptionsAndSetThemeField(t *testing.T) {
	style := NewStyle(WithStyleBold(true))
	provider := NewThemeProvider(nil, WithThemeProviderMatchStyle(style))
	if provider.MatchStyle == nil || provider.MatchStyle.Bold == nil || !*provider.MatchStyle.Bold {
		t.Errorf("expected match style bold")
	}
	if matcher := provider.Matcher("x", true); matcher == nil {
		t.Errorf("expected matcher")
	}

	app := &struct {
		Theme string
	}{}
	themeProviderSetTheme(app, "nord")
	if app.Theme != "nord" {
		t.Errorf("expected field theme to be set, got %q", app.Theme)
	}
}

type themeProviderFieldApp struct {
	AvailableThemes []Theme
}

type themeProviderErrorSetterApp struct {
	Set string
}

func (a *themeProviderErrorSetterApp) SetTheme(name string) error {
	a.Set = name
	return nil
}

func TestThemeProviderReflectionFallbacks(t *testing.T) {
	app := &themeProviderFieldApp{AvailableThemes: []Theme{{Name: "b"}, {Name: "a"}}}
	provider := NewThemeProvider(app)
	commands := provider.Commands()
	if len(commands) != 2 || commands[0].Name != "a" || commands[1].Name != "b" {
		t.Fatalf("unexpected commands from field app: %+v", commands)
	}
	appPtr := &struct{ AvailableThemes []*Theme }{AvailableThemes: []*Theme{{Name: "x"}}}
	if themes := themeProviderAvailableThemes(appPtr); len(themes) != 1 || themes[0].Name != "x" {
		t.Errorf("unexpected themes from slice field: %+v", themes)
	}
	if themes := themeProviderAvailableThemes(&struct{ AvailableThemes []Theme }{AvailableThemes: []Theme{{Name: "y"}}}); len(themes) != 1 || themes[0].Name != "y" {
		t.Errorf("unexpected themes from value slice field: %+v", themes)
	}

	setter := &themeProviderErrorSetterApp{}
	themeProviderSetTheme(setter, "dracula")
	if setter.Set != "dracula" {
		t.Errorf("expected error setter app to receive dracula, got %q", setter.Set)
	}

	// A SetTheme method with an incompatible signature falls back to a field.
	fieldSetter := &struct {
		Theme    string
		SetTheme int
	}{}
	themeProviderSetTheme(fieldSetter, "nord")
	if fieldSetter.Theme != "nord" {
		t.Errorf("expected field fallback to set nord, got %q", fieldSetter.Theme)
	}

	// Pointer themes via reflection.
	themes, ok := txselection.SelectionField(&struct{ Themes map[string]*Theme }{Themes: map[string]*Theme{"v": {Name: "v"}}}, "Themes")
	if !ok || !themes.IsValid() {
		t.Fatalf("expected Themes field")
	}
	if converted := themeProviderThemeFromValue(reflect.ValueOf(&Theme{Name: "direct"})); converted == nil || converted.Name != "direct" {
		t.Errorf("expected pointer theme conversion, got %+v", converted)
	}
	if converted := themeProviderThemeFromValue(reflect.ValueOf(Theme{Name: "value"})); converted == nil || converted.Name != "value" {
		t.Errorf("expected value theme conversion, got %+v", converted)
	}
	if converted := themeProviderThemeFromValue(reflect.ValueOf((*Theme)(nil))); converted != nil {
		t.Errorf("expected nil theme conversion, got %+v", converted)
	}
}

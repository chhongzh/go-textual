package textual

import (
	txcss "github.com/chhongzh/go-textualize/css"
)

import (
	txcolor "github.com/chhongzh/go-textualize/color"
)

import (
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// style.go is a faithful Go port of textual/style.py.
//
// Style contains all the information needed to generate styled terminal
// output. It mirrors Python's frozen dataclass Style: colors and attributes
// are optional (nil means "not set"), styles may be added together to combine
// their attributes, and a Style converts to a rich.Style for rendering.
//
// Python stores meta data as pickled bytes (`_meta: bytes | None`); Go stores
// it directly as a map[string]any (`Meta`). Like Python, a nil map means "no
// meta" while a non-nil empty map is still considered meta data.

import (
	"fmt"
	"hash/fnv"
	"reflect"
	"sort"
	"strconv"
	"strings"

	rich "github.com/chhongzh/go-rich"
)

// Style represents a style in the visual interface (color and other
// attributes).
//
// Styles may be added together, which combines their style attributes. The
// zero value is the null style (see NullStyle).
//
// Optional fields use pointers: a nil *Color or *bool means the attribute was
// not set (Python's None), while a non-nil pointer to false means the
// attribute was explicitly turned off ("not bold").
type Style struct {
	// Background is the background color, or nil if not set.
	Background *txcolor.Color
	// Foreground is the foreground (text) color, or nil if not set.
	Foreground *txcolor.Color
	// Bold enables bold text.
	Bold *bool
	// Dim enables dim text.
	Dim *bool
	// Italic enables italic text.
	Italic *bool
	// Underline enables underlined text.
	Underline *bool
	// Underline2 enables doubly underlined text.
	Underline2 *bool
	// Reverse enables reverse video.
	Reverse *bool
	// Strike enables strikethrough text.
	Strike *bool
	// Blink enables blinking text.
	Blink *bool
	// Link is the hyperlink URL, or nil if not set.
	Link *string
	// Meta is meta data attached to the style (Python's pickled `_meta`).
	Meta map[string]any
	// AutoColor is true if the foreground is an automatic (contrast) color.
	AutoColor bool
}

// NullStyle is the null style: no color and no attributes
// (Python's NULL_STYLE).
var NullStyle = Style{}

// ---------------------------------------------------------------------------
// Construction
// ---------------------------------------------------------------------------

// StyleOption configures a Style created with NewStyle.
type StyleOption func(*Style)

// WithStyleBackground sets the background color.
func WithStyleBackground(color txcolor.Color) StyleOption {
	return func(style *Style) {
		c := color
		style.Background = &c
	}
}

// WithStyleBackgroundPtr sets the background color from an optional color.
func WithStyleBackgroundPtr(color *txcolor.Color) StyleOption {
	return func(style *Style) {
		if color == nil {
			style.Background = nil
			return
		}
		c := *color
		style.Background = &c
	}
}

// WithStyleForeground sets the foreground color.
func WithStyleForeground(color txcolor.Color) StyleOption {
	return func(style *Style) {
		c := color
		style.Foreground = &c
	}
}

// WithStyleForegroundPtr sets the foreground color from an optional color.
func WithStyleForegroundPtr(color *txcolor.Color) StyleOption {
	return func(style *Style) {
		if color == nil {
			style.Foreground = nil
			return
		}
		c := *color
		style.Foreground = &c
	}
}

// WithStyleBold sets the bold attribute.
func WithStyleBold(bold bool) StyleOption {
	return func(style *Style) { style.Bold = &bold }
}

// WithStyleDim sets the dim attribute.
func WithStyleDim(dim bool) StyleOption {
	return func(style *Style) { style.Dim = &dim }
}

// WithStyleItalic sets the italic attribute.
func WithStyleItalic(italic bool) StyleOption {
	return func(style *Style) { style.Italic = &italic }
}

// WithStyleUnderline sets the underline attribute.
func WithStyleUnderline(underline bool) StyleOption {
	return func(style *Style) { style.Underline = &underline }
}

// WithStyleUnderline2 sets the underline2 attribute.
func WithStyleUnderline2(underline2 bool) StyleOption {
	return func(style *Style) { style.Underline2 = &underline2 }
}

// WithStyleReverse sets the reverse attribute.
func WithStyleReverse(reverse bool) StyleOption {
	return func(style *Style) { style.Reverse = &reverse }
}

// WithStyleStrike sets the strike attribute.
func WithStyleStrike(strike bool) StyleOption {
	return func(style *Style) { style.Strike = &strike }
}

// WithStyleBlink sets the blink attribute.
func WithStyleBlink(blink bool) StyleOption {
	return func(style *Style) { style.Blink = &blink }
}

// WithStyleLink sets the hyperlink URL.
func WithStyleLink(link string) StyleOption {
	return func(style *Style) { style.Link = &link }
}

// WithStyleMeta sets the meta data. The map is copied.
func WithStyleMeta(meta map[string]any) StyleOption {
	return func(style *Style) { style.Meta = styleCloneMeta(meta) }
}

// WithStyleAutoColor sets the automatic color flag.
func WithStyleAutoColor(autoColor bool) StyleOption {
	return func(style *Style) { style.AutoColor = autoColor }
}

// NewStyle creates a Style from options. With no options the result is the
// null style.
func NewStyle(options ...StyleOption) Style {
	var style Style
	for _, option := range options {
		if option != nil {
			option(&style)
		}
	}
	return style
}

// StyleFromMeta creates a visual Style containing meta information
// (Python's Style.from_meta).
func StyleFromMeta(meta map[string]any) Style {
	return Style{Meta: styleCloneMeta(meta)}
}

// StyleFromRichStyle builds a Style from a Rich Style (Python's
// Style.from_rich_style). theme is an optional terminal theme used when
// converting ANSI colors to RGB; pass nil to use Rich's default theme.
func StyleFromRichStyle(richStyle rich.Style, theme ...*rich.TerminalTheme) Style {
	var terminalTheme *rich.TerminalTheme
	if len(theme) > 0 {
		terminalTheme = theme[0]
	}
	style := Style{
		Foreground: styleColorFromRich(richStyle.Color, terminalTheme, true),
		Bold:       styleCloneBool(richStyle.Bold),
		Dim:        styleCloneBool(richStyle.Dim),
		Italic:     styleCloneBool(richStyle.Italic),
		Underline:  styleCloneBool(richStyle.Underline),
		Underline2: styleCloneBool(richStyle.Underline2),
		Reverse:    styleCloneBool(richStyle.Reverse),
		Strike:     styleCloneBool(richStyle.Strike),
		Blink:      styleCloneBool(richStyle.Blink),
		Link:       styleCloneString(richStyle.Link),
		Meta:       styleCloneMeta(richStyle.Meta),
	}
	if richStyle.Bgcolor != nil {
		style.Background = styleColorFromRich(richStyle.Bgcolor, terminalTheme, false)
	}
	return style
}

// StyleFromStyles creates a Style from a Textual styles object (Python's
// Style.from_styles).
func StyleFromStyles(styles *txcss.StylesBase) Style {
	if styles == nil {
		return NullStyle
	}
	textStyle := styles.TextStyle()
	foreground := styles.Color()
	if styles.AutoColor() {
		foreground = txcolor.Color{R: 0, G: 0, B: 0, A: foreground.A, Auto: true}
	}
	background := styles.Background()
	return Style{
		Background: &background,
		Foreground: &foreground,
		Bold:       styleCloneBool(textStyle.Bold),
		Dim:        styleCloneBool(textStyle.Dim),
		Italic:     styleCloneBool(textStyle.Italic),
		Underline:  styleCloneBool(textStyle.Underline),
		Underline2: styleCloneBool(textStyle.Underline2),
		Reverse:    styleCloneBool(textStyle.Reverse),
		Strike:     styleCloneBool(textStyle.Strike),
		Blink:      styleCloneBool(textStyle.Blink),
		AutoColor:  styles.AutoColor(),
	}
}

// ---------------------------------------------------------------------------
// Parsing
// ---------------------------------------------------------------------------

// ParseStyle parses a style from text (Python's Style.parse).
//
// variables is an optional mapping of CSS variables. If omitted, the parse
// uses the active app's stylesheet variables when available, otherwise no
// variables.
func ParseStyle(textStyle string, variables ...map[string]string) (Style, error) {
	var vars map[string]string
	if len(variables) > 0 {
		vars = variables[0]
	}
	return parseStyle(textStyle, vars)
}

// Parse parses a style from text (Python's Style.parse classmethod).
func (Style) Parse(textStyle string, variables ...map[string]string) (Style, error) {
	return ParseStyle(textStyle, variables...)
}

// NormalizeMarkupTag produces a normalized form of a style, used to match
// closing tags with opening tags (Python's Style._normalize_markup_tag).
func NormalizeMarkupTag(textStyle string) string {
	style, err := ParseStyle(textStyle)
	if err != nil {
		return strings.TrimSpace(textStyle)
	}
	return style.MarkupTag()
}

// styleNormalizeMarkupTag is the unexported alias used internally.
func styleNormalizeMarkupTag(textStyle string) string {
	return NormalizeMarkupTag(textStyle)
}

// ---------------------------------------------------------------------------
// Null / equality / hashing
// ---------------------------------------------------------------------------

// IsNull reports whether the style has no colors, attributes, link or meta
// data (Python's `_is_null`; the inverse of bool(style)).
func (s Style) IsNull() bool {
	return s.Background == nil &&
		s.Foreground == nil &&
		s.Bold == nil &&
		s.Dim == nil &&
		s.Italic == nil &&
		s.Underline == nil &&
		s.Underline2 == nil &&
		s.Reverse == nil &&
		s.Strike == nil &&
		s.Blink == nil &&
		s.Link == nil &&
		s.Meta == nil
}

// Null returns the null style (Python's Style.null classmethod).
func (Style) Null() Style { return NullStyle }

// Equal reports whether two styles are equal (Python's Style.__eq__). All
// attributes, including whether each was explicitly set, auto_color, link and
// meta data are compared.
func (s Style) Equal(other Style) bool {
	if s.AutoColor != other.AutoColor {
		return false
	}
	if !styleColorPtrEqual(s.Background, other.Background) ||
		!styleColorPtrEqual(s.Foreground, other.Foreground) ||
		!styleBoolPtrEqual(s.Bold, other.Bold) ||
		!styleBoolPtrEqual(s.Dim, other.Dim) ||
		!styleBoolPtrEqual(s.Italic, other.Italic) ||
		!styleBoolPtrEqual(s.Underline, other.Underline) ||
		!styleBoolPtrEqual(s.Underline2, other.Underline2) ||
		!styleBoolPtrEqual(s.Reverse, other.Reverse) ||
		!styleBoolPtrEqual(s.Strike, other.Strike) ||
		!styleBoolPtrEqual(s.Blink, other.Blink) ||
		!styleStringPtrEqual(s.Link, other.Link) {
		return false
	}
	return styleMetaEqual(s.Meta, other.Meta)
}

// Hash returns a hash of the style's attributes (Python's Style.hash). Two
// equal styles always produce the same hash.
func (s Style) Hash() uint64 {
	h := fnv.New64a()
	var b strings.Builder
	styleWriteColorKey(&b, "bg", s.Background)
	styleWriteColorKey(&b, "fg", s.Foreground)
	styleWriteBoolKey(&b, "bold", s.Bold)
	styleWriteBoolKey(&b, "dim", s.Dim)
	styleWriteBoolKey(&b, "italic", s.Italic)
	styleWriteBoolKey(&b, "underline", s.Underline)
	styleWriteBoolKey(&b, "underline2", s.Underline2)
	styleWriteBoolKey(&b, "reverse", s.Reverse)
	styleWriteBoolKey(&b, "strike", s.Strike)
	styleWriteBoolKey(&b, "blink", s.Blink)
	styleWriteStringKey(&b, "link", s.Link)
	b.WriteString("auto:")
	b.WriteString(strconv.FormatBool(s.AutoColor))
	b.WriteByte(';')
	if s.Meta == nil {
		b.WriteString("meta:nil;")
	} else {
		b.WriteString("meta:")
		styleWriteMetaCanonical(&b, s.Meta)
		b.WriteByte(';')
	}
	_, _ = h.Write([]byte(b.String()))
	return h.Sum64()
}

func styleWriteColorKey(b *strings.Builder, name string, color *txcolor.Color) {
	b.WriteString(name)
	if color == nil {
		b.WriteString(":nil;")
		return
	}
	fmt.Fprintf(b, ":%d,%d,%d,%s,%v,%d,%v;", color.R, color.G, color.B,
		txcolor.ColorPyFloatStr(color.A), color.ANSI.Set, color.ANSI.Index, color.Auto)
}

func styleWriteBoolKey(b *strings.Builder, name string, value *bool) {
	b.WriteString(name)
	if value == nil {
		b.WriteString(":nil;")
		return
	}
	b.WriteByte(':')
	b.WriteString(strconv.FormatBool(*value))
	b.WriteByte(';')
}

func styleWriteStringKey(b *strings.Builder, name string, value *string) {
	b.WriteString(name)
	if value == nil {
		b.WriteString(":nil;")
		return
	}
	b.WriteString(":")
	b.WriteString(strconv.Quote(*value))
	b.WriteByte(';')
}

// styleWriteMetaCanonical writes a deterministic representation of meta to b.
func styleWriteMetaCanonical(b *strings.Builder, meta map[string]any) {
	if meta == nil {
		b.WriteString("None")
		return
	}
	keys := make([]string, 0, len(meta))
	for key := range meta {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	b.WriteByte('{')
	for _, key := range keys {
		b.WriteString(strconv.Quote(key))
		b.WriteByte(':')
		styleWriteMetaValue(b, meta[key])
		b.WriteByte(',')
	}
	b.WriteByte('}')
}

func styleWriteMetaValue(b *strings.Builder, value any) {
	if value == nil {
		b.WriteString("null")
		return
	}
	switch v := value.(type) {
	case string:
		b.WriteString(strconv.Quote(v))
	case bool:
		b.WriteString(strconv.FormatBool(v))
	case int:
		b.WriteString(strconv.Itoa(v))
	case int8:
		b.WriteString(strconv.FormatInt(int64(v), 10))
	case int16:
		b.WriteString(strconv.FormatInt(int64(v), 10))
	case int32:
		b.WriteString(strconv.FormatInt(int64(v), 10))
	case int64:
		b.WriteString(strconv.FormatInt(v, 10))
	case uint:
		b.WriteString(strconv.FormatUint(uint64(v), 10))
	case uint64:
		b.WriteString(strconv.FormatUint(v, 10))
	case float64:
		b.WriteString(txcolor.ColorPyFloatStr(v))
	case float32:
		b.WriteString(txcolor.ColorPyFloatStr(float64(v)))
	case []any:
		b.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			styleWriteMetaValue(b, item)
		}
		b.WriteByte(']')
	case map[string]any:
		styleWriteMetaCanonical(b, v)
	default:
		fmt.Fprintf(b, "%v", value)
	}
}

func styleColorPtrEqual(a, b *txcolor.Color) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func styleBoolPtrEqual(a, b *bool) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func styleStringPtrEqual(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func styleMetaEqual(a, b map[string]any) bool {
	if (a == nil) != (b == nil) {
		return false
	}
	if len(a) != len(b) {
		return false
	}
	for key, aValue := range a {
		bValue, ok := b[key]
		if !ok || !styleMetaValueEqual(aValue, bValue) {
			return false
		}
	}
	return true
}

func styleMetaValueEqual(a, b any) bool {
	if reflect.DeepEqual(a, b) {
		return true
	}
	// reflect.DeepEqual considers two non-nil functions unequal; compare
	// function pointers instead (handler meta).
	va := reflect.ValueOf(a)
	vb := reflect.ValueOf(b)
	if va.IsValid() && vb.IsValid() && va.Kind() == reflect.Func && vb.Kind() == reflect.Func && va.Type() == vb.Type() {
		return va.Pointer() == vb.Pointer()
	}
	return false
}

func styleCloneBool(value *bool) *bool {
	if value == nil {
		return nil
	}
	v := *value
	return &v
}

func styleCloneString(value *string) *string {
	if value == nil {
		return nil
	}
	v := *value
	return &v
}

func styleCloneColor(value *txcolor.Color) *txcolor.Color {
	if value == nil {
		return nil
	}
	v := *value
	return &v
}

func styleCloneMeta(meta map[string]any) map[string]any {
	if meta == nil {
		return nil
	}
	cloned := make(map[string]any, len(meta))
	for key, value := range meta {
		cloned[key] = value
	}
	return cloned
}

// ---------------------------------------------------------------------------
// String representations
// ---------------------------------------------------------------------------

// String returns the style encoded as a string (Python's __str__ /
// style_definition).
func (s Style) String() string { return s.StyleDefinition() }

// GoString returns the style definition.
func (s Style) GoString() string { return s.StyleDefinition() }

// StyleDefinition returns the style encoded in a string, which may be parsed
// with ParseStyle (Python's Style.style_definition).
func (s Style) StyleDefinition() string {
	output := make([]string, 0, 8)
	if s.Foreground != nil {
		output = append(output, s.Foreground.CSS())
	}
	if s.Background != nil {
		output = append(output, "on "+s.Background.CSS())
	}
	if s.Bold != nil {
		output = append(output, styleOnOff("bold", *s.Bold))
	}
	if s.Dim != nil {
		output = append(output, styleOnOff("dim", *s.Dim))
	}
	if s.Italic != nil {
		output = append(output, styleOnOff("italic", *s.Italic))
	}
	if s.Underline != nil {
		output = append(output, styleOnOff("underline", *s.Underline))
	}
	if s.Underline2 != nil {
		output = append(output, styleOnOff("underline2", *s.Underline2))
	}
	if s.Strike != nil {
		output = append(output, styleOnOff("strike", *s.Strike))
	}
	if s.Blink != nil {
		output = append(output, styleOnOff("blink", *s.Blink))
	}
	// Note: as in Python, reverse is not included in the style definition.
	if s.Link != nil {
		if !strings.Contains(*s.Link, "'") {
			output = append(output, fmt.Sprintf("link='%s'", *s.Link))
		} else if !strings.Contains(*s.Link, "\"") {
			output = append(output, fmt.Sprintf("link=\"%s\"", *s.Link))
		}
	}
	if s.Meta != nil {
		for _, key := range styleSortedMetaKeys(s.Meta) {
			value := s.Meta[key]
			if text, ok := value.(string); ok {
				if !strings.Contains(key, "'") {
					output = append(output, fmt.Sprintf("%s='%s'", key, text))
				} else if !strings.Contains(key, "\"") {
					output = append(output, fmt.Sprintf("%s=\"%s\"", key, text))
				} else {
					output = append(output, fmt.Sprintf("%s=%s", key, txcolor.ColorPyRepr(text)))
				}
			} else {
				output = append(output, fmt.Sprintf("%s=%s", key, styleMetaPyRepr(value)))
			}
		}
	}
	return strings.Join(output, " ")
}

// MarkupTag returns the identifier used to close tags in markup (Python's
// Style.markup_tag).
func (s Style) MarkupTag() string {
	output := make([]string, 0, 8)
	if s.Foreground != nil {
		output = append(output, s.Foreground.CSS())
	}
	if s.Background != nil {
		output = append(output, "on "+s.Background.CSS())
	}
	if s.Bold != nil {
		output = append(output, styleOnOff("bold", *s.Bold))
	}
	if s.Dim != nil {
		output = append(output, styleOnOff("dim", *s.Dim))
	}
	if s.Italic != nil {
		output = append(output, styleOnOff("italic", *s.Italic))
	}
	if s.Underline != nil {
		output = append(output, styleOnOff("underline", *s.Underline))
	}
	if s.Underline2 != nil {
		output = append(output, styleOnOff("underline2", *s.Underline2))
	}
	if s.Strike != nil {
		output = append(output, styleOnOff("strike", *s.Strike))
	}
	if s.Blink != nil {
		output = append(output, styleOnOff("blink", *s.Blink))
	}
	if s.Link != nil {
		output = append(output, "link")
	}
	if s.Meta != nil {
		for _, key := range styleSortedMetaKeys(s.Meta) {
			if _, ok := s.Meta[key].(string); ok {
				output = append(output, key+"=")
			}
		}
	}
	return strings.Join(output, " ")
}

func styleOnOff(name string, value bool) string {
	if value {
		return name
	}
	return "not " + name
}

func styleSortedMetaKeys(meta map[string]any) []string {
	keys := make([]string, 0, len(meta))
	for key := range meta {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// styleMetaPyRepr approximates Python's repr() for simple meta values.
func styleMetaPyRepr(value any) string {
	switch v := value.(type) {
	case nil:
		return "None"
	case string:
		return txcolor.ColorPyRepr(v)
	case bool:
		if v {
			return "True"
		}
		return "False"
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return txcolor.ColorPyFloatStr(v)
	case float32:
		return txcolor.ColorPyFloatStr(float64(v))
	case []any:
		parts := make([]string, len(v))
		for i, item := range v {
			parts[i] = styleMetaPyRepr(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		keys := styleSortedMetaKeys(v)
		parts := make([]string, len(keys))
		for i, key := range keys {
			parts[i] = txcolor.ColorPyRepr(key) + ": " + styleMetaPyRepr(v[key])
		}
		return "{" + strings.Join(parts, ", ") + "}"
	default:
		return fmt.Sprintf("%v", value)
	}
}

// ---------------------------------------------------------------------------
// Combining styles
// ---------------------------------------------------------------------------

// Add combines this style with another (Python's Style.__add__).
//
// Background colors are blended, other attributes from other override those
// set on this style, and meta maps are merged. Note that, as in Python, the
// auto_color flag is not carried over by combining styles.
func (s Style) Add(other Style) Style {
	if s.IsNull() {
		return other
	}
	if other.IsNull() {
		return s
	}

	var background *txcolor.Color
	if s.Background == nil || s.Background.A == 0 {
		background = styleCloneColor(other.Background)
	} else if other.Background == nil {
		background = styleCloneColor(s.Background)
	} else {
		blended := s.Background.Add(*other.Background)
		background = &blended
	}

	var foreground *txcolor.Color
	if other.Foreground == nil || other.Foreground.A == 0 {
		foreground = styleCloneColor(s.Foreground)
	} else {
		foreground = styleCloneColor(other.Foreground)
	}

	link := s.Link
	if other.Link != nil {
		link = other.Link
	}

	var meta map[string]any
	switch {
	case s.Meta != nil && other.Meta != nil:
		meta = make(map[string]any, len(s.Meta)+len(other.Meta))
		for key, value := range s.Meta {
			meta[key] = value
		}
		for key, value := range other.Meta {
			meta[key] = value
		}
	case other.Meta == nil:
		meta = styleCloneMeta(s.Meta)
	default:
		meta = styleCloneMeta(other.Meta)
	}

	return Style{
		Background: background,
		Foreground: foreground,
		Bold:       stylePickBool(s.Bold, other.Bold),
		Dim:        stylePickBool(s.Dim, other.Dim),
		Italic:     stylePickBool(s.Italic, other.Italic),
		Underline:  stylePickBool(s.Underline, other.Underline),
		Underline2: stylePickBool(s.Underline2, other.Underline2),
		Reverse:    stylePickBool(s.Reverse, other.Reverse),
		Strike:     stylePickBool(s.Strike, other.Strike),
		Blink:      stylePickBool(s.Blink, other.Blink),
		Link:       styleCloneString(link),
		Meta:       meta,
	}
}

// AddOptional combines this style with an optional other style. A nil other
// returns this style unchanged (Python's `style + None`).
func (s Style) AddOptional(other *Style) Style {
	if other == nil {
		return s
	}
	return s.Add(*other)
}

func stylePickBool(base, override *bool) *bool {
	if override == nil {
		return styleCloneBool(base)
	}
	return styleCloneBool(override)
}

// Combine adds a number of styles and returns the result (Python's
// Style.combine). An empty slice returns the null style.
func CombineStyles(styles []Style) Style {
	if len(styles) == 0 {
		return NullStyle
	}
	result := styles[0]
	for _, style := range styles[1:] {
		result = result.Add(style)
	}
	return result
}

// Combine adds a number of styles and returns the result (Python's
// Style.combine classmethod).
func (Style) Combine(styles []Style) Style { return CombineStyles(styles) }

// ---------------------------------------------------------------------------
// Derived styles
// ---------------------------------------------------------------------------

// RichStyle converts this Style into a Rich style (Python's
// Style.rich_style).
func (s Style) RichStyle() rich.Style {
	return s.richStyle(false, 0, 0)
}

// RichStyleWithOffset gets a Rich style with the given offset included in
// meta. This is used in text selection (Python's Style.rich_style_with_offset).
func (s Style) RichStyleWithOffset(x, y int) rich.Style {
	return s.richStyle(true, x, y)
}

func (s Style) richStyle(withOffset bool, x, y int) rich.Style {
	var color *txcolor.Color
	if s.Foreground != nil {
		if s.Background != nil {
			blended := s.Background.Add(*s.Foreground)
			color = &blended
		} else {
			foreground := *s.Foreground
			color = &foreground
		}
	}
	var meta map[string]any
	if withOffset {
		meta = make(map[string]any, len(s.Meta)+1)
		for key, value := range s.Meta {
			meta[key] = value
		}
		meta["offset"] = txgeom.Offset{X: x, Y: y}
	} else if s.Meta != nil {
		meta = styleCloneMeta(s.Meta)
	}
	return rich.Style{
		Color:      styleColorToRich(color),
		Bgcolor:    styleColorToRich(s.Background),
		Bold:       styleCloneBool(s.Bold),
		Dim:        styleCloneBool(s.Dim),
		Italic:     styleCloneBool(s.Italic),
		Underline:  styleCloneBool(s.Underline),
		Underline2: styleCloneBool(s.Underline2),
		Reverse:    styleCloneBool(s.Reverse),
		Strike:     styleCloneBool(s.Strike),
		Blink:      styleCloneBool(s.Blink),
		Link:       styleCloneString(s.Link),
		Meta:       meta,
	}
}

// WithoutColor returns the style without any colors (Python's
// Style.without_color).
func (s Style) WithoutColor() Style {
	return Style{
		Bold:       styleCloneBool(s.Bold),
		Dim:        styleCloneBool(s.Dim),
		Italic:     styleCloneBool(s.Italic),
		Underline:  styleCloneBool(s.Underline),
		Underline2: styleCloneBool(s.Underline2),
		Reverse:    styleCloneBool(s.Reverse),
		Strike:     styleCloneBool(s.Strike),
		Blink:      styleCloneBool(s.Blink),
		Link:       styleCloneString(s.Link),
		Meta:       styleCloneMeta(s.Meta),
	}
}

// BackgroundStyle returns just the background color, with no other attributes
// (Python's Style.background_style).
func (s Style) BackgroundStyle() Style {
	return Style{
		Background: styleCloneColor(s.Background),
		Meta:       styleCloneMeta(s.Meta),
	}
}

// HasTransparentForeground reports whether the foreground is transparent (or
// not set) (Python's Style.has_transparent_foreground).
func (s Style) HasTransparentForeground() bool {
	return s.Foreground == nil || s.Foreground.A == 0
}

// MetaMap returns the style's meta information. It returns an empty map when
// there is no meta data (Python's Style.meta).
func (s Style) MetaMap() map[string]any {
	if s.Meta == nil {
		return map[string]any{}
	}
	return styleCloneMeta(s.Meta)
}

// ---------------------------------------------------------------------------
// Rich color interoperability
// ---------------------------------------------------------------------------

// styleColorToRich converts a textual Color to a go-rich Color (Python's
// Color.rich_color).
func styleColorToRich(color *txcolor.Color) *rich.Color {
	if color == nil {
		return nil
	}
	var parsed rich.Color
	if color.ANSI.Set {
		if color.ANSI.Index < 0 {
			parsed, _ = rich.ParseColor("default")
		} else {
			parsed = rich.ColorFromAnsi(color.ANSI.Index)
		}
	} else {
		parsed, _ = rich.ParseColor(color.Hex6())
	}
	return &parsed
}

// styleColorFromRich converts a go-rich Color to a textual Color, mirroring
// Python's Color.from_rich_color (with ansi=True).
func styleColorFromRich(richColor *rich.Color, theme *rich.TerminalTheme, foreground bool) *txcolor.Color {
	if richColor == nil {
		return nil
	}
	r, g, b := 0, 0, 0
	if richColor.HasTriplet {
		r, g, b = int(richColor.Triplet.Red), int(richColor.Triplet.Green), int(richColor.Triplet.Blue)
	}
	switch richColor.Type {
	case rich.ColorTypeDefault:
		return &txcolor.Color{R: r, G: g, B: b, A: 1.0, ANSI: txcolor.ANSIIndex{Set: true, Index: -1}}
	case rich.ColorTypeStandard:
		return &txcolor.Color{R: r, G: g, B: b, A: 1.0, ANSI: txcolor.ANSIIndex{Set: true, Index: richColor.Number}}
	}
	triplet := richColor.GetTruecolor(theme, foreground)
	color := txcolor.Color{R: int(triplet.Red), G: int(triplet.Green), B: int(triplet.Blue), A: 1.0}
	if richColor.IsSystemDefined() {
		color.ANSI = txcolor.ANSIIndex{Set: true, Index: richColor.Number}
	}
	return &color
}

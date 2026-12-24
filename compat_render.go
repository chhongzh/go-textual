package textual

// Compatibility facade for package render.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txrender "github.com/chhongzh/go-textualize/render"
)

// AlignLines aligns a list of lines on both axis, adding padding with style.
//
// It mirrors textual._segment_tools.align_lines.
var AlignLines = txrender.AlignLines

// AlignStrips aligns a list of strips on both axis (Python's Strip.align
// classmethod).
//
// height is optional: nil means no vertical padding (Python's height=None).
// The returned strips include additional padding using style.
var AlignStrips = txrender.AlignStrips

// ApplyHatch replaces runs of spaces in segments with another character and
// style. It mirrors textual._segment_tools.apply_hatch.
var ApplyHatch = txrender.ApplyHatch

// ApplyOpacity takes a slice of foreground segments and blends them into the
// supplied background color, returning copies of the segments with blended
// foreground and background colors applied.
//
// It mirrors textual._opacity._apply_opacity. A value of 1.0 means output
// segments will have identical foreground and background colors to the input
// segments.
var ApplyOpacity = txrender.ApplyOpacity

// BlankStrip creates a blank strip of the given cell length and optional style
// (Python's Strip.blank classmethod).
//
// The style may be omitted, nil, a rich.Style, a *rich.Style or a style
// definition string.
var BlankStrip = txrender.BlankStrip

// BoxCharacters maps a Quad on to the corresponding box drawing character.
//
// It mirrors textual._box_drawing.BOX_CHARACTERS.
var BoxCharacters = txrender.BoxCharacters

// BoxModel is the result of get_box_model (Python's BoxModel NamedTuple).
type BoxModel = txrender.BoxModel

// Canvas is a character canvas.
type Canvas = txrender.Canvas

// Canvas line types.
const CanvasLineDouble = txrender.CanvasLineDouble

// Canvas line types.
const CanvasLineHeavy = txrender.CanvasLineHeavy

// Canvas line types.
const CanvasLineThin = txrender.CanvasLineThin

// CanvasLineType is the type of a canvas line: "thin", "heavy" or "double".
// It mirrors textual.canvas.CanvasLineType.
type CanvasLineType = txrender.CanvasLineType

// CombineQuads combines two box drawing quads.
//
// The lines of box2 take precedence over those of box1. It mirrors
// textual._box_drawing.combine_quads.
var CombineQuads = txrender.CombineQuads

// Extrema specifies minimum and maximum dimensions (Python's Extrema
// NamedTuple). A nil field means no constraint.
type Extrema = txrender.Extrema

// GetLineLength gets the line length (total cell length of all segments).
//
// It mirrors textual.strip.get_line_length: control segments (those with a
// truthy control list) are skipped.
var GetLineLength = txrender.GetLineLength

// HorizontalLine is a horizontal line primitive.
type HorizontalLine = txrender.HorizontalLine

// HorizontalPad is a Rich renderable to add padding on the left and right of a
// renderable (Python's HorizontalPad).
//
// Note that unlike Rich's Padding class this aligns each line independently.
type HorizontalPad = txrender.HorizontalPad

// IndexToCellPosition returns the cell position of the character at index
// within the supplied segments. This is the sum of the cell lengths of all
// the characters *before* the character at index.
//
// It mirrors textual._segment_tools.index_to_cell_position and returns a
// *NoCellPositionForIndex error if index does not fall within the segments.
var IndexToCellPosition = txrender.IndexToCellPosition

// JoinStrips joins a number of strips into one (Python's Strip.join
// classmethod). Nil strips and strips with a cell count of zero are ignored.
var JoinStrips = txrender.JoinStrips

// LineCrop crops a list of segments between two cell offsets.
//
// It mirrors textual._segment_tools.line_crop: start is inclusive, end is
// exclusive and total is the total cell length of segments.
var LineCrop = txrender.LineCrop

// LineFilterApplier is the interface satisfied by line filters such as
// Monochrome and NoColor (Python's textual.filter.LineFilter).
//
// Strip.ApplyFilter accepts any value implementing this interface, so that
// this file does not depend on the concrete filter types defined by the
// filter module.
type LineFilterApplier = txrender.LineFilterApplier

// LinePad adds padding to the left and / or right of a list of segments.
//
// It mirrors textual._segment_tools.line_pad.
var LinePad = txrender.LinePad

// LineTrim optionally removes a cell from the start and / or end of a list of
// segments. It mirrors textual._segment_tools.line_trim.
var LineTrim = txrender.LineTrim

// MakeBlank creates a blank segment of the given width and style
// (Python's make_blank).
//
// A width of zero or less produces an empty segment, matching Python's
// `" " * width` semantics.
var MakeBlank = txrender.MakeBlank

// Measure measures a rich renderable (Python's render.measure).
//
//   - console: a console object.
//   - renderable: a rich renderable.
//   - defaultWidth: default width to use if the renderable does not expose
//     dimensions.
//   - containerWidth: optional width of the container; when nil the console
//     width is used.
//
// It returns the width in cells.
var Measure = txrender.Measure

// NewBlankStrip is an alias for [BlankStrip].
var NewBlankStrip = txrender.NewBlankStrip

// NewBoxModel creates a BoxModel. The rational values are copied so later
// mutations of the arguments do not affect the box model.
var NewBoxModel = txrender.NewBoxModel

// NewCanvas creates a Canvas of the given width and height (in cells).
var NewCanvas = txrender.NewCanvas

// NewExtrema creates an Extrema from optional rational bounds.
var NewExtrema = txrender.NewExtrema

// NewHorizontalLine creates a HorizontalLine. The optional line type defaults
// to "thin".
var NewHorizontalLine = txrender.NewHorizontalLine

// NewHorizontalPad creates a HorizontalPad (Python's
// HorizontalPad(renderable, left, right, pad_style, justify)).
var NewHorizontalPad = txrender.NewHorizontalPad

// NewRectangle creates a Rectangle. The optional line type defaults to
// "thin".
var NewRectangle = txrender.NewRectangle

// NewStrip creates a Strip from segments.
//
// cellLength is the cell length if known; when omitted it is calculated on
// demand (Python's cell_length=None). The segments are copied, as Python's
// list(segments) does.
var NewStrip = txrender.NewStrip

// NewStripRenderable creates a StripRenderable from strips.
//
// The optional width corresponds to Python's `width` argument; when omitted
// the width is measured from the widest strip.
var NewStripRenderable = txrender.NewStripRenderable

// NewVerticalLine creates a VerticalLine. The optional line type defaults to
// "thin".
var NewVerticalLine = txrender.NewVerticalLine

// NoCellPositionForIndex is returned when a character index does not fall
// within the given segments (Python's NoCellPositionForIndex exception).
type NoCellPositionForIndex = txrender.NoCellPositionForIndex

// Primitive is the base interface for a canvas primitive
// (Python's Primitive base class). Implementations draw themselves on to the
// canvas in Render.
type Primitive = txrender.Primitive

// Quad indicates the composition of a box character.
//
// The four values are the line types radiating from the center of the glyph:
// top, right, bottom, and left. A value of 0 means no line; 1, 2 and 3 mean
// thin, heavy and double lines respectively.
type Quad = txrender.Quad

// Rectangle is a rectangle primitive.
type Rectangle = txrender.Rectangle

// SGRStyles maps style attribute bit offsets on to ANSI SGR parameters.
// It mirrors textual.strip.SGR_STYLES (and rich's Style._style_map).
var SGRStyles = txrender.SGRStyles

// Strip represents a 'strip' (horizontal line) of a Textual Widget.
//
// A Strip is like an immutable list of Segments. The immutability allows for
// effective caching.
type Strip = txrender.Strip

// StripAlign is an alias for [AlignStrips].
var StripAlign = txrender.StripAlign

// StripBlank is an alias for [BlankStrip].
var StripBlank = txrender.StripBlank

// StripFromLines is an alias for [StripsFromLines].
var StripFromLines = txrender.StripFromLines

// StripJoin is an alias for [JoinStrips].
var StripJoin = txrender.StripJoin

// StripRenderAnsi renders ANSI codes for a given style (Python's
// Strip.render_ansi classmethod).
//
// It returns a string of ANSI escape sequences to render the style (without
// the escape sequence wrapper).
var StripRenderAnsi = txrender.StripRenderAnsi

// StripRenderStyle renders a Rich style and text (Python's Strip.render_style
// classmethod). It returns text with ANSI escape sequences.
var StripRenderStyle = txrender.StripRenderStyle

// StripRenderable is a renderable which renders a list of strips into lines.
//
// It mirrors textual.strip.StripRenderable and implements rich.Renderable and
// rich.Measurable.
type StripRenderable = txrender.StripRenderable

// StripsFromLines converts lines (lists of segments) to a list of Strips
// (Python's Strip.from_lines classmethod).
var StripsFromLines = txrender.StripsFromLines

// VerticalLine is a vertical line primitive.
type VerticalLine = txrender.VerticalLine

package csstypes

import (
	txcolor "github.com/chhongzh/go-textualize/color"
	txcssscalar "github.com/chhongzh/go-textualize/css/scalar"
	txgeom "github.com/chhongzh/go-textualize/geometry"
)

// This file is a faithful Go port of textual/css/types.py.
//
// Python's `Literal[...]` type aliases are represented as named string types
// with constants for every permitted value (the Go equivalent of a closed set
// of strings). Tuple aliases are represented as Go arrays or structs.

// DockEdge is the edge a widget is docked to (Python's DockEdge literal).
type DockEdge string

// DockEdge values.
const (
	DockEdgeNone   DockEdge = "none"
	DockEdgeTop    DockEdge = "top"
	DockEdgeRight  DockEdge = "right"
	DockEdgeBottom DockEdge = "bottom"
	DockEdgeLeft   DockEdge = "left"
)

// EdgeType is the type of border / outline edge (Python's EdgeType literal).
type EdgeType string

// EdgeType values.
const (
	EdgeTypeEmpty  EdgeType = ""
	EdgeTypeAscii  EdgeType = "ascii" //nolint:revive // legacy exported name
	EdgeTypeNone   EdgeType = "none"
	EdgeTypeHidden EdgeType = "hidden"
	EdgeTypeBlank  EdgeType = "blank"
	EdgeTypeRound  EdgeType = "round"
	EdgeTypeSolid  EdgeType = "solid"
	EdgeTypeThick  EdgeType = "thick"
	EdgeTypeBlock  EdgeType = "block"
	EdgeTypeDouble EdgeType = "double"
	EdgeTypeDashed EdgeType = "dashed"
	EdgeTypeHeavy  EdgeType = "heavy"
	EdgeTypeInner  EdgeType = "inner"
	EdgeTypeOuter  EdgeType = "outer"
	EdgeTypeHkey   EdgeType = "hkey"
	EdgeTypeVkey   EdgeType = "vkey"
	EdgeTypeTall   EdgeType = "tall"
	EdgeTypeTab    EdgeType = "tab"
	EdgeTypePanel  EdgeType = "panel"
	EdgeTypeWide   EdgeType = "wide"
)

// Visibility is the visibility of a widget (Python's Visibility literal).
type Visibility string

// Visibility values.
const (
	VisibilityVisible Visibility = "visible"
	VisibilityHidden  Visibility = "hidden"
	VisibilityInitial Visibility = "initial"
	VisibilityInherit Visibility = "inherit"
)

// Display is the display mode of a widget (Python's Display literal).
type Display string

// Display values.
const (
	DisplayBlock Display = "block"
	DisplayNone  Display = "none"
)

// AlignHorizontal is horizontal alignment (Python's AlignHorizontal literal).
type AlignHorizontal string

// AlignHorizontal values.
const (
	AlignHorizontalLeft   AlignHorizontal = "left"
	AlignHorizontalCenter AlignHorizontal = "center"
	AlignHorizontalRight  AlignHorizontal = "right"
)

// AlignVertical is vertical alignment (Python's AlignVertical literal).
type AlignVertical string

// AlignVertical values.
const (
	AlignVerticalTop    AlignVertical = "top"
	AlignVerticalMiddle AlignVertical = "middle"
	AlignVerticalBottom AlignVertical = "bottom"
)

// ScrollbarGutter is the scrollbar gutter behavior (Python's ScrollbarGutter
// literal).
type ScrollbarGutter string

// ScrollbarGutter values.
const (
	ScrollbarGutterAuto   ScrollbarGutter = "auto"
	ScrollbarGutterStable ScrollbarGutter = "stable"
)

// BoxSizing is the box sizing model (Python's BoxSizing literal).
type BoxSizing string

// BoxSizing values.
const (
	BoxSizingBorderBox  BoxSizing = "border-box"
	BoxSizingContentBox BoxSizing = "content-box"
)

// Overflow is the overflow behavior of an axis (Python's Overflow literal).
type Overflow string

// Overflow values.
const (
	OverflowScroll Overflow = "scroll"
	OverflowHidden Overflow = "hidden"
	OverflowAuto   Overflow = "auto"
)

// EdgeStyle is an edge type paired with its color (Python's
// `EdgeStyle = Tuple[EdgeType, Color]`).
type EdgeStyle struct {
	Edge  EdgeType
	Color txcolor.Color
}

// TextAlign is the text alignment (Python's TextAlign literal).
type TextAlign string

// TextAlign values.
const (
	TextAlignLeft    TextAlign = "left"
	TextAlignStart   TextAlign = "start"
	TextAlignCenter  TextAlign = "center"
	TextAlignRight   TextAlign = "right"
	TextAlignEnd     TextAlign = "end"
	TextAlignJustify TextAlign = "justify"
)

// Constrain is the region constrain mode (Python's Constrain literal).
//
// It is an alias of ConstrainAxis, which is defined by the geometry port along
// with the ConstrainNone, ConstrainInflect and ConstrainInside constants.
type Constrain = txgeom.ConstrainAxis

// Overlay is the overlay mode (Python's Overlay literal).
type Overlay string

// Overlay values.
const (
	OverlayNone   Overlay = "none"
	OverlayScreen Overlay = "screen"
)

// Position is the CSS position mode (Python's Position literal).
type Position string

// Position values.
const (
	PositionRelative Position = "relative"
	PositionAbsolute Position = "absolute"
)

// PointerShape is the mouse pointer shape (Python's PointerShape literal).
type PointerShape string

// PointerShape values.
const (
	PointerShapeAlias        PointerShape = "alias"
	PointerShapeCell         PointerShape = "cell"
	PointerShapeCopy         PointerShape = "copy"
	PointerShapeCrosshair    PointerShape = "crosshair"
	PointerShapeDefault      PointerShape = "default"
	PointerShapeEResize      PointerShape = "e-resize"
	PointerShapeEWResize     PointerShape = "ew-resize"
	PointerShapeGrab         PointerShape = "grab"
	PointerShapeGrabbing     PointerShape = "grabbing"
	PointerShapeHelp         PointerShape = "help"
	PointerShapeMove         PointerShape = "move"
	PointerShapeNResize      PointerShape = "n-resize"
	PointerShapeNEResize     PointerShape = "ne-resize"
	PointerShapeNESWResize   PointerShape = "nesw-resize"
	PointerShapeNoDrop       PointerShape = "no-drop"
	PointerShapeNotAllowed   PointerShape = "not-allowed"
	PointerShapeNSResize     PointerShape = "ns-resize"
	PointerShapeNWResize     PointerShape = "nw-resize"
	PointerShapeNWSEResize   PointerShape = "nwse-resize"
	PointerShapePointer      PointerShape = "pointer"
	PointerShapeProgress     PointerShape = "progress"
	PointerShapeSResize      PointerShape = "s-resize"
	PointerShapeSEResize     PointerShape = "se-resize"
	PointerShapeSWResize     PointerShape = "sw-resize"
	PointerShapeText         PointerShape = "text"
	PointerShapeVerticalText PointerShape = "vertical-text"
	PointerShapeWResize      PointerShape = "w-resize"
	PointerShapeWait         PointerShape = "wait"
	PointerShapeZoomIn       PointerShape = "zoom-in"
	PointerShapeZoomOut      PointerShape = "zoom-out"
)

// TextWrap is the text wrapping mode (Python's TextWrap literal).
type TextWrap string

// TextWrap values.
const (
	TextWrapWrap   TextWrap = "wrap"
	TextWrapNoWrap TextWrap = "nowrap"
)

// TextOverflow is the text overflow mode (Python's TextOverflow literal).
type TextOverflow string

// TextOverflow values.
const (
	TextOverflowClip     TextOverflow = "clip"
	TextOverflowFold     TextOverflow = "fold"
	TextOverflowEllipsis TextOverflow = "ellipsis"
)

// Expand is the expand mode (Python's Expand literal).
//
// Note: Python's types.py declares Expand as Literal["greedy", "expand"] while
// textual/css/constants.py lists VALID_EXPAND = {"greedy", "optimal"}. Both
// are ported exactly as they appear upstream; see ValidExpand.
type Expand string

// Expand values.
const (
	ExpandGreedy Expand = "greedy"
	ExpandExpand Expand = "expand"
)

// ScrollbarVisibility is the scrollbar visibility (Python's ScrollbarVisibility
// literal).
type ScrollbarVisibility string

// ScrollbarVisibility values.
const (
	ScrollbarVisibilityVisible ScrollbarVisibility = "visible"
	ScrollbarVisibilityHidden  ScrollbarVisibility = "hidden"
)

// Specificity3 is a CSS specificity triple (Python's
// `Specificity3 = Tuple[int, int, int]`).
//
// Go arrays are comparable with ==, but do not support the ordering operators
// that Python tuples have; use Compare or Less to order specificities.
type Specificity3 [3]int

// Compare compares two specificity triples lexicographically, returning -1 if s
// sorts before other, 0 if they are equal and +1 if s sorts after other, like
// Python's tuple comparison.
func (s Specificity3) Compare(other Specificity3) int {
	for index := range s {
		if s[index] < other[index] {
			return -1
		}
		if s[index] > other[index] {
			return 1
		}
	}
	return 0
}

// Less reports whether s sorts before other, as Python's `s < other` does for
// tuples.
func (s Specificity3) Less(other Specificity3) bool { return s.Compare(other) < 0 }

// Add combines two specificity triples by adding their components, as
// _add_specificity in textual/css/parse.py does.
func (s Specificity3) Add(other Specificity3) Specificity3 {
	return Specificity3{s[0] + other[0], s[1] + other[1], s[2] + other[2]}
}

// Specificity6 is a CSS specificity with tie breakers (Python's
// `Specificity6 = Tuple[int, int, int, int, int, int]`).
type Specificity6 [6]int

// Compare compares two specificities lexicographically, returning -1 if s sorts
// before other, 0 if they are equal and +1 if s sorts after other, like
// Python's tuple comparison.
func (s Specificity6) Compare(other Specificity6) int {
	for index := range s {
		if s[index] < other[index] {
			return -1
		}
		if s[index] > other[index] {
			return 1
		}
	}
	return 0
}

// Less reports whether s sorts before other, as Python's `s < other` does for
// tuples.
func (s Specificity6) Less(other Specificity6) bool { return s.Compare(other) < 0 }

// CSSLocation represents the definition location of a piece of CSS code
// (Python's `CSSLocation = Tuple[str, str]`).
//
// Path is the file path from where the CSS was read. If the CSS was read from a
// Go source file, Variable contains the name of the location it was read from
// (the equivalent of Python's class variable, e.g. "Widget.DEFAULT_CSS"),
// otherwise it's an empty string.
type CSSLocation struct {
	Path     string
	Variable string
}

// String returns the Python tuple representation of the location, e.g.
// "('foo.tcss', ”)".
func (l CSSLocation) String() string {
	return "(" + txcssscalar.ScalarPyReprString(l.Path) + ", " + txcssscalar.ScalarPyReprString(l.Variable) + ")"
}

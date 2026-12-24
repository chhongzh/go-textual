package textual

// Compatibility facade for package csstypes.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

// AlignHorizontal is horizontal alignment (Python's AlignHorizontal literal).
type AlignHorizontal = txcsstypes.AlignHorizontal

// AlignHorizontal values.
const AlignHorizontalCenter = txcsstypes.AlignHorizontalCenter

// AlignHorizontal values.
const AlignHorizontalLeft = txcsstypes.AlignHorizontalLeft

// AlignHorizontal values.
const AlignHorizontalRight = txcsstypes.AlignHorizontalRight

// AlignVertical is vertical alignment (Python's AlignVertical literal).
type AlignVertical = txcsstypes.AlignVertical

// AlignVertical values.
const AlignVerticalBottom = txcsstypes.AlignVerticalBottom

// AlignVertical values.
const AlignVerticalMiddle = txcsstypes.AlignVerticalMiddle

// AlignVertical values.
const AlignVerticalTop = txcsstypes.AlignVerticalTop

// BoxSizing is the box sizing model (Python's BoxSizing literal).
type BoxSizing = txcsstypes.BoxSizing

// BoxSizing values.
const BoxSizingBorderBox = txcsstypes.BoxSizingBorderBox

// BoxSizing values.
const BoxSizingContentBox = txcsstypes.BoxSizingContentBox

// CSSLocation represents the definition location of a piece of CSS code
// (Python's `CSSLocation = Tuple[str, str]`).
//
// Path is the file path from where the CSS was read. If the CSS was read from a
// Go source file, Variable contains the name of the location it was read from
// (the equivalent of Python's class variable, e.g. "Widget.DEFAULT_CSS"),
// otherwise it's an empty string.
type CSSLocation = txcsstypes.CSSLocation

// Constrain is the region constrain mode (Python's Constrain literal).
//
// It is an alias of ConstrainAxis, which is defined by the geometry port along
// with the ConstrainNone, ConstrainInflect and ConstrainInside constants.
type Constrain = txcsstypes.Constrain

// Display is the display mode of a widget (Python's Display literal).
type Display = txcsstypes.Display

// Display values.
const DisplayBlock = txcsstypes.DisplayBlock

// Display values.
const DisplayNone = txcsstypes.DisplayNone

// DockEdge is the edge a widget is docked to (Python's DockEdge literal).
type DockEdge = txcsstypes.DockEdge

// DockEdge values.
const DockEdgeBottom = txcsstypes.DockEdgeBottom

// DockEdge values.
const DockEdgeLeft = txcsstypes.DockEdgeLeft

// DockEdge values.
const DockEdgeNone = txcsstypes.DockEdgeNone

// DockEdge values.
const DockEdgeRight = txcsstypes.DockEdgeRight

// DockEdge values.
const DockEdgeTop = txcsstypes.DockEdgeTop

// EdgeStyle is an edge type paired with its color (Python's
// `EdgeStyle = Tuple[EdgeType, Color]`).
type EdgeStyle = txcsstypes.EdgeStyle

// EdgeType is the type of border / outline edge (Python's EdgeType literal).
type EdgeType = txcsstypes.EdgeType

// EdgeType values.
const EdgeTypeAscii = txcsstypes.EdgeTypeAscii //nolint:revive // legacy exported name matching txcsstypes.EdgeTypeAscii

// EdgeType values.
const EdgeTypeBlank = txcsstypes.EdgeTypeBlank

// EdgeType values.
const EdgeTypeBlock = txcsstypes.EdgeTypeBlock

// EdgeType values.
const EdgeTypeDashed = txcsstypes.EdgeTypeDashed

// EdgeType values.
const EdgeTypeDouble = txcsstypes.EdgeTypeDouble

// EdgeType values.
const EdgeTypeEmpty = txcsstypes.EdgeTypeEmpty

// EdgeType values.
const EdgeTypeHeavy = txcsstypes.EdgeTypeHeavy

// EdgeType values.
const EdgeTypeHidden = txcsstypes.EdgeTypeHidden

// EdgeType values.
const EdgeTypeHkey = txcsstypes.EdgeTypeHkey

// EdgeType values.
const EdgeTypeInner = txcsstypes.EdgeTypeInner

// EdgeType values.
const EdgeTypeNone = txcsstypes.EdgeTypeNone

// EdgeType values.
const EdgeTypeOuter = txcsstypes.EdgeTypeOuter

// EdgeType values.
const EdgeTypePanel = txcsstypes.EdgeTypePanel

// EdgeType values.
const EdgeTypeRound = txcsstypes.EdgeTypeRound

// EdgeType values.
const EdgeTypeSolid = txcsstypes.EdgeTypeSolid

// EdgeType values.
const EdgeTypeTab = txcsstypes.EdgeTypeTab

// EdgeType values.
const EdgeTypeTall = txcsstypes.EdgeTypeTall

// EdgeType values.
const EdgeTypeThick = txcsstypes.EdgeTypeThick

// EdgeType values.
const EdgeTypeVkey = txcsstypes.EdgeTypeVkey

// EdgeType values.
const EdgeTypeWide = txcsstypes.EdgeTypeWide

// Expand is the expand mode (Python's Expand literal).
//
// Note: Python's types.py declares Expand as Literal["greedy", "expand"] while
// textual/css/constants.py lists VALID_EXPAND = {"greedy", "optimal"}. Both
// are ported exactly as they appear upstream; see ValidExpand.
type Expand = txcsstypes.Expand

// Expand values.
const ExpandExpand = txcsstypes.ExpandExpand

// Expand values.
const ExpandGreedy = txcsstypes.ExpandGreedy

// Overflow is the overflow behavior of an axis (Python's Overflow literal).
type Overflow = txcsstypes.Overflow

// Overflow values.
const OverflowAuto = txcsstypes.OverflowAuto

// Overflow values.
const OverflowHidden = txcsstypes.OverflowHidden

// Overflow values.
const OverflowScroll = txcsstypes.OverflowScroll

// Overlay is the overlay mode (Python's Overlay literal).
type Overlay = txcsstypes.Overlay

// Overlay values.
const OverlayNone = txcsstypes.OverlayNone

// Overlay values.
const OverlayScreen = txcsstypes.OverlayScreen

// PointerShape is the mouse pointer shape (Python's PointerShape literal).
type PointerShape = txcsstypes.PointerShape

// PointerShape values.
const PointerShapeAlias = txcsstypes.PointerShapeAlias

// PointerShape values.
const PointerShapeCell = txcsstypes.PointerShapeCell

// PointerShape values.
const PointerShapeCopy = txcsstypes.PointerShapeCopy

// PointerShape values.
const PointerShapeCrosshair = txcsstypes.PointerShapeCrosshair

// PointerShape values.
const PointerShapeDefault = txcsstypes.PointerShapeDefault

// PointerShape values.
const PointerShapeEResize = txcsstypes.PointerShapeEResize

// PointerShape values.
const PointerShapeEWResize = txcsstypes.PointerShapeEWResize

// PointerShape values.
const PointerShapeGrab = txcsstypes.PointerShapeGrab

// PointerShape values.
const PointerShapeGrabbing = txcsstypes.PointerShapeGrabbing

// PointerShape values.
const PointerShapeHelp = txcsstypes.PointerShapeHelp

// PointerShape values.
const PointerShapeMove = txcsstypes.PointerShapeMove

// PointerShape values.
const PointerShapeNEResize = txcsstypes.PointerShapeNEResize

// PointerShape values.
const PointerShapeNESWResize = txcsstypes.PointerShapeNESWResize

// PointerShape values.
const PointerShapeNResize = txcsstypes.PointerShapeNResize

// PointerShape values.
const PointerShapeNSResize = txcsstypes.PointerShapeNSResize

// PointerShape values.
const PointerShapeNWResize = txcsstypes.PointerShapeNWResize

// PointerShape values.
const PointerShapeNWSEResize = txcsstypes.PointerShapeNWSEResize

// PointerShape values.
const PointerShapeNoDrop = txcsstypes.PointerShapeNoDrop

// PointerShape values.
const PointerShapeNotAllowed = txcsstypes.PointerShapeNotAllowed

// PointerShape values.
const PointerShapePointer = txcsstypes.PointerShapePointer

// PointerShape values.
const PointerShapeProgress = txcsstypes.PointerShapeProgress

// PointerShape values.
const PointerShapeSEResize = txcsstypes.PointerShapeSEResize

// PointerShape values.
const PointerShapeSResize = txcsstypes.PointerShapeSResize

// PointerShape values.
const PointerShapeSWResize = txcsstypes.PointerShapeSWResize

// PointerShape values.
const PointerShapeText = txcsstypes.PointerShapeText

// PointerShape values.
const PointerShapeVerticalText = txcsstypes.PointerShapeVerticalText

// PointerShape values.
const PointerShapeWResize = txcsstypes.PointerShapeWResize

// PointerShape values.
const PointerShapeWait = txcsstypes.PointerShapeWait

// PointerShape values.
const PointerShapeZoomIn = txcsstypes.PointerShapeZoomIn

// PointerShape values.
const PointerShapeZoomOut = txcsstypes.PointerShapeZoomOut

// Position is the CSS position mode (Python's Position literal).
type Position = txcsstypes.Position

// Position values.
const PositionAbsolute = txcsstypes.PositionAbsolute

// Position values.
const PositionRelative = txcsstypes.PositionRelative

// ScrollbarGutter is the scrollbar gutter behavior (Python's ScrollbarGutter
// literal).
type ScrollbarGutter = txcsstypes.ScrollbarGutter

// ScrollbarGutter values.
const ScrollbarGutterAuto = txcsstypes.ScrollbarGutterAuto

// ScrollbarGutter values.
const ScrollbarGutterStable = txcsstypes.ScrollbarGutterStable

// ScrollbarVisibility is the scrollbar visibility (Python's ScrollbarVisibility
// literal).
type ScrollbarVisibility = txcsstypes.ScrollbarVisibility

// ScrollbarVisibility values.
const ScrollbarVisibilityHidden = txcsstypes.ScrollbarVisibilityHidden

// ScrollbarVisibility values.
const ScrollbarVisibilityVisible = txcsstypes.ScrollbarVisibilityVisible

// Specificity3 is a CSS specificity triple (Python's
// `Specificity3 = Tuple[int, int, int]`).
//
// Go arrays are comparable with ==, but do not support the ordering operators
// that Python tuples have; use Compare or Less to order specificities.
type Specificity3 = txcsstypes.Specificity3

// Specificity6 is a CSS specificity with tie breakers (Python's
// `Specificity6 = Tuple[int, int, int, int, int, int]`).
type Specificity6 = txcsstypes.Specificity6

// TextAlign is the text alignment (Python's TextAlign literal).
type TextAlign = txcsstypes.TextAlign

// TextAlign values.
const TextAlignCenter = txcsstypes.TextAlignCenter

// TextAlign values.
const TextAlignEnd = txcsstypes.TextAlignEnd

// TextAlign values.
const TextAlignJustify = txcsstypes.TextAlignJustify

// TextAlign values.
const TextAlignLeft = txcsstypes.TextAlignLeft

// TextAlign values.
const TextAlignRight = txcsstypes.TextAlignRight

// TextAlign values.
const TextAlignStart = txcsstypes.TextAlignStart

// TextOverflow is the text overflow mode (Python's TextOverflow literal).
type TextOverflow = txcsstypes.TextOverflow

// TextOverflow values.
const TextOverflowClip = txcsstypes.TextOverflowClip

// TextOverflow values.
const TextOverflowEllipsis = txcsstypes.TextOverflowEllipsis

// TextOverflow values.
const TextOverflowFold = txcsstypes.TextOverflowFold

// TextWrap is the text wrapping mode (Python's TextWrap literal).
type TextWrap = txcsstypes.TextWrap

// TextWrap values.
const TextWrapNoWrap = txcsstypes.TextWrapNoWrap

// TextWrap values.
const TextWrapWrap = txcsstypes.TextWrapWrap

// Visibility is the visibility of a widget (Python's Visibility literal).
type Visibility = txcsstypes.Visibility

// Visibility values.
const VisibilityHidden = txcsstypes.VisibilityHidden

// Visibility values.
const VisibilityInherit = txcsstypes.VisibilityInherit

// Visibility values.
const VisibilityInitial = txcsstypes.VisibilityInitial

// Visibility values.
const VisibilityVisible = txcsstypes.VisibilityVisible

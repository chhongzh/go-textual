package textual

// Compatibility facade for package cssconstants.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txcssconstants "github.com/chhongzh/go-textualize/css/constants"
)

// Hatches maps hatch names to the character used to draw them (Python's
// HATCHES).
var Hatches = txcssconstants.Hatches

// ValidAlignHorizontal is the set of valid horizontal alignment values
// (Python's VALID_ALIGN_HORIZONTAL).
var ValidAlignHorizontal = txcssconstants.ValidAlignHorizontal

// ValidAlignVertical is the set of valid vertical alignment values (Python's
// VALID_ALIGN_VERTICAL).
var ValidAlignVertical = txcssconstants.ValidAlignVertical

// ValidBorder is the set of valid border types (Python's VALID_BORDER).
var ValidBorder = txcssconstants.ValidBorder

// ValidBoxSizing is the set of valid box-sizing values (Python's
// VALID_BOX_SIZING).
var ValidBoxSizing = txcssconstants.ValidBoxSizing

// ValidConstrain is the set of valid constrain values (Python's
// VALID_CONSTRAIN).
var ValidConstrain = txcssconstants.ValidConstrain

// ValidDisplay is the set of valid values for the display property (Python's
// VALID_DISPLAY).
var ValidDisplay = txcssconstants.ValidDisplay

// ValidEdge is the set of valid dock edges (Python's VALID_EDGE).
var ValidEdge = txcssconstants.ValidEdge

// ValidExpand is the set of valid expand values (Python's VALID_EXPAND).
var ValidExpand = txcssconstants.ValidExpand

// ValidHatch is the set of valid hatch names (Python's VALID_HATCH).
var ValidHatch = txcssconstants.ValidHatch

// ValidKeyline is the set of valid keyline types (Python's VALID_KEYLINE).
var ValidKeyline = txcssconstants.ValidKeyline

// ValidLayout is the set of valid layout names (Python's VALID_LAYOUT).
var ValidLayout = txcssconstants.ValidLayout

// ValidOverflow is the set of valid overflow values (Python's VALID_OVERFLOW).
var ValidOverflow = txcssconstants.ValidOverflow

// ValidOverlay is the set of valid overlay values (Python's VALID_OVERLAY).
var ValidOverlay = txcssconstants.ValidOverlay

// ValidPointer is the set of valid mouse pointer shape values (Python's
// VALID_POINTER).
var ValidPointer = txcssconstants.ValidPointer

// ValidPosition is the set of valid position values (Python's VALID_POSITION).
var ValidPosition = txcssconstants.ValidPosition

// ValidPseudoClasses is the set of valid CSS pseudo-classes (Python's
// VALID_PSEUDO_CLASSES).
var ValidPseudoClasses = txcssconstants.ValidPseudoClasses

// ValidScrollbarGutter is the set of valid scrollbar-gutter values (Python's
// VALID_SCROLLBAR_GUTTER).
var ValidScrollbarGutter = txcssconstants.ValidScrollbarGutter

// ValidScrollbarVisibility is the set of valid scrollbar visibility values
// (Python's VALID_SCROLLBAR_VISIBILITY).
var ValidScrollbarVisibility = txcssconstants.ValidScrollbarVisibility

// ValidStyleFlags is the set of valid style flag names (Python's
// VALID_STYLE_FLAGS).
var ValidStyleFlags = txcssconstants.ValidStyleFlags

// ValidTextAlign is the set of valid text-align values (Python's
// VALID_TEXT_ALIGN).
var ValidTextAlign = txcssconstants.ValidTextAlign

// ValidTextOverflow is the set of valid text-overflow values (Python's
// VALID_TEXT_OVERFLOW).
var ValidTextOverflow = txcssconstants.ValidTextOverflow

// ValidTextWrap is the set of valid text-wrap values (Python's
// VALID_TEXT_WRAP).
var ValidTextWrap = txcssconstants.ValidTextWrap

// ValidVisibility is the set of valid values for the visibility property
// (Python's VALID_VISIBILITY).
var ValidVisibility = txcssconstants.ValidVisibility

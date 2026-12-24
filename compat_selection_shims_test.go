package textual

// Test-only compatibility shims for unexported names moved to package selection.

import (
	txselection "github.com/chhongzh/go-textualize/selection"
)

var selectionCommonAncestor = txselection.SelectionCommonAncestor

var selectionDeref = txselection.SelectionDeref

var selectionField = txselection.SelectionField

var selectionGet = txselection.SelectionGet

var selectionGetBool = txselection.SelectionGetBool

var selectionGetChildren = txselection.SelectionGetChildren

var selectionGetInt = txselection.SelectionGetInt

var selectionGetOffset = txselection.SelectionGetOffset

var selectionGetRegion = txselection.SelectionGetRegion

var selectionIntAt = txselection.SelectionIntAt

var selectionIsScreen = txselection.SelectionIsScreen

var selectionMethod = txselection.SelectionMethod

var selectionOffsetLessEqual = txselection.SelectionOffsetLessEqual

var selectionOrderKey = txselection.SelectionOrderKey

var selectionRuneSlice = txselection.SelectionRuneSlice

var selectionSameWidget = txselection.SelectionSameWidget

var selectionSplitLines = txselection.SelectionSplitLines

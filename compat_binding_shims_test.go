package textual

// Test-only compatibility shims for unexported names moved to package binding.

import (
	txbinding "github.com/chhongzh/go-textualize/binding"
)

type actionLiteralNode = txbinding.ActionLiteralNode

type actionLiteralParser = txbinding.ActionLiteralParser

const actionNodeBinary = txbinding.ActionNodeBinary

const actionNodeConstant = txbinding.ActionNodeConstant

var actionNumberFromFloat = txbinding.ActionNumberFromFloat

type actionNumberPart = txbinding.ActionNumberPart

var actionNumberPartEqual = txbinding.ActionNumberPartEqual

var actionNumberParts = txbinding.ActionNumberParts

var actionParsePyFloat = txbinding.ActionParsePyFloat

var actionParsePyInt = txbinding.ActionParsePyInt

var actionStringPrefix = txbinding.ActionStringPrefix

var actionValueHashable = txbinding.ActionValueHashable

var actionValuesEqual = txbinding.ActionValuesEqual

var convertActionLiteral = txbinding.ConvertActionLiteral

var decodeBytesEscape = txbinding.DecodeBytesEscape

var decodeStrEscape = txbinding.DecodeStrEscape

var evalActionLiteral = txbinding.EvalActionLiteral

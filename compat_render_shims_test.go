package textual

// Test-only compatibility shims for unexported names moved to package render.

import (
	txrender "github.com/chhongzh/go-textualize/render"
)

var applyOpacity = txrender.ApplyOpacityX

var canvasLineTypeValue = txrender.CanvasLineTypeValue

var canvasPySlice = txrender.CanvasPySlice

var ratClone = txrender.RatClone

var stripColorFromRich = txrender.StripColorFromRich

var stripRepeatSpaces = txrender.StripRepeatSpaces

var stripRichColor = txrender.StripRichColor

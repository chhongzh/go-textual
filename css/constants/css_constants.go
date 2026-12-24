package cssconstants

// This file is a faithful Go port of textual/css/constants.py.
//
// Python's `Final` sets of valid string values are represented as
// `map[string]struct{}` sets (the idiomatic Go set type). Membership is
// tested with the two-value map lookup:
//
//	if _, ok := ValidDisplay[value]; ok { ... }

// CSS keyword values shared by several validation sets.
const (
	valueNone  = "none"
	valueLeft  = "left"
	valueRight = "right"
)

// ValidVisibility is the set of valid values for the visibility property
// (Python's VALID_VISIBILITY).
var ValidVisibility = map[string]struct{}{
	"visible": {},
	"hidden":  {},
}

// ValidDisplay is the set of valid values for the display property (Python's
// VALID_DISPLAY).
var ValidDisplay = map[string]struct{}{
	"block":   {},
	valueNone: {},
}

// ValidBorder is the set of valid border types (Python's VALID_BORDER).
var ValidBorder = map[string]struct{}{
	"ascii":   {},
	"blank":   {},
	"dashed":  {},
	"double":  {},
	"heavy":   {},
	"hidden":  {},
	"hkey":    {},
	"inner":   {},
	valueNone: {},
	"outer":   {},
	"panel":   {},
	"round":   {},
	"solid":   {},
	"tall":    {},
	"tab":     {},
	"thick":   {},
	"block":   {},
	"vkey":    {},
	"wide":    {},
}

// ValidEdge is the set of valid dock edges (Python's VALID_EDGE).
var ValidEdge = map[string]struct{}{
	"top":      {},
	valueRight: {},
	"bottom":   {},
	valueLeft:  {},
	valueNone:  {},
}

// ValidLayout is the set of valid layout names (Python's VALID_LAYOUT).
var ValidLayout = map[string]struct{}{
	"vertical":   {},
	"horizontal": {},
	"grid":       {},
	"stream":     {},
}

// ValidBoxSizing is the set of valid box-sizing values (Python's
// VALID_BOX_SIZING).
var ValidBoxSizing = map[string]struct{}{
	"border-box":  {},
	"content-box": {},
}

// ValidOverflow is the set of valid overflow values (Python's VALID_OVERFLOW).
var ValidOverflow = map[string]struct{}{
	"scroll": {},
	"hidden": {},
	"auto":   {},
}

// ValidAlignHorizontal is the set of valid horizontal alignment values
// (Python's VALID_ALIGN_HORIZONTAL).
var ValidAlignHorizontal = map[string]struct{}{
	valueLeft:  {},
	"center":   {},
	valueRight: {},
}

// ValidAlignVertical is the set of valid vertical alignment values (Python's
// VALID_ALIGN_VERTICAL).
var ValidAlignVertical = map[string]struct{}{
	"top":    {},
	"middle": {},
	"bottom": {},
}

// ValidPosition is the set of valid position values (Python's VALID_POSITION).
var ValidPosition = map[string]struct{}{
	"relative": {},
	"absolute": {},
}

// ValidTextAlign is the set of valid text-align values (Python's
// VALID_TEXT_ALIGN).
var ValidTextAlign = map[string]struct{}{
	"start":    {},
	"end":      {},
	valueLeft:  {},
	valueRight: {},
	"center":   {},
	"justify":  {},
}

// ValidScrollbarGutter is the set of valid scrollbar-gutter values (Python's
// VALID_SCROLLBAR_GUTTER).
var ValidScrollbarGutter = map[string]struct{}{
	"auto":   {},
	"stable": {},
}

// ValidStyleFlags is the set of valid style flag names (Python's
// VALID_STYLE_FLAGS).
var ValidStyleFlags = map[string]struct{}{
	"b":         {},
	"blink":     {},
	"bold":      {},
	"dim":       {},
	"i":         {},
	"italic":    {},
	valueNone:   {},
	"not":       {},
	"o":         {},
	"overline":  {},
	"reverse":   {},
	"strike":    {},
	"u":         {},
	"underline": {},
	"uu":        {},
}

// ValidPseudoClasses is the set of valid CSS pseudo-classes (Python's
// VALID_PSEUDO_CLASSES).
var ValidPseudoClasses = map[string]struct{}{
	"ansi":          {},
	"blur":          {},
	"can-focus":     {},
	"dark":          {},
	"disabled":      {},
	"enabled":       {},
	"focus-within":  {},
	"focus":         {},
	"hover":         {},
	"inline":        {},
	"light":         {},
	"nocolor":       {},
	"first-of-type": {},
	"last-of-type":  {},
	"first-child":   {},
	"last-child":    {},
	"odd":           {},
	"even":          {},
	"empty":         {},
}

// ValidOverlay is the set of valid overlay values (Python's VALID_OVERLAY).
var ValidOverlay = map[string]struct{}{
	valueNone: {},
	"screen":  {},
}

// ValidConstrain is the set of valid constrain values (Python's
// VALID_CONSTRAIN).
var ValidConstrain = map[string]struct{}{
	"inflect": {},
	"inside":  {},
	valueNone: {},
}

// ValidKeyline is the set of valid keyline types (Python's VALID_KEYLINE).
var ValidKeyline = map[string]struct{}{
	valueNone: {},
	"thin":    {},
	"heavy":   {},
	"double":  {},
}

// ValidHatch is the set of valid hatch names (Python's VALID_HATCH).
var ValidHatch = map[string]struct{}{
	valueLeft:    {},
	valueRight:   {},
	"cross":      {},
	"vertical":   {},
	"horizontal": {},
}

// ValidTextWrap is the set of valid text-wrap values (Python's
// VALID_TEXT_WRAP).
var ValidTextWrap = map[string]struct{}{
	"wrap":   {},
	"nowrap": {},
}

// ValidTextOverflow is the set of valid text-overflow values (Python's
// VALID_TEXT_OVERFLOW).
var ValidTextOverflow = map[string]struct{}{
	"clip":     {},
	"fold":     {},
	"ellipsis": {},
}

// ValidExpand is the set of valid expand values (Python's VALID_EXPAND).
var ValidExpand = map[string]struct{}{
	"greedy":  {},
	"optimal": {},
}

// ValidScrollbarVisibility is the set of valid scrollbar visibility values
// (Python's VALID_SCROLLBAR_VISIBILITY).
var ValidScrollbarVisibility = map[string]struct{}{
	"visible": {},
	"hidden":  {},
}

// ValidPointer is the set of valid mouse pointer shape values (Python's
// VALID_POINTER).
var ValidPointer = map[string]struct{}{
	"alias":         {},
	"cell":          {},
	"copy":          {},
	"crosshair":     {},
	"default":       {},
	"e-resize":      {},
	"ew-resize":     {},
	"grab":          {},
	"grabbing":      {},
	"help":          {},
	"move":          {},
	"n-resize":      {},
	"ne-resize":     {},
	"nesw-resize":   {},
	"no-drop":       {},
	"not-allowed":   {},
	"ns-resize":     {},
	"nw-resize":     {},
	"nwse-resize":   {},
	"pointer":       {},
	"progress":      {},
	"s-resize":      {},
	"se-resize":     {},
	"sw-resize":     {},
	"text":          {},
	"vertical-text": {},
	"w-resize":      {},
	"wait":          {},
	"zoom-in":       {},
	"zoom-out":      {},
}

// Hatches maps hatch names to the character used to draw them (Python's
// HATCHES).
var Hatches = map[string]string{
	valueLeft:    "╲",
	valueRight:   "╱",
	"cross":      "╳",
	"horizontal": "─",
	"vertical":   "│",
}

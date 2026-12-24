package pycompat

// easing.go is a faithful Go port of textual/_easing.py.
//
// It defines the easing functions used by animations (taken from
// https://easings.net/ and translated from JavaScript), indexed by name in the
// Easing map.

import "math"

// Easing maps an easing name to an easing function.
//
// Every function maps a progress value x (normally in the range 0 to 1) to an
// eased progress value.
var Easing = map[string]func(float64) float64{
	"none": func(x float64) float64 { return 1.0 },
	"round": func(x float64) float64 {
		if x < 0.5 {
			return 0.0
		}
		return 1.0
	},
	"linear":  func(x float64) float64 { return x },
	"in_sine": func(x float64) float64 { return 1 - math.Cos((x*math.Pi)/2) },
	"in_out_sine": func(x float64) float64 {
		return -(math.Cos(x*math.Pi) - 1) / 2
	},
	"out_sine": func(x float64) float64 { return math.Sin((x * math.Pi) / 2) },
	"in_quad":  func(x float64) float64 { return x * x },
	"in_out_quad": func(x float64) float64 {
		if x < 0.5 {
			return 2 * x * x
		}
		return 1 - math.Pow(-2*x+2, 2)/2
	},
	"out_quad": func(x float64) float64 { return 1 - math.Pow(1-x, 2) },
	"in_cubic": func(x float64) float64 { return x * x * x },
	"in_out_cubic": func(x float64) float64 {
		if x < 0.5 {
			return 4 * x * x * x
		}
		return 1 - math.Pow(-2*x+2, 3)/2
	},
	"out_cubic": func(x float64) float64 { return 1 - math.Pow(1-x, 3) },
	"in_quart":  func(x float64) float64 { return math.Pow(x, 4) },
	"in_out_quart": func(x float64) float64 {
		if x < 0.5 {
			return 8 * math.Pow(x, 4)
		}
		return 1 - math.Pow(-2*x+2, 4)/2
	},
	"out_quart": func(x float64) float64 { return 1 - math.Pow(1-x, 4) },
	"in_quint":  func(x float64) float64 { return math.Pow(x, 5) },
	"in_out_quint": func(x float64) float64 {
		if x < 0.5 {
			return 16 * math.Pow(x, 5)
		}
		return 1 - math.Pow(-2*x+2, 5)/2
	},
	"out_quint": func(x float64) float64 { return 1 - math.Pow(1-x, 5) },
	"in_expo": func(x float64) float64 {
		if x != 0 {
			return math.Pow(2, 10*x-10)
		}
		return 0
	},
	"in_out_expo": easingInOutExpo,
	"out_expo": func(x float64) float64 {
		if x != 1 {
			return 1 - math.Pow(2, -10*x)
		}
		return 1
	},
	"in_circ":     func(x float64) float64 { return 1 - math.Sqrt(1-math.Pow(x, 2)) },
	"in_out_circ": easingInOutCirc,
	"out_circ":    func(x float64) float64 { return math.Sqrt(1 - math.Pow(x-1, 2)) },
	"in_back": func(x float64) float64 {
		return 2.70158*math.Pow(x, 3) - 1.70158*math.Pow(x, 2)
	},
	"in_out_back": easingInOutBack,
	"out_back": func(x float64) float64 {
		return 1 + 2.70158*math.Pow(x-1, 3) + 1.70158*math.Pow(x-1, 2)
	},
	"in_elastic":     easingInElastic,
	"in_out_elastic": easingInOutElastic,
	"out_elastic":    easingOutElastic,
	"in_bounce":      easingInBounce,
	"in_out_bounce":  easingInOutBounce,
	"out_bounce":     easingOutBounce,
}

// DefaultEasing is the default easing name (Python's DEFAULT_EASING).
const DefaultEasing = "in_out_cubic"

// DefaultScrollEasing is the default easing name for scrolling (Python's
// DEFAULT_SCROLL_EASING).
const DefaultScrollEasing = "out_cubic"

// GetEasing returns the easing function with the given name, and whether the
// name is known.
func GetEasing(name string) (func(float64) float64, bool) {
	easing, ok := Easing[name]
	return easing, ok
}

// easingInOutExpo implements https://easings.net/#easeInOutExpo.
func easingInOutExpo(x float64) float64 {
	if 0 < x && x < 0.5 {
		return math.Pow(2, 20*x-10) / 2
	} else if 0.5 <= x && x < 1 {
		return (2 - math.Pow(2, -20*x+10)) / 2
	}
	return x
}

// easingInOutCirc implements https://easings.net/#easeInOutCirc.
func easingInOutCirc(x float64) float64 {
	if x < 0.5 {
		return (1 - math.Sqrt(1-math.Pow(2*x, 2))) / 2
	}
	return (math.Sqrt(1-math.Pow(-2*x+2, 2)) + 1) / 2
}

// easingInOutBack implements https://easings.net/#easeInOutBack.
func easingInOutBack(x float64) float64 {
	c := 1.70158 * 1.525
	if x < 0.5 {
		return (math.Pow(2*x, 2) * ((c+1)*2*x - c)) / 2
	}
	return (math.Pow(2*x-2, 2)*((c+1)*(x*2-2)+c) + 2) / 2
}

// easingInElastic implements https://easings.net/#easeInElastic.
func easingInElastic(x float64) float64 {
	c := 2 * math.Pi / 3
	if 0 < x && x < 1 {
		return -math.Pow(2, 10*x-10) * math.Sin((x*10-10.75)*c)
	}
	return x
}

// easingInOutElastic implements https://easings.net/#easeInOutElastic.
func easingInOutElastic(x float64) float64 {
	c := 2 * math.Pi / 4.5
	if 0 < x && x < 0.5 {
		return -(math.Pow(2, 20*x-10) * math.Sin((20*x-11.125)*c)) / 2
	} else if 0.5 <= x && x < 1 {
		return (math.Pow(2, -20*x+10)*math.Sin((20*x-11.125)*c))/2 + 1
	}
	return x
}

// easingOutElastic implements https://easings.net/#easeOutElastic (the Python
// docstring says easeInOutElastic, but the formula is easeOutElastic).
func easingOutElastic(x float64) float64 {
	c := 2 * math.Pi / 3
	if 0 < x && x < 1 {
		return math.Pow(2, -10*x)*math.Sin((x*10-0.75)*c) + 1
	}
	return x
}

// easingOutBounce implements https://easings.net/#easeOutBounce.
func easingOutBounce(x float64) float64 {
	const n, d = 7.5625, 2.75
	switch {
	case x < 1/d:
		return n * x * x
	case x < 2/d:
		shifted := x - 1.5/d
		return n*shifted*shifted + 0.75
	case x < 2.5/d:
		shifted := x - 2.25/d
		return n*shifted*shifted + 0.9375
	default:
		shifted := x - 2.625/d
		return n*shifted*shifted + 0.984375
	}
}

// easingInBounce implements https://easings.net/#easeInBounce.
func easingInBounce(x float64) float64 {
	return 1 - easingOutBounce(1-x)
}

// easingInOutBounce implements https://easings.net/#easeInOutBounce.
func easingInOutBounce(x float64) float64 {
	if x < 0.5 {
		return (1 - easingOutBounce(1-2*x)) / 2
	}
	return (1 + easingOutBounce(2*x-1)) / 2
}

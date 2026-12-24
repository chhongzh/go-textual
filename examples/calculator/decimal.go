package main

// decimal.go implements the subset of Python's decimal.Decimal (with the
// default context: 28 significant digits, ROUND_HALF_EVEN) used by the
// calculator example.

import (
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// decimalPrecision is the default decimal context precision.
const decimalPrecision = 28

// decimal is a finite decimal number: value = (-1)^neg * coeff * 10^exp.
type decimal struct {
	neg   bool
	coeff *big.Int // non-negative
	exp   int
}

var (
	decimalZero = decimal{coeff: big.NewInt(0)}
	decimalOne  = decimal{coeff: big.NewInt(1)}
	decimalNeg1 = decimal{neg: true, coeff: big.NewInt(1)}
)

// pow10 returns 10^n as a *big.Int (n >= 0).
func pow10(n int) *big.Int {
	if n <= 0 {
		return big.NewInt(1)
	}
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
}

// parseDecimal parses a decimal string such as "12", "-0.50", ".5", "5." or
// "1e3" (Python's Decimal(str)).
func parseDecimal(text string) (decimal, error) {
	original := text
	s := text
	neg := false
	if strings.HasPrefix(s, "+") {
		s = s[1:]
	} else if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	exp := 0
	if index := strings.IndexAny(s, "eE"); index >= 0 {
		parsed, err := strconv.Atoi(s[index+1:])
		if err != nil {
			return decimal{}, fmt.Errorf("InvalidOperation: %q", original)
		}
		exp = parsed
		s = s[:index]
	}
	intPart, fracPart := s, ""
	if index := strings.IndexByte(s, '.'); index >= 0 {
		intPart, fracPart = s[:index], s[index+1:]
		if strings.Contains(fracPart, ".") {
			return decimal{}, fmt.Errorf("InvalidOperation: %q", original)
		}
	}
	digits := intPart + fracPart
	if digits == "" {
		return decimal{}, fmt.Errorf("InvalidOperation: %q", original)
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return decimal{}, fmt.Errorf("InvalidOperation: %q", original)
		}
	}
	coeff, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		return decimal{}, fmt.Errorf("InvalidOperation: %q", original)
	}
	exp -= len(fracPart)
	return decimal{neg: neg, coeff: coeff, exp: exp}, nil
}

// mustParseDecimal parses text, panicking on invalid input (like Python's
// uncaught decimal.InvalidOperation).
func mustParseDecimal(text string) decimal {
	value, err := parseDecimal(text)
	if err != nil {
		panic(err)
	}
	return value
}

// String formats the decimal as Python's str(Decimal) does.
func (d decimal) String() string {
	if d.coeff == nil {
		d.coeff = big.NewInt(0)
	}
	sign := ""
	if d.neg {
		sign = "-"
	}
	digits := d.coeff.String()
	leftDigits := d.exp + len(digits)
	if d.exp <= 0 && leftDigits > -6 {
		switch {
		case d.exp == 0:
			return sign + digits
		case leftDigits > 0:
			return sign + digits[:leftDigits] + "." + digits[leftDigits:]
		default:
			return sign + "0." + strings.Repeat("0", -leftDigits) + digits
		}
	}
	exponent := leftDigits - 1
	mantissa := digits[:1]
	if len(digits) > 1 {
		mantissa += "." + digits[1:]
	}
	expSign := "+"
	if exponent < 0 {
		expSign = "-"
		exponent = -exponent
	}
	return sign + mantissa + "E" + expSign + strconv.Itoa(exponent)
}

// roundDecimal rounds a sign/magnitude/exp value to decimalPrecision digits
// using ROUND_HALF_EVEN.
func roundDecimal(neg bool, coeff *big.Int, exp int) decimal {
	if coeff.Sign() == 0 {
		return decimal{neg: neg, coeff: big.NewInt(0), exp: exp}
	}
	digits := len(coeff.String())
	if digits > decimalPrecision {
		drop := digits - decimalPrecision
		divisor := pow10(drop)
		quotient, remainder := new(big.Int).QuoRem(coeff, divisor, new(big.Int))
		twice := new(big.Int).Lsh(remainder, 1)
		switch comparison := twice.Cmp(divisor); {
		case comparison > 0:
			quotient.Add(quotient, big.NewInt(1))
		case comparison == 0 && quotient.Bit(0) == 1:
			quotient.Add(quotient, big.NewInt(1))
		}
		coeff = quotient
		exp += drop
		if len(coeff.String()) > decimalPrecision {
			coeff = new(big.Int).Quo(coeff, big.NewInt(10))
			exp++
		}
	}
	return decimal{neg: neg, coeff: coeff, exp: exp}
}

// negated returns -d (as in Python, Decimal("-0") negated is "0").
func (d decimal) negated() decimal {
	return decimal{neg: !d.neg, coeff: new(big.Int).Set(d.coeff), exp: d.exp}
}

// add returns d + other.
func (d decimal) add(other decimal) decimal {
	exp := d.exp
	if other.exp < exp {
		exp = other.exp
	}
	left := new(big.Int).Mul(d.coeff, pow10(d.exp-exp))
	right := new(big.Int).Mul(other.coeff, pow10(other.exp-exp))
	if d.neg {
		left.Neg(left)
	}
	if other.neg {
		right.Neg(right)
	}
	sum := new(big.Int).Add(left, right)
	if sum.Sign() == 0 {
		return roundDecimal(d.neg && other.neg, new(big.Int), exp)
	}
	return roundDecimal(sum.Sign() < 0, sum.Abs(sum), exp)
}

// sub returns d - other.
func (d decimal) sub(other decimal) decimal {
	return d.add(other.negated())
}

// mul returns d * other.
func (d decimal) mul(other decimal) decimal {
	coeff := new(big.Int).Mul(d.coeff, other.coeff)
	return roundDecimal(d.neg != other.neg, coeff, d.exp+other.exp)
}

// div returns d / other using the default decimal context (precision 28,
// ROUND_HALF_EVEN), or an error on division by zero.
func (d decimal) div(other decimal) (decimal, error) {
	if other.coeff.Sign() == 0 {
		return decimal{}, errors.New("DivisionByZero")
	}
	neg := d.neg != other.neg
	idealExp := d.exp - other.exp
	if d.coeff.Sign() == 0 {
		return decimal{neg: neg, coeff: big.NewInt(0), exp: idealExp}, nil
	}
	numerator := d.coeff
	denominator := other.coeff

	// k = floor(log10(numerator / denominator)).
	k := len(numerator.String()) - len(denominator.String())
	var compare int
	if k >= 0 {
		compare = numerator.Cmp(new(big.Int).Mul(denominator, pow10(k)))
	} else {
		compare = new(big.Int).Mul(numerator, pow10(-k)).Cmp(denominator)
	}
	if compare < 0 {
		k--
	}
	adjustedExp := k + idealExp
	// Scale so the quotient has decimalPrecision digits.
	shift := (decimalPrecision - 1) - k
	scaledNum := numerator
	scaledDen := denominator
	if shift >= 0 {
		scaledNum = new(big.Int).Mul(numerator, pow10(shift))
	} else {
		scaledDen = new(big.Int).Mul(denominator, pow10(-shift))
	}
	quotient, remainder := new(big.Int).QuoRem(scaledNum, scaledDen, new(big.Int))
	if remainder.Sign() != 0 {
		twice := new(big.Int).Lsh(remainder, 1)
		switch comparison := twice.Cmp(scaledDen); {
		case comparison > 0:
			quotient.Add(quotient, big.NewInt(1))
		case comparison == 0 && quotient.Bit(0) == 1:
			quotient.Add(quotient, big.NewInt(1))
		}
	}
	exp := adjustedExp - (decimalPrecision - 1)
	if len(quotient.String()) > decimalPrecision {
		quotient = new(big.Int).Quo(quotient, big.NewInt(10))
		exp++
	}
	if remainder.Sign() == 0 {
		// Exact quotient: trailing zeros are removed down to the ideal
		// exponent, as Python's Decimal division does.
		ten := big.NewInt(10)
		mod := new(big.Int)
		for exp < idealExp && quotient.Sign() != 0 {
			q, r := new(big.Int).QuoRem(quotient, ten, mod)
			if r.Sign() != 0 {
				break
			}
			quotient = q
			exp++
		}
	}
	return decimal{neg: neg, coeff: quotient, exp: exp}, nil
}

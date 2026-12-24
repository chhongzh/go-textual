package textual

import (
	txpycompat "github.com/chhongzh/go-textualize/internal/pycompat"
)

import (
	txkeys "github.com/chhongzh/go-textualize/keys"
)

// actions.go is a faithful Go port of textual/actions.py.
//
// Python's parse() extracts an action name, optional namespace and an argument
// tuple from an action string such as "quit", "app.quit()" or
// "foo.bar(1, 'two', (3, 4))". Arguments are decoded with ast.literal_eval, so
// only Python literal expressions are accepted; this file contains a small
// recursive-descent parser implementing the subset of Python expression
// syntax that literal_eval accepts.
//
// Go value mapping for parsed literals:
//
//	None        -> nil
//	True/False  -> bool
//	int         -> int (or *big.Int when it does not fit in an int)
//	float       -> float64
//	complex     -> complex128
//	str         -> string
//	bytes       -> []byte
//	tuple       -> ActionTuple
//	list        -> []any
//	set         -> ActionSet
//	dict        -> ActionDict
//	Ellipsis    -> ActionEllipsis

import (
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ActionParseResult is the parsed form of an action string: its namespace,
// action name and the tuple of arguments.
//
// In Python this is the tuple[str, str, tuple[object, ...]] alias
// ActionParseResult.
type ActionParseResult struct {
	// Namespace is the action namespace (the part before the last "."), or
	// "" when the action has no namespace.
	Namespace string
	// Name is the action name (the part after the last ".").
	Name string
	// Arguments are the positional arguments from the action call.
	Arguments []any
}

// SkipAction is returned/raised by an action to skip the action and allow any
// parent bindings to run (Python: textual.actions.SkipAction).
type SkipAction struct {
	Message string
}

// NewSkipAction creates a SkipAction with an optional message.
func NewSkipAction(message ...string) *SkipAction {
	action := &SkipAction{}
	if len(message) > 0 {
		action.Message = message[0]
	}
	return action
}

// Error implements the error interface.
func (e *SkipAction) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "skip action"
}

// ActionError is returned when an action string has invalid syntax
// (Python: textual.actions.ActionError).
type ActionError struct {
	Message string
}

// NewActionError creates an ActionError with the given message.
func NewActionError(message string) *ActionError { return &ActionError{Message: message} }

// Error implements the error interface.
func (e *ActionError) Error() string { return e.Message }

// reActionArgs matches an action with arguments (Python: re_action_args).
//
// Python's \w matches Unicode word characters, so letters and numbers of any
// script are accepted; the trailing .* is greedy and, as in Python, does not
// match newlines.
var reActionArgs = regexp.MustCompile(`^([\p{L}\p{N}_\.]+)\((.*)\)`)

// ActionTuple is a Python tuple appearing in action arguments.
type ActionTuple []any

// ActionSet is a Python set appearing in action arguments.
type ActionSet []any

// ActionDictEntry is one key/value pair of a Python dict action argument.
type ActionDictEntry struct {
	Key   any
	Value any
}

// ActionDict is a Python dict appearing in action arguments. Insertion order
// is preserved.
type ActionDict []ActionDictEntry

// ActionEllipsisType is the type of Python's Ellipsis literal (...).
type ActionEllipsisType struct{}

// ActionEllipsis is the value of a Python Ellipsis literal in action arguments.
var ActionEllipsis = ActionEllipsisType{}

// String implements fmt.Stringer.
func (ActionEllipsisType) String() string { return "Ellipsis" }

// ParseAction parses an action string into its namespace, name and arguments
// (Python: textual.actions.parse).
//
// It returns an *ActionError if the action arguments cannot be parsed as a
// Python literal.
func ParseAction(action string) (ActionParseResult, error) {
	var result ActionParseResult

	argsMatch := reActionArgs.FindStringSubmatch(action)
	actionName := action
	var actionArgs []any
	if argsMatch != nil {
		actionName = argsMatch[1]
		actionArgsString := argsMatch[2]
		if actionArgsString != "" {
			// Wrap in a tuple to disambiguate a comma-separated list of
			// values from a single tuple argument, exactly as Python does.
			value, err := evalActionLiteral("(" + actionArgsString + ",)")
			if err != nil {
				return ActionParseResult{}, NewActionError(fmt.Sprintf(
					"unable to parse %s in action %s",
					txpycompat.StrRepr(actionArgsString),
					txpycompat.StrRepr(action),
				))
			}
			tuple, ok := value.(ActionTuple)
			if !ok {
				return ActionParseResult{}, NewActionError(fmt.Sprintf(
					"unable to parse %s in action %s",
					txpycompat.StrRepr(actionArgsString),
					txpycompat.StrRepr(action),
				))
			}
			actionArgs = []any(tuple)
		} else {
			actionArgs = []any{}
		}
	} else {
		actionArgs = []any{}
	}

	namespace := ""
	if index := strings.LastIndex(actionName, "."); index >= 0 {
		namespace = actionName[:index]
		actionName = actionName[index+1:]
	}

	result.Namespace = namespace
	result.Name = actionName
	result.Arguments = actionArgs
	return result, nil
}

// ---------------------------------------------------------------------------
// Python literal parser (ast.literal_eval subset)
// ---------------------------------------------------------------------------

type actionLiteralKind int

const (
	actionNodeConstant actionLiteralKind = iota
	actionNodeTuple
	actionNodeList
	actionNodeSet
	actionNodeDict
	actionNodeName
	actionNodeCall
	actionNodeUnary
	actionNodeBinary
)

type actionLiteralNode struct {
	kind     actionLiteralKind
	value    any // constant value, operator or name
	left     *actionLiteralNode
	right    *actionLiteralNode
	elts     []actionLiteralNode
	keys     []actionLiteralNode
	values   []actionLiteralNode
	funcName string
}

var errActionLiteral = fmt.Errorf("invalid Python literal")

type actionLiteralParser struct {
	src string
	pos int
}

// evalActionLiteral evaluates a Python literal expression (mirroring
// ast.literal_eval).
func evalActionLiteral(source string) (any, error) {
	parser := &actionLiteralParser{src: source}
	node, err := parser.parseTop()
	if err != nil {
		return nil, err
	}
	parser.skipSpace()
	if parser.pos != len(parser.src) {
		return nil, errActionLiteral
	}
	return convertActionLiteral(&node)
}

func (p *actionLiteralParser) eof() bool { return p.pos >= len(p.src) }

func (p *actionLiteralParser) peek() byte {
	if p.pos < len(p.src) {
		return p.src[p.pos]
	}
	return 0
}

func (p *actionLiteralParser) skipSpace() {
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case ' ', '\t', '\n', '\r', '\f', '\v':
			p.pos++
		default:
			return
		}
	}
}

// parseTop parses a top-level expression, including a bare tuple "1, 2".
func (p *actionLiteralParser) parseTop() (actionLiteralNode, error) {
	first, err := p.parseExpression()
	if err != nil {
		return actionLiteralNode{}, err
	}
	p.skipSpace()
	if p.peek() != ',' {
		return first, nil
	}
	elements := []actionLiteralNode{first}
	for p.peek() == ',' {
		p.pos++
		p.skipSpace()
		if p.eof() {
			break
		}
		element, err := p.parseExpression()
		if err != nil {
			return actionLiteralNode{}, err
		}
		elements = append(elements, element)
		p.skipSpace()
	}
	return actionLiteralNode{kind: actionNodeTuple, elts: elements}, nil
}

// parseExpression parses unary expressions joined by binary + and -.
func (p *actionLiteralParser) parseExpression() (actionLiteralNode, error) {
	left, err := p.parseUnary()
	if err != nil {
		return actionLiteralNode{}, err
	}
	for {
		p.skipSpace()
		operator := p.peek()
		if operator != '+' && operator != '-' {
			break
		}
		p.pos++
		right, err := p.parseUnary()
		if err != nil {
			return actionLiteralNode{}, err
		}
		leftCopy := left
		rightCopy := right
		left = actionLiteralNode{
			kind:  actionNodeBinary,
			value: string(operator),
			left:  &leftCopy,
			right: &rightCopy,
		}
	}
	return left, nil
}

func (p *actionLiteralParser) parseUnary() (actionLiteralNode, error) {
	p.skipSpace()
	operator := p.peek()
	if operator == '+' || operator == '-' {
		p.pos++
		operand, err := p.parseUnary()
		if err != nil {
			return actionLiteralNode{}, err
		}
		return actionLiteralNode{
			kind:  actionNodeUnary,
			value: string(operator),
			elts:  []actionLiteralNode{operand},
		}, nil
	}
	return p.parsePrimary()
}

func (p *actionLiteralParser) parsePrimary() (actionLiteralNode, error) {
	p.skipSpace()
	if p.eof() {
		return actionLiteralNode{}, errActionLiteral
	}
	c := p.peek()

	// Parenthesised expression or tuple.
	if c == '(' {
		return p.parseParen()
	}
	// List.
	if c == '[' {
		return p.parseList()
	}
	// Dict or set.
	if c == '{' {
		return p.parseDictOrSet()
	}
	// String literal (possibly prefixed with r/u/b...).
	if c == '\'' || c == '"' {
		return p.parseStringLiteral()
	}
	if _, _, ok := actionStringPrefix(p.src, p.pos); ok {
		return p.parseStringLiteral()
	}
	// Ellipsis.
	if c == '.' {
		if strings.HasPrefix(p.src[p.pos:], "...") {
			p.pos += 3
			return actionLiteralNode{kind: actionNodeConstant, value: ActionEllipsis}, nil
		}
		if p.pos+1 < len(p.src) && isDecimalDigit(p.src[p.pos+1]) {
			return p.parseNumber()
		}
		return actionLiteralNode{}, errActionLiteral
	}
	// Number.
	if isDecimalDigit(c) {
		return p.parseNumber()
	}
	// Identifier, keyword literal or call.
	r, _ := utf8.DecodeRuneInString(p.src[p.pos:])
	if r == '_' || unicode.IsLetter(r) {
		return p.parseNameOrCall()
	}
	return actionLiteralNode{}, errActionLiteral
}

func (p *actionLiteralParser) parseParen() (actionLiteralNode, error) {
	p.pos++ // consume '('
	p.skipSpace()
	if p.peek() == ')' {
		p.pos++
		return actionLiteralNode{kind: actionNodeTuple}, nil
	}
	first, err := p.parseExpression()
	if err != nil {
		return actionLiteralNode{}, err
	}
	p.skipSpace()
	if p.peek() == ',' {
		elements := []actionLiteralNode{first}
		for p.peek() == ',' {
			p.pos++
			p.skipSpace()
			if p.peek() == ')' {
				break
			}
			element, err := p.parseExpression()
			if err != nil {
				return actionLiteralNode{}, err
			}
			elements = append(elements, element)
			p.skipSpace()
		}
		if p.peek() != ')' {
			return actionLiteralNode{}, errActionLiteral
		}
		p.pos++
		return actionLiteralNode{kind: actionNodeTuple, elts: elements}, nil
	}
	if p.peek() != ')' {
		return actionLiteralNode{}, errActionLiteral
	}
	p.pos++
	return first, nil
}

func (p *actionLiteralParser) parseList() (actionLiteralNode, error) {
	p.pos++ // consume '['
	p.skipSpace()
	elements := []actionLiteralNode{}
	if p.peek() == ']' {
		p.pos++
		return actionLiteralNode{kind: actionNodeList, elts: elements}, nil
	}
	for {
		element, err := p.parseExpression()
		if err != nil {
			return actionLiteralNode{}, err
		}
		elements = append(elements, element)
		p.skipSpace()
		if p.peek() != ',' {
			break
		}
		p.pos++
		p.skipSpace()
		if p.peek() == ']' {
			break
		}
	}
	if p.peek() != ']' {
		return actionLiteralNode{}, errActionLiteral
	}
	p.pos++
	return actionLiteralNode{kind: actionNodeList, elts: elements}, nil
}

func (p *actionLiteralParser) parseDictOrSet() (actionLiteralNode, error) {
	p.pos++ // consume '{'
	p.skipSpace()
	if p.peek() == '}' {
		p.pos++
		return actionLiteralNode{kind: actionNodeDict}, nil
	}
	first, err := p.parseExpression()
	if err != nil {
		return actionLiteralNode{}, err
	}
	p.skipSpace()
	if p.peek() == ':' {
		p.pos++
		firstValue, err := p.parseExpression()
		if err != nil {
			return actionLiteralNode{}, err
		}
		keys := []actionLiteralNode{first}
		values := []actionLiteralNode{firstValue}
		p.skipSpace()
		for p.peek() == ',' {
			p.pos++
			p.skipSpace()
			if p.peek() == '}' {
				break
			}
			key, err := p.parseExpression()
			if err != nil {
				return actionLiteralNode{}, err
			}
			p.skipSpace()
			if p.peek() != ':' {
				return actionLiteralNode{}, errActionLiteral
			}
			p.pos++
			value, err := p.parseExpression()
			if err != nil {
				return actionLiteralNode{}, err
			}
			keys = append(keys, key)
			values = append(values, value)
			p.skipSpace()
		}
		if p.peek() != '}' {
			return actionLiteralNode{}, errActionLiteral
		}
		p.pos++
		return actionLiteralNode{kind: actionNodeDict, keys: keys, values: values}, nil
	}

	// Set literal.
	elements := []actionLiteralNode{first}
	p.skipSpace()
	for p.peek() == ',' {
		p.pos++
		p.skipSpace()
		if p.peek() == '}' {
			break
		}
		element, err := p.parseExpression()
		if err != nil {
			return actionLiteralNode{}, err
		}
		elements = append(elements, element)
		p.skipSpace()
	}
	if p.peek() != '}' {
		return actionLiteralNode{}, errActionLiteral
	}
	p.pos++
	return actionLiteralNode{kind: actionNodeSet, elts: elements}, nil
}

func (p *actionLiteralParser) parseNameOrCall() (actionLiteralNode, error) {
	start := p.pos
	for p.pos < len(p.src) {
		r, size := utf8.DecodeRuneInString(p.src[p.pos:])
		if r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			p.pos += size
			continue
		}
		break
	}
	name := p.src[start:p.pos]
	p.skipSpace()
	if p.peek() == '(' {
		p.pos++ // consume '('
		p.skipSpace()
		args := []actionLiteralNode{}
		if p.peek() == ')' {
			p.pos++
			return actionLiteralNode{kind: actionNodeCall, funcName: name, elts: args}, nil
		}
		for {
			arg, err := p.parseExpression()
			if err != nil {
				return actionLiteralNode{}, err
			}
			args = append(args, arg)
			p.skipSpace()
			if p.peek() != ',' {
				break
			}
			p.pos++
			p.skipSpace()
			if p.peek() == ')' {
				break
			}
		}
		if p.peek() != ')' {
			return actionLiteralNode{}, errActionLiteral
		}
		p.pos++
		return actionLiteralNode{kind: actionNodeCall, funcName: name, elts: args}, nil
	}

	switch name {
	case "True":
		return actionLiteralNode{kind: actionNodeConstant, value: true}, nil
	case "False":
		return actionLiteralNode{kind: actionNodeConstant, value: false}, nil
	case "None":
		return actionLiteralNode{kind: actionNodeConstant, value: nil}, nil
	}
	return actionLiteralNode{kind: actionNodeName, value: name}, nil
}

// ---------------------------------------------------------------------------
// Numbers
// ---------------------------------------------------------------------------

func isDecimalDigit(c byte) bool { return c >= '0' && c <= '9' }

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func hexDigitValue(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	default:
		return int(c-'A') + 10
	}
}

// scanDigitRun scans a Python digitpart: digits optionally separated by single
// underscores. It returns the digits without underscores.
func scanDigitRun(src string, pos int, valid func(byte) bool) (string, int, bool) {
	if pos >= len(src) || !valid(src[pos]) {
		return "", pos, false
	}
	var builder strings.Builder
	index := pos
	for index < len(src) {
		c := src[index]
		if valid(c) {
			builder.WriteByte(c)
			index++
			continue
		}
		if c == '_' && index+1 < len(src) && valid(src[index+1]) {
			index++
			continue
		}
		break
	}
	return builder.String(), index, true
}

func isIdentifierContinueByte(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80
}

func actionParsePyInt(digits string, base int) any {
	if value, err := strconv.ParseInt(digits, base, 64); err == nil {
		return int(value)
	}
	value, ok := new(big.Int).SetString(digits, base)
	if !ok {
		return int(0)
	}
	return value
}

func actionParsePyFloat(text string) (float64, error) {
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		if numErr, ok := err.(*strconv.NumError); ok && numErr.Err == strconv.ErrRange {
			// Python returns inf for overflow (and 0 for underflow), which is
			// what ParseFloat reported alongside ErrRange.
			return value, nil
		}
		return 0, err
	}
	return value, nil
}

func (p *actionLiteralParser) parseNumber() (actionLiteralNode, error) {
	src := p.src

	// Base-prefixed integers.
	if src[p.pos] == '0' && p.pos+1 < len(src) {
		var valid func(byte) bool
		base := 0
		switch src[p.pos+1] {
		case 'x', 'X':
			valid, base = isHexDigit, 16
		case 'b', 'B':
			valid, base = func(c byte) bool { return c == '0' || c == '1' }, 2
		case 'o', 'O':
			valid, base = func(c byte) bool { return c >= '0' && c <= '7' }, 8
		}
		if base != 0 {
			index := p.pos + 2
			if index < len(src) && src[index] == '_' {
				index++
			}
			digits, next, ok := scanDigitRun(src, index, valid)
			if !ok {
				return actionLiteralNode{}, errActionLiteral
			}
			if next < len(src) && isIdentifierContinueByte(src[next]) {
				return actionLiteralNode{}, errActionLiteral
			}
			p.pos = next
			return actionLiteralNode{kind: actionNodeConstant, value: actionParsePyInt(digits, base)}, nil
		}
	}

	intPart := ""
	index := p.pos
	if src[index] != '.' {
		digits, next, ok := scanDigitRun(src, index, isDecimalDigit)
		if !ok {
			return actionLiteralNode{}, errActionLiteral
		}
		intPart = digits
		index = next
	}
	isFloat := false
	fracPart := ""
	if index < len(src) && src[index] == '.' {
		isFloat = true
		index++
		if index < len(src) && isDecimalDigit(src[index]) {
			digits, next, ok := scanDigitRun(src, index, isDecimalDigit)
			if !ok {
				return actionLiteralNode{}, errActionLiteral
			}
			fracPart = digits
			index = next
		}
		if intPart == "" && fracPart == "" {
			return actionLiteralNode{}, errActionLiteral
		}
	} else if intPart == "" {
		return actionLiteralNode{}, errActionLiteral
	}

	exponent := ""
	if index < len(src) && (src[index] == 'e' || src[index] == 'E') {
		isFloat = true
		index++
		sign := ""
		if index < len(src) && (src[index] == '+' || src[index] == '-') {
			sign = string(src[index])
			index++
		}
		digits, next, ok := scanDigitRun(src, index, isDecimalDigit)
		if !ok {
			return actionLiteralNode{}, errActionLiteral
		}
		exponent = "e" + sign + digits
		index = next
	}

	// Imaginary suffix.
	if index < len(src) && (src[index] == 'j' || src[index] == 'J') {
		index++
		if index < len(src) && isIdentifierContinueByte(src[index]) {
			return actionLiteralNode{}, errActionLiteral
		}
		numberText := intPart
		if isFloat {
			if numberText == "" {
				numberText = "0"
			}
			numberText = numberText + "." + fracPart + exponent
		}
		value, err := actionParsePyFloat(numberText)
		if err != nil {
			return actionLiteralNode{}, errActionLiteral
		}
		p.pos = index
		return actionLiteralNode{kind: actionNodeConstant, value: complex(0, value)}, nil
	}

	if index < len(src) && isIdentifierContinueByte(src[index]) {
		return actionLiteralNode{}, errActionLiteral
	}

	p.pos = index
	if isFloat {
		numberText := intPart
		if numberText == "" {
			numberText = "0"
		}
		if fracPart == "" {
			numberText += "." + "0"
		} else {
			numberText += "." + fracPart
		}
		numberText += exponent
		value, err := actionParsePyFloat(numberText)
		if err != nil {
			return actionLiteralNode{}, errActionLiteral
		}
		return actionLiteralNode{kind: actionNodeConstant, value: value}, nil
	}

	// Python 3 forbids leading zeros on non-zero decimal integers, but allows
	// any number of zeros ("000", "0_0").
	if len(intPart) > 1 && intPart[0] == '0' {
		for index := 0; index < len(intPart); index++ {
			if intPart[index] != '0' {
				return actionLiteralNode{}, errActionLiteral
			}
		}
	}
	return actionLiteralNode{kind: actionNodeConstant, value: actionParsePyInt(intPart, 10)}, nil
}

// ---------------------------------------------------------------------------
// Strings
// ---------------------------------------------------------------------------

func isASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// actionStringPrefix reports whether a string literal starts at pos. It
// returns the lower-cased prefix and the index of the opening quote.
func actionStringPrefix(src string, pos int) (prefix string, quotePos int, ok bool) {
	index := pos
	for index < len(src) && index-pos < 2 && isASCIILetter(src[index]) {
		index++
	}
	if index >= len(src) || (src[index] != '\'' && src[index] != '"') {
		return "", 0, false
	}
	prefix = strings.ToLower(src[pos:index])
	switch prefix {
	case "", "r", "u", "b", "br", "rb", "f", "fr", "rf":
		return prefix, index, true
	default:
		return "", 0, false
	}
}

func (p *actionLiteralParser) parseStringLiteral() (actionLiteralNode, error) {
	firstBytes, firstValue, err := p.parseStringToken()
	if err != nil {
		return actionLiteralNode{}, err
	}
	isBytes := firstBytes
	var strBuilder strings.Builder
	var byteBuilder []byte
	if isBytes {
		byteBuilder = append(byteBuilder, firstValue.([]byte)...)
	} else {
		strBuilder.WriteString(firstValue.(string))
	}
	for {
		p.skipSpace()
		if _, _, ok := actionStringPrefix(p.src, p.pos); !ok {
			break
		}
		nextBytes, nextValue, err := p.parseStringToken()
		if err != nil {
			return actionLiteralNode{}, err
		}
		if nextBytes != isBytes {
			// Python: cannot mix bytes and nonbytes literals.
			return actionLiteralNode{}, errActionLiteral
		}
		if isBytes {
			byteBuilder = append(byteBuilder, nextValue.([]byte)...)
		} else {
			strBuilder.WriteString(nextValue.(string))
		}
	}
	if isBytes {
		return actionLiteralNode{kind: actionNodeConstant, value: byteBuilder}, nil
	}
	return actionLiteralNode{kind: actionNodeConstant, value: strBuilder.String()}, nil
}

// parseStringToken parses a single Python string/bytes literal token.
func (p *actionLiteralParser) parseStringToken() (isBytes bool, value any, err error) {
	prefix, quotePos, ok := actionStringPrefix(p.src, p.pos)
	if !ok {
		return false, nil, errActionLiteral
	}
	if prefix == "f" || prefix == "fr" || prefix == "rf" {
		// f-strings are not literal structures accepted by literal_eval.
		return false, nil, errActionLiteral
	}
	isBytes = strings.Contains(prefix, "b")
	isRaw := strings.Contains(prefix, "r")
	quote := p.src[quotePos]
	triple := quotePos+2 < len(p.src) && p.src[quotePos+1] == quote && p.src[quotePos+2] == quote
	index := quotePos + 1
	if triple {
		index = quotePos + 3
	}

	var strBuilder strings.Builder
	var byteBuilder []byte
	appendRune := func(r rune) error {
		if isBytes {
			if r > 0x7f {
				return errActionLiteral
			}
			byteBuilder = append(byteBuilder, byte(r))
			return nil
		}
		strBuilder.WriteRune(r)
		return nil
	}

	src := p.src
	closed := false
	for index < len(src) {
		if triple {
			if index+2 < len(src) && src[index] == quote && src[index+1] == quote && src[index+2] == quote {
				index += 3
				closed = true
				break
			}
		} else {
			if src[index] == quote {
				index++
				closed = true
				break
			}
			if src[index] == '\n' || src[index] == '\r' {
				return false, nil, errActionLiteral
			}
		}

		if src[index] == '\\' {
			if index+1 >= len(src) {
				return false, nil, errActionLiteral
			}
			if isRaw {
				if isBytes {
					if src[index] > 0x7f || src[index+1] > 0x7f {
						return false, nil, errActionLiteral
					}
					byteBuilder = append(byteBuilder, '\\', src[index+1])
					index += 2
					continue
				}
				r, size := utf8.DecodeRuneInString(src[index+1:])
				strBuilder.WriteByte('\\')
				strBuilder.WriteRune(r)
				index += 1 + size
				continue
			}
			if isBytes {
				decoded, next, decodeErr := decodeBytesEscape(src, index)
				if decodeErr != nil {
					return false, nil, decodeErr
				}
				byteBuilder = append(byteBuilder, decoded...)
				index = next
			} else {
				decoded, next, decodeErr := decodeStrEscape(src, index)
				if decodeErr != nil {
					return false, nil, decodeErr
				}
				strBuilder.WriteString(decoded)
				index = next
			}
			continue
		}

		if isBytes {
			if src[index] > 0x7f {
				return false, nil, errActionLiteral
			}
			byteBuilder = append(byteBuilder, src[index])
			index++
			continue
		}
		r, size := utf8.DecodeRuneInString(src[index:])
		if err := appendRune(r); err != nil {
			return false, nil, err
		}
		index += size
	}
	if !closed {
		return false, nil, errActionLiteral
	}
	p.pos = index
	if isBytes {
		if byteBuilder == nil {
			byteBuilder = []byte{}
		}
		return true, byteBuilder, nil
	}
	return false, strBuilder.String(), nil
}

func decodeStrEscape(src string, pos int) (string, int, error) {
	c := src[pos+1]
	switch c {
	case '\n':
		return "", pos + 2, nil
	case '\r':
		if pos+2 < len(src) && src[pos+2] == '\n' {
			return "", pos + 3, nil
		}
		return "", pos + 2, nil
	case '\\':
		return "\\", pos + 2, nil
	case '\'':
		return "'", pos + 2, nil
	case '"':
		return "\"", pos + 2, nil
	case 'a':
		return "\a", pos + 2, nil
	case 'b':
		return "\b", pos + 2, nil
	case 'f':
		return "\f", pos + 2, nil
	case 'n':
		return "\n", pos + 2, nil
	case 'r':
		return "\r", pos + 2, nil
	case 't':
		return "\t", pos + 2, nil
	case 'v':
		return "\v", pos + 2, nil
	case '0', '1', '2', '3', '4', '5', '6', '7':
		index := pos + 1
		value := 0
		count := 0
		for index < len(src) && count < 3 && src[index] >= '0' && src[index] <= '7' {
			value = value*8 + int(src[index]-'0')
			index++
			count++
		}
		return string(rune(value)), index, nil
	case 'x':
		if pos+3 >= len(src) || !isHexDigit(src[pos+2]) || !isHexDigit(src[pos+3]) {
			return "", pos, errActionLiteral
		}
		value := hexDigitValue(src[pos+2])*16 + hexDigitValue(src[pos+3])
		return string(rune(value)), pos + 4, nil
	case 'u':
		if pos+5 >= len(src) {
			return "", pos, errActionLiteral
		}
		value := 0
		for index := pos + 2; index <= pos+5; index++ {
			if !isHexDigit(src[index]) {
				return "", pos, errActionLiteral
			}
			value = value*16 + hexDigitValue(src[index])
		}
		return string(rune(value)), pos + 6, nil
	case 'U':
		if pos+9 >= len(src) {
			return "", pos, errActionLiteral
		}
		value := 0
		for index := pos + 2; index <= pos+9; index++ {
			if !isHexDigit(src[index]) {
				return "", pos, errActionLiteral
			}
			value = value*16 + hexDigitValue(src[index])
		}
		if value > utf8.MaxRune || (value >= 0xD800 && value <= 0xDFFF) {
			return "", pos, errActionLiteral
		}
		return string(rune(value)), pos + 10, nil
	case 'N':
		if pos+2 < len(src) && src[pos+2] == '{' {
			end := strings.IndexByte(src[pos+3:], '}')
			if end < 0 {
				return "", pos, errActionLiteral
			}
			name := src[pos+3 : pos+3+end]
			character, found := txkeys.UnicodeLookup(name)
			if !found {
				return "", pos, errActionLiteral
			}
			return character, pos + 3 + end + 1, nil
		}
		return "", pos, errActionLiteral
	default:
		r, size := utf8.DecodeRuneInString(src[pos+1:])
		return "\\" + string(r), pos + 1 + size, nil
	}
}

func decodeBytesEscape(src string, pos int) ([]byte, int, error) {
	c := src[pos+1]
	switch c {
	case '\n':
		return nil, pos + 2, nil
	case '\r':
		if pos+2 < len(src) && src[pos+2] == '\n' {
			return nil, pos + 3, nil
		}
		return nil, pos + 2, nil
	case '\\':
		return []byte{'\\'}, pos + 2, nil
	case '\'':
		return []byte{'\''}, pos + 2, nil
	case '"':
		return []byte{'"'}, pos + 2, nil
	case 'a':
		return []byte{'\a'}, pos + 2, nil
	case 'b':
		return []byte{'\b'}, pos + 2, nil
	case 'f':
		return []byte{'\f'}, pos + 2, nil
	case 'n':
		return []byte{'\n'}, pos + 2, nil
	case 'r':
		return []byte{'\r'}, pos + 2, nil
	case 't':
		return []byte{'\t'}, pos + 2, nil
	case 'v':
		return []byte{'\v'}, pos + 2, nil
	case '0', '1', '2', '3', '4', '5', '6', '7':
		index := pos + 1
		value := 0
		count := 0
		for index < len(src) && count < 3 && src[index] >= '0' && src[index] <= '7' {
			value = value*8 + int(src[index]-'0')
			index++
			count++
		}
		return []byte{byte(value & 0xff)}, index, nil
	case 'x':
		if pos+3 >= len(src) || !isHexDigit(src[pos+2]) || !isHexDigit(src[pos+3]) {
			return nil, pos, errActionLiteral
		}
		value := hexDigitValue(src[pos+2])*16 + hexDigitValue(src[pos+3])
		return []byte{byte(value)}, pos + 4, nil
	case 'u', 'U', 'N':
		// Not recognised in bytes literals: Python keeps the backslash and
		// the letter.
		return []byte{'\\', c}, pos + 2, nil
	default:
		r, size := utf8.DecodeRuneInString(src[pos+1:])
		if r > 0x7f {
			return []byte{'\\'}, pos + 1, nil
		}
		return []byte{'\\', byte(r)}, pos + 1 + size, nil
	}
}

// ---------------------------------------------------------------------------
// Conversion (mirrors ast._convert_literal)
// ---------------------------------------------------------------------------

func convertActionLiteral(node *actionLiteralNode) (any, error) {
	switch node.kind {
	case actionNodeConstant:
		return node.value, nil
	case actionNodeTuple:
		values := make(ActionTuple, 0, len(node.elts))
		for index := range node.elts {
			value, err := convertActionLiteral(&node.elts[index])
			if err != nil {
				return nil, err
			}
			values = append(values, value)
		}
		return values, nil
	case actionNodeList:
		values := make([]any, 0, len(node.elts))
		for index := range node.elts {
			value, err := convertActionLiteral(&node.elts[index])
			if err != nil {
				return nil, err
			}
			values = append(values, value)
		}
		return values, nil
	case actionNodeSet:
		values := make(ActionSet, 0, len(node.elts))
		for index := range node.elts {
			value, err := convertActionLiteral(&node.elts[index])
			if err != nil {
				return nil, err
			}
			if !actionValueHashable(value) {
				return nil, errActionLiteral
			}
			duplicate := false
			for _, existing := range values {
				if actionValuesEqual(existing, value) {
					duplicate = true
					break
				}
			}
			if !duplicate {
				values = append(values, value)
			}
		}
		return values, nil
	case actionNodeDict:
		dict := make(ActionDict, 0, len(node.keys))
		for index := range node.keys {
			key, err := convertActionLiteral(&node.keys[index])
			if err != nil {
				return nil, err
			}
			if !actionValueHashable(key) {
				return nil, errActionLiteral
			}
			value, err := convertActionLiteral(&node.values[index])
			if err != nil {
				return nil, err
			}
			found := false
			for entryIndex := range dict {
				if actionValuesEqual(dict[entryIndex].Key, key) {
					dict[entryIndex].Value = value
					found = true
					break
				}
			}
			if !found {
				dict = append(dict, ActionDictEntry{Key: key, Value: value})
			}
		}
		return dict, nil
	case actionNodeName:
		return nil, errActionLiteral
	case actionNodeCall:
		if node.funcName == "set" && len(node.elts) == 0 {
			return ActionSet{}, nil
		}
		return nil, errActionLiteral
	case actionNodeUnary:
		operator, _ := node.value.(string)
		if len(node.elts) != 1 || node.elts[0].kind != actionNodeConstant {
			return nil, errActionLiteral
		}
		switch operand := node.elts[0].value.(type) {
		case bool:
			return nil, errActionLiteral
		case int:
			if operator == "-" {
				return -operand, nil
			}
			return operand, nil
		case *big.Int:
			if operator == "-" {
				return new(big.Int).Neg(operand), nil
			}
			return new(big.Int).Set(operand), nil
		case float64:
			if operator == "-" {
				return -operand, nil
			}
			return operand, nil
		case complex128:
			if operator == "-" {
				return -operand, nil
			}
			return operand, nil
		default:
			return nil, errActionLiteral
		}
	case actionNodeBinary:
		operator, _ := node.value.(string)
		if node.left == nil || node.right == nil {
			return nil, errActionLiteral
		}
		if node.left.kind != actionNodeConstant && node.left.kind != actionNodeUnary {
			return nil, errActionLiteral
		}
		if node.right.kind != actionNodeConstant {
			return nil, errActionLiteral
		}
		leftValue, err := convertActionLiteral(node.left)
		if err != nil {
			return nil, err
		}
		rightValue, err := convertActionLiteral(node.right)
		if err != nil {
			return nil, err
		}
		rightComplex, ok := rightValue.(complex128)
		if !ok {
			return nil, errActionLiteral
		}
		var leftFloat float64
		switch left := leftValue.(type) {
		case bool:
			return nil, errActionLiteral
		case int:
			leftFloat = float64(left)
		case *big.Int:
			converted, _ := new(big.Float).SetInt(left).Float64()
			if math.IsInf(converted, 0) {
				// Python raises OverflowError converting an int too large for
				// a float; literal_eval therefore rejects the expression.
				return nil, errActionLiteral
			}
			leftFloat = converted
		case float64:
			leftFloat = left
		default:
			return nil, errActionLiteral
		}
		if operator == "+" {
			return complex(leftFloat+real(rightComplex), imag(rightComplex)), nil
		}
		// CPython's float - complex subtraction produces a negative zero
		// imaginary component when the right-hand imaginary part is +0.0.
		return complex(leftFloat-real(rightComplex), -imag(rightComplex)), nil
	default:
		return nil, errActionLiteral
	}
}

// actionValueHashable reports whether a converted Python literal value would
// be hashable in Python (used for dict keys and set members).
func actionValueHashable(value any) bool {
	switch typed := value.(type) {
	case []any, ActionDict, ActionSet:
		return false
	case ActionTuple:
		for _, element := range typed {
			if !actionValueHashable(element) {
				return false
			}
		}
		return true
	default:
		return true
	}
}

// actionNumberPart is one component (real or imaginary) of a Python numeric
// literal, used for Python-compatible numeric equality in sets and dicts.
type actionNumberPart struct {
	rat *big.Rat
	inf int // -1, 0 (finite), or +1
	nan bool
}

func actionNumberFromFloat(value float64) actionNumberPart {
	switch {
	case math.IsNaN(value):
		return actionNumberPart{nan: true}
	case math.IsInf(value, 1):
		return actionNumberPart{inf: 1}
	case math.IsInf(value, -1):
		return actionNumberPart{inf: -1}
	default:
		return actionNumberPart{rat: new(big.Rat).SetFloat64(value)}
	}
}

func actionNumberPartEqual(first, second actionNumberPart) bool {
	if first.nan || second.nan {
		return false
	}
	if first.inf != 0 || second.inf != 0 {
		return first.inf == second.inf
	}
	firstRat := first.rat
	if firstRat == nil {
		firstRat = new(big.Rat)
	}
	secondRat := second.rat
	if secondRat == nil {
		secondRat = new(big.Rat)
	}
	return firstRat.Cmp(secondRat) == 0
}

// actionNumberParts converts a Python numeric literal value (bool is a subclass
// of int) into real and imaginary rational components.
func actionNumberParts(value any) (realPart, imagPart actionNumberPart, ok bool) {
	switch typed := value.(type) {
	case bool:
		if typed {
			realPart.rat = big.NewRat(1, 1)
		}
	case int:
		realPart.rat = new(big.Rat).SetInt64(int64(typed))
	case *big.Int:
		if typed == nil {
			return realPart, imagPart, false
		}
		realPart.rat = new(big.Rat).SetInt(typed)
	case float64:
		realPart = actionNumberFromFloat(typed)
	case complex128:
		realPart = actionNumberFromFloat(real(typed))
		imagPart = actionNumberFromFloat(imag(typed))
	default:
		return realPart, imagPart, false
	}
	return realPart, imagPart, true
}

// actionValuesEqual compares two converted literal values for the purpose of
// set/dict deduplication, following Python equality semantics (including bool
// and int/float/complex numeric equality).
func actionValuesEqual(first, second any) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	switch a := first.(type) {
	case ActionTuple:
		b, ok := second.(ActionTuple)
		if !ok || len(a) != len(b) {
			return false
		}
		for index := range a {
			if !actionValuesEqual(a[index], b[index]) {
				return false
			}
		}
		return true
	case ActionDict, ActionSet, []any:
		return false // unhashable; never used as dict keys in valid dicts
	case ActionEllipsisType:
		_, ok := second.(ActionEllipsisType)
		return ok
	case bool, int, *big.Int, float64, complex128:
		firstReal, firstImaginary, firstOK := actionNumberParts(first)
		secondReal, secondImaginary, secondOK := actionNumberParts(second)
		if !firstOK || !secondOK {
			return false
		}
		return actionNumberPartEqual(firstReal, secondReal) &&
			actionNumberPartEqual(firstImaginary, secondImaginary)
	case string:
		b, ok := second.(string)
		return ok && a == b
	case []byte:
		b, ok := second.([]byte)
		return ok && string(a) == string(b)
	default:
		return false
	}
}

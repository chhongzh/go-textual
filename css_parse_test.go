package textual

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	txcss "github.com/chhongzh/go-textualize/css"
	txcsserrors "github.com/chhongzh/go-textualize/css/errors"
	txcsstokenizer "github.com/chhongzh/go-textualize/css/tokenizer"
	txcsstypes "github.com/chhongzh/go-textualize/css/types"
)

// Tests for the CSS tokenizer, parser and model ports:
//   css_tokenizer.go  (textual/css/tokenizer.py)
//   css_tokenize.go   (textual/css/tokenize.py)
//   css_model.go      (textual/css/model.py)
//   css_parse.go      (textual/css/parse.py)
//
// The golden tables at the end of this file were generated from the Python
// textual implementation (the authoritative specification) via an oracle
// script; they pin down token streams, source locations, error messages and
// parsed rule sets.

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

// cssTestTokenSummary renders a token as "name|value|line,col", with an
// optional "|ref:name@line,col/length" suffix for substituted tokens.
func cssTestTokenSummary(token txcsstokenizer.Token) string {
	summary := fmt.Sprintf("%s|%s|%d,%d", token.Name, token.Value, token.Location[0], token.Location[1])
	if token.ReferencedBy != nil {
		ref := token.ReferencedBy
		summary += fmt.Sprintf("|ref:%s@%d,%d/%d", ref.Name, ref.Location[0], ref.Location[1], ref.Length)
	}
	return summary
}

func cssTestTokenSummaries(tokens []txcsstokenizer.Token) []string {
	summaries := make([]string, len(tokens))
	for index, token := range tokens {
		summaries[index] = cssTestTokenSummary(token)
	}
	return summaries
}

// cssTestPyBool formats a bool like Python's str(bool), for golden comparisons.
func cssTestPyBool(value bool) string {
	if value {
		return "True"
	}
	return "False"
}

// cssTestSelectorSetSummary renders a SelectorSet for golden comparisons.
func cssTestSelectorSetSummary(set txcss.SelectorSet) string {
	parts := make([]string, len(set.Selectors))
	for index, selector := range set.Selectors {
		pseudo := make([]string, 0, len(selector.PseudoClasses))
		for name := range selector.PseudoClasses {
			pseudo = append(pseudo, name)
		}
		sort.Strings(pseudo)
		parts[index] = fmt.Sprintf("%s,%d,%d,%d/%d/%d,%d,%s",
			selector.Name,
			int(selector.Combinator),
			int(selector.Type),
			selector.Specificity[0],
			selector.Specificity[1],
			selector.Specificity[2],
			selector.Advance,
			strings.Join(pseudo, "+"),
		)
	}
	return fmt.Sprintf("%s || spec=%d/%d/%d css=%s simple=%s",
		strings.Join(parts, "|"),
		set.Specificity[0],
		set.Specificity[1],
		set.Specificity[2],
		set.CSS(),
		cssTestPyBool(set.IsSimple()),
	)
}

func cssTestSelectorSetSummaries(sets []txcss.SelectorSet) []string {
	summaries := make([]string, len(sets))
	for index, set := range sets {
		summaries[index] = cssTestSelectorSetSummary(set)
	}
	return summaries
}

// cssTestRuleSetSummary renders a RuleSet's selectors, selector names,
// pseudo-classes, tie breaker and default flag for golden comparisons.
func cssTestRuleSetSummary(rule txcss.RuleSet) string {
	names := make([]string, 0, len(rule.SelectorNames))
	for name := range rule.SelectorNames {
		names = append(names, name)
	}
	sort.Strings(names)
	pseudo := make([]string, 0, len(rule.PseudoClasses))
	for name := range rule.PseudoClasses {
		pseudo = append(pseudo, name)
	}
	sort.Strings(pseudo)
	return fmt.Sprintf("%s || names=%s pseudo=%s tie=%d default=%s",
		rule.Selectors(),
		strings.Join(names, "+"),
		strings.Join(pseudo, "+"),
		rule.TieBreaker,
		cssTestPyBool(rule.IsDefaultRules),
	)
}

// cssTestErrorInfo classifies an error produced by the tokenizer/parser in the
// same way as the Python oracle (error class name, message and 1-indexed
// start/end locations).
func cssTestErrorInfo(err error) (kind, message string, start, end [2]int) {
	if err == nil {
		return "<nil>", "", [2]int{}, [2]int{}
	}
	var unexpected *txcsstokenizer.UnexpectedEnd
	if errors.As(err, &unexpected) {
		return "UnexpectedEnd", unexpected.Message, unexpected.Start, unexpected.End
	}
	var tokenErr *txcsstokenizer.TokenError
	if errors.As(err, &tokenErr) {
		return "TokenError", tokenErr.Message, tokenErr.Start, tokenErr.End
	}
	var unresolved *txcsserrors.UnresolvedVariableError
	if errors.As(err, &unresolved) {
		return "UnresolvedVariableError", unresolved.Message, unresolved.Start, unresolved.End
	}
	if errors.Is(err, txcss.ErrGeneratorStopIteration) {
		return "RuntimeError", err.Error(), [2]int{}, [2]int{}
	}
	if errors.Is(err, txcss.ErrListIndexOutOfRange) {
		return "IndexError", err.Error(), [2]int{}, [2]int{}
	}
	return fmt.Sprintf("%T", err), err.Error(), [2]int{}, [2]int{}
}

type cssTestErrorExpectation struct {
	css     string
	kind    string
	message string
	start   [2]int
	end     [2]int
}

func cssTestCheckErrors(t *testing.T, label string, cases []cssTestErrorExpectation, run func(string) error) {
	t.Helper()
	for _, testCase := range cases {
		t.Run(testCase.css, func(t *testing.T) {
			err := run(testCase.css)
			if err == nil {
				t.Fatalf("%s(%q): expected %s error, got nil", label, testCase.css, testCase.kind)
			}
			kind, message, start, end := cssTestErrorInfo(err)
			if kind != testCase.kind {
				t.Errorf("%s(%q): error kind = %s, want %s (%v)", label, testCase.css, kind, testCase.kind, err)
			}
			if message != testCase.message {
				t.Errorf("%s(%q): error message =\n  %q\nwant:\n  %q", label, testCase.css, message, testCase.message)
			}
			if start != testCase.start {
				t.Errorf("%s(%q): error start = %v, want %v", label, testCase.css, start, testCase.start)
			}
			if end != testCase.end {
				t.Errorf("%s(%q): error end = %v, want %v", label, testCase.css, end, testCase.end)
			}
		})
	}
}

// cssTestSwapBuilder replaces the declaration builder factory for the duration
// of a test and restores the previous factory afterwards.
func cssTestSwapBuilder(t *testing.T, factory func() txcss.DeclarationBuilder) {
	t.Helper()
	txcss.DeclarationBuilderMu.Lock()
	previous := txcss.DeclarationBuilderFactory
	txcss.DeclarationBuilderFactory = factory
	txcss.DeclarationBuilderMu.Unlock()
	t.Cleanup(func() {
		txcss.DeclarationBuilderMu.Lock()
		txcss.DeclarationBuilderFactory = previous
		txcss.DeclarationBuilderMu.Unlock()
	})
}

// ---------------------------------------------------------------------------
// Tokenizer tests
// ---------------------------------------------------------------------------

func TestTokenizeGolden(t *testing.T) {
	for _, testCase := range cssTokenizeGolden {
		t.Run(testCase.css, func(t *testing.T) {
			tokens, err := txcsstokenizer.Tokenize(testCase.css, txcsstypes.CSSLocation{})
			if err != nil {
				t.Fatalf("Tokenize(%q) returned error: %v", testCase.css, err)
			}
			got := cssTestTokenSummaries(tokens)
			if !reflect.DeepEqual(got, testCase.want) {
				t.Errorf("Tokenize(%q) tokens:\n got: %v\nwant: %v", testCase.css, got, testCase.want)
			}
		})
	}
}

func TestTokenizeUnicodeGolden(t *testing.T) {
	for _, testCase := range cssUnicodeGolden {
		t.Run(testCase.css, func(t *testing.T) {
			tokens, err := txcsstokenizer.Tokenize(testCase.css, txcsstypes.CSSLocation{})
			if err != nil {
				t.Fatalf("Tokenize(%q) returned error: %v", testCase.css, err)
			}
			got := cssTestTokenSummaries(tokens)
			if !reflect.DeepEqual(got, testCase.want) {
				t.Errorf("Tokenize(%q) tokens:\n got: %v\nwant: %v", testCase.css, got, testCase.want)
			}
		})
	}
}

func TestTokenizeValueGolden(t *testing.T) {
	for _, testCase := range cssValueGolden {
		tokens, err := txcsstokenizer.TokenizeValue(testCase.css, txcsstypes.CSSLocation{Path: "__name__"})
		if err != nil {
			t.Fatalf("TokenizeValue(%q) returned error: %v", testCase.css, err)
		}
		if got := cssTestTokenSummaries(tokens); !reflect.DeepEqual(got, testCase.want) {
			t.Errorf("TokenizeValue(%q):\n got: %v\nwant: %v", testCase.css, got, testCase.want)
		}
	}
}

func TestTokenizeDeclarationsGolden(t *testing.T) {
	for _, testCase := range cssDeclGolden {
		tokens, err := txcsstokenizer.TokenizeDeclarations(testCase.css, txcsstypes.CSSLocation{Path: "f.tcss"})
		if err != nil {
			t.Fatalf("TokenizeDeclarations(%q) returned error: %v", testCase.css, err)
		}
		if got := cssTestTokenSummaries(tokens); !reflect.DeepEqual(got, testCase.want) {
			t.Errorf("TokenizeDeclarations(%q):\n got: %v\nwant: %v", testCase.css, got, testCase.want)
		}
	}
}

func TestTokenizeStyleGolden(t *testing.T) {
	for _, testCase := range cssStyleGolden {
		tokens, err := txcsstokenizer.TokenizeStyle(testCase.css, txcsstypes.CSSLocation{Path: "f.tcss"})
		if err != nil {
			t.Fatalf("TokenizeStyle(%q) returned error: %v", testCase.css, err)
		}
		if got := cssTestTokenSummaries(tokens); !reflect.DeepEqual(got, testCase.want) {
			t.Errorf("TokenizeStyle(%q):\n got: %v\nwant: %v", testCase.css, got, testCase.want)
		}
	}
}

func TestTokenizeErrors(t *testing.T) {
	const allValid = "must be one of 'ansi', 'blur', 'can-focus', 'dark', 'disabled', 'empty', 'enabled', 'even', 'first-child', 'first-of-type', 'focus', 'focus-within', 'hover', 'inline', 'last-child', 'last-of-type', 'light', 'nocolor', or 'odd'"
	cases := []cssTestErrorExpectation{
		{
			css:     "$x:(@$12x)",
			kind:    "TokenError",
			message: "Expected variable value (found '(@$12x)').; Did you forget a semicolon at the end of a line?",
			start:   [2]int{1, 4}, end: [2]int{1, 4},
		},
		{
			css:     "Button:blu { color: red; }",
			kind:    "TokenError",
			message: "unknown pseudo-class 'blu'; did you mean 'blur'?; " + allValid,
			start:   [2]int{1, 7}, end: [2]int{1, 7},
		},
		{
			css:     "a { color: red; }",
			kind:    "TokenError",
			message: "Expected selector or end of file (found 'a { color: red').; Did you forget a semicolon at the end of a line?",
			start:   [2]int{1, 1}, end: [2]int{1, 1},
		},
		{
			css:     ".a { COLOR: red; }",
			kind:    "TokenError",
			message: "Expected selector or { (found ': red').; Did you forget a semicolon at the end of a line?",
			start:   [2]int{1, 11}, end: [2]int{1, 11},
		},
		{
			css:     ".a { color red; }",
			kind:    "TokenError",
			message: "Expected rule or selector (found 'color red').; Did you forget a semicolon at the end of a line?",
			start:   [2]int{1, 6}, end: [2]int{1, 6},
		},
		{
			css:     ".a { /* comment",
			kind:    "UnexpectedEnd",
			message: "Unexpected end of file; did you forget a '}' ?",
			start:   [2]int{1, 0}, end: [2]int{1, 0},
		},
		{
			css:     ".a { color: red; } /*",
			kind:    "UnexpectedEnd",
			message: "Unexpected end of file; did you forget a '}' ?",
			start:   [2]int{1, 0}, end: [2]int{1, 0},
		},
		{
			css:     "A { # nested-id { color: red; } }",
			kind:    "UnexpectedEnd",
			message: "Unexpected end of file; did you forget a '}' ?",
			start:   [2]int{2, 1}, end: [2]int{2, 1},
		},
		{
			css:     "  A  {  color : red ;  }  ",
			kind:    "TokenError",
			message: "Expected rule or selector (found 'color : red ').; Did you forget a semicolon at the end of a line?",
			start:   [2]int{1, 9}, end: [2]int{1, 9},
		},
		{
			css:     "A:not-valid { color: red; }",
			kind:    "TokenError",
			message: "unknown pseudo-class 'not-valid'; " + allValid,
			start:   [2]int{1, 2}, end: [2]int{1, 2},
		},
		{
			css:     "A {",
			kind:    "UnexpectedEnd",
			message: "Unexpected end of file; did you forget a '}' ?",
			start:   [2]int{2, 1}, end: [2]int{2, 1},
		},
		{
			css:     "A {} }",
			kind:    "UnexpectedEnd",
			message: "Unexpected end of file; did you forget a '}' ?",
			start:   [2]int{2, 1}, end: [2]int{2, 1},
		},
		{
			css:     "}",
			kind:    "UnexpectedEnd",
			message: "Unexpected end of file; did you forget a '}' ?",
			start:   [2]int{2, 1}, end: [2]int{2, 1},
		},
		{
			css:     "&",
			kind:    "TokenError",
			message: "Expected selector or end of file (found '&').; Did you forget a semicolon at the end of a line?",
			start:   [2]int{1, 1}, end: [2]int{1, 1},
		},
		{
			css:     "&.foo",
			kind:    "TokenError",
			message: "Expected selector or end of file (found '&.foo').; Did you forget a semicolon at the end of a line?",
			start:   [2]int{1, 1}, end: [2]int{1, 1},
		},
		{
			css:     "A { :hover { color: red; } }",
			kind:    "TokenError",
			message: "Expected rule or selector (found ':hover { color: red').; Did you forget a semicolon at the end of a line?",
			start:   [2]int{1, 5}, end: [2]int{1, 5},
		},
	}
	cssTestCheckErrors(t, "Tokenize", cases, func(css string) error {
		_, err := txcsstokenizer.Tokenize(css, txcsstypes.CSSLocation{Path: "f.tcss"})
		return err
	})
}

func TestTokenizeErrorTypes(t *testing.T) {
	// An unexpected end is an UnexpectedEnd, and also matches TokenError.
	_, err := txcsstokenizer.Tokenize("A {", txcsstypes.CSSLocation{})
	if err == nil {
		t.Fatal("expected error")
	}
	var unexpected *txcsstokenizer.UnexpectedEnd
	if !errors.As(err, &unexpected) {
		t.Fatalf("error %T is not *UnexpectedEnd", err)
	}
	var tokenErr *txcsstokenizer.TokenError
	if !errors.As(err, &tokenErr) {
		t.Fatalf("UnexpectedEnd should unwrap to *TokenError")
	}
	if tokenErr != &unexpected.TokenError {
		t.Errorf("Unwrap returned wrong TokenError")
	}
	if !txcsstokenizer.IsTokenError(err) {
		t.Errorf("IsTokenError(UnexpectedEnd) = false")
	}

	// A syntax error is a TokenError but not an UnexpectedEnd.
	_, err = txcsstokenizer.Tokenize(".a { color red; }", txcsstypes.CSSLocation{})
	if err == nil {
		t.Fatal("expected error")
	}
	if errors.As(err, &unexpected) {
		t.Errorf("syntax error should not be *UnexpectedEnd")
	}
	if !errors.As(err, &tokenErr) {
		t.Errorf("syntax error should be *TokenError")
	}
	if !txcsstokenizer.IsTokenError(err) {
		t.Errorf("IsTokenError(TokenError) = false")
	}
	if txcsstokenizer.IsTokenError(nil) || txcsstokenizer.IsTokenError(errors.New("other")) {
		t.Errorf("IsTokenError returned true for non-token errors")
	}
	unresolved := txcsserrors.NewUnresolvedVariableError(txcsstypes.CSSLocation{}, "", [2]int{1, 1}, "nope")
	if !txcsstokenizer.IsTokenError(unresolved) {
		t.Errorf("IsTokenError(UnresolvedVariableError) = false")
	}
}

func TestNewTokenError(t *testing.T) {
	location := txcsstypes.CSSLocation{Path: "a.tcss", Variable: "Widget.CSS"}
	err := txcsstokenizer.NewTokenError(location, "code", [2]int{3, 4}, "bad")
	if err.Error() != "bad" || err.ReadFrom != location || err.Code != "code" {
		t.Errorf("unexpected error fields: %+v", err)
	}
	if err.Start != [2]int{3, 4} || err.End != [2]int{3, 4} {
		t.Errorf("end should default to start: start=%v end=%v", err.Start, err.End)
	}
	withEnd := txcsstokenizer.NewTokenError(location, "code", [2]int{3, 4}, "bad", [2]int{5, 6})
	if withEnd.End != [2]int{5, 6} {
		t.Errorf("end = %v, want [5 6]", withEnd.End)
	}
	unexpected := txcsstokenizer.NewUnexpectedEnd(location, "code", [2]int{1, 2}, "end", [2]int{3, 4})
	if unexpected.Error() != "end" || unexpected.End != [2]int{3, 4} || unexpected.Start != [2]int{1, 2} {
		t.Errorf("unexpected UnexpectedEnd fields: %+v", unexpected)
	}
}

func TestTokenizePseudoClassSuggestions(t *testing.T) {
	cases := []struct {
		pseudoClass string
		suggestion  string
	}{
		{"blue", "blur"},
		{"br", "blur"},
		{"canfocus", "can-focus"},
		{"can_focus", "can-focus"},
		{"can-foc", "can-focus"},
		{"drk", "dark"},
		{"ark", "dark"},
		{"disssabled", "disabled"},
		{"enalbed", "enabled"},
		{"focoswithin", "focus-within"},
		{"focus_whitin", "focus-within"},
		{"fcus", "focus"},
		{"huver", "hover"},
		{"LIght", "light"},
		{"zzzz", ""},
		{"zzzzzzzz", ""},
		{"a", ""},
	}
	for _, testCase := range cases {
		for _, css := range []string{
			fmt.Sprintf("Button:%s {\n    background: red;\n}\n", testCase.pseudoClass),
			fmt.Sprintf("Screen {\n    Button:%s {\n        background: red;\n    }\n}\n", testCase.pseudoClass),
		} {
			_, err := txcsstokenizer.Tokenize(css, txcsstypes.CSSLocation{})
			if err == nil {
				t.Fatalf("Tokenize(%q): expected error", css)
			}
			var tokenErr *txcsstokenizer.TokenError
			if !errors.As(err, &tokenErr) {
				t.Fatalf("Tokenize(%q): error is %T, want *TokenError", css, err)
			}
			message := tokenErr.Message
			if !strings.Contains(message, fmt.Sprintf("unknown pseudo-class '%s'", testCase.pseudoClass)) {
				t.Errorf("message %q does not mention the pseudo-class", message)
			}
			if testCase.suggestion != "" {
				if !strings.Contains(message, fmt.Sprintf("did you mean '%s'?", testCase.suggestion)) {
					t.Errorf("message %q does not suggest %q", message, testCase.suggestion)
				}
			} else if strings.Contains(message, "did you mean") {
				t.Errorf("message %q unexpectedly suggests a pseudo-class", message)
			}
			if !strings.Contains(message, "must be one of ") {
				t.Errorf("message %q does not list valid pseudo-classes", message)
			}
		}
	}
}

func TestTokenizeFields(t *testing.T) {
	css := "$x: 1"
	location := txcsstypes.CSSLocation{Path: "widget.tcss", Variable: "Widget.DEFAULT_CSS"}
	tokens, err := txcsstokenizer.Tokenize(css, location)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"variable_name", "whitespace", "number"}
	if len(tokens) != len(names) {
		t.Fatalf("got %d tokens, want %d", len(tokens), len(names))
	}
	for index, token := range tokens {
		if token.Name != names[index] {
			t.Errorf("token %d name = %q, want %q", index, token.Name, names[index])
		}
		if token.ReadFrom != location {
			t.Errorf("token %d ReadFrom = %+v, want %+v", index, token.ReadFrom, location)
		}
		if token.Code != css {
			t.Errorf("token %d Code = %q, want %q", index, token.Code, css)
		}
		if token.ReferencedBy != nil {
			t.Errorf("token %d has unexpected reference", index)
		}
		if token.String() != token.Value {
			t.Errorf("token %d String() = %q, want %q", index, token.String(), token.Value)
		}
	}
	first := tokens[0]
	if first.Location != [2]int{0, 0} {
		t.Errorf("first token location = %v", first.Location)
	}
	if first.Start() != [2]int{1, 1} || first.End() != [2]int{1, 4} {
		t.Errorf("first token start/end = %v/%v, want [1 1]/[1 4]", first.Start(), first.End())
	}
	number := tokens[2]
	if number.Location != [2]int{0, 4} || number.Start() != [2]int{1, 5} || number.End() != [2]int{1, 6} {
		t.Errorf("number token location/start/end = %v/%v/%v", number.Location, number.Start(), number.End())
	}
}

func TestTokenEndWithMultibyteValue(t *testing.T) {
	token := txcsstokenizer.Token{Name: "string", Value: `"中文"`, Location: [2]int{2, 3}}
	// Python's Token.end uses len(value), i.e. the number of characters.
	if got := token.End(); got != [2]int{3, 8} {
		t.Errorf("End() = %v, want [3 8]", got)
	}
}

func TestTokenReferenceAndEquality(t *testing.T) {
	base := txcsstokenizer.Token{Name: "token", Value: "red", ReadFrom: txcsstypes.CSSLocation{Path: "a"}, Code: "red", Location: [2]int{0, 4}}
	if base.HasReference() {
		t.Errorf("base token should not have a reference")
	}
	by1 := &txcsstokenizer.ReferencedBy{Name: "x", Location: [2]int{0, 13}, Length: 2, Code: "red"}
	by2 := &txcsstokenizer.ReferencedBy{Name: "x", Location: [2]int{0, 13}, Length: 2, Code: "red"}
	withRef := base.WithReference(by1)
	if !withRef.HasReference() {
		t.Errorf("WithReference token should have a reference")
	}
	if base.HasReference() {
		t.Errorf("WithReference must not mutate the receiver")
	}
	if withRef.ReferencedBy != by1 {
		t.Errorf("WithReference did not attach the given reference")
	}
	other := base.WithReference(by2)
	if !withRef.Equal(other) {
		t.Errorf("Equal should compare references by value")
	}
	if base.Equal(withRef) {
		t.Errorf("tokens with and without references should not be equal")
	}
	if !base.Equal(base) { //nolint:gocritic // reflexivity: Equal must report a token equal to itself.
		t.Errorf("token should equal itself")
	}
	if base.Equal(txcsstokenizer.Token{Name: "other", Value: "red", ReadFrom: base.ReadFrom, Code: base.Code, Location: base.Location}) {
		t.Errorf("tokens with different names should not be equal")
	}
	if base.Equal(txcsstokenizer.Token{Name: "token", Value: "blue", ReadFrom: base.ReadFrom, Code: base.Code, Location: base.Location}) {
		t.Errorf("tokens with different values should not be equal")
	}
	if base.Equal(txcsstokenizer.Token{Name: "token", Value: "red", ReadFrom: base.ReadFrom, Code: base.Code, Location: [2]int{1, 0}}) {
		t.Errorf("tokens with different locations should not be equal")
	}
	if base.Equal(txcsstokenizer.Token{Name: "token", Value: "red", ReadFrom: txcsstypes.CSSLocation{Path: "b"}, Code: base.Code, Location: base.Location}) {
		t.Errorf("tokens with different read_from should not be equal")
	}
	if base.Equal(txcsstokenizer.Token{Name: "token", Value: "red", ReadFrom: base.ReadFrom, Code: "other", Location: base.Location}) {
		t.Errorf("tokens with different code should not be equal")
	}
	differentRef := base.WithReference(&txcsstokenizer.ReferencedBy{Name: "y", Location: [2]int{0, 13}, Length: 2, Code: "red"})
	if withRef.Equal(differentRef) {
		t.Errorf("tokens with different references should not be equal")
	}
}

// ---------------------------------------------------------------------------
// Expect / Tokenizer / TokenizerState tests
// ---------------------------------------------------------------------------

func TestExpectFieldsAndFlags(t *testing.T) {
	expect := txcsstokenizer.NewExpect("thing",
		txcsstokenizer.ExpectToken{Name: "word", Regex: `[a-z]+`},
		txcsstokenizer.ExpectToken{Name: "ws", Regex: `\s+`},
	)
	if expect.Description != "Expected thing" {
		t.Errorf("Description = %q", expect.Description)
	}
	if !reflect.DeepEqual(expect.Names, []string{"word", "ws"}) {
		t.Errorf("Names = %v", expect.Names)
	}
	if !reflect.DeepEqual(expect.Regexes, []string{`[a-z]+`, `\s+`}) {
		t.Errorf("Regexes = %v", expect.Regexes)
	}
	if expect.ExpectsEOF() || expect.ExtractsText() || !expect.ExpectsSemicolon() {
		t.Errorf("unexpected default flags: eof=%v semicolon=%v extract=%v", expect.ExpectsEOF(), expect.ExpectsSemicolon(), expect.ExtractsText())
	}
	if expect.ExpectEOF(true) != expect || expect.ExpectSemicolon(false) != expect || expect.ExtractText(true) != expect {
		t.Errorf("flag setters should return the receiver for chaining")
	}
	if !expect.ExpectsEOF() || expect.ExpectsSemicolon() || !expect.ExtractsText() {
		t.Errorf("flags not updated: eof=%v semicolon=%v extract=%v", expect.ExpectsEOF(), expect.ExpectsSemicolon(), expect.ExtractsText())
	}
}

func TestExpectMatchAndSearch(t *testing.T) {
	expect := txcsstokenizer.NewExpect("thing",
		txcsstokenizer.ExpectToken{Name: "word", Regex: `[a-z]+`},
		txcsstokenizer.ExpectToken{Name: "ws", Regex: `\s+`},
	)
	line := "  hello world"

	match := expect.Match(line, 2)
	if match == nil {
		t.Fatal("Match at 2 returned nil")
	}
	if value, ok := match.Group(0); !ok || value != "hello" {
		t.Errorf("Group(0) = %q, %v", value, ok)
	}
	if value, ok := match.Group(1); !ok || value != "hello" {
		t.Errorf("Group(1) = %q, %v (outer alternation group)", value, ok)
	}
	if value, ok := match.Group(2); !ok || value != "hello" {
		t.Errorf("Group(2) = %q, %v (word group)", value, ok)
	}
	if value, ok := match.Group(3); ok || value != "" {
		t.Errorf("Group(3) = %q, %v (unmatched ws group)", value, ok)
	}
	if _, ok := match.Group(99); ok {
		t.Errorf("out-of-range group should not match")
	}
	if groups := match.Groups(); !reflect.DeepEqual(groups, []string{"hello", "hello", ""}) {
		t.Errorf("Groups() = %v", groups)
	}
	if match.NumGroups() != 3 {
		t.Errorf("NumGroups() = %d, want 3", match.NumGroups())
	}
	if match.Start() != 2 || match.End() != 7 {
		t.Errorf("Start/End = %d/%d, want 2/7", match.Start(), match.End())
	}
	if start, end := match.Span(); start != 2 || end != 7 {
		t.Errorf("Span() = %d,%d, want 2,7", start, end)
	}

	// Match is anchored at pos: whitespace only matches at the start.
	if match := expect.Match(line, 0); match == nil || match.Start() != 0 || match.End() != 2 {
		t.Errorf("Match at 0 expected the whitespace token, got %+v", match)
	}
	if match := expect.Match(line, 1); match == nil || match.Start() != 1 || match.End() != 2 {
		t.Errorf("Match at 1 expected a single whitespace, got %+v", match)
	}
	if match := expect.Match("hello!!!", 5); match != nil {
		t.Errorf("Match at a non-matching position should fail, got %+v", match)
	}
	// Search finds the next match at or after pos.
	if match := expect.Search(line, 3); match == nil || match.Start() != 3 || match.End() != 7 {
		t.Errorf("Search at 3 expected the word \"ello\" at 3, got %+v", match)
	}
	if match := expect.Search(line, 7); match == nil || match.Start() != 7 || match.End() != 8 {
		t.Errorf("Search at 7 expected whitespace at 7, got %+v", match)
	}
	if match := expect.Search(line, 21); match != nil {
		t.Errorf("Search beyond the string should fail")
	}
	if match := expect.Match("!!!", 0); match != nil {
		t.Errorf("Match on non-matching input should fail")
	}
	// Positions past the end are clamped and fail; negative positions are clamped to 0.
	if match := expect.Match(line, 1000); match != nil {
		t.Errorf("Match past end should fail")
	}
	if match := expect.Search(line, 1000); match != nil {
		t.Errorf("Search past end should fail")
	}
	if match := expect.Match(line, -5); match == nil || match.Start() != 0 {
		t.Errorf("negative Match position should behave like 0")
	}
}

func TestExpectMatchUnicodePositions(t *testing.T) {
	expect := txcsstokenizer.NewExpect("word", txcsstokenizer.ExpectToken{Name: "word", Regex: `[a-z]+`})
	line := "éé abc"
	match := expect.Match(line, 3)
	if match == nil {
		t.Fatal("Match returned nil")
	}
	if match.Start() != 3 || match.End() != 6 {
		t.Errorf("Start/End = %d/%d, want 3/6 (character offsets)", match.Start(), match.End())
	}
	if value, ok := match.Group(2); !ok || value != "abc" {
		t.Errorf("word group = %q, %v", value, ok)
	}
	// Byte indices are stored in Indices.
	if match.Indices[0] != 5 || match.Indices[1] != 8 {
		t.Errorf("Indices[0:2] = %v, want [5 8] (byte offsets)", match.Indices[:2])
	}
	search := expect.Search(line, 0)
	if search == nil || search.Start() != 3 {
		t.Errorf("Search should find the word at character 3, got %+v", search)
	}
}

func TestExpectTranslationOfPythonClasses(t *testing.T) {
	// Python's \s matches Unicode whitespace (including NBSP and U+3000),
	// \d matches Unicode decimal digits and \w matches Unicode word characters.
	ws := txcsstokenizer.NewExpect("ws", txcsstokenizer.ExpectToken{Name: "ws", Regex: `\s+`})
	for _, text := range []string{" \t\n", "\u00a0", "\u3000", "\x1c"} {
		if match := ws.Match(text, 0); match == nil || match.End() != len([]rune(text)) {
			t.Errorf("\\s did not match %q", text)
		}
	}
	if ws.Match("a", 0) != nil {
		t.Errorf("\\s matched a letter")
	}
	digit := txcsstokenizer.NewExpect("num", txcsstokenizer.ExpectToken{Name: "num", Regex: `\d+`})
	if match := digit.Match("٣٤", 0); match == nil {
		t.Errorf("\\d did not match Arabic-Indic digits")
	}
	word := txcsstokenizer.NewExpect("word", txcsstokenizer.ExpectToken{Name: "word", Regex: `\w+`})
	for _, text := range []string{"abc", "abc_1", "中文"} {
		if match := word.Match(text, 0); match == nil {
			t.Errorf("\\w did not match %q", text)
		}
	}
	if word.Match("!!!", 0) != nil {
		t.Errorf("\\w matched punctuation")
	}
	// A character class containing \s keeps working.
	notSpace := txcsstokenizer.NewExpect("x", txcsstokenizer.ExpectToken{Name: "x", Regex: `[^\s]+`})
	if match := notSpace.Match("abc def", 0); match == nil || match.End() != 3 {
		t.Errorf("[^\\s]+ match = %+v", match)
	}
	// Dollar matches before a trailing newline, as in Python's re.
	comment := txcsstokenizer.NewExpect("comment", txcsstokenizer.ExpectToken{Name: "comment", Regex: `\# .*$`})
	if match := comment.Match("# hi\n", 0); match == nil {
		t.Fatal("comment did not match")
	} else if value, _ := match.Group(2); value != "# hi" {
		t.Errorf("comment value = %q, want %q", value, "# hi")
	}
}

func TestTokenizerExtractTextGolden(t *testing.T) {
	expect := txcsstokenizer.NewExpect("markup text",
		txcsstokenizer.ExpectToken{Name: "open", Regex: `\[`},
		txcsstokenizer.ExpectToken{Name: "close", Regex: `\]`},
		txcsstokenizer.ExpectToken{Name: "word", Regex: `[a-z]+`},
		txcsstokenizer.ExpectToken{Name: "ws", Regex: `\s+`},
		txcsstokenizer.ExpectToken{Name: "bold", Regex: `[a-z]+=`},
	).ExtractText(true).ExpectSemicolon(false).ExpectEOF(true)
	for _, testCase := range cssExtractGolden {
		tokenizer := txcsstokenizer.NewTokenizer(testCase.text, txcsstypes.CSSLocation{Path: "f.tcss"})
		var tokens []txcsstokenizer.Token
		for {
			token, err := tokenizer.GetToken(expect)
			if err != nil {
				t.Fatalf("GetToken(%q) error: %v", testCase.text, err)
			}
			tokens = append(tokens, token)
			if token.Name == "eof" {
				break
			}
		}
		if got := cssTestTokenSummaries(tokens); !reflect.DeepEqual(got, testCase.want) {
			t.Errorf("extract %q:\n got: %v\nwant: %v", testCase.text, got, testCase.want)
		}
	}
}

func TestTokenizerSkipTo(t *testing.T) {
	expect := txcsstokenizer.NewExpect("comment end", txcsstokenizer.ExpectToken{Name: "comment_end", Regex: `\*\/`})
	tokenizer := txcsstokenizer.NewTokenizer("abc */ def", txcsstypes.CSSLocation{Path: "f.tcss"})
	token, err := tokenizer.SkipTo(expect)
	if err != nil {
		t.Fatalf("SkipTo error: %v", err)
	}
	if token.Name != "comment_end" || token.Value != "*/" || token.Location != [2]int{0, 4} {
		t.Errorf("SkipTo token = %+v", token)
	}
	if tokenizer.LineNo != 0 || tokenizer.ColNo != 6 {
		t.Errorf("tokenizer position after SkipTo = %d,%d", tokenizer.LineNo, tokenizer.ColNo)
	}

	// Skip across lines.
	multi := txcsstokenizer.NewTokenizer("a\nb\nc */", txcsstypes.CSSLocation{})
	token, err = multi.SkipTo(expect)
	if err != nil || token.Location != [2]int{2, 2} {
		t.Errorf("SkipTo across lines: token=%+v err=%v", token, err)
	}

	// Reaching EOF: message depends on expect_semicolon (default true).
	noEnd := txcsstokenizer.NewTokenizer("abc", txcsstypes.CSSLocation{})
	_, err = noEnd.SkipTo(expect)
	if err == nil {
		t.Fatal("expected UnexpectedEnd")
	}
	kind, message, start, end := cssTestErrorInfo(err)
	if kind != "UnexpectedEnd" || message != "Unexpected end of file; did you forget a '}' ?" || start != [2]int{1, 0} || end != [2]int{1, 0} {
		t.Errorf("SkipTo EOF error = %s %q %v %v", kind, message, start, end)
	}

	noSemicolon := txcsstokenizer.NewExpect("comment end", txcsstokenizer.ExpectToken{Name: "comment_end", Regex: `\*\/`}).ExpectSemicolon(false)
	_, err = txcsstokenizer.NewTokenizer("abc", txcsstypes.CSSLocation{}).SkipTo(noSemicolon)
	if err == nil {
		t.Fatal("expected UnexpectedEnd")
	}
	kind, message, start, end = cssTestErrorInfo(err)
	if kind != "UnexpectedEnd" || message != "Unexpected end of markup" || start != [2]int{1, 0} || end != [2]int{1, 0} {
		t.Errorf("SkipTo EOF error (no semicolon) = %s %q %v %v", kind, message, start, end)
	}
}

func TestTokenizerConstruction(t *testing.T) {
	tokenizer := txcsstokenizer.NewTokenizer("a\r\nb\nc\rd\x0be\x0cf\x1cg\u0085h\u2028i\u2029", txcsstypes.CSSLocation{Path: "f"})
	wantLines := []string{"a\r\n", "b\n", "c\r", "d\x0b", "e\x0c", "f\x1c", "g\u0085", "h\u2028", "i\u2029"}
	if !reflect.DeepEqual(tokenizer.Lines, wantLines) {
		t.Errorf("Lines = %q\nwant: %q", tokenizer.Lines, wantLines)
	}
	if tokenizer.ReadFrom != (txcsstypes.CSSLocation{Path: "f"}) || tokenizer.Code == "" {
		t.Errorf("unexpected tokenizer fields: %+v", tokenizer)
	}
	if tokenizer.LineNo != 0 || tokenizer.ColNo != 0 {
		t.Errorf("initial position should be 0,0")
	}

	empty := txcsstokenizer.NewTokenizer("")
	if len(empty.Lines) != 0 {
		t.Errorf("NewTokenizer(\"\").Lines = %q, want empty", empty.Lines)
	}
	if empty.ReadFrom != (txcsstypes.CSSLocation{}) {
		t.Errorf("default ReadFrom = %+v", empty.ReadFrom)
	}

	custom := txcsstokenizer.NewTokenizer("x", txcsstypes.CSSLocation{Path: "p", Variable: "v"})
	if custom.ReadFrom != (txcsstypes.CSSLocation{Path: "p", Variable: "v"}) {
		t.Errorf("ReadFrom = %+v", custom.ReadFrom)
	}

	// splitlines edge cases.
	splitCases := map[string][]string{
		"abc":        {"abc"},
		"\n":         {"\n"},
		"\r\n":       {"\r\n"},
		"a\rb\r\r\n": {"a\r", "b\r", "\r\n"},
		"":           nil,
	}
	for input, want := range splitCases {
		if got := txcsstokenizer.CssSplitLines(input); !reflect.DeepEqual(got, want) {
			t.Errorf("cssSplitLines(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestTokenizerGetTokenEOFAndErrors(t *testing.T) {
	// No EOF allowed: UnexpectedEnd with the classic message.
	tokenizer := txcsstokenizer.NewTokenizer("", txcsstypes.CSSLocation{})
	expect := txcsstokenizer.NewExpect("thing", txcsstokenizer.ExpectToken{Name: "word", Regex: `[a-z]+`})
	_, err := tokenizer.GetToken(expect)
	kind, message, start, _ := cssTestErrorInfo(err)
	if kind != "UnexpectedEnd" || message != "Unexpected end of file; did you forget a '}' ?" || start != [2]int{1, 1} {
		t.Errorf("EOF error = %s %q %v", kind, message, start)
	}
	// No EOF and no semicolon: "Unexpected end of text".
	expectNoSemi := txcsstokenizer.NewExpect("thing", txcsstokenizer.ExpectToken{Name: "word", Regex: `[a-z]+`}).ExpectSemicolon(false)
	_, err = tokenizer.GetToken(expectNoSemi)
	kind, message, start, _ = cssTestErrorInfo(err)
	if kind != "UnexpectedEnd" || message != "Unexpected end of text" || start != [2]int{1, 1} {
		t.Errorf("EOF error = %s %q %v", kind, message, start)
	}
	// EOF allowed: returns the eof token.
	expectEOF := txcsstokenizer.NewExpect("thing", txcsstokenizer.ExpectToken{Name: "word", Regex: `[a-z]+`}).ExpectEOF(true)
	token, err := tokenizer.GetToken(expectEOF)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token.Name != "eof" || token.Value != "" || token.Location != [2]int{0, 0} {
		t.Errorf("eof token = %+v", token)
	}
	// The position is not advanced by the eof token.
	tokenAgain, err := tokenizer.GetToken(expectEOF)
	if err != nil || tokenAgain.Name != "eof" {
		t.Errorf("second eof token = %+v, err=%v", tokenAgain, err)
	}

	// A syntax error without semicolon hint when the line ends with ';'.
	semiEnded := txcsstokenizer.NewTokenizer("red;", txcsstypes.CSSLocation{})
	numberOnly := txcsstokenizer.NewExpect("number", txcsstokenizer.ExpectToken{Name: "number", Regex: `\d+`})
	_, err = semiEnded.GetToken(numberOnly)
	kind, message, _, _ = cssTestErrorInfo(err)
	if kind != "TokenError" || message != "Expected number (found 'red')." {
		t.Errorf("syntax error = %s %q", kind, message)
	}
	// With the hint when the line does not end in ';'.
	_, err = txcsstokenizer.NewTokenizer("red more", txcsstypes.CSSLocation{}).GetToken(numberOnly)
	kind, message, _, _ = cssTestErrorInfo(err)
	want := "Expected number (found 'red more').; Did you forget a semicolon at the end of a line?"
	if kind != "TokenError" || message != want {
		t.Errorf("syntax error = %s %q, want %q", kind, message, want)
	}
}

func TestTokenizerErrorAtLine(t *testing.T) {
	// The error on a later line reports the corresponding line/column.
	_, err := txcsstokenizer.Tokenize(".a {\n  color red;\n}", txcsstypes.CSSLocation{Path: "f"})
	kind, message, start, _ := cssTestErrorInfo(err)
	if kind != "TokenError" || start != [2]int{2, 3} {
		t.Errorf("error = %s %q at %v", kind, message, start)
	}
	if !strings.HasPrefix(message, "Expected rule or selector (found 'color red').") {
		t.Errorf("message = %q", message)
	}
}

func TestTokenizerStatePushPop(t *testing.T) {
	expOuter := txcsstokenizer.NewExpect("expr",
		txcsstokenizer.ExpectToken{Name: "open", Regex: `\[`},
		txcsstokenizer.ExpectToken{Name: "close", Regex: `\]`},
		txcsstokenizer.ExpectToken{Name: "lparen", Regex: `\(`},
		txcsstokenizer.ExpectToken{Name: "rparen", Regex: `\)`},
		txcsstokenizer.ExpectToken{Name: "word", Regex: `[a-z]+`},
		txcsstokenizer.ExpectToken{Name: "ws", Regex: `\s+`},
	).ExpectEOF(true).ExpectSemicolon(false)
	expInner := txcsstokenizer.NewExpect("inner",
		txcsstokenizer.ExpectToken{Name: "lparen", Regex: `\(`},
		txcsstokenizer.ExpectToken{Name: "rparen", Regex: `\)`},
		txcsstokenizer.ExpectToken{Name: "word", Regex: `[a-z]+`},
		txcsstokenizer.ExpectToken{Name: "ws", Regex: `\s+`},
		txcsstokenizer.ExpectToken{Name: "comma", Regex: `,`},
	).ExpectEOF(true).ExpectSemicolon(false)

	newState := func() *txcsstokenizer.TokenizerState {
		state := txcsstokenizer.NewTokenizerState(expOuter)
		state.StateMap = map[string]*txcsstokenizer.Expect{"open": expInner}
		state.StatePush = map[string]*txcsstokenizer.Expect{"lparen": expInner}
		state.StatePop = map[string]string{"rparen": "lparen"}
		return state
	}

	validCases := []struct {
		text string
		want []string
	}{
		{
			"(a (b) c)",
			[]string{
				"lparen|(|0,0", "word|a|0,1", "ws| |0,2", "lparen|(|0,3", "word|b|0,4",
				"rparen|)|0,5", "ws| |0,6", "word|c|0,7", "rparen|)|0,8", "eof||1,0",
			},
		},
		{"a b", []string{"word|a|0,0", "ws| |0,1", "word|b|0,2", "eof||1,0"}},
		{"a (b", []string{"word|a|0,0", "ws| |0,1", "lparen|(|0,2", "word|b|0,3", "eof||1,0"}},
		{"a b)", []string{"word|a|0,0", "ws| |0,1", "word|b|0,2", "end_tag|)|0,3", "eof||1,0"}},
		{
			"(a (b) c",
			[]string{
				"lparen|(|0,0", "word|a|0,1", "ws| |0,2", "lparen|(|0,3", "word|b|0,4",
				"rparen|)|0,5", "ws| |0,6", "word|c|0,7", "eof||1,0",
			},
		},
	}
	for _, testCase := range validCases {
		state := newState()
		tokens, err := state.Tokenize(testCase.text, txcsstypes.CSSLocation{Path: "f.tcss"})
		if err != nil {
			t.Errorf("Tokenize(%q) error: %v", testCase.text, err)
			continue
		}
		if got := cssTestTokenSummaries(tokens); !reflect.DeepEqual(got, testCase.want) {
			t.Errorf("Tokenize(%q):\n got: %v\nwant: %v", testCase.text, got, testCase.want)
		}
	}

	// Errors raised by the state machine.
	_, err := newState().Tokenize("[a (b, c) d]", txcsstypes.CSSLocation{Path: "f.tcss"})
	kind, message, start, _ := cssTestErrorInfo(err)
	if kind != "TokenError" || message != "Expected inner (found ']')." || start != [2]int{1, 12} {
		t.Errorf("pushpop error = %s %q %v", kind, message, start)
	}
	_, err = newState().Tokenize("[a] (b)", txcsstypes.CSSLocation{Path: "f.tcss"})
	kind, message, start, _ = cssTestErrorInfo(err)
	if kind != "TokenError" || message != "Expected inner (found '] (b)')." || start != [2]int{1, 3} {
		t.Errorf("pushpop error = %s %q %v", kind, message, start)
	}

	// Expect() replaces the current expectation (Python's TokenizerState.expect).
	state := newState()
	state.Expect(expInner)
	tokens, err := state.Tokenize("abc", txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	if got := cssTestTokenSummaries(tokens); !reflect.DeepEqual(got, []string{"word|abc|0,0", "eof||1,0"}) {
		t.Errorf("after Expect(): %v", got)
	}

	// An end_tag with the end-of-file token: the eof token stops the machine.
	state = txcsstokenizer.NewTokenizerState(expOuter)
	state.StatePop = map[string]string{"rparen": "lparen"}
	tokens, err = state.Tokenize("a)", txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	if got := cssTestTokenSummaries(tokens); !reflect.DeepEqual(got, []string{"word|a|0,0", "end_tag|)|0,1", "eof||1,0"}) {
		t.Errorf("end_tag: %v", got)
	}

	// NewTokenizerState(nil) defaults to ExpectRootScope.
	defaultState := txcsstokenizer.NewTokenizerState(nil)
	if defaultState.InitialExpect != txcsstokenizer.ExpectRootScope {
		t.Errorf("NewTokenizerState(nil) should default to ExpectRootScope")
	}
}

// ---------------------------------------------------------------------------
// Tokenize tables and states
// ---------------------------------------------------------------------------

func TestRegexConstants(t *testing.T) {
	constants := map[string]struct {
		got  string
		want string
	}{
		"CSSPercent":          {txcsstokenizer.CSSPercent, `-?\d+\.?\d*%`},
		"CSSDecimal":          {txcsstokenizer.CSSDecimal, `-?\d+\.?\d*`},
		"CSSComma":            {txcsstokenizer.CSSComma, `\s*,\s*`},
		"CSSOpenBrace":        {txcsstokenizer.CSSOpenBrace, `\(\s*`},
		"CSSCloseBrace":       {txcsstokenizer.CSSCloseBrace, `\s*\)`},
		"CSSHexColor":         {txcsstokenizer.CSSHexColor, `\#[0-9a-fA-F]{8}|\#[0-9a-fA-F]{6}|\#[0-9a-fA-F]{4}|\#[0-9a-fA-F]{3}`},
		"CSSRGBColor":         {txcsstokenizer.CSSRGBColor, `rgb\(\s*-?\d+\.?\d*\s*,\s*-?\d+\.?\d*\s*,\s*-?\d+\.?\d*\s*\)|rgba\(\s*-?\d+\.?\d*\s*,\s*-?\d+\.?\d*\s*,\s*-?\d+\.?\d*\s*,\s*-?\d+\.?\d*\s*\)`},
		"CSSHSLColor":         {txcsstokenizer.CSSHSLColor, `hsl\(\s*-?\d+\.?\d*\s*,\s*-?\d+\.?\d*%\s*,\s*-?\d+\.?\d*%\s*\)|hsla\(\s*-?\d+\.?\d*\s*,\s*-?\d+\.?\d*%\s*,\s*-?\d+\.?\d*%\s*,\s*-?\d+\.?\d*\s*\)`},
		"CSSCommentLine":      {txcsstokenizer.CSSCommentLine, `\# .*$`},
		"CSSCommentStart":     {txcsstokenizer.CSSCommentStart, `\/\*`},
		"CSSScalar":           {txcsstokenizer.CSSScalar, `-?\d+\.?\d*(?:fr|%|w|h|vw|vh)`},
		"CSSDuration":         {txcsstokenizer.CSSDuration, `\d+\.?\d*(?:ms|s)`},
		"CSSNumber":           {txcsstokenizer.CSSNumber, `\-?\d+\.?\d*`},
		"CSSColor":            {txcsstokenizer.CSSColor, txcsstokenizer.CSSHexColor + "|" + txcsstokenizer.CSSRGBColor + "|" + txcsstokenizer.CSSHSLColor},
		"CSSKeyValue":         {txcsstokenizer.CSSKeyValue, `[a-zA-Z_-][a-zA-Z0-9_-]*=[0-9a-zA-Z_\-\/]+`},
		"CSSToken":            {txcsstokenizer.CSSToken, `[a-zA-Z_][a-zA-Z0-9_-]*`},
		"CSSString":           {txcsstokenizer.CSSString, `\".*?\"`},
		"CSSVariableRef":      {txcsstokenizer.CSSVariableRef, `\$[a-zA-Z0-9_\-]+`},
		"CSSIdentifier":       {txcsstokenizer.CSSIdentifier, `[a-zA-Z_\-][a-zA-Z0-9_\-]*`},
		"CSSSelectorTypeName": {txcsstokenizer.CSSSelectorTypeName, `[A-Z_][a-zA-Z0-9_]*`},
		"CSSDeclarationName":  {txcsstokenizer.CSSDeclarationName, `[a-z][a-zA-Z0-9_\-]*`},
	}
	for name, testCase := range constants {
		if testCase.got != testCase.want {
			t.Errorf("%s = %q, want %q", name, testCase.got, testCase.want)
		}
	}
	wantDeclarationValues := []string{"scalar", "duration", "number", "color", "key_value", "token", "string", "variable_ref"}
	gotDeclarationValues := make([]string, len(txcsstokenizer.CSSDeclarationValues))
	for index, token := range txcsstokenizer.CSSDeclarationValues {
		gotDeclarationValues[index] = token.Name
	}
	if !reflect.DeepEqual(gotDeclarationValues, wantDeclarationValues) {
		t.Errorf("CSSDeclarationValues names = %v, want %v", gotDeclarationValues, wantDeclarationValues)
	}
}

func TestExpectTables(t *testing.T) {
	declarationValueNames := []string{"scalar", "duration", "number", "color", "key_value", "token", "string", "variable_ref"}
	table := []struct {
		name        string
		expect      *txcsstokenizer.Expect
		names       []string
		eof         bool
		semicolon   bool
		extractText bool
	}{
		{
			"ExpectRootScope", txcsstokenizer.ExpectRootScope,
			[]string{"whitespace", "comment_start", "comment_line", "selector_start_id", "selector_start_class", "selector_start_universal", "selector_start", "variable_name", "declaration_set_end"},
			true, true, false,
		},
		{
			"ExpectRootNested", txcsstokenizer.ExpectRootNested,
			[]string{"whitespace", "comment_start", "comment_line", "declaration_name", "selector_start_id", "selector_start_class", "selector_start_universal", "selector_start", "variable_name", "declaration_set_end", "nested"},
			false, true, false,
		},
		{
			"ExpectVariableNameContinue", txcsstokenizer.ExpectVariableNameContinue,
			append([]string{"variable_value_end", "whitespace", "comment_start", "comment_line"}, declarationValueNames...),
			true, true, false,
		},
		{
			"ExpectCommentEnd", txcsstokenizer.ExpectCommentEnd,
			[]string{"comment_end"},
			false, true, false,
		},
		{
			"ExpectSelectorContinue", txcsstokenizer.ExpectSelectorContinue,
			[]string{"whitespace", "comment_start", "comment_line", "pseudo_class", "selector_id", "selector_class", "selector_universal", "selector", "combinator_child", "new_selector", "declaration_set_start", "declaration_set_end", "nested"},
			true, true, false,
		},
		{
			"ExpectDeclaration", txcsstokenizer.ExpectDeclaration,
			[]string{"nested", "whitespace", "comment_start", "comment_line", "declaration_name", "declaration_set_end", "selector_start_id", "selector_start_class", "selector_start_universal", "selector_start"},
			false, true, false,
		},
		{
			"ExpectDeclarationSolo", txcsstokenizer.ExpectDeclarationSolo,
			[]string{"whitespace", "comment_start", "comment_line", "declaration_name", "declaration_set_end"},
			true, true, false,
		},
		{
			"ExpectDeclarationContent", txcsstokenizer.ExpectDeclarationContent,
			append(append([]string{"declaration_end", "whitespace", "comment_start", "comment_line"}, declarationValueNames...), "important", "comma", "declaration_set_end"),
			false, true, false,
		},
		{
			"ExpectDeclarationContentSolo", txcsstokenizer.ExpectDeclarationContentSolo,
			append(append([]string{"declaration_end", "whitespace", "comment_start", "comment_line"}, declarationValueNames...), "important", "comma", "declaration_set_end"),
			true, true, false,
		},
		{
			"StyleTokenizerState.Expect", txcsstokenizer.NewStyleTokenizerState().Expect,
			[]string{"key_value", "key_value_quote", "key_value_double_quote", "percent", "color", "token", "variable_ref", "whitespace"},
			true, false, false,
		},
	}
	for _, testCase := range table {
		if !reflect.DeepEqual(testCase.expect.Names, testCase.names) {
			t.Errorf("%s names = %v\nwant: %v", testCase.name, testCase.expect.Names, testCase.names)
		}
		if len(testCase.expect.Regexes) != len(testCase.names) {
			t.Errorf("%s has %d regexes for %d names", testCase.name, len(testCase.expect.Regexes), len(testCase.names))
		}
		if testCase.expect.ExpectsEOF() != testCase.eof {
			t.Errorf("%s expectsEOF = %v, want %v", testCase.name, testCase.expect.ExpectsEOF(), testCase.eof)
		}
		if testCase.expect.ExpectsSemicolon() != testCase.semicolon {
			t.Errorf("%s expectsSemicolon = %v, want %v", testCase.name, testCase.expect.ExpectsSemicolon(), testCase.semicolon)
		}
		if testCase.expect.ExtractsText() != testCase.extractText {
			t.Errorf("%s extractsText = %v, want %v", testCase.name, testCase.expect.ExtractsText(), testCase.extractText)
		}
	}
	if txcsstokenizer.ExpectRootScope.Description != "Expected selector or end of file" {
		t.Errorf("ExpectRootScope description = %q", txcsstokenizer.ExpectRootScope.Description)
	}
	if txcsstokenizer.ExpectRootNested.Description != "Expected selector or end of file" {
		t.Errorf("ExpectRootNested description = %q", txcsstokenizer.ExpectRootNested.Description)
	}
	if txcsstokenizer.ExpectDeclaration.Description != "Expected rule or selector" {
		t.Errorf("ExpectDeclaration description = %q", txcsstokenizer.ExpectDeclaration.Description)
	}
	if txcsstokenizer.ExpectDeclarationContent.Description != "Expected rule value or end of declaration" {
		t.Errorf("ExpectDeclarationContent description = %q", txcsstokenizer.ExpectDeclarationContent.Description)
	}
	if txcsstokenizer.NewStyleTokenizerState().Expect.Description != "Expected style token" {
		t.Errorf("style expect description = %q", txcsstokenizer.NewStyleTokenizerState().Expect.Description)
	}
}

func TestTokenizerStateTables(t *testing.T) {
	state := txcsstokenizer.NewTCSSTokenizerState()
	if state.Expect != txcsstokenizer.ExpectRootScope {
		t.Errorf("TCSS state Expect = %p, want ExpectRootScope", state.Expect)
	}
	wantMap := map[string]*txcsstokenizer.Expect{
		"variable_name":            txcsstokenizer.ExpectVariableNameContinue,
		"variable_value_end":       txcsstokenizer.ExpectRootScope,
		"selector_start":           txcsstokenizer.ExpectSelectorContinue,
		"selector_start_id":        txcsstokenizer.ExpectSelectorContinue,
		"selector_start_class":     txcsstokenizer.ExpectSelectorContinue,
		"selector_start_universal": txcsstokenizer.ExpectSelectorContinue,
		"selector_id":              txcsstokenizer.ExpectSelectorContinue,
		"selector_class":           txcsstokenizer.ExpectSelectorContinue,
		"selector_universal":       txcsstokenizer.ExpectSelectorContinue,
		"declaration_set_start":    txcsstokenizer.ExpectDeclaration,
		"declaration_name":         txcsstokenizer.ExpectDeclarationContent,
		"declaration_end":          txcsstokenizer.ExpectDeclaration,
		"declaration_set_end":      txcsstokenizer.ExpectRootNested,
		"nested":                   txcsstokenizer.ExpectSelectorContinue,
	}
	if len(state.StateMap) != len(wantMap) {
		t.Errorf("TCSS StateMap has %d entries, want %d", len(state.StateMap), len(wantMap))
	}
	for name, expect := range wantMap {
		if state.StateMap[name] != expect {
			t.Errorf("TCSS StateMap[%q] is not the expected Expect", name)
		}
	}

	declarationState := txcsstokenizer.NewDeclarationTokenizerState()
	if declarationState.Expect != txcsstokenizer.ExpectDeclarationSolo {
		t.Errorf("declaration state Expect mismatch")
	}
	if len(declarationState.StateMap) != 2 ||
		declarationState.StateMap["declaration_name"] != txcsstokenizer.ExpectDeclarationContent ||
		declarationState.StateMap["declaration_end"] != txcsstokenizer.ExpectDeclarationSolo {
		t.Errorf("declaration state StateMap = %v", declarationState.StateMap)
	}

	valueState := txcsstokenizer.NewValueTokenizerState()
	if valueState.Expect != txcsstokenizer.ExpectDeclarationContentSolo {
		t.Errorf("value state Expect mismatch")
	}
	if len(valueState.StateMap) != len(wantMap) {
		t.Errorf("value state StateMap should inherit the TCSS map")
	}

	styleState := txcsstokenizer.NewStyleTokenizerState()
	if styleState.Expect != txcsstokenizer.ExpectStyleToken {
		t.Errorf("style state Expect mismatch")
	}
	if len(styleState.StateMap) != len(wantMap) {
		t.Errorf("style state StateMap should inherit the TCSS map")
	}
}

func TestTokenizeValues(t *testing.T) {
	values := map[string]string{
		"primary":   "red",
		"secondary": "2vw 4%",
		"flag":      "bold on blue",
	}
	result, err := txcsstokenizer.TokenizeValues(values)
	if err != nil {
		t.Fatalf("TokenizeValues error: %v", err)
	}
	if len(result) != len(values) {
		t.Fatalf("got %d entries, want %d", len(result), len(values))
	}
	wantPrimary := []string{"token|red|0,0"}
	if got := cssTestTokenSummaries(result["primary"]); !reflect.DeepEqual(got, wantPrimary) {
		t.Errorf("primary tokens = %v, want %v", got, wantPrimary)
	}
	if len(result["secondary"]) == 0 || len(result["flag"]) == 0 {
		t.Errorf("missing tokens for variables: %v", result)
	}
	for _, token := range result["primary"] {
		if token.ReadFrom.Path != "__name__" || token.ReadFrom.Variable != "" {
			t.Errorf("token read_from = %+v, want __name__", token.ReadFrom)
		}
	}

	// An invalid value raises a TokenError, like Python's tokenize_values.
	_, err = txcsstokenizer.TokenizeValues(map[string]string{"bad": "(("})
	if err == nil {
		t.Fatal("expected error for invalid variable value")
	}
	kind, message, _, _ := cssTestErrorInfo(err)
	if kind != "TokenError" || !strings.Contains(message, "(found '((')") {
		t.Errorf("error = %s %q", kind, message)
	}

	empty, err := txcsstokenizer.TokenizeValues(nil)
	if err != nil || len(empty) != 0 {
		t.Errorf("TokenizeValues(nil) = %v, %v", empty, err)
	}
}

// ---------------------------------------------------------------------------
// Variable substitution tests
// ---------------------------------------------------------------------------

func TestSubstituteReferencesGolden(t *testing.T) {
	for _, testCase := range cssSubstGolden {
		tokens, err := txcsstokenizer.Tokenize(testCase.css, txcsstypes.CSSLocation{})
		if err != nil {
			t.Fatalf("Tokenize(%q) error: %v", testCase.css, err)
		}
		substituted, err := txcss.SubstituteReferences(tokens)
		if err != nil {
			t.Fatalf("SubstituteReferences(%q) error: %v", testCase.css, err)
		}
		if got := cssTestTokenSummaries(substituted); !reflect.DeepEqual(got, testCase.want) {
			t.Errorf("SubstituteReferences(%q):\n got: %v\nwant: %v", testCase.css, got, testCase.want)
		}
	}
}

func TestSubstituteReferencesErrors(t *testing.T) {
	cases := []cssTestErrorExpectation{
		{
			css:     ".thing { border: $not-defined; }",
			kind:    "UnresolvedVariableError",
			message: "reference to undefined variable '$not-defined'",
			start:   [2]int{1, 18}, end: [2]int{1, 30},
		},
		{
			css:     "$primary: red; .a { color: $primry; }",
			kind:    "UnresolvedVariableError",
			message: "reference to undefined variable '$primry'; did you mean '$primary'?",
			start:   [2]int{1, 28}, end: [2]int{1, 35},
		},
		{
			css:     "$a: red; .x { color: $zzzzzzzz; }",
			kind:    "UnresolvedVariableError",
			message: "reference to undefined variable '$zzzzzzzz'",
			start:   [2]int{1, 22}, end: [2]int{1, 31},
		},
		{
			css:     "A { color: $x; } $x: red;",
			kind:    "UnresolvedVariableError",
			message: "reference to undefined variable '$x'",
			start:   [2]int{1, 12}, end: [2]int{1, 14},
		},
	}
	cssTestCheckErrors(t, "SubstituteReferences", cases, func(css string) error {
		tokens, err := txcsstokenizer.Tokenize(css, txcsstypes.CSSLocation{Path: "f.tcss"})
		if err != nil {
			return err
		}
		_, err = txcss.SubstituteReferences(tokens)
		return err
	})

	// The error carries the code and location that were being parsed.
	tokens, _ := txcsstokenizer.Tokenize(".thing { border: $nope; }", txcsstypes.CSSLocation{Path: "x.tcss"})
	_, err := txcss.SubstituteReferences(tokens)
	var unresolved *txcsserrors.UnresolvedVariableError
	if !errors.As(err, &unresolved) {
		t.Fatalf("error is %T, want *UnresolvedVariableError", err)
	}
	if unresolved.ReadFrom != (txcsstypes.CSSLocation{Path: "x.tcss"}) || unresolved.Code != ".thing { border: $nope; }" {
		t.Errorf("error metadata = %+v", unresolved)
	}
}

func TestSubstituteReferencesWithVariables(t *testing.T) {
	// A reference to a predefined variable expands to its tokens, tagged with
	// the reference location.
	css := ".a { color: $x; }"
	variables, err := txcsstokenizer.TokenizeValues(map[string]string{"x": "blue"})
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := txcsstokenizer.Tokenize(css, txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	substituted, err := txcss.SubstituteReferences(tokens, variables)
	if err != nil {
		t.Fatal(err)
	}
	var found []txcsstokenizer.Token
	for _, token := range substituted {
		if token.ReferencedBy != nil {
			found = append(found, token)
		}
	}
	if len(found) != 1 {
		t.Fatalf("got %d referenced tokens, want 1: %v", len(found), cssTestTokenSummaries(substituted))
	}
	refToken := found[0]
	if refToken.Name != "token" || refToken.Value != "blue" || refToken.Location != [2]int{0, 0} {
		t.Errorf("substituted token = %+v", refToken)
	}
	wantRef := txcsstokenizer.ReferencedBy{Name: "x", Location: [2]int{0, 12}, Length: 2, Code: css}
	if *refToken.ReferencedBy != wantRef {
		t.Errorf("reference = %+v, want %+v", *refToken.ReferencedBy, wantRef)
	}
	// The caller's variables are untouched when no redefinition happens.
	if got := cssTestTokenSummaries(variables["x"]); !reflect.DeepEqual(got, []string{"token|blue|0,0"}) {
		t.Errorf("variables[x] changed: %v", got)
	}
}

func TestSubstituteReferencesRedefinitionAliasing(t *testing.T) {
	// Upstream Python copies the variables dict shallowly, so defining a
	// variable with the same name appends to the shared token list: the new
	// value is the concatenation of the old value and the definition, and the
	// caller's token list is mutated too.
	css := "$a: blue; .x { color: $a; }"
	variables, err := txcsstokenizer.TokenizeValues(map[string]string{"a": "red"})
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := txcsstokenizer.Tokenize(css, txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	substituted, err := txcss.SubstituteReferences(tokens, variables)
	if err != nil {
		t.Fatal(err)
	}
	after := cssTestTokenSummaries(variables["a"])
	wantAfter := []string{"token|red|0,0", "token|blue|0,4"}
	if !reflect.DeepEqual(after, wantAfter) {
		t.Errorf("variables[a] after substitution = %v, want %v", after, wantAfter)
	}
	var valueTokens []txcsstokenizer.Token
	for _, token := range substituted {
		if token.ReferencedBy != nil {
			valueTokens = append(valueTokens, token)
		}
	}
	if len(valueTokens) != 2 {
		t.Fatalf("expected two expanded tokens, got %d", len(valueTokens))
	}
	if valueTokens[0].Value != "red" || valueTokens[1].Value != "blue" {
		t.Errorf("expanded values = %q, %q", valueTokens[0].Value, valueTokens[1].Value)
	}
	for _, token := range valueTokens {
		if token.ReferencedBy == nil || token.ReferencedBy.Name != "a" ||
			token.ReferencedBy.Location != [2]int{0, 22} || token.ReferencedBy.Length != 2 {
			t.Errorf("bad reference: %+v", token.ReferencedBy)
		}
	}
}

func TestSubstituteReferencesTransitive(t *testing.T) {
	css := "$a: red; $b: $a; .x { color: $b; }"
	tokens, err := txcsstokenizer.Tokenize(css, txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	substituted, err := txcss.SubstituteReferences(tokens)
	if err != nil {
		t.Fatal(err)
	}
	var refs []txcsstokenizer.Token
	for _, token := range substituted {
		if token.ReferencedBy != nil {
			refs = append(refs, token)
		}
	}
	if len(refs) != 2 {
		t.Fatalf("got %d referenced tokens, want 2: %v", len(refs), cssTestTokenSummaries(substituted))
	}
	// The definition of $b expands $a, referencing a at its location.
	if refs[0].Value != "red" || refs[0].Location != [2]int{0, 4} ||
		*refs[0].ReferencedBy != (txcsstokenizer.ReferencedBy{Name: "a", Location: [2]int{0, 13}, Length: 2, Code: css}) {
		t.Errorf("first expansion = %+v, ref %+v", refs[0], refs[0].ReferencedBy)
	}
	// The declaration expands $b, referencing b (not a).
	if refs[1].Value != "red" || refs[1].Location != [2]int{0, 4} ||
		*refs[1].ReferencedBy != (txcsstokenizer.ReferencedBy{Name: "b", Location: [2]int{0, 29}, Length: 2, Code: css}) {
		t.Errorf("second expansion = %+v, ref %+v", refs[1], refs[1].ReferencedBy)
	}
}

func TestSubstituteReferencesSelfReference(t *testing.T) {
	// "$a: $a;" with a predefined a extends the shared list with itself,
	// doubling it and yielding both copies.
	variables, err := txcsstokenizer.TokenizeValues(map[string]string{"a": "red"})
	if err != nil {
		t.Fatal(err)
	}
	css := "$a: $a;"
	tokens, err := txcsstokenizer.Tokenize(css, txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	substituted, err := txcss.SubstituteReferences(tokens, variables)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"variable_name|$a:|0,0",
		"whitespace| |0,3",
		"token|red|0,0|ref:a@0,4/2",
		"token|red|0,0|ref:a@0,4/2",
		"variable_value_end|;|0,6",
	}
	if got := cssTestTokenSummaries(substituted); !reflect.DeepEqual(got, want) {
		t.Errorf("self reference tokens:\n got: %v\nwant: %v", got, want)
	}
	if got := cssTestTokenSummaries(variables["a"]); !reflect.DeepEqual(got, []string{"token|red|0,0", "token|red|0,0"}) {
		t.Errorf("variables[a] after self reference = %v", got)
	}
}

func TestSubstituteReferencesNestedDefinition(t *testing.T) {
	// A variable with a multi token value expands to all of its tokens.
	css := "$x: 1 2 3; .a { margin: $x; }"
	tokens, err := txcsstokenizer.Tokenize(css, txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	substituted, err := txcss.SubstituteReferences(tokens)
	if err != nil {
		t.Fatal(err)
	}
	var values []string
	for _, token := range substituted {
		if token.ReferencedBy != nil {
			values = append(values, token.Value)
		}
	}
	if !reflect.DeepEqual(values, []string{"1", " ", "2", " ", "3"}) {
		t.Errorf("expanded values = %v, want [1 \" \" 2 \" \" 3]", values)
	}
}

func TestSubstituteReferencesWeirdCases(t *testing.T) {
	// A variable reference in a definition to a variable defined later is an
	// error (variables are only known once defined).
	css := "$a: $b; $b: 1;"
	tokens, err := txcsstokenizer.Tokenize(css, txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = txcss.SubstituteReferences(tokens)
	if err == nil || !txcsstokenizer.IsTokenError(err) {
		t.Fatalf("expected UnresolvedVariableError, got %v", err)
	}
	var unresolved *txcsserrors.UnresolvedVariableError
	if !errors.As(err, &unresolved) {
		t.Fatalf("error type %T", err)
	}
	if unresolved.Message != "reference to undefined variable '$b'" {
		t.Errorf("message = %q", unresolved.Message)
	}

	// Empty variable definitions expand to nothing.
	css = "$x: ; .a { color: $x; }"
	tokens, err = txcsstokenizer.Tokenize(css, txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	substituted, err := txcss.SubstituteReferences(tokens)
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range substituted {
		if token.ReferencedBy != nil {
			t.Errorf("empty variable should not expand to anything: %v", cssTestTokenSummaries(substituted))
		}
	}

	// A variable definition at EOF ends the value loop cleanly.
	css = "$x: 1"
	tokens, err = txcsstokenizer.Tokenize(css, txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	if _, subErr := txcss.SubstituteReferences(tokens); subErr != nil {
		t.Errorf("unexpected error: %v", subErr)
	}

	// A definition with trailing whitespace at EOF stops at the whitespace.
	css = "$x: 1  "
	tokens, err = txcsstokenizer.Tokenize(css, txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	if _, subErr := txcss.SubstituteReferences(tokens); subErr != nil {
		t.Errorf("unexpected error: %v", subErr)
	}
}

// ---------------------------------------------------------------------------
// ParseSelectors tests
// ---------------------------------------------------------------------------

func TestParseSelectorsGolden(t *testing.T) {
	for _, testCase := range cssSelectorsGolden {
		sets, err := txcss.ParseSelectors(testCase.css)
		if err != nil {
			t.Errorf("ParseSelectors(%q) error: %v", testCase.css, err)
			continue
		}
		if got := cssTestSelectorSetSummaries(sets); !reflect.DeepEqual(got, testCase.want) {
			t.Errorf("ParseSelectors(%q):\n got: %v\nwant: %v", testCase.css, got, testCase.want)
		}
	}
}

func TestParseSelectorsErrors(t *testing.T) {
	const allValid = "must be one of 'ansi', 'blur', 'can-focus', 'dark', 'disabled', 'empty', 'enabled', 'even', 'first-child', 'first-of-type', 'focus', 'focus-within', 'hover', 'inline', 'last-child', 'last-of-type', 'light', 'nocolor', or 'odd'"
	cases := []cssTestErrorExpectation{
		{
			css:     "Button:unko",
			kind:    "TokenError",
			message: "unknown pseudo-class 'unko'; " + allValid,
			start:   [2]int{1, 7}, end: [2]int{1, 7},
		},
		{
			css:     ":hover",
			kind:    "TokenError",
			message: "Expected selector or end of file (found ':hover').; Did you forget a semicolon at the end of a line?",
			start:   [2]int{1, 1}, end: [2]int{1, 1},
		},
		{
			css:     ",A",
			kind:    "TokenError",
			message: "Expected selector or end of file (found ',A').; Did you forget a semicolon at the end of a line?",
			start:   [2]int{1, 1}, end: [2]int{1, 1},
		},
		{
			css:     "A:B",
			kind:    "TokenError",
			message: "unknown pseudo-class 'B'; " + allValid,
			start:   [2]int{1, 2}, end: [2]int{1, 2},
		},
		{
			css:     "A::B",
			kind:    "TokenError",
			message: "Expected selector or { (found '::B').; Did you forget a semicolon at the end of a line?",
			start:   [2]int{1, 2}, end: [2]int{1, 2},
		},
		{
			css:     "A, :hover",
			kind:    "IndexError",
			message: "list index out of range",
		},
	}
	cssTestCheckErrors(t, "ParseSelectors", cases, func(css string) error {
		_, err := txcss.ParseSelectors(css)
		return err
	})
}

func TestParseSelectorsDetails(t *testing.T) {
	// Blank selector strings return no selector sets.
	for _, blank := range []string{"", "   ", "\t\n", "\u00a0"} {
		sets, err := txcss.ParseSelectors(blank)
		if err != nil {
			t.Errorf("ParseSelectors(%q) error: %v", blank, err)
		}
		if len(sets) != 0 {
			t.Errorf("ParseSelectors(%q) = %v, want empty", blank, sets)
		}
	}

	// A selector string stops at "{", ignoring the rest.
	sets, err := txcss.ParseSelectors("A { color: red; }")
	if err != nil || len(sets) != 1 || sets[0].CSS() != "A" {
		t.Errorf("ParseSelectors with declaration set = %v, %v", sets, err)
	}

	// An unterminated block comment raises UnexpectedEnd, which
	// parse_selectors swallows, keeping the selectors parsed so far.
	sets, err = txcss.ParseSelectors(".foo /* x")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := cssTestSelectorSetSummaries(sets); !reflect.DeepEqual(got, []string{"foo,2,3,0/1/0,1, || spec=0/1/0 css=.foo simple=False"}) {
		t.Errorf("partial selectors = %v", got)
	}

	// Selector details for a compound selector with pseudo-class.
	sets, err = txcss.ParseSelectors("A.b#c:hover")
	if err != nil {
		t.Fatal(err)
	}
	if len(sets) != 1 || len(sets[0].Selectors) != 3 {
		t.Fatalf("unexpected selectors: %v", sets)
	}
	first, second, third := sets[0].Selectors[0], sets[0].Selectors[1], sets[0].Selectors[2]
	if first.Name != "A" || first.Type != txcss.SelectorTypeType || first.Combinator != txcss.CombinatorDescendent || first.Advance != 0 || first.Specificity != (txcsstypes.Specificity3{0, 0, 1}) {
		t.Errorf("first selector = %+v", first)
	}
	if second.Name != "b" || second.Type != txcss.SelectorTypeClass || second.Combinator != txcss.CombinatorSame || second.Advance != 0 || second.Specificity != (txcsstypes.Specificity3{0, 1, 0}) {
		t.Errorf("second selector = %+v", second)
	}
	if third.Name != "c" || third.Type != txcss.SelectorTypeID || third.Combinator != txcss.CombinatorSame || third.Advance != 1 || third.Specificity != (txcsstypes.Specificity3{1, 1, 0}) {
		t.Errorf("third selector = %+v", third)
	}
	if _, ok := third.PseudoClasses["hover"]; !ok || len(third.PseudoClasses) != 1 {
		t.Errorf("third selector pseudo-classes = %v", third.PseudoClasses)
	}
	if sets[0].Specificity != (txcsstypes.Specificity3{1, 2, 1}) {
		t.Errorf("selector set specificity = %v", sets[0].Specificity)
	}
	if sets[0].CSS() != "A.b#c:hover" {
		t.Errorf("selector set css = %q", sets[0].CSS())
	}
	if sets[0].IsSimple() {
		t.Errorf("compound selector with pseudo-class should not be simple")
	}

	// The universal selector is simple with zero specificity.
	sets, err = txcss.ParseSelectors("*")
	if err != nil {
		t.Fatal(err)
	}
	if sets[0].Selectors[0].Type != txcss.SelectorTypeUniversal || sets[0].Selectors[0].Name != "*" ||
		sets[0].Specificity != (txcsstypes.Specificity3{}) || sets[0].IsSimple() {
		t.Errorf("universal selector = %+v", sets[0])
	}

	// Each call returns independent selector sets.
	firstCall, _ := txcss.ParseSelectors("A")
	firstCall[0].Selectors[0].Name = "mutated"
	secondCall, _ := txcss.ParseSelectors("A")
	if secondCall[0].Selectors[0].Name != "A" {
		t.Errorf("ParseSelectors results should not be shared between calls")
	}
}

func TestIsIDSelector(t *testing.T) {
	cases := []struct {
		selector string
		want     bool
	}{
		{"#foo", true},
		{"#bar", true},
		{"#f", true},
		{"#", false},
		{"Foo", false},
		{".foo", false},
		{"#5foo", false},
		{"#foo .bar", false},
		{"#foo>.bar", false},
		{"#foo.bar", false},
		{".foo #foo", false},
		{"#foo #bar", false},
		{"#foo\n", false},
		{" #foo", false},
		{"#foo-1", true},
		{"#a_b", true},
		{"#-foo", true},
		{"", false},
	}
	for _, testCase := range cases {
		if got := txcss.IsIDSelector(testCase.selector); got != testCase.want {
			t.Errorf("IsIDSelector(%q) = %v, want %v", testCase.selector, got, testCase.want)
		}
	}
}

// ---------------------------------------------------------------------------
// Parse tests
// ---------------------------------------------------------------------------

func TestParseGolden(t *testing.T) {
	for _, testCase := range cssParseGolden {
		rules, err := txcss.Parse(testCase.scope, testCase.css, txcsstypes.CSSLocation{Path: "f.tcss"})
		if err != nil {
			t.Errorf("Parse(%q, %q) error: %v", testCase.scope, testCase.css, err)
			continue
		}
		got := make([]string, len(rules))
		for index, rule := range rules {
			got[index] = cssTestRuleSetSummary(rule)
		}
		if !reflect.DeepEqual(got, testCase.want) {
			t.Errorf("Parse(%q, %q):\n got: %v\nwant: %v", testCase.scope, testCase.css, got, testCase.want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	const allValid = "must be one of 'ansi', 'blur', 'can-focus', 'dark', 'disabled', 'empty', 'enabled', 'even', 'first-child', 'first-of-type', 'focus', 'focus-within', 'hover', 'inline', 'last-child', 'last-of-type', 'light', 'nocolor', or 'odd'"
	cases := []cssTestErrorExpectation{
		{
			css:     "Button",
			kind:    "RuntimeError",
			message: "generator raised StopIteration",
		},
		{
			css:     "Button {",
			kind:    "UnexpectedEnd",
			message: "Unexpected end of file; did you forget a '}' ?",
			start:   [2]int{2, 1}, end: [2]int{2, 1},
		},
		{
			css:     "> {}",
			kind:    "TokenError",
			message: "Expected selector or end of file (found '> {}').; Did you forget a semicolon at the end of a line?",
			start:   [2]int{1, 1}, end: [2]int{1, 1},
		},
		{
			css:     "&&",
			kind:    "TokenError",
			message: "Expected selector or end of file (found '&&').; Did you forget a semicolon at the end of a line?",
			start:   [2]int{1, 1}, end: [2]int{1, 1},
		},
		{
			css:     "*{",
			kind:    "UnexpectedEnd",
			message: "Unexpected end of file; did you forget a '}' ?",
			start:   [2]int{2, 1}, end: [2]int{2, 1},
		},
		{
			css:     ".thing { border: $not-defined; }",
			kind:    "UnresolvedVariableError",
			message: "reference to undefined variable '$not-defined'",
			start:   [2]int{1, 18}, end: [2]int{1, 30},
		},
		{
			css:     ".a { color: red; } }",
			kind:    "UnexpectedEnd",
			message: "Unexpected end of file; did you forget a '}' ?",
			start:   [2]int{2, 1}, end: [2]int{2, 1},
		},
		{
			css:     ".a {",
			kind:    "UnexpectedEnd",
			message: "Unexpected end of file; did you forget a '}' ?",
			start:   [2]int{2, 1}, end: [2]int{2, 1},
		},
		{
			css:     ".a { color red; }",
			kind:    "TokenError",
			message: "Expected rule or selector (found 'color red').; Did you forget a semicolon at the end of a line?",
			start:   [2]int{1, 6}, end: [2]int{1, 6},
		},
		{
			css:     "A { color: $x; } $x: red;",
			kind:    "UnresolvedVariableError",
			message: "reference to undefined variable '$x'",
			start:   [2]int{1, 12}, end: [2]int{1, 14},
		},
		{
			css:     "A:blu { color: red; }",
			kind:    "TokenError",
			message: "unknown pseudo-class 'blu'; did you mean 'blur'?; " + allValid,
			start:   [2]int{1, 2}, end: [2]int{1, 2},
		},
		{
			css:     "A { B:blu { color: red; } }",
			kind:    "TokenError",
			message: "unknown pseudo-class 'blu'; did you mean 'blur'?; " + allValid,
			start:   [2]int{1, 6}, end: [2]int{1, 6},
		},
		{
			css:     "A, :hover { color: red; }",
			kind:    "IndexError",
			message: "list index out of range",
		},
		{
			css:     "A { ; ; }",
			kind:    "TokenError",
			message: "Expected rule or selector (found '').; Did you forget a semicolon at the end of a line?",
			start:   [2]int{1, 5}, end: [2]int{1, 5},
		},
	}
	cssTestCheckErrors(t, "Parse", cases, func(css string) error {
		_, err := txcss.Parse("", css, txcsstypes.CSSLocation{Path: "f.tcss"})
		return err
	})

	// The nested CSS error cases from upstream test_nested_css.py.
	nestedCases := []cssTestErrorExpectation{
		{css: "Selector {", kind: "UnexpectedEnd", message: "Unexpected end of file; did you forget a '}' ?", start: [2]int{2, 1}, end: [2]int{2, 1}},
		{css: "Selector{ Foo {", kind: "UnexpectedEnd", message: "Unexpected end of file; did you forget a '}' ?", start: [2]int{2, 1}, end: [2]int{2, 1}},
		{css: "Selector{ Foo {}", kind: "UnexpectedEnd", message: "Unexpected end of file; did you forget a '}' ?", start: [2]int{2, 1}, end: [2]int{2, 1}},
		{css: "& .foo", kind: "TokenError", message: "Expected selector or end of file (found '& .foo').; Did you forget a semicolon at the end of a line?", start: [2]int{1, 1}, end: [2]int{1, 1}},
		{css: "{", kind: "TokenError", message: "Expected selector or end of file (found '{').; Did you forget a semicolon at the end of a line?", start: [2]int{1, 1}, end: [2]int{1, 1}},
	}
	cssTestCheckErrors(t, "Parse nested", nestedCases, func(css string) error {
		_, err := txcss.Parse("", css, txcsstypes.CSSLocation{Path: "foo"})
		return err
	})
}

func TestParseRuleSetDetails(t *testing.T) {
	// Pseudo-class specificity and the selector CSS.
	rules, err := txcss.Parse("", "Button:hover { }", txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 {
		t.Fatalf("got %d rules, want 1", len(rules))
	}
	rule := rules[0]
	selector := rule.SelectorSet[0].Selectors[0]
	if selector.Name != "Button" || selector.Type != txcss.SelectorTypeType || selector.Combinator != txcss.CombinatorDescendent {
		t.Errorf("selector = %+v", selector)
	}
	if selector.Specificity != (txcsstypes.Specificity3{0, 1, 1}) {
		t.Errorf("specificity = %v, want [0 1 1]", selector.Specificity)
	}
	if selector.Advance != 1 || len(selector.PseudoClasses) != 1 {
		t.Errorf("advance/pseudo = %d/%v", selector.Advance, selector.PseudoClasses)
	}
	if rule.SelectorSet[0].Specificity != (txcsstypes.Specificity3{0, 1, 1}) {
		t.Errorf("set specificity = %v", rule.SelectorSet[0].Specificity)
	}
	if _, ok := rule.SelectorNames["Button"]; !ok || len(rule.SelectorNames) != 1 {
		t.Errorf("selector names = %v", rule.SelectorNames)
	}
	if _, ok := rule.PseudoClasses["hover"]; !ok || len(rule.PseudoClasses) != 1 {
		t.Errorf("pseudo classes = %v", rule.PseudoClasses)
	}
	if rule.Selectors() != "Button:hover" {
		t.Errorf("selectors = %q", rule.Selectors())
	}

	// Nested "&:hover" merges its pseudo-class into the parent selector.
	rules, err = txcss.Parse("", "A { &:hover { color: red; } }", txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 2 {
		t.Fatalf("got %d rules, want 2", len(rules))
	}
	if rules[0].CSS() != "A {\n\n}" {
		t.Errorf("empty rule css = %q", rules[0].CSS())
	}
	nested := rules[1]
	if nested.Selectors() != "A:hover" || len(nested.SelectorSet) != 1 {
		t.Fatalf("nested selectors = %q", nested.Selectors())
	}
	merged := nested.SelectorSet[0].Selectors[0]
	if merged.Name != "A" || merged.Type != txcss.SelectorTypeType || merged.Combinator != txcss.CombinatorDescendent {
		t.Errorf("merged selector = %+v", merged)
	}
	if merged.Specificity != (txcsstypes.Specificity3{0, 1, 1}) || nested.SelectorSet[0].Specificity != (txcsstypes.Specificity3{0, 1, 1}) {
		t.Errorf("merged specificity = %v / %v", merged.Specificity, nested.SelectorSet[0].Specificity)
	}
	if _, ok := merged.PseudoClasses["hover"]; !ok || len(merged.PseudoClasses) != 1 {
		t.Errorf("merged pseudo = %v", merged.PseudoClasses)
	}
	if _, ok := nested.SelectorNames["A"]; !ok {
		t.Errorf("nested selector names = %v", nested.SelectorNames)
	}

	// Combining "&" that itself has a pseudo-class with a parent that has one.
	rules, err = txcss.Parse("", ".a:hover { &:focus { } }", txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 2 || rules[1].Selectors() != ".a:focus:hover" {
		t.Fatalf("nested pseudo merge: %v", cssTestRuleSetSummaryList(rules))
	}
	merged = rules[1].SelectorSet[0].Selectors[0]
	if merged.Specificity != (txcsstypes.Specificity3{0, 3, 0}) {
		t.Errorf("merged specificity = %v, want [0 3 0]", merged.Specificity)
	}
	if _, ok := merged.PseudoClasses["hover"]; !ok {
		t.Errorf("missing hover pseudo-class: %v", merged.PseudoClasses)
	}
	if _, ok := merged.PseudoClasses["focus"]; !ok {
		t.Errorf("missing focus pseudo-class: %v", merged.PseudoClasses)
	}
	if rules[1].SelectorSet[0].Specificity != (txcsstypes.Specificity3{0, 3, 0}) {
		t.Errorf("set specificity = %v, want [0 3 0]", rules[1].SelectorSet[0].Specificity)
	}

	// Advance values in compound selectors.
	rules, err = txcss.Parse("", "#id.x:hover { color: red; }", txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	selectors := rules[0].SelectorSet[0].Selectors
	if len(selectors) != 2 {
		t.Fatalf("got %d selectors, want 2", len(selectors))
	}
	if selectors[0].Name != "id" || selectors[0].Type != txcss.SelectorTypeID || selectors[0].Combinator != txcss.CombinatorDescendent || selectors[0].Advance != 0 || selectors[0].Specificity != (txcsstypes.Specificity3{1, 0, 0}) {
		t.Errorf("first selector = %+v", selectors[0])
	}
	if selectors[1].Name != "x" || selectors[1].Type != txcss.SelectorTypeClass || selectors[1].Combinator != txcss.CombinatorSame || selectors[1].Advance != 1 || selectors[1].Specificity != (txcsstypes.Specificity3{0, 2, 0}) {
		t.Errorf("second selector = %+v", selectors[1])
	}
	if rules[0].SelectorSet[0].Specificity != (txcsstypes.Specificity3{1, 2, 0}) {
		t.Errorf("set specificity = %v", rules[0].SelectorSet[0].Specificity)
	}
	if rules[0].Selectors() != "#id.x:hover" {
		t.Errorf("selectors = %q", rules[0].Selectors())
	}

	// Multiple comma separated selectors produce multiple selector sets.
	rules, err = txcss.Parse("", ".a:hover, .b > .c { }", txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 || len(rules[0].SelectorSet) != 2 {
		t.Fatalf("expected one rule with two selector sets, got %v", rules)
	}
	if rules[0].Selectors() != ".a:hover, .b > .c" {
		t.Errorf("selectors = %q", rules[0].Selectors())
	}
	if _, ok := rules[0].SelectorNames[".a"]; !ok {
		t.Errorf("selector names = %v", rules[0].SelectorNames)
	}
	if _, ok := rules[0].SelectorNames[".c"]; !ok || len(rules[0].SelectorNames) != 2 {
		t.Errorf("selector names = %v", rules[0].SelectorNames)
	}
	child := rules[0].SelectorSet[1].Selectors
	if child[0].Name != "b" || child[1].Name != "c" || child[1].Combinator != txcss.CombinatorChild || child[0].Advance != 1 {
		t.Errorf("child selectors = %+v", child)
	}
	if rules[0].SelectorSet[1].CSS() != ".b > .c" {
		t.Errorf("child css = %q", rules[0].SelectorSet[1].CSS())
	}
}

func cssTestRuleSetSummaryList(rules []txcss.RuleSet) []string {
	out := make([]string, len(rules))
	for index, rule := range rules {
		out[index] = cssTestRuleSetSummary(rule)
	}
	return out
}

func TestParseScope(t *testing.T) {
	rules, err := txcss.Parse("Button", ".a { } Button { } Button.x { }", txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 3 {
		t.Fatalf("got %d rules, want 3", len(rules))
	}
	if rules[0].Selectors() != "Button .a" {
		t.Errorf("scoped rule selectors = %q", rules[0].Selectors())
	}
	// The prepended scope selector has TYPE selector specificity (0, 0, 0), as
	// in Python (SELECTOR_MAP has no "Button" key, so the default is used).
	scopeSelector := rules[0].SelectorSet[0].Selectors[0]
	if scopeSelector.Name != "Button" || scopeSelector.Type != txcss.SelectorTypeType ||
		scopeSelector.Combinator != txcss.CombinatorDescendent || scopeSelector.Specificity != (txcsstypes.Specificity3{}) {
		t.Errorf("scope selector = %+v", scopeSelector)
	}
	if rules[0].SelectorSet[0].Specificity != (txcsstypes.Specificity3{0, 1, 0}) {
		t.Errorf("scoped spec = %v", rules[0].SelectorSet[0].Specificity)
	}
	// An unscoped first selector matching the scope is not duplicated.
	if rules[1].Selectors() != "Button" {
		t.Errorf("scope match selectors = %q", rules[1].Selectors())
	}
	if rules[1].SelectorSet[0].Specificity != (txcsstypes.Specificity3{0, 0, 1}) {
		t.Errorf("scope match spec = %v", rules[1].SelectorSet[0].Specificity)
	}
	// "Button.x" already starts with the scope name: no prepend.
	if rules[2].Selectors() != "Button.x" {
		t.Errorf("Button.x selectors = %q", rules[2].Selectors())
	}
}

func TestParseOptions(t *testing.T) {
	// tie_breaker propagates, and nested rules add it again (as upstream does).
	rules, err := txcss.Parse("", ".a { .b { } }", txcsstypes.CSSLocation{}, txcss.WithTieBreaker(7))
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 2 || rules[0].TieBreaker != 7 || rules[1].TieBreaker != 14 {
		t.Errorf("tie breakers = %d, %d; want 7, 14", rules[0].TieBreaker, rules[1].TieBreaker)
	}

	// is_default_rules propagates to nested rules.
	rules, err = txcss.Parse("", ".a { .b { } }", txcsstypes.CSSLocation{}, txcss.WithIsDefaultRules(true))
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 2 || !rules[0].IsDefaultRules || !rules[1].IsDefaultRules {
		t.Errorf("default flags = %v, %v", rules[0].IsDefaultRules, rules[1].IsDefaultRules)
	}

	// variable_tokens are substituted.
	variables, err := txcsstokenizer.TokenizeValues(map[string]string{"primary": "red"})
	if err != nil {
		t.Fatal(err)
	}
	rules, err = txcss.Parse("", ".a { color: $primary; }", txcsstypes.CSSLocation{}, txcss.WithVariableTokens(variables))
	if err != nil {
		t.Errorf("WithVariableTokens parse error: %v", err)
	}
	if len(rules) != 1 {
		t.Errorf("got %d rules, want 1", len(rules))
	}

	// The `variables` kwarg is tokenized (and may raise) but is NOT used for
	// substitution, mirroring an upstream quirk in parse.py.
	_, err = txcss.Parse("", ".a { color: $primary; }", txcsstypes.CSSLocation{}, txcss.WithVariables(map[string]string{"primary": "red"}))
	if err == nil {
		t.Fatal("expected UnresolvedVariableError: upstream parse ignores the variables kwarg")
	}
	var unresolved *txcsserrors.UnresolvedVariableError
	if !errors.As(err, &unresolved) {
		t.Errorf("error is %T, want *UnresolvedVariableError", err)
	}
	_, err = txcss.Parse("", ".a { color: red; }", txcsstypes.CSSLocation{}, txcss.WithVariables(map[string]string{"bad": "(("}))
	if err == nil || !txcsstokenizer.IsTokenError(err) {
		t.Errorf("invalid variables should raise TokenError, got %v", err)
	}
	// Even with valid variable_tokens, invalid `variables` still raises.
	_, err = txcss.Parse("", ".a { color: $primary; }", txcsstypes.CSSLocation{},
		txcss.WithVariables(map[string]string{"bad": "(("}), txcss.WithVariableTokens(variables))
	if err == nil || !txcsstokenizer.IsTokenError(err) {
		t.Errorf("invalid variables with variable_tokens should raise TokenError, got %v", err)
	}

	// Variable aliasing across Parse: the caller's variable token list is
	// mutated when the stylesheet redefines a variable (upstream behaviour).
	variables, err = txcsstokenizer.TokenizeValues(map[string]string{"a": "red"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = txcss.Parse("", "$a: blue; .x { color: $a; }", txcsstypes.CSSLocation{}, txcss.WithVariableTokens(variables))
	if err != nil {
		t.Fatal(err)
	}
	if got := cssTestTokenSummaries(variables["a"]); !reflect.DeepEqual(got, []string{"token|red|0,0", "token|blue|0,4"}) {
		t.Errorf("variables[a] after Parse = %v", got)
	}
}

// ---------------------------------------------------------------------------
// Declaration builder integration
// ---------------------------------------------------------------------------

// cssTestRecordingBuilder records every declaration passed to it and can fail
// selected declarations.
type cssTestRecordingBuilder struct {
	styles       txcss.Styles
	declarations []txcss.Declaration
	failOn       map[string]bool
}

func (b *cssTestRecordingBuilder) AddDeclaration(declaration txcss.Declaration) *txcsserrors.DeclarationError {
	b.declarations = append(b.declarations, declaration)
	if b.failOn[declaration.Name] {
		message := "invalid " + declaration.Name
		if len(declaration.Tokens) > 0 {
			message += ": " + declaration.Tokens[0].Value
		}
		return txcsserrors.NewDeclarationError(declaration.Name, declaration.Token, message)
	}
	return nil
}

func (b *cssTestRecordingBuilder) Styles() *txcss.Styles { return &b.styles }

// cssTestHelpBuilder rejects every named declaration with a non-string
// message (standing in for a HelpText renderable).
type cssTestHelpBuilder struct {
	styles  txcss.Styles
	message any
}

func (b *cssTestHelpBuilder) AddDeclaration(declaration txcss.Declaration) *txcsserrors.DeclarationError {
	if declaration.Name == "" {
		return nil
	}
	return txcsserrors.NewDeclarationError(declaration.Name, declaration.Token, b.message)
}

func (b *cssTestHelpBuilder) Styles() *txcss.Styles { return &b.styles }

func TestParseUsesDeclarationBuilder(t *testing.T) {
	builder := &cssTestRecordingBuilder{failOn: map[string]bool{"bad": true}}
	_, err := txcss.Parse("", ".a { color: red; bad: thing; }", txcsstypes.CSSLocation{Path: "f.tcss"},
		txcss.WithDeclarationBuilder(func() txcss.DeclarationBuilder { return builder }))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	if len(builder.declarations) != 3 {
		t.Fatalf("got %d declarations, want 3: %+v", len(builder.declarations), builder.declarations)
	}
	// The first (empty) declaration is added when the first declaration name is
	// seen; its token is the declaration_set_start token.
	first := builder.declarations[0]
	if first.Name != "" || first.Token.Name != "declaration_set_start" || first.Token.Location != [2]int{0, 3} || len(first.Tokens) != 0 {
		t.Errorf("first declaration = %+v", first)
	}
	second := builder.declarations[1]
	if second.Name != "color" || second.Token.Name != "declaration_name" || second.Token.Location != [2]int{0, 5} {
		t.Errorf("second declaration = %+v", second)
	}
	if got := cssTestTokenSummaries(second.Tokens); !reflect.DeepEqual(got, []string{"token|red|0,12"}) {
		t.Errorf("color declaration tokens = %v", got)
	}
	third := builder.declarations[2]
	if third.Name != "bad" || third.Token.Location != [2]int{0, 17} {
		t.Errorf("third declaration = %+v", third)
	}
	if got := cssTestTokenSummaries(third.Tokens); !reflect.DeepEqual(got, []string{"token|thing|0,22"}) {
		t.Errorf("bad declaration tokens = %v", got)
	}
}

func TestParseRuleSetErrors(t *testing.T) {
	builder := &cssTestRecordingBuilder{failOn: map[string]bool{"bad": true}}
	rules, err := txcss.Parse("", ".a { color: red; bad: thing; }", txcsstypes.CSSLocation{},
		txcss.WithDeclarationBuilder(func() txcss.DeclarationBuilder { return builder }))
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 {
		t.Fatalf("got %d rules, want 1", len(rules))
	}
	if len(rules[0].Errors) != 1 {
		t.Fatalf("got %d errors, want 1: %+v", len(rules[0].Errors), rules[0].Errors)
	}
	ruleError := rules[0].Errors[0]
	if ruleError.Token.Name != "declaration_name" || ruleError.Token.Value != "bad:" || ruleError.Token.Location != [2]int{0, 17} {
		t.Errorf("error token = %+v", ruleError.Token)
	}
	if ruleError.Message != "invalid bad: thing" {
		t.Errorf("error message = %v", ruleError.Message)
	}
	if rules[0].Styles != builder.Styles() {
		t.Errorf("rule styles should come from the declaration builder")
	}

	// A message that is not a string (e.g. a help text renderable) is
	// preserved verbatim in the rule error.
	helperType := struct{ text string }{text: "helpful"}
	rules, err = txcss.Parse("", ".a { bad: thing; }", txcsstypes.CSSLocation{},
		txcss.WithDeclarationBuilder(func() txcss.DeclarationBuilder { return &cssTestHelpBuilder{message: helperType} }))
	if err != nil {
		t.Fatal(err)
	}
	if len(rules[0].Errors) != 1 || rules[0].Errors[0].Message != helperType {
		t.Errorf("non-string error message not preserved: %+v", rules[0].Errors)
	}

	// Multiple errors in one rule are recorded in order.
	builder = &cssTestRecordingBuilder{failOn: map[string]bool{"bad": true, "worse": true}}
	rules, err = txcss.Parse("", ".a { bad: 1; worse: 2; }", txcsstypes.CSSLocation{},
		txcss.WithDeclarationBuilder(func() txcss.DeclarationBuilder { return builder }))
	if err != nil {
		t.Fatal(err)
	}
	if len(rules[0].Errors) != 2 {
		t.Fatalf("got %d errors, want 2", len(rules[0].Errors))
	}
	if rules[0].Errors[0].Message != "invalid bad: 1" || rules[0].Errors[1].Message != "invalid worse: 2" {
		t.Errorf("error messages = %v, %v", rules[0].Errors[0].Message, rules[0].Errors[1].Message)
	}
}

func TestParseNestedErrors(t *testing.T) {
	// The nested rule set gets its own error, and both rule sets share the
	// styles object of their own parse.
	makeBuilder := func() txcss.DeclarationBuilder {
		return &cssTestRecordingBuilder{failOn: map[string]bool{"bad": true}}
	}
	rules, err := txcss.Parse("", "A { bad: x; .b { bad: y; } }", txcsstypes.CSSLocation{},
		txcss.WithDeclarationBuilder(makeBuilder))
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 2 {
		t.Fatalf("got %d rules, want 2", len(rules))
	}
	if len(rules[0].Errors) != 1 || rules[0].Errors[0].Message != "invalid bad: x" {
		t.Errorf("outer errors = %+v", rules[0].Errors)
	}
	if len(rules[1].Errors) != 1 || rules[1].Errors[0].Message != "invalid bad: y" {
		t.Errorf("nested errors = %+v", rules[1].Errors)
	}
	// Nested rule sets reuse the styles object built by the recursive parse
	// (as in Python, where the nested RuleSet reuses rule_set.styles): several
	// nested rule sets produced from the same recursive parse share it.
	rules, err = txcss.Parse("", "A, B { .c { } }", txcsstypes.CSSLocation{}, txcss.WithDeclarationBuilder(makeBuilder))
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 3 {
		t.Fatalf("got %d rules, want 3", len(rules))
	}
	if rules[1].Selectors() != "A .c" || rules[2].Selectors() != "B .c" {
		t.Errorf("nested selectors = %q, %q", rules[1].Selectors(), rules[2].Selectors())
	}
	if rules[1].Styles != rules[2].Styles {
		t.Errorf("nested rules from the same recursive parse should share styles")
	}
}

func TestParseDeclarations(t *testing.T) {
	// Successful parse: declarations are passed to the builder in order and the
	// builder's styles object is returned.
	builder := &cssTestRecordingBuilder{}
	cssTestSwapBuilder(t, func() txcss.DeclarationBuilder { return builder })
	styles, err := txcss.ParseDeclarations("color: red; text: blue;", txcsstypes.CSSLocation{Path: "f.tcss"})
	if err != nil {
		t.Fatalf("ParseDeclarations error: %v", err)
	}
	if styles != builder.Styles() {
		t.Errorf("ParseDeclarations should return the builder styles")
	}
	if len(builder.declarations) != 2 {
		t.Fatalf("got %d declarations, want 2", len(builder.declarations))
	}
	if builder.declarations[0].Name != "color" || builder.declarations[1].Name != "text" {
		t.Errorf("declaration names = %q, %q", builder.declarations[0].Name, builder.declarations[1].Name)
	}
	if got := cssTestTokenSummaries(builder.declarations[0].Tokens); !reflect.DeepEqual(got, []string{"token|red|0,7"}) {
		t.Errorf("color tokens = %v", got)
	}
	if got := cssTestTokenSummaries(builder.declarations[1].Tokens); !reflect.DeepEqual(got, []string{"token|blue|0,18"}) {
		t.Errorf("text tokens = %v", got)
	}

	// A closing brace stops declaration parsing; the pending declaration is
	// still added afterwards.
	builder = &cssTestRecordingBuilder{}
	cssTestSwapBuilder(t, func() txcss.DeclarationBuilder { return builder })
	if _, parseErr := txcss.ParseDeclarations("color: red; } text: blue", txcsstypes.CSSLocation{}); parseErr != nil {
		t.Fatal(parseErr)
	}
	if len(builder.declarations) != 1 || builder.declarations[0].Name != "color" {
		t.Errorf("declarations before closing brace = %+v", builder.declarations)
	}

	// Whitespace, comments, semicolons and eof are ignored.
	builder = &cssTestRecordingBuilder{}
	cssTestSwapBuilder(t, func() txcss.DeclarationBuilder { return builder })
	if _, parseErr := txcss.ParseDeclarations("  color: red; # comment\n text: blue;  ", txcsstypes.CSSLocation{}); parseErr != nil {
		t.Fatal(parseErr)
	}
	if len(builder.declarations) != 2 {
		t.Errorf("got %d declarations, want 2: %+v", len(builder.declarations), builder.declarations)
	}

	// An empty declaration string adds nothing.
	builder = &cssTestRecordingBuilder{}
	cssTestSwapBuilder(t, func() txcss.DeclarationBuilder { return builder })
	if _, parseErr := txcss.ParseDeclarations("   ", txcsstypes.CSSLocation{}); parseErr != nil {
		t.Fatal(parseErr)
	}
	if len(builder.declarations) != 0 {
		t.Errorf("expected no declarations, got %+v", builder.declarations)
	}

	// Builder errors are returned (declarations after the error are not processed).
	builder = &cssTestRecordingBuilder{failOn: map[string]bool{"bad": true}}
	cssTestSwapBuilder(t, func() txcss.DeclarationBuilder { return builder })
	_, err = txcss.ParseDeclarations("color: red; bad: x; text: blue", txcsstypes.CSSLocation{})
	if err == nil {
		t.Fatal("expected error")
	}
	var declarationErr *txcsserrors.DeclarationError
	if !errors.As(err, &declarationErr) {
		t.Fatalf("error is %T, want *DeclarationError", err)
	}
	if declarationErr.Name != "bad" || declarationErr.Error() != "invalid bad: x" {
		t.Errorf("declaration error = %+v", declarationErr)
	}
	if len(builder.declarations) != 2 {
		t.Errorf("expected processing to stop at the bad declaration, got %d declarations", len(builder.declarations))
	}

	// Tokenizer errors propagate.
	_, err = txcss.ParseDeclarations("color red;", txcsstypes.CSSLocation{})
	if err == nil || !txcsstokenizer.IsTokenError(err) {
		t.Errorf("expected TokenError, got %v", err)
	}
}

func TestRegisterDeclarationBuilder(t *testing.T) {
	txcss.DeclarationBuilderMu.Lock()
	previous := txcss.DeclarationBuilderFactory
	txcss.DeclarationBuilderMu.Unlock()
	t.Cleanup(func() {
		txcss.DeclarationBuilderMu.Lock()
		txcss.DeclarationBuilderFactory = previous
		txcss.DeclarationBuilderMu.Unlock()
	})

	factory := func() txcss.DeclarationBuilder { return &cssTestRecordingBuilder{} }
	txcss.RegisterDeclarationBuilder(factory)
	builder := txcss.NewDeclarationBuilder()
	if _, ok := builder.(*cssTestRecordingBuilder); !ok {
		t.Errorf("registered factory not used: %T", builder)
	}
	txcss.RegisterDeclarationBuilder(nil)
	defaultBuilder := txcss.NewDeclarationBuilder()
	if _, ok := defaultBuilder.(*txcss.PlaceholderDeclarationBuilder); !ok {
		t.Errorf("nil factory should restore the placeholder builder, got %T", defaultBuilder)
	}
	// The placeholder accepts everything and returns empty styles.
	if err := defaultBuilder.AddDeclaration(txcss.Declaration{Name: "whatever"}); err != nil {
		t.Errorf("placeholder builder returned error: %v", err)
	}
	if defaultBuilder.Styles() == nil {
		t.Errorf("placeholder builder Styles() is nil")
	}
	if len(defaultBuilder.Styles().CSSLines()) != 0 {
		t.Errorf("placeholder styles should have no CSS lines")
	}
}

func TestParseWithoutBuilderIgnoresDeclarationErrors(t *testing.T) {
	// With no registered builder, declarations are accepted and no errors are
	// recorded on the rule set.
	rules, err := txcss.Parse("", ".a { color: red; }", txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 || len(rules[0].Errors) != 0 {
		t.Errorf("unexpected rules: %+v", rules)
	}
	if rules[0].Styles == nil {
		t.Errorf("rule styles should not be nil")
	}
}

// ---------------------------------------------------------------------------
// Model tests
// ---------------------------------------------------------------------------

func TestEnumStrings(t *testing.T) {
	selectorTypeNames := map[txcss.SelectorType]string{
		txcss.SelectorTypeUniversal: "UNIVERSAL",
		txcss.SelectorTypeType:      "TYPE",
		txcss.SelectorTypeClass:     "CLASS",
		txcss.SelectorTypeID:        "ID",
		txcss.SelectorTypeNested:    "NESTED",
		txcss.SelectorType(99):      "SelectorType(99)",
	}
	for value, want := range selectorTypeNames {
		if got := value.String(); got != want {
			t.Errorf("SelectorType(%d).String() = %q, want %q", int(value), got, want)
		}
	}
	combinatorNames := map[txcss.CombinatorType]string{
		txcss.CombinatorSame:       "SAME",
		txcss.CombinatorDescendent: "DESCENDENT",
		txcss.CombinatorChild:      "CHILD",
		txcss.CombinatorType(99):   "CombinatorType(99)",
	}
	for value, want := range combinatorNames {
		if got := value.String(); got != want {
			t.Errorf("CombinatorType(%d).String() = %q, want %q", int(value), got, want)
		}
	}
}

func TestSelectorCSS(t *testing.T) {
	cases := []struct {
		selector txcss.Selector
		want     string
	}{
		{txcss.Selector{Name: "foo", Type: txcss.SelectorTypeType}, "foo"},
		{txcss.Selector{Name: "foo", Type: txcss.SelectorTypeType, PseudoClasses: map[string]struct{}{"hover": {}}}, "foo:hover"},
		{txcss.Selector{Name: "foo", Type: txcss.SelectorTypeClass}, ".foo"},
		{txcss.Selector{Name: "foo", Type: txcss.SelectorTypeClass, PseudoClasses: map[string]struct{}{"hover": {}, "focus": {}}}, ".foo:focus:hover"},
		{txcss.Selector{Name: "foo", Type: txcss.SelectorTypeID, PseudoClasses: map[string]struct{}{"odd": {}}}, "#foo:odd"},
		{txcss.Selector{Name: "*", Type: txcss.SelectorTypeUniversal}, "*"},
		{txcss.Selector{Name: "*", Type: txcss.SelectorTypeUniversal, PseudoClasses: map[string]struct{}{"hover": {}}}, "*"},
		// The NESTED selector falls into the else branch in Python too.
		{txcss.Selector{Name: "&", Type: txcss.SelectorTypeNested}, "#&"},
	}
	for _, testCase := range cases {
		if got := testCase.selector.CSS(); got != testCase.want {
			t.Errorf("Selector%+v.CSS() = %q, want %q", testCase.selector, got, testCase.want)
		}
	}
}

func TestNewSelectorDefaultsAndOptions(t *testing.T) {
	selector := txcss.NewSelector("Button")
	if selector.Name != "Button" || selector.Combinator != txcss.CombinatorDescendent ||
		selector.Type != txcss.SelectorTypeType || selector.Advance != 1 ||
		selector.Specificity != (txcsstypes.Specificity3{}) || len(selector.PseudoClasses) != 0 {
		t.Errorf("default selector = %+v", selector)
	}
	pseudo := map[string]struct{}{"hover": {}}
	optioned := txcss.NewSelector("foo",
		txcss.WithCombinator(txcss.CombinatorChild),
		txcss.WithSelectorType(txcss.SelectorTypeClass),
		txcss.WithPseudoClasses(pseudo),
		txcss.WithSpecificity(txcsstypes.Specificity3{1, 2, 3}),
		txcss.WithAdvance(0),
	)
	if optioned.Combinator != txcss.CombinatorChild || optioned.Type != txcss.SelectorTypeClass ||
		optioned.Specificity != (txcsstypes.Specificity3{1, 2, 3}) || optioned.Advance != 0 {
		t.Errorf("optioned selector = %+v", optioned)
	}
	if _, ok := optioned.PseudoClasses["hover"]; !ok {
		t.Errorf("optioned pseudo classes = %v", optioned.PseudoClasses)
	}
	// WithPseudoClasses copies the map.
	pseudo["focus"] = struct{}{}
	if _, ok := optioned.PseudoClasses["focus"]; ok {
		t.Errorf("WithPseudoClasses should copy the set")
	}
}

func TestSelectorAddPseudoClass(t *testing.T) {
	selector := txcss.NewSelector("A", txcss.WithSpecificity(txcsstypes.Specificity3{1, 0, 2}))
	selector.AddPseudoClass("hover")
	// Like Python, every call increments the specificity, even for a
	// pseudo-class that is already present.
	selector.AddPseudoClass("hover")
	if selector.Specificity != (txcsstypes.Specificity3{1, 2, 2}) {
		t.Errorf("specificity after two pseudo-class calls = %v, want [1 2 2]", selector.Specificity)
	}
	selector.AddPseudoClass("focus")
	if selector.Specificity != (txcsstypes.Specificity3{1, 3, 2}) {
		t.Errorf("specificity after three pseudo-class calls = %v, want [1 3 2]", selector.Specificity)
	}
	if len(selector.PseudoClasses) != 2 {
		t.Errorf("pseudo classes = %v", selector.PseudoClasses)
	}
	// AddPseudoClass initialises a nil set.
	zero := txcss.Selector{Name: "x", Type: txcss.SelectorTypeType}
	zero.AddPseudoClass("hover")
	if len(zero.PseudoClasses) != 1 {
		t.Errorf("pseudo classes = %v", zero.PseudoClasses)
	}
}

// cssTestNode is a minimal SelectorNode implementation for Selector.Check tests.
type cssTestNode struct {
	id      string
	classes map[string]struct{}
	types   map[string]struct{}
	pseudo  map[string]struct{}
}

func (n *cssTestNode) HasClass(classNames ...string) bool {
	for _, name := range classNames {
		if _, ok := n.classes[name]; !ok {
			return false
		}
	}
	return true
}

func (n *cssTestNode) HasCSSTypeName(name string) bool {
	_, ok := n.types[name]
	return ok
}

func (n *cssTestNode) CSSNodeID() string { return n.id }

func (n *cssTestNode) HasPseudoClasses(pseudoClasses map[string]struct{}) bool {
	for name := range pseudoClasses {
		if _, ok := n.pseudo[name]; !ok {
			return false
		}
	}
	return true
}

func TestSelectorCheck(t *testing.T) {
	set := func(names ...string) map[string]struct{} {
		result := make(map[string]struct{}, len(names))
		for _, name := range names {
			result[name] = struct{}{}
		}
		return result
	}
	node := &cssTestNode{
		id:      "main",
		classes: set("active", "primary"),
		types:   set("Button", "Widget"),
		pseudo:  set("hover", "focus"),
	}

	cases := []struct {
		selector txcss.Selector
		want     bool
	}{
		{txcss.Selector{Name: "*", Type: txcss.SelectorTypeUniversal}, true},
		{txcss.Selector{Name: "&", Type: txcss.SelectorTypeNested}, true},
		{txcss.Selector{Name: "Button", Type: txcss.SelectorTypeType}, true},
		{txcss.Selector{Name: "Label", Type: txcss.SelectorTypeType}, false},
		{txcss.Selector{Name: "active", Type: txcss.SelectorTypeClass}, true},
		{txcss.Selector{Name: "missing", Type: txcss.SelectorTypeClass}, false},
		{txcss.Selector{Name: "main", Type: txcss.SelectorTypeID}, true},
		{txcss.Selector{Name: "other", Type: txcss.SelectorTypeID}, false},
		{txcss.Selector{Name: "Button", Type: txcss.SelectorTypeType, PseudoClasses: set("hover")}, true},
		{txcss.Selector{Name: "Button", Type: txcss.SelectorTypeType, PseudoClasses: set("hover", "disabled")}, false},
		{txcss.Selector{Name: "missing", Type: txcss.SelectorTypeClass, PseudoClasses: set("hover")}, false},
		{txcss.Selector{Name: "Button", Type: txcss.SelectorType(99)}, false},
	}
	for _, testCase := range cases {
		if got := testCase.selector.Check(node); got != testCase.want {
			t.Errorf("Selector%+v.Check(node) = %v, want %v", testCase.selector, got, testCase.want)
		}
	}
	// The universal selector does not match system nodes.
	systemNode := &cssTestNode{classes: set("-textual-system"), types: set("Button")}
	if (txcss.Selector{Name: "*", Type: txcss.SelectorTypeUniversal}).Check(systemNode) {
		t.Errorf("universal selector should not match a -textual-system node")
	}
	if !(txcss.Selector{Name: "Button", Type: txcss.SelectorTypeType}).Check(systemNode) {
		t.Errorf("type selector should still match nodes with the -textual-system class")
	}
	// A nil node does not match.
	if (txcss.Selector{Name: "*", Type: txcss.SelectorTypeUniversal}).Check(nil) {
		t.Errorf("nil node should not match")
	}
}

func TestSelectorSetModel(t *testing.T) {
	// NewSelectorSet computes advances: a selector advances if the next one is
	// not SAME; the final selector keeps its advance.
	selectors := []txcss.Selector{
		{Name: "a", Combinator: txcss.CombinatorDescendent, Type: txcss.SelectorTypeClass, Specificity: txcsstypes.Specificity3{0, 1, 0}, Advance: 1},
		{Name: "b", Combinator: txcss.CombinatorChild, Type: txcss.SelectorTypeClass, Specificity: txcsstypes.Specificity3{0, 1, 0}, Advance: 1},
		{Name: "c", Combinator: txcss.CombinatorSame, Type: txcss.SelectorTypeID, Specificity: txcsstypes.Specificity3{1, 0, 0}, Advance: 1},
	}
	set := txcss.NewSelectorSet(selectors, txcsstypes.Specificity3{1, 2, 0})
	if set.Selectors[0].Advance != 1 || set.Selectors[1].Advance != 0 || set.Selectors[2].Advance != 1 {
		t.Errorf("advances = %d, %d, %d; want 1, 0, 1", set.Selectors[0].Advance, set.Selectors[1].Advance, set.Selectors[2].Advance)
	}
	// NewSelectorSet copies its input slice.
	if selectors[0].Advance != 1 || selectors[2].Advance != 1 {
		t.Errorf("NewSelectorSet must not mutate the caller's slice")
	}
	// The last selector's existing advance is preserved.
	lastAdvance := txcss.NewSelectorSet([]txcss.Selector{
		{Name: "x", Combinator: txcss.CombinatorDescendent, Type: txcss.SelectorTypeType, Advance: 1},
	}, txcsstypes.Specificity3{})
	if lastAdvance.Selectors[0].Advance != 1 {
		t.Errorf("single selector advance = %d", lastAdvance.Selectors[0].Advance)
	}
	keepZero := txcss.NewSelectorSet([]txcss.Selector{
		{Name: "x", Combinator: txcss.CombinatorDescendent, Type: txcss.SelectorTypeType, Advance: 0},
	}, txcsstypes.Specificity3{})
	if keepZero.Selectors[0].Advance != 0 {
		t.Errorf("last selector advance should be preserved, got %d", keepZero.Selectors[0].Advance)
	}
	if set.CSS() != ".a > .b#c" {
		t.Errorf("CSS() = %q", set.CSS())
	}

	// IsSimple.
	simple := txcss.NewSelectorSet([]txcss.Selector{
		{Name: "Button", Type: txcss.SelectorTypeType},
		{Name: "main", Type: txcss.SelectorTypeID},
	}, txcsstypes.Specificity3{})
	if !simple.IsSimple() {
		t.Errorf("type/id selector set should be simple")
	}
	withPseudo := txcss.NewSelectorSet([]txcss.Selector{
		{Name: "Button", Type: txcss.SelectorTypeType, PseudoClasses: map[string]struct{}{"hover": {}}},
	}, txcsstypes.Specificity3{})
	if withPseudo.IsSimple() {
		t.Errorf("pseudo-class selector should not be simple")
	}
	withClass := txcss.NewSelectorSet([]txcss.Selector{{Name: "x", Type: txcss.SelectorTypeClass}}, txcsstypes.Specificity3{})
	if withClass.IsSimple() {
		t.Errorf("class selector should not be simple")
	}
	empty := txcss.NewSelectorSet(nil, txcsstypes.Specificity3{})
	if !empty.IsSimple() {
		t.Errorf("empty selector set should be simple")
	}

	// TotalSpecificity.
	total := txcss.SelectorSet{Selectors: []txcss.Selector{
		{Specificity: txcsstypes.Specificity3{1, 0, 0}},
		{Specificity: txcsstypes.Specificity3{0, 2, 0}},
		{Specificity: txcsstypes.Specificity3{0, 0, 3}},
	}}
	result := total.TotalSpecificity()
	if result != &total {
		t.Errorf("TotalSpecificity should return its receiver")
	}
	if total.Specificity != (txcsstypes.Specificity3{1, 2, 3}) {
		t.Errorf("TotalSpecificity = %v, want [1 2 3]", total.Specificity)
	}

	// SelectorSetFromSelectors.
	sets := txcss.SelectorSetFromSelectors([][]txcss.Selector{
		{
			{Name: "a", Combinator: txcss.CombinatorDescendent, Type: txcss.SelectorTypeType, Specificity: txcsstypes.Specificity3{0, 0, 1}, Advance: 1},
			{Name: "b", Combinator: txcss.CombinatorSame, Type: txcss.SelectorTypeClass, Specificity: txcsstypes.Specificity3{0, 1, 0}, Advance: 1},
		},
		{
			{Name: "c", Combinator: txcss.CombinatorDescendent, Type: txcss.SelectorTypeID, Specificity: txcsstypes.Specificity3{1, 0, 0}, Advance: 1},
		},
	})
	if len(sets) != 2 {
		t.Fatalf("got %d selector sets, want 2", len(sets))
	}
	if sets[0].Specificity != (txcsstypes.Specificity3{0, 1, 1}) || sets[1].Specificity != (txcsstypes.Specificity3{1, 0, 0}) {
		t.Errorf("specificities = %v, %v", sets[0].Specificity, sets[1].Specificity)
	}
	if sets[0].Selectors[0].Advance != 0 || sets[0].CSS() != "a.b" {
		t.Errorf("first set = %+v / %q", sets[0].Selectors[0], sets[0].CSS())
	}
	if len(txcss.SelectorSetFromSelectors(nil)) != 0 {
		t.Errorf("empty input should produce no selector sets")
	}
}

func TestDeclarationModel(t *testing.T) {
	token := txcsstokenizer.Token{Name: "declaration_name", Value: "color:", Location: [2]int{0, 5}}
	declaration := txcss.NewDeclaration(token, "color")
	if declaration.Token != token || declaration.Name != "color" || declaration.Tokens != nil {
		t.Errorf("declaration = %+v", declaration)
	}
	value := txcsstokenizer.Token{Name: "token", Value: "red", Location: [2]int{0, 12}}
	declaration.Tokens = append(declaration.Tokens, value)
	if len(declaration.Tokens) != 1 || declaration.Tokens[0] != value {
		t.Errorf("declaration tokens = %v", declaration.Tokens)
	}
}

func TestRuleSetModel(t *testing.T) {
	// Defaults.
	rule := txcss.NewRuleSet(nil, nil, nil, false, 0)
	if rule.Styles == nil || rule.SelectorNames == nil || rule.PseudoClasses == nil {
		t.Errorf("NewRuleSet should initialise Styles and sets")
	}
	if rule.CSS() != " {\n\n}" || rule.Selectors() != "" {
		t.Errorf("empty rule css = %q, selectors = %q", rule.CSS(), rule.Selectors())
	}
	if txcss.NewRuleSet(nil, &txcss.Styles{}, nil, true, 3).IsDefaultRules != true || rule.TieBreaker != 0 {
		t.Errorf("unexpected rule flags")
	}
	if txcss.NewRuleSet(nil, nil, nil, false, 3).TieBreaker != 3 {
		t.Errorf("tie breaker not stored")
	}

	// Zero value RuleSet works too (nil Styles treated as no CSS lines).
	var zero txcss.RuleSet
	if zero.CSS() != " {\n\n}" {
		t.Errorf("zero rule css = %q", zero.CSS())
	}

	// ruleSetCSSText formats declarations with four space indentation.
	if got := txcss.RuleSetCSSText("A", []string{"color: red;", "background: blue;"}); got != "A {\n    color: red;\n    background: blue;\n}" {
		t.Errorf("ruleSetCSSText = %q", got)
	}
	if got := txcss.RuleSetCSSText("A", nil); got != "A {\n\n}" {
		t.Errorf("ruleSetCSSText(nil) = %q", got)
	}
	if got := txcss.RuleSetCSSText("", []string{"color: red;"}); got != " {\n    color: red;\n}" {
		t.Errorf("ruleSetCSSText empty selector = %q", got)
	}

	// RuleSet.CSS() uses the style lines reported by Styles; exercise the
	// formatting through the shared helper and confirm CSS() composes them.
	withLines := &txcss.RuleSet{SelectorSet: txcss.SelectorSetFromSelectors([][]txcss.Selector{{{Name: "A", Type: txcss.SelectorTypeType, Specificity: txcsstypes.Specificity3{0, 0, 1}, Advance: 1}}})}
	if got := txcss.RuleSetCSSText(withLines.Selectors(), []string{"color: #FF0000;"}); got != "A {\n    color: #FF0000;\n}" {
		t.Errorf("formatted css = %q", got)
	}

	// Selectors joins selector sets with ", ".
	multi := &txcss.RuleSet{SelectorSet: []txcss.SelectorSet{
		txcss.NewSelectorSet([]txcss.Selector{{Name: "a", Type: txcss.SelectorTypeClass}}, txcsstypes.Specificity3{0, 1, 0}),
		txcss.NewSelectorSet([]txcss.Selector{{Name: "B", Type: txcss.SelectorTypeType}}, txcsstypes.Specificity3{0, 0, 1}),
	}}
	if got := multi.Selectors(); got != ".a, B" {
		t.Errorf("Selectors() = %q, want \".a, B\"", got)
	}
}

func TestRuleSetPostParse(t *testing.T) {
	sets := []txcss.SelectorSet{
		txcss.NewSelectorSet([]txcss.Selector{
			{Name: "a", Type: txcss.SelectorTypeClass, PseudoClasses: map[string]struct{}{"hover": {}}, Advance: 1},
		}, txcsstypes.Specificity3{0, 2, 0}),
		txcss.NewSelectorSet([]txcss.Selector{
			{Name: "main", Type: txcss.SelectorTypeID, Advance: 1},
		}, txcsstypes.Specificity3{1, 0, 0}),
		txcss.NewSelectorSet([]txcss.Selector{
			{Name: "Button", Type: txcss.SelectorTypeType, PseudoClasses: map[string]struct{}{"focus": {}}, Advance: 1},
		}, txcsstypes.Specificity3{0, 1, 1}),
		txcss.NewSelectorSet([]txcss.Selector{
			{Name: "*", Type: txcss.SelectorTypeUniversal, Advance: 1},
		}, txcsstypes.Specificity3{}),
		txcss.NewSelectorSet([]txcss.Selector{
			{Name: "&", Type: txcss.SelectorTypeNested, Advance: 1},
		}, txcsstypes.Specificity3{}),
		// Empty selector sets have no names, and do not panic.
		txcss.NewSelectorSet(nil, txcsstypes.Specificity3{}),
	}
	rule := txcss.RuleSet{SelectorSet: sets}
	rule.PostParse()
	wantNames := map[string]struct{}{".a": {}, "#main": {}, "Button": {}, "*": {}}
	if !reflect.DeepEqual(rule.SelectorNames, wantNames) {
		t.Errorf("selector names = %v, want %v", rule.SelectorNames, wantNames)
	}
	wantPseudo := map[string]struct{}{"hover": {}, "focus": {}}
	if !reflect.DeepEqual(rule.PseudoClasses, wantPseudo) {
		t.Errorf("pseudo classes = %v, want %v", rule.PseudoClasses, wantPseudo)
	}

	// PostParse initialises nil maps.
	zero := txcss.RuleSet{SelectorSet: []txcss.SelectorSet{txcss.NewSelectorSet([]txcss.Selector{{Name: "x", Type: txcss.SelectorTypeClass}}, txcsstypes.Specificity3{})}}
	zero.PostParse()
	if _, ok := zero.SelectorNames[".x"]; !ok {
		t.Errorf("zero rule selector names = %v", zero.SelectorNames)
	}
	if len(zero.PseudoClasses) != 0 {
		t.Errorf("zero rule pseudo classes = %v", zero.PseudoClasses)
	}
}

// ---------------------------------------------------------------------------
// Misc helper tests
// ---------------------------------------------------------------------------

func TestFriendlyList(t *testing.T) {
	cases := []struct {
		words    []string
		joiner   string
		omit     []bool
		expected string
	}{
		{[]string{"foo", "bar", "baz"}, "or", nil, "'bar', 'baz', or 'foo'"},
		{[]string{"foo", "bar"}, "or", nil, "'bar' or 'foo'"},
		{[]string{"foo"}, "or", nil, "'foo'"},
		{[]string{"Foo", "bar", "foobar"}, "and", nil, "'bar', 'Foo', and 'foobar'"},
		{[]string{"foo", "", "bar"}, "or", nil, "'bar' or 'foo'"},
		{[]string{"foo", "", "bar"}, "or", []bool{false}, "'', 'bar', or 'foo'"},
		{nil, "or", nil, ""},
	}
	for _, testCase := range cases {
		if got := txcsstokenizer.CssFriendlyList(testCase.words, testCase.joiner, testCase.omit...); got != testCase.expected {
			t.Errorf("cssFriendlyList(%v, %q) = %q, want %q", testCase.words, testCase.joiner, got, testCase.expected)
		}
	}
}

func TestGetSuggestion(t *testing.T) {
	possible := []string{"ansi", "blur", "can-focus", "dark", "focus", "hover"}
	cases := map[string]string{
		"huver":  "hover",
		"canfoc": "can-focus",
		"zzzz":   "",
		"":       "",
	}
	for word, want := range cases {
		if got := txcsstokenizer.CssGetSuggestion(word, possible); got != want {
			t.Errorf("cssGetSuggestion(%q) = %q, want %q", word, got, want)
		}
	}
	if got := txcsstokenizer.CssGetSuggestion("anything", nil); got != "" {
		t.Errorf("cssGetSuggestion with no possibilities = %q", got)
	}
}

func TestSortedKeys(t *testing.T) {
	set := map[string]struct{}{"odd": {}, "even": {}, "focus-within": {}, "ansi": {}}
	got := txcsstokenizer.CssSortedKeys(set)
	want := []string{"ansi", "even", "focus-within", "odd"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("cssSortedKeys = %v, want %v", got, want)
	}
}

func TestCSSSplitLines(t *testing.T) {
	cases := map[string][]string{
		"a\nb\r\nc\rd\x0be\x0cf\x1cg\u0085h\u2028i\u2029": {"a\n", "b\r\n", "c\r", "d\x0b", "e\x0c", "f\x1c", "g\u0085", "h\u2028", "i\u2029"},
		"":           nil,
		"abc":        {"abc"},
		"\n":         {"\n"},
		"\r\n":       {"\r\n"},
		"a\rb\r\r\n": {"a\r", "b\r", "\r\n"},
	}
	for input, want := range cases {
		if got := txcsstokenizer.CssSplitLines(input); !reflect.DeepEqual(got, want) {
			t.Errorf("cssSplitLines(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestRuneIndexToByte(t *testing.T) {
	s := "aé中b" // 1 + 2 + 3 + 1 bytes, 4 runes
	byteOffsets := []int{0, 1, 3, 6, 7, 7, 7}
	for runeIndex, want := range byteOffsets {
		if got := txcsstokenizer.CssRuneIndexToByte(s, runeIndex); got != want {
			t.Errorf("cssRuneIndexToByte(%q, %d) = %d, want %d", s, runeIndex, got, want)
		}
	}
	if got := txcsstokenizer.CssRuneIndexToByte(s, -1); got != 0 {
		t.Errorf("negative index = %d, want 0", got)
	}
}

func TestCombineSelectors(t *testing.T) {
	// Non-nested combination appends the lists.
	first := []txcss.Selector{{Name: "a", Type: txcss.SelectorTypeClass}}
	second := []txcss.Selector{{Name: "B", Type: txcss.SelectorTypeType}}
	combined, err := txcss.CombineSelectors(first, second)
	if err != nil {
		t.Fatal(err)
	}
	if len(combined) != 2 || combined[0].Name != "a" || combined[1].Name != "B" {
		t.Errorf("combined = %+v", combined)
	}

	// Nested combination merges the "&" into the final selector of the first
	// list and appends the remaining selectors.
	first = []txcss.Selector{{Name: "a", Combinator: txcss.CombinatorDescendent, Type: txcss.SelectorTypeClass, PseudoClasses: map[string]struct{}{"hover": {}}, Specificity: txcsstypes.Specificity3{0, 2, 0}, Advance: 1}}
	second = []txcss.Selector{
		{Name: "&", Type: txcss.SelectorTypeNested, PseudoClasses: map[string]struct{}{"focus": {}}, Specificity: txcsstypes.Specificity3{0, 1, 0}, Advance: 1},
		{Name: "x", Type: txcss.SelectorTypeClass, Combinator: txcss.CombinatorSame, Specificity: txcsstypes.Specificity3{0, 1, 0}, Advance: 1},
	}
	combined, err = txcss.CombineSelectors(first, second)
	if err != nil {
		t.Fatal(err)
	}
	if len(combined) != 2 {
		t.Fatalf("combined length = %d, want 2", len(combined))
	}
	merged := combined[0]
	if merged.Name != "a" || merged.Type != txcss.SelectorTypeClass || merged.Combinator != txcss.CombinatorDescendent {
		t.Errorf("merged selector = %+v", merged)
	}
	if merged.Specificity != (txcsstypes.Specificity3{0, 3, 0}) {
		t.Errorf("merged specificity = %v, want [0 3 0]", merged.Specificity)
	}
	if _, ok := merged.PseudoClasses["hover"]; !ok {
		t.Errorf("merged pseudo classes = %v", merged.PseudoClasses)
	}
	if _, ok := merged.PseudoClasses["focus"]; !ok {
		t.Errorf("merged pseudo classes = %v", merged.PseudoClasses)
	}
	// The original selectors were not mutated.
	if len(first[0].PseudoClasses) != 1 {
		t.Errorf("original selector pseudo classes mutated: %v", first[0].PseudoClasses)
	}
	if combined[1].Name != "x" {
		t.Errorf("second combined selector = %+v", combined[1])
	}

	// A nested selector with an empty first list fails like Python's IndexError.
	if _, err := txcss.CombineSelectors(nil, second); !errors.Is(err, txcss.ErrListIndexOutOfRange) {
		t.Errorf("combine with empty first list error = %v", err)
	}
}

func TestCssErrorToken(t *testing.T) {
	token := txcsstokenizer.Token{Name: "declaration_name", Value: "bad:", Location: [2]int{0, 5}}
	if got := txcss.CssErrorToken(token); got != token {
		t.Errorf("cssErrorToken(value) = %+v", got)
	}
	if got := txcss.CssErrorToken(&token); got != token {
		t.Errorf("cssErrorToken(pointer) = %+v", got)
	}
	if got := txcss.CssErrorToken(nil); got != (txcsstokenizer.Token{}) {
		t.Errorf("cssErrorToken(nil) = %+v", got)
	}
	var nilToken *txcsstokenizer.Token
	if got := txcss.CssErrorToken(nilToken); got != (txcsstokenizer.Token{}) {
		t.Errorf("cssErrorToken(nil pointer) = %+v", got)
	}
	if got := txcss.CssErrorToken("nope"); got != (txcsstokenizer.Token{}) {
		t.Errorf("cssErrorToken(string) = %+v", got)
	}
}

func TestCSSLocationModelString(t *testing.T) {
	location := txcsstypes.CSSLocation{Path: "foo.tcss", Variable: "Widget.CSS"}
	if got := location.String(); got != "('foo.tcss', 'Widget.CSS')" {
		t.Errorf("CSSLocation.String() = %q", got)
	}
}

// ---------------------------------------------------------------------------
// Golden data tables generated from the Python textual oracle
// ---------------------------------------------------------------------------

var cssTokenizeGolden = []struct {
	css  string
	want []string
}{
	{"$warning-text: black on red;", []string{"variable_name|$warning-text:|0,0", "whitespace| |0,14", "token|black|0,15", "whitespace| |0,20", "token|on|0,21", "whitespace| |0,23", "token|red|0,24", "variable_value_end|;|0,27"}},
	{"$x: 2vw\t4% 6s  red;", []string{"variable_name|$x:|0,0", "whitespace| |0,3", "scalar|2vw|0,4", "whitespace|\t|0,7", "scalar|4%|0,8", "whitespace| |0,10", "duration|6s|0,11", "whitespace|  |0,13", "token|red|0,15", "variable_value_end|;|0,18"}},
	{"$x: red; /* comment */", []string{"variable_name|$x:|0,0", "whitespace| |0,3", "token|red|0,4", "variable_value_end|;|0,7", "whitespace| |0,8"}},
	{"$x: re/* comment */d;", []string{"variable_name|$x:|0,0", "whitespace| |0,3", "token|re|0,4", "token|d|0,19", "variable_value_end|;|0,20"}},
	{"$x: 1\n$y: 2", []string{"variable_name|$x:|0,0", "whitespace| |0,3", "number|1|0,4", "variable_value_end|\n|0,5", "variable_name|$y:|1,0", "whitespace| |1,3", "number|2|1,4"}},
	{"$x:1; .thing{text:red;} $y:2;", []string{"variable_name|$x:|0,0", "number|1|0,3", "variable_value_end|;|0,4", "whitespace| |0,5", "selector_start_class|.thing|0,6", "declaration_set_start|{|0,12", "declaration_name|text:|0,13", "token|red|0,18", "declaration_end|;|0,21", "declaration_set_end|}|0,22", "whitespace| |0,23", "variable_name|$y:|0,24", "number|2|0,27", "variable_value_end|;|0,28"}},
	{".warn{text: $warning;}", []string{"selector_start_class|.warn|0,0", "declaration_set_start|{|0,5", "declaration_name|text:|0,6", "whitespace| |0,11", "variable_ref|$warning|0,12", "declaration_end|;|0,20", "declaration_set_end|}|0,21"}},
	{".card{padding: $pad-y $pad-x;}", []string{"selector_start_class|.card|0,0", "declaration_set_start|{|0,5", "declaration_name|padding:|0,6", "whitespace| |0,14", "variable_ref|$pad-y|0,15", "whitespace| |0,21", "variable_ref|$pad-x|0,22", "declaration_end|;|0,28", "declaration_set_end|}|0,29"}},
	{"$x: $y  $z\n", []string{"variable_name|$x:|0,0", "whitespace| |0,3", "variable_ref|$y|0,4", "whitespace|  |0,6", "variable_ref|$z|0,8", "variable_value_end|\n|0,10"}},
	{".foo{margin: 1\n1 0 0}", []string{"selector_start_class|.foo|0,0", "declaration_set_start|{|0,4", "declaration_name|margin:|0,5", "whitespace| |0,12", "number|1|0,13", "whitespace|\n|0,14", "number|1|1,0", "whitespace| |1,1", "number|0|1,2", "whitespace| |1,3", "number|0|1,4", "declaration_set_end|}|1,5"}},
	{"# Ignored\n#foo { # Ignored\n    color: red; # Also ignored\n} # Nada", []string{"whitespace|\n|0,9", "selector_start_id|#foo|1,0", "whitespace| |1,4", "declaration_set_start|{|1,5", "whitespace| |1,6", "whitespace|\n|1,16", "whitespace|    |2,0", "declaration_name|color:|2,4", "whitespace| |2,10", "token|red|2,11", "declaration_end|;|2,14", "whitespace| |2,15", "whitespace|\n|2,30", "declaration_set_end|}|3,0", "whitespace| |3,1"}},
	{"Button:hover { color: red; }", []string{"selector_start|Button|0,0", "pseudo_class|:hover|0,6", "whitespace| |0,12", "declaration_set_start|{|0,13", "whitespace| |0,14", "declaration_name|color:|0,15", "whitespace| |0,21", "token|red|0,22", "declaration_end|;|0,25", "whitespace| |0,26", "declaration_set_end|}|0,27"}},
	{"Button:focus-within { color: red; }", []string{"selector_start|Button|0,0", "pseudo_class|:focus-within|0,6", "whitespace| |0,19", "declaration_set_start|{|0,20", "whitespace| |0,21", "declaration_name|color:|0,22", "whitespace| |0,28", "token|red|0,29", "declaration_end|;|0,32", "whitespace| |0,33", "declaration_set_end|}|0,34"}},
	{".a { color: red; }", []string{"selector_start_class|.a|0,0", "whitespace| |0,2", "declaration_set_start|{|0,3", "whitespace| |0,4", "declaration_name|color:|0,5", "whitespace| |0,11", "token|red|0,12", "declaration_end|;|0,15", "whitespace| |0,16", "declaration_set_end|}|0,17"}},
	{".a { color: red }", []string{"selector_start_class|.a|0,0", "whitespace| |0,2", "declaration_set_start|{|0,3", "whitespace| |0,4", "declaration_name|color:|0,5", "whitespace| |0,11", "token|red|0,12", "whitespace| |0,15", "declaration_set_end|}|0,16"}},
	{"Screen { .a { color: red; } }", []string{"selector_start|Screen|0,0", "whitespace| |0,6", "declaration_set_start|{|0,7", "whitespace| |0,8", "selector_start_class|.a|0,9", "whitespace| |0,11", "declaration_set_start|{|0,12", "whitespace| |0,13", "declaration_name|color:|0,14", "whitespace| |0,20", "token|red|0,21", "declaration_end|;|0,24", "whitespace| |0,25", "declaration_set_end|}|0,26", "whitespace| |0,27", "declaration_set_end|}|0,28"}},
	{".a { &:hover { color: red; } }", []string{"selector_start_class|.a|0,0", "whitespace| |0,2", "declaration_set_start|{|0,3", "whitespace| |0,4", "nested|&|0,5", "pseudo_class|:hover|0,6", "whitespace| |0,12", "declaration_set_start|{|0,13", "whitespace| |0,14", "declaration_name|color:|0,15", "whitespace| |0,21", "token|red|0,22", "declaration_end|;|0,25", "whitespace| |0,26", "declaration_set_end|}|0,27", "whitespace| |0,28", "declaration_set_end|}|0,29"}},
	{".a { &.foo, &.bar { color: red; } }", []string{"selector_start_class|.a|0,0", "whitespace| |0,2", "declaration_set_start|{|0,3", "whitespace| |0,4", "nested|&|0,5", "selector_class|.foo|0,6", "new_selector|,|0,10", "whitespace| |0,11", "nested|&|0,12", "selector_class|.bar|0,13", "whitespace| |0,17", "declaration_set_start|{|0,18", "whitespace| |0,19", "declaration_name|color:|0,20", "whitespace| |0,26", "token|red|0,27", "declaration_end|;|0,30", "whitespace| |0,31", "declaration_set_end|}|0,32", "whitespace| |0,33", "declaration_set_end|}|0,34"}},
	{"Vertical { Button:light, Button:dark { background: red; } min-height: 3; #two, *:focus { background: green !important; } }", []string{"selector_start|Vertical|0,0", "whitespace| |0,8", "declaration_set_start|{|0,9", "whitespace| |0,10", "selector_start|Button|0,11", "pseudo_class|:light|0,17", "new_selector|,|0,23", "whitespace| |0,24", "selector|Button|0,25", "pseudo_class|:dark|0,31", "whitespace| |0,36", "declaration_set_start|{|0,37", "whitespace| |0,38", "declaration_name|background:|0,39", "whitespace| |0,50", "token|red|0,51", "declaration_end|;|0,54", "whitespace| |0,55", "declaration_set_end|}|0,56", "whitespace| |0,57", "declaration_name|min-height:|0,58", "whitespace| |0,69", "number|3|0,70", "declaration_end|;|0,71", "whitespace| |0,72", "selector_start_id|#two|0,73", "new_selector|,|0,77", "whitespace| |0,78", "selector_universal|*|0,79", "pseudo_class|:focus|0,80", "whitespace| |0,86", "declaration_set_start|{|0,87", "whitespace| |0,88", "declaration_name|background:|0,89", "whitespace| |0,100", "token|green|0,101", "whitespace| |0,106", "important|!important|0,107", "declaration_end|;|0,117", "whitespace| |0,118", "declaration_set_end|}|0,119", "whitespace| |0,120", "declaration_set_end|}|0,121"}},
	{"*{color:red;}", []string{"selector_start_universal|*|0,0", "declaration_set_start|{|0,1", "declaration_name|color:|0,2", "token|red|0,8", "declaration_end|;|0,11", "declaration_set_end|}|0,12"}},
	{"A > B { color: rgb(1, 2, 3); }", []string{"selector_start|A|0,0", "whitespace| |0,1", "combinator_child|>|0,2", "whitespace| |0,3", "selector|B|0,4", "whitespace| |0,5", "declaration_set_start|{|0,6", "whitespace| |0,7", "declaration_name|color:|0,8", "whitespace| |0,14", "color|rgb(1, 2, 3)|0,15", "declaration_end|;|0,27", "whitespace| |0,28", "declaration_set_end|}|0,29"}},
	{"A { color: rgba(1,2,3,0.5); background: hsl(120, 50%, 50%); border: hsla(1,2%,3%,0.4); }", []string{"selector_start|A|0,0", "whitespace| |0,1", "declaration_set_start|{|0,2", "whitespace| |0,3", "declaration_name|color:|0,4", "whitespace| |0,10", "color|rgba(1,2,3,0.5)|0,11", "declaration_end|;|0,26", "whitespace| |0,27", "declaration_name|background:|0,28", "whitespace| |0,39", "color|hsl(120, 50%, 50%)|0,40", "declaration_end|;|0,58", "whitespace| |0,59", "declaration_name|border:|0,60", "whitespace| |0,67", "color|hsla(1,2%,3%,0.4)|0,68", "declaration_end|;|0,85", "whitespace| |0,86", "declaration_set_end|}|0,87"}},
	{"A { color: #fff; background: #ffff; border-color: #ffffffff; }", []string{"selector_start|A|0,0", "whitespace| |0,1", "declaration_set_start|{|0,2", "whitespace| |0,3", "declaration_name|color:|0,4", "whitespace| |0,10", "color|#fff|0,11", "declaration_end|;|0,15", "whitespace| |0,16", "declaration_name|background:|0,17", "whitespace| |0,28", "color|#ffff|0,29", "declaration_end|;|0,34", "whitespace| |0,35", "declaration_name|border-color:|0,36", "whitespace| |0,49", "color|#ffffffff|0,50", "declaration_end|;|0,59", "whitespace| |0,60", "declaration_set_end|}|0,61"}},
	{"A { content: \"hello world\"; }", []string{"selector_start|A|0,0", "whitespace| |0,1", "declaration_set_start|{|0,2", "whitespace| |0,3", "declaration_name|content:|0,4", "whitespace| |0,12", "string|\"hello world\"|0,13", "declaration_end|;|0,26", "whitespace| |0,27", "declaration_set_end|}|0,28"}},
	{"A { foo: bar=1; }", []string{"selector_start|A|0,0", "whitespace| |0,1", "declaration_set_start|{|0,2", "whitespace| |0,3", "declaration_name|foo:|0,4", "whitespace| |0,8", "key_value|bar=1|0,9", "declaration_end|;|0,14", "whitespace| |0,15", "declaration_set_end|}|0,16"}},
	{"A { foo: !important; }", []string{"selector_start|A|0,0", "whitespace| |0,1", "declaration_set_start|{|0,2", "whitespace| |0,3", "declaration_name|foo:|0,4", "whitespace| |0,8", "important|!important|0,9", "declaration_end|;|0,19", "whitespace| |0,20", "declaration_set_end|}|0,21"}},
	{"/* multi\nline\ncomment */ A { color: red; }", []string{"whitespace| |2,10", "selector_start|A|2,11", "whitespace| |2,12", "declaration_set_start|{|2,13", "whitespace| |2,14", "declaration_name|color:|2,15", "whitespace| |2,21", "token|red|2,22", "declaration_end|;|2,25", "whitespace| |2,26", "declaration_set_end|}|2,27"}},
	{"A { color: red; /* inline */ background: blue; }", []string{"selector_start|A|0,0", "whitespace| |0,1", "declaration_set_start|{|0,2", "whitespace| |0,3", "declaration_name|color:|0,4", "whitespace| |0,10", "token|red|0,11", "declaration_end|;|0,14", "whitespace| |0,15", "whitespace| |0,28", "declaration_name|background:|0,29", "whitespace| |0,40", "token|blue|0,41", "declaration_end|;|0,45", "whitespace| |0,46", "declaration_set_end|}|0,47"}},
	{"A { margin: 1 2 3 4; }", []string{"selector_start|A|0,0", "whitespace| |0,1", "declaration_set_start|{|0,2", "whitespace| |0,3", "declaration_name|margin:|0,4", "whitespace| |0,11", "number|1|0,12", "whitespace| |0,13", "number|2|0,14", "whitespace| |0,15", "number|3|0,16", "whitespace| |0,17", "number|4|0,18", "declaration_end|;|0,19", "whitespace| |0,20", "declaration_set_end|}|0,21"}},
	{"A { color: red; } # comment\n", []string{"selector_start|A|0,0", "whitespace| |0,1", "declaration_set_start|{|0,2", "whitespace| |0,3", "declaration_name|color:|0,4", "whitespace| |0,10", "token|red|0,11", "declaration_end|;|0,14", "whitespace| |0,15", "declaration_set_end|}|0,16", "whitespace| |0,17", "whitespace|\n|0,27"}},
	{"$x: 1 2 3; A { margin: $x; }", []string{"variable_name|$x:|0,0", "whitespace| |0,3", "number|1|0,4", "whitespace| |0,5", "number|2|0,6", "whitespace| |0,7", "number|3|0,8", "variable_value_end|;|0,9", "whitespace| |0,10", "selector_start|A|0,11", "whitespace| |0,12", "declaration_set_start|{|0,13", "whitespace| |0,14", "declaration_name|margin:|0,15", "whitespace| |0,22", "variable_ref|$x|0,23", "declaration_end|;|0,25", "whitespace| |0,26", "declaration_set_end|}|0,27"}},
}

var cssUnicodeGolden = []struct {
	css  string
	want []string
}{
	{".a { content: \"中文\"; }", []string{"selector_start_class|.a|0,0", "whitespace| |0,2", "declaration_set_start|{|0,3", "whitespace| |0,4", "declaration_name|content:|0,5", "whitespace| |0,13", "string|\"中文\"|0,14", "declaration_end|;|0,18", "whitespace| |0,19", "declaration_set_end|}|0,20"}},
	{"# 注释内容\n.a { color: red; }", []string{"whitespace|\n|0,6", "selector_start_class|.a|1,0", "whitespace| |1,2", "declaration_set_start|{|1,3", "whitespace| |1,4", "declaration_name|color:|1,5", "whitespace| |1,11", "token|red|1,12", "declaration_end|;|1,15", "whitespace| |1,16", "declaration_set_end|}|1,17"}},
	{"/* 中文注释 */ .a { color: red; }", []string{"whitespace| |0,10", "selector_start_class|.a|0,11", "whitespace| |0,13", "declaration_set_start|{|0,14", "whitespace| |0,15", "declaration_name|color:|0,16", "whitespace| |0,22", "token|red|0,23", "declaration_end|;|0,26", "whitespace| |0,27", "declaration_set_end|}|0,28"}},
	{".a { content: \"héllo\"; background: red; }", []string{"selector_start_class|.a|0,0", "whitespace| |0,2", "declaration_set_start|{|0,3", "whitespace| |0,4", "declaration_name|content:|0,5", "whitespace| |0,13", "string|\"héllo\"|0,14", "declaration_end|;|0,21", "whitespace| |0,22", "declaration_name|background:|0,23", "whitespace| |0,34", "token|red|0,35", "declaration_end|;|0,38", "whitespace| |0,39", "declaration_set_end|}|0,40"}},
	{".a { content: \"é\"; }\n.b { color: red; }", []string{"selector_start_class|.a|0,0", "whitespace| |0,2", "declaration_set_start|{|0,3", "whitespace| |0,4", "declaration_name|content:|0,5", "whitespace| |0,13", "string|\"é\"|0,14", "declaration_end|;|0,17", "whitespace| |0,18", "declaration_set_end|}|0,19", "whitespace|\n|0,20", "selector_start_class|.b|1,0", "whitespace| |1,2", "declaration_set_start|{|1,3", "whitespace| |1,4", "declaration_name|color:|1,5", "whitespace| |1,11", "token|red|1,12", "declaration_end|;|1,15", "whitespace| |1,16", "declaration_set_end|}|1,17"}},
	{" .a { color: red; }", []string{"whitespace| |0,0", "selector_start_class|.a|0,1", "whitespace| |0,3", "declaration_set_start|{|0,4", "whitespace| |0,5", "declaration_name|color:|0,6", "whitespace| |0,12", "token|red|0,13", "declaration_end|;|0,16", "whitespace| |0,17", "declaration_set_end|}|0,18"}},
	{".a { color: red; }", []string{"selector_start_class|.a|0,0", "whitespace| |0,2", "declaration_set_start|{|0,3", "whitespace| |0,4", "declaration_name|color:|0,5", "whitespace| |0,11", "token|red|0,12", "declaration_end|;|0,15", "whitespace| |0,16", "declaration_set_end|}|0,17"}},
	{".a { content: \"tab\there\"; }", []string{"selector_start_class|.a|0,0", "whitespace| |0,2", "declaration_set_start|{|0,3", "whitespace| |0,4", "declaration_name|content:|0,5", "whitespace| |0,13", "string|\"tab\there\"|0,14", "declaration_end|;|0,24", "whitespace| |0,25", "declaration_set_end|}|0,26"}},
	{".a { color: red; } # 注释\n.b { color: blue; }", []string{"selector_start_class|.a|0,0", "whitespace| |0,2", "declaration_set_start|{|0,3", "whitespace| |0,4", "declaration_name|color:|0,5", "whitespace| |0,11", "token|red|0,12", "declaration_end|;|0,15", "whitespace| |0,16", "declaration_set_end|}|0,17", "whitespace| |0,18", "whitespace|\n|0,23", "selector_start_class|.b|1,0", "whitespace| |1,2", "declaration_set_start|{|1,3", "whitespace| |1,4", "declaration_name|color:|1,5", "whitespace| |1,11", "token|blue|1,12", "declaration_end|;|1,16", "whitespace| |1,17", "declaration_set_end|}|1,18"}},
	{".a { /* ✓ */ color: red; }", []string{"selector_start_class|.a|0,0", "whitespace| |0,2", "declaration_set_start|{|0,3", "whitespace| |0,4", "whitespace| |0,12", "declaration_name|color:|0,13", "whitespace| |0,19", "token|red|0,20", "declaration_end|;|0,23", "whitespace| |0,24", "declaration_set_end|}|0,25"}},
}

var cssValueGolden = []struct {
	css  string
	want []string
}{
	{"black on red", []string{"token|black|0,0", "whitespace| |0,5", "token|on|0,6", "whitespace| |0,8", "token|red|0,9"}},
	{"2vw\t4% 6s  red", []string{"scalar|2vw|0,0", "whitespace|\t|0,3", "scalar|4%|0,4", "whitespace| |0,6", "duration|6s|0,7", "whitespace|  |0,9", "token|red|0,11"}},
	{"1", []string{"number|1|0,0"}},
	{"red", []string{"token|red|0,0"}},
	{"1 2 3", []string{"number|1|0,0", "whitespace| |0,1", "number|2|0,2", "whitespace| |0,3", "number|3|0,4"}},
	{"$x", []string{"variable_ref|$x|0,0"}},
	{"10", []string{"number|10|0,0"}},
	{"-2.5", []string{"number|-2.5|0,0"}},
	{"\"quoted\"", []string{"string|\"quoted\"|0,0"}},
	{"#ff0000", []string{"color|#ff0000|0,0"}},
	{"rgb(1,2,3)", []string{"color|rgb(1,2,3)|0,0"}},
	{"50%", []string{"scalar|50%|0,0"}},
}

var cssDeclGolden = []struct {
	css  string
	want []string
}{
	{"color: red;", []string{"declaration_name|color:|0,0", "whitespace| |0,6", "token|red|0,7", "declaration_end|;|0,10"}},
	{"color: red; text: blue;", []string{"declaration_name|color:|0,0", "whitespace| |0,6", "token|red|0,7", "declaration_end|;|0,10", "whitespace| |0,11", "declaration_name|text:|0,12", "whitespace| |0,17", "token|blue|0,18", "declaration_end|;|0,22"}},
	{"width: 50%; height: 100%;", []string{"declaration_name|width:|0,0", "whitespace| |0,6", "scalar|50%|0,7", "declaration_end|;|0,10", "whitespace| |0,11", "declaration_name|height:|0,12", "whitespace| |0,19", "scalar|100%|0,20", "declaration_end|;|0,24"}},
	{"text: \"hi\";", []string{"declaration_name|text:|0,0", "whitespace| |0,5", "string|\"hi\"|0,6", "declaration_end|;|0,10"}},
	{"color: red; # comment\n", []string{"declaration_name|color:|0,0", "whitespace| |0,6", "token|red|0,7", "declaration_end|;|0,10", "whitespace| |0,11", "whitespace|\n|0,21"}},
	{"", []string{}},
}

var cssStyleGolden = []struct {
	css  string
	want []string
}{
	{"bold", []string{"token|bold|0,0"}},
	{"bold red on blue", []string{"token|bold|0,0", "whitespace| |0,4", "token|red|0,5", "whitespace| |0,8", "token|on|0,9", "whitespace| |0,11", "token|blue|0,12"}},
	{"#ff0000", []string{"color|#ff0000|0,0"}},
	{"50%", []string{"percent|50%|0,0"}},
	{"$primary", []string{"variable_ref|$primary|0,0"}},
	{"italic underline", []string{"token|italic|0,0", "whitespace| |0,6", "token|underline|0,7"}},
	{"b i u", []string{"token|b|0,0", "whitespace| |0,1", "token|i|0,2", "whitespace| |0,3", "token|u|0,4"}},
	{"@click=app.notify('x')", []string{"key_value|@click=app.notify('x')|0,0"}},
	{"rgb(1, 2, 3) on #fff", []string{"color|rgb(1, 2, 3)|0,0", "whitespace| |0,12", "token|on|0,13", "whitespace| |0,15", "color|#fff|0,16"}},
	{"", []string{}},
}

var cssExtractGolden = []struct {
	text string
	want []string
}{
	{"hello [bold]world[/] done", []string{"word|hello|0,0", "ws| |0,5", "open|[|0,6", "word|bold|0,7", "close|]|0,11", "word|world|0,12", "open|[|0,17", "text|/|0,19", "close|]|0,19", "ws| |0,20", "word|done|0,21", "eof||1,0"}},
	{"[a]b[c]", []string{"open|[|0,0", "word|a|0,1", "close|]|0,2", "word|b|0,3", "open|[|0,4", "word|c|0,5", "close|]|0,6", "eof||1,0"}},
	{"plain text", []string{"word|plain|0,0", "ws| |0,5", "word|text|0,6", "eof||1,0"}},
	{"", []string{"eof||0,0"}},
	{"[bold]", []string{"open|[|0,0", "word|bold|0,1", "close|]|0,5", "eof||1,0"}},
	{"abc [x=1] def", []string{"word|abc|0,0", "ws| |0,3", "open|[|0,4", "word|x|0,5", "text|=1|0,8", "close|]|0,8", "ws| |0,9", "word|def|0,10", "eof||1,0"}},
	{"trailing [", []string{"word|trailing|0,0", "ws| |0,8", "open|[|0,9", "eof||1,0"}},
	{"a\nb [c]\nd", []string{"word|a|0,0", "ws|\n|0,1", "word|b|1,0", "ws| |1,1", "open|[|1,2", "word|c|1,3", "close|]|1,4", "ws|\n|1,5", "word|d|2,0", "eof||3,0"}},
	{"x [y] z\n", []string{"word|x|0,0", "ws| |0,1", "open|[|0,2", "word|y|0,3", "close|]|0,4", "ws| |0,5", "word|z|0,6", "ws|\n|0,7", "eof||1,0"}},
	{"[unclosed", []string{"open|[|0,0", "word|unclosed|0,1", "eof||1,0"}},
}

var cssSelectorsGolden = []struct {
	css  string
	want []string
}{
	{"Button", []string{"Button,2,2,0/0/1,1, || spec=0/0/1 css=Button simple=True"}},
	{".foo", []string{"foo,2,3,0/1/0,1, || spec=0/1/0 css=.foo simple=False"}},
	{"#bar", []string{"bar,2,4,1/0/0,1, || spec=1/0/0 css=#bar simple=True"}},
	{"Button:hover", []string{"Button,2,2,0/1/1,1,hover || spec=0/1/1 css=Button:hover simple=False"}},
	{"A B", []string{"A,2,2,0/0/1,1,|B,2,2,0/0/1,1, || spec=0/0/2 css=A B simple=True"}},
	{"A > B", []string{"A,2,2,0/0/1,1,|B,3,2,0/0/1,1, || spec=0/0/2 css=A > B simple=True"}},
	{"A, B", []string{"A,2,2,0/0/1,1, || spec=0/0/1 css=A simple=True", "B,2,2,0/0/1,1, || spec=0/0/1 css=B simple=True"}},
	{"*", []string{"*,2,1,0/0/0,1, || spec=0/0/0 css=* simple=False"}},
	{"A.b#c:hover", []string{"A,2,2,0/0/1,0,|b,1,3,0/1/0,0,|c,1,4,1/1/0,1,hover || spec=1/2/1 css=A.b#c:hover simple=False"}},
	{" A  >  B .c ", []string{"A,2,2,0/0/1,1,|B,3,2,0/0/1,1,|c,2,3,0/1/0,1, || spec=0/1/2 css=A > B .c simple=False"}},
	{"", []string{}},
	{"   ", []string{}},
	{".foo /* x", []string{"foo,2,3,0/1/0,1, || spec=0/1/0 css=.foo simple=False"}},
	{".a:hover, .b > .c", []string{"a,2,3,0/2/0,1,hover || spec=0/2/0 css=.a:hover simple=False", "b,2,3,0/1/0,1,|c,3,3,0/1/0,1, || spec=0/2/0 css=.b > .c simple=False"}},
	{"A>>B", []string{"A,2,2,0/0/1,1,|B,3,2,0/0/1,1, || spec=0/0/2 css=A > B simple=True"}},
	{"A B C D", []string{"A,2,2,0/0/1,1,|B,2,2,0/0/1,1,|C,2,2,0/0/1,1,|D,2,2,0/0/1,1, || spec=0/0/4 css=A B C D simple=True"}},
	{"A,", []string{"A,2,2,0/0/1,1, || spec=0/0/1 css=A simple=True"}},
	{"A,", []string{"A,2,2,0/0/1,1, || spec=0/0/1 css=A simple=True"}},
	{"A { color: red; }", []string{"A,2,2,0/0/1,1, || spec=0/0/1 css=A simple=True"}},
	{"A }", []string{"A,2,2,0/0/1,1,|},2,2,0/0/0,1, || spec=0/0/1 css=A } simple=True"}},
}

var cssParseGolden = []struct {
	scope string
	css   string
	want  []string
}{
	{"", "", []string{}},
	{"", "Button { color: red; }", []string{"Button || names=Button pseudo= tie=0 default=False"}},
	{"", ".a { .b { color: red; } }", []string{".a || names=.a pseudo= tie=0 default=False", ".a .b || names=.b pseudo= tie=0 default=False"}},
	{"", "Screen { & > #foo { background: red; #egg { background: green; } .paul { background: blue; } &.jessica { color: magenta; } } }", []string{"Screen || names=Screen pseudo= tie=0 default=False", "Screen > #foo || names=#foo pseudo= tie=0 default=False", "Screen > #foo #egg || names=#egg pseudo= tie=0 default=False", "Screen > #foo .paul || names=.paul pseudo= tie=0 default=False", "Screen > #foo.jessica || names=.jessica pseudo= tie=0 default=False"}},
	{"", "Label { &.foo, &.bar { background: red; } }", []string{"Label || names=Label pseudo= tie=0 default=False", "Label.foo, Label.bar || names=.bar+.foo pseudo= tie=0 default=False"}},
	{"", "Screen { background: green; Label { background: red; } }", []string{"Screen || names=Screen pseudo= tie=0 default=False", "Screen Label || names=Label pseudo= tie=0 default=False"}},
	{"", "A { &:hover { color: red; } }", []string{"A || names=A pseudo= tie=0 default=False", "A:hover || names=A pseudo=hover tie=0 default=False"}},
	{"", "A { .b, .c > .d { .e { color: red; } } }", []string{"A || names=A pseudo= tie=0 default=False", "A .b, A .c > .d || names=.b+.d pseudo= tie=0 default=False", "A .b .e || names=.e pseudo= tie=0 default=False", "A .c > .d .e || names=.e pseudo= tie=0 default=False"}},
	{"", "$x: 1; .a{color: $x;}", []string{".a || names=.a pseudo= tie=0 default=False"}},
	{"", "$x:\n* { background:$x; }", []string{"* || names=* pseudo= tie=0 default=False"}},
	{"", "$x: 1\n$y: $x\n.thing { border: $y }", []string{".thing || names=.thing pseudo= tie=0 default=False"}},
	{"", "$x:    123;.thing{border: $x}", []string{".thing || names=.thing pseudo= tie=0 default=False"}},
	{"", "$x: 1", []string{}},
	{"", "$x: 1; $x: 2; .a { width: $x; }", []string{".a || names=.a pseudo= tie=0 default=False"}},
	{"", "$a: red; $b: $a; .x { color: $b; }", []string{".x || names=.x pseudo= tie=0 default=False"}},
	{"", ".a { color: red; }", []string{".a || names=.a pseudo= tie=0 default=False"}},
	{"Button", ".a { color: red; } Button { color: blue; } Button.x {color: green;}", []string{"Button .a || names=.a pseudo= tie=0 default=False", "Button || names=Button pseudo= tie=0 default=False", "Button.x || names=.x pseudo= tie=0 default=False"}},
	{"", "A { color: red; } /* hi */", []string{"A || names=A pseudo= tie=0 default=False"}},
	{"", "/* hi */", []string{}},
	{"", "A { .b { } }", []string{"A || names=A pseudo= tie=0 default=False", "A .b || names=.b pseudo= tie=0 default=False"}},
	{"", "A { color: red }", []string{"A || names=A pseudo= tie=0 default=False"}},
	{"", "A { color: red !important; }", []string{"A || names=A pseudo= tie=0 default=False"}},
	{"", "$x: red; A { color: $x; } $x: blue; B { color: $x; }", []string{"A || names=A pseudo= tie=0 default=False", "B || names=B pseudo= tie=0 default=False"}},
}
var cssSubstGolden = []struct {
	css  string
	want []string
}{
	{"$x: 1; #some-widget{border: $x;}", []string{"variable_name|$x:|0,0", "whitespace| |0,3", "number|1|0,4", "variable_value_end|;|0,5", "whitespace| |0,6", "selector_start_id|#some-widget|0,7", "declaration_set_start|{|0,19", "declaration_name|border:|0,20", "whitespace| |0,27", "number|1|0,4|ref:x@0,28/2", "declaration_end|;|0,30", "declaration_set_end|}|0,31"}},
	{"$x:1;#some-widget{border:$x;}", []string{"variable_name|$x:|0,0", "number|1|0,3", "variable_value_end|;|0,4", "selector_start_id|#some-widget|0,5", "declaration_set_start|{|0,17", "declaration_name|border:|0,18", "number|1|0,3|ref:x@0,25/2", "declaration_end|;|0,27", "declaration_set_end|}|0,28"}},
	{"$x:\n* { background:$x; }", []string{"variable_name|$x:|0,0", "variable_value_end|\n|0,3", "selector_start_universal|*|1,0", "whitespace| |1,1", "declaration_set_start|{|1,2", "whitespace| |1,3", "declaration_name|background:|1,4", "declaration_end|;|1,17", "whitespace| |1,18", "declaration_set_end|}|1,19"}},
	{"$x: 1\n$y: $x\n.thing { border: $y }", []string{"variable_name|$x:|0,0", "whitespace| |0,3", "number|1|0,4", "variable_value_end|\n|0,5", "variable_name|$y:|1,0", "whitespace| |1,3", "number|1|0,4|ref:x@1,4/2", "variable_value_end|\n|1,6", "selector_start_class|.thing|2,0", "whitespace| |2,6", "declaration_set_start|{|2,7", "whitespace| |2,8", "declaration_name|border:|2,9", "whitespace| |2,16", "number|1|0,4|ref:y@2,17/2", "whitespace| |2,19", "declaration_set_end|}|2,20"}},
	{"$x: 1 2 3; A { margin: $x; }", []string{"variable_name|$x:|0,0", "whitespace| |0,3", "number|1|0,4", "whitespace| |0,5", "number|2|0,6", "whitespace| |0,7", "number|3|0,8", "variable_value_end|;|0,9", "whitespace| |0,10", "selector_start|A|0,11", "whitespace| |0,12", "declaration_set_start|{|0,13", "whitespace| |0,14", "declaration_name|margin:|0,15", "whitespace| |0,22", "number|1|0,4|ref:x@0,23/2", "whitespace| |0,5|ref:x@0,23/2", "number|2|0,6|ref:x@0,23/2", "whitespace| |0,7|ref:x@0,23/2", "number|3|0,8|ref:x@0,23/2", "declaration_end|;|0,25", "whitespace| |0,26", "declaration_set_end|}|0,27"}},
	{"$x: 1", []string{"variable_name|$x:|0,0", "whitespace| |0,3", "number|1|0,4"}},
	{"$x:", []string{"variable_name|$x:|0,0"}},
	{"$x: ;", []string{"variable_name|$x:|0,0", "whitespace| |0,3", "variable_value_end|;|0,4"}},
	{"$x: 1; $x: 2; A { w: $x; }", []string{"variable_name|$x:|0,0", "whitespace| |0,3", "number|1|0,4", "variable_value_end|;|0,5", "whitespace| |0,6", "variable_name|$x:|0,7", "whitespace| |0,10", "number|2|0,11", "variable_value_end|;|0,12", "whitespace| |0,13", "selector_start|A|0,14", "whitespace| |0,15", "declaration_set_start|{|0,16", "whitespace| |0,17", "declaration_name|w:|0,18", "whitespace| |0,20", "number|1|0,4|ref:x@0,21/2", "number|2|0,11|ref:x@0,21/2", "declaration_end|;|0,23", "whitespace| |0,24", "declaration_set_end|}|0,25"}},
	{"$x:    red;  .a { color: $x; }", []string{"variable_name|$x:|0,0", "whitespace|    |0,3", "token|red|0,7", "variable_value_end|;|0,10", "whitespace|  |0,11", "selector_start_class|.a|0,13", "whitespace| |0,15", "declaration_set_start|{|0,16", "whitespace| |0,17", "declaration_name|color:|0,18", "whitespace| |0,24", "token|red|0,7|ref:x@0,25/2", "declaration_end|;|0,27", "whitespace| |0,28", "declaration_set_end|}|0,29"}},
	{"$x: red; $y: $x 10; .a { c: $y; }", []string{"variable_name|$x:|0,0", "whitespace| |0,3", "token|red|0,4", "variable_value_end|;|0,7", "whitespace| |0,8", "variable_name|$y:|0,9", "whitespace| |0,12", "token|red|0,4|ref:x@0,13/2", "whitespace| |0,15", "number|10|0,16", "variable_value_end|;|0,18", "whitespace| |0,19", "selector_start_class|.a|0,20", "whitespace| |0,22", "declaration_set_start|{|0,23", "whitespace| |0,24", "declaration_name|c:|0,25", "whitespace| |0,27", "token|red|0,4|ref:y@0,28/2", "whitespace| |0,15|ref:y@0,28/2", "number|10|0,16|ref:y@0,28/2", "declaration_end|;|0,30", "whitespace| |0,31", "declaration_set_end|}|0,32"}},
	{"$a: 1; $b: $a; $c: $b; .d { x: $c; }", []string{"variable_name|$a:|0,0", "whitespace| |0,3", "number|1|0,4", "variable_value_end|;|0,5", "whitespace| |0,6", "variable_name|$b:|0,7", "whitespace| |0,10", "number|1|0,4|ref:a@0,11/2", "variable_value_end|;|0,13", "whitespace| |0,14", "variable_name|$c:|0,15", "whitespace| |0,18", "number|1|0,4|ref:b@0,19/2", "variable_value_end|;|0,21", "whitespace| |0,22", "selector_start_class|.d|0,23", "whitespace| |0,25", "declaration_set_start|{|0,26", "whitespace| |0,27", "declaration_name|x:|0,28", "whitespace| |0,30", "number|1|0,4|ref:c@0,31/2", "declaration_end|;|0,33", "whitespace| |0,34", "declaration_set_end|}|0,35"}},
	{"$x: 1; $y: 2; .a { w: $x $y; }", []string{"variable_name|$x:|0,0", "whitespace| |0,3", "number|1|0,4", "variable_value_end|;|0,5", "whitespace| |0,6", "variable_name|$y:|0,7", "whitespace| |0,10", "number|2|0,11", "variable_value_end|;|0,12", "whitespace| |0,13", "selector_start_class|.a|0,14", "whitespace| |0,16", "declaration_set_start|{|0,17", "whitespace| |0,18", "declaration_name|w:|0,19", "whitespace| |0,21", "number|1|0,4|ref:x@0,22/2", "whitespace| |0,24", "number|2|0,11|ref:y@0,25/2", "declaration_end|;|0,27", "whitespace| |0,28", "declaration_set_end|}|0,29"}},
}

// ---------------------------------------------------------------------------
// Extra edge case tests
// ---------------------------------------------------------------------------

func TestTranslateRegexInsideCharacterClasses(t *testing.T) {
	digit := txcsstokenizer.NewExpect("digits", txcsstokenizer.ExpectToken{Name: "digits", Regex: `[\d]+`})
	if match := digit.Match("٣٤", 0); match == nil {
		t.Errorf("[\\d]+ should match Unicode decimal digits")
	}
	if digit.Match("ab", 0) != nil {
		t.Errorf("[\\d]+ matched letters")
	}
	word := txcsstokenizer.NewExpect("words", txcsstokenizer.ExpectToken{Name: "words", Regex: `[\w]+`})
	if match := word.Match("中文_1", 0); match == nil {
		t.Errorf("[\\w]+ should match Unicode word characters")
	}
	if word.Match("!!", 0) != nil {
		t.Errorf("[\\w]+ matched punctuation")
	}
	space := txcsstokenizer.NewExpect("spaces", txcsstokenizer.ExpectToken{Name: "spaces", Regex: `[\s]+`})
	if match := space.Match("\u00a0 ", 0); match == nil {
		t.Errorf("[\\s]+ should match Unicode whitespace")
	}
	// Escaped backslashes are left alone (\\d is a literal backslash then d).
	literal := txcsstokenizer.NewExpect("literal", txcsstokenizer.ExpectToken{Name: "literal", Regex: `\\d`})
	if match := literal.Match(`\d`, 0); match == nil {
		t.Errorf(`\\d should match a literal backslash followed by d`)
	}
}

func TestExpectEmptyAndZeroValue(t *testing.T) {
	// A zero-value Expect has no compiled patterns and never matches.
	var zero txcsstokenizer.Expect
	if zero.Match("abc", 0) != nil {
		t.Errorf("zero Expect.Match should be nil")
	}
	if zero.Search("abc", 0) != nil {
		t.Errorf("zero Expect.Search should be nil")
	}

	// Zero-value ExpectMatch accessors are safe.
	var match txcsstokenizer.ExpectMatch
	if match.NumGroups() != 0 {
		t.Errorf("zero ExpectMatch.NumGroups() = %d", match.NumGroups())
	}
	if match.Start() != -1 || match.End() != -1 {
		t.Errorf("zero ExpectMatch Start/End = %d/%d, want -1/-1", match.Start(), match.End())
	}
	if value, ok := match.Group(0); ok || value != "" {
		t.Errorf("zero ExpectMatch.Group(0) = %q, %v", value, ok)
	}
	if groups := match.Groups(); len(groups) != 0 {
		t.Errorf("zero ExpectMatch.Groups() = %v", groups)
	}
	// An unmatched outer group reports -1 for Start/End.
	unmatchedSpan := &txcsstokenizer.ExpectMatch{Line: "abc", Indices: []int{-1, -1, -1, -1}}
	if unmatchedSpan.Start() != -1 || unmatchedSpan.End() != -1 {
		t.Errorf("unmatched Start/End = %d/%d", unmatchedSpan.Start(), unmatchedSpan.End())
	}
	emptySpan := &txcsstokenizer.ExpectMatch{Line: "", Indices: []int{-1}}
	if emptySpan.NumGroups() != 0 || emptySpan.Start() != -1 {
		t.Errorf("short Indices: NumGroups=%d Start=%d", emptySpan.NumGroups(), emptySpan.Start())
	}
}

func TestTokenizerStateNilInitialExpect(t *testing.T) {
	// A TCSSTokenizerState with a nil Expect defaults to ExpectRootScope.
	state := &txcsstokenizer.TCSSTokenizerState{StateMap: txcsstokenizer.TcssStateMap()}
	tokens, err := state.Tokenize(".a { color: red; }", txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatalf("Tokenize error: %v", err)
	}
	if len(tokens) == 0 || tokens[0].Name != "selector_start_class" {
		t.Errorf("unexpected tokens: %v", cssTestTokenSummaries(tokens))
	}
}

func TestSortedKeysTieBreak(t *testing.T) {
	set := map[string]struct{}{"b": {}, "A": {}, "a": {}}
	got := txcsstokenizer.CssSortedKeys(set)
	want := []string{"A", "a", "b"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("cssSortedKeys = %v, want %v", got, want)
	}
}

func TestSelectorsWithoutWhitespaceAfterComma(t *testing.T) {
	// With no whitespace after a comma the combinator stays unset and defaults
	// to DESCENDENT.
	sets, err := txcss.ParseSelectors("A,B")
	if err != nil {
		t.Fatal(err)
	}
	if len(sets) != 2 {
		t.Fatalf("got %d selector sets, want 2", len(sets))
	}
	if sets[1].Selectors[0].Combinator != txcss.CombinatorDescendent {
		t.Errorf("combinator after comma without whitespace = %v, want DESCENDENT", sets[1].Selectors[0].Combinator)
	}
	rules, err := txcss.Parse("", ".a,.b { }", txcsstypes.CSSLocation{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 || len(rules[0].SelectorSet) != 2 {
		t.Fatalf("unexpected rules: %v", rules)
	}
	if rules[0].Selectors() != ".a, .b" {
		t.Errorf("selectors = %q", rules[0].Selectors())
	}
}

func TestSelectorEmptyPseudoClassesOption(t *testing.T) {
	selector := txcss.NewSelector("x", txcss.WithPseudoClasses(nil))
	if selector.PseudoClasses != nil {
		t.Errorf("WithPseudoClasses(nil) = %v, want nil", selector.PseudoClasses)
	}
}

func TestStylesNilReceiver(t *testing.T) {
	var styles *txcss.Styles
	if lines := styles.CSSLines(); lines != nil {
		t.Errorf("nil Styles.CSSLines() = %v, want nil", lines)
	}
	rule := txcss.RuleSet{}
	if rule.Styles != nil {
		t.Fatalf("unexpected styles")
	}
	if got := rule.CSS(); got != " {\n\n}" {
		t.Errorf("zero RuleSet.CSS() = %q", got)
	}
}

// cssTestOrderBuilder records declaration names into a shared log, to verify
// the order in which the parser and its nested recursive parses call the
// builder.
type cssTestOrderBuilder struct {
	styles txcss.Styles
	log    *[]string
}

func (b *cssTestOrderBuilder) AddDeclaration(declaration txcss.Declaration) *txcsserrors.DeclarationError {
	*b.log = append(*b.log, declaration.Name)
	return nil
}

func (b *cssTestOrderBuilder) Styles() *txcss.Styles { return &b.styles }

func TestParseDeclarationOrderWithNestedRules(t *testing.T) {
	// Mirrors the order in which Python's parse_rule_set calls
	// styles_builder.add_declaration: a pending declaration is added when the
	// next declaration name is seen (or at the end of the rule set), so
	// nested recursive parses run before the pending outer declaration.
	cases := []struct {
		css  string
		want []string
	}{
		{
			"Screen { background: green; Label { background: red; } height: 1; }",
			[]string{"", "", "background", "background", "height"},
		},
		{
			"A { .b { x: 1; } .c { y: 2; } z: 3; }",
			[]string{"", "x", "", "y", "", "z"},
		},
	}
	for _, testCase := range cases {
		var log []string
		factory := func() txcss.DeclarationBuilder { return &cssTestOrderBuilder{log: &log} }
		if _, err := txcss.Parse("", testCase.css, txcsstypes.CSSLocation{}, txcss.WithDeclarationBuilder(factory)); err != nil {
			t.Fatalf("Parse(%q) error: %v", testCase.css, err)
		}
		// The inner separator entries are the empty initial declarations of
		// each rule set body.
		if !reflect.DeepEqual(log, testCase.want) {
			t.Errorf("Parse(%q) declaration order = %v, want %v", testCase.css, log, testCase.want)
		}
	}
}

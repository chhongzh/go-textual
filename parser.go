package textual

import (
	txtexterrors "github.com/chhongzh/go-textualize/texterrors"
)

// parser.go is a Go port of textual/_parser.py.
//
// Python's Parser is built on a generator-based coroutine: the parse method
// yields Read1/Peek1 requests and receives single characters (or ParseEOF /
// ParseTimeout exceptions thrown into the generator). Go has no generators,
// so the same protocol is implemented with a goroutine which runs a ParseFunc
// and blocks in Read1/Peek1 until Feed or Tick supplies a character, EOF or a
// timeout.

import "fmt"

// ParseError is the base class for parse related errors (Python's ParseError).
type ParseError struct {
	Message string
	// Cause holds the underlying error, for example a recovered panic wrapped
	// in a *rich.PanicError so tracebacks keep the panic frames.
	Cause error
}

// NewParseError creates a ParseError.
func NewParseError(message string) *ParseError {
	return &ParseError{Message: message}
}

// Error implements the error interface.
func (e *ParseError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// Unwrap returns Cause so errors.Is and errors.As reach the panic carrier.
func (e *ParseError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// ParseEOF indicates the end of stream (Python's ParseEOF).
type ParseEOF struct {
	ParseError
}

// NewParseEOF creates a ParseEOF.
func NewParseEOF() *ParseEOF {
	return &ParseEOF{ParseError: ParseError{Message: "end of stream"}}
}

// Unwrap returns the embedded ParseError so errors.As can match it.
func (e *ParseEOF) Unwrap() error {
	if e == nil {
		return nil
	}
	return &e.ParseError
}

// ParseTimeout indicates that a read has timed out (Python's ParseTimeout).
type ParseTimeout struct {
	ParseError
}

// NewParseTimeout creates a ParseTimeout.
func NewParseTimeout() *ParseTimeout {
	return &ParseTimeout{ParseError: ParseError{Message: "read timed out"}}
}

// Unwrap returns the embedded ParseError so errors.As can match it.
func (e *ParseTimeout) Unwrap() error {
	if e == nil {
		return nil
	}
	return &e.ParseError
}

// Read1 reads a single character (Python's Read1 NamedTuple). Timeout is an
// optional timeout in seconds; nil means no timeout.
type Read1 struct {
	Timeout *float64
}

// Peek1 reads a single character, but does not advance the parser position
// (Python's Peek1 NamedTuple). Timeout is an optional timeout in seconds; nil
// means no timeout.
type Peek1 struct {
	Timeout *float64
}

type parserReadKind int

const (
	parserRead1 parserReadKind = iota
	parserPeek1
)

type parserReadRequest struct {
	kind    parserReadKind
	timeout *float64
}

type parserReadResponse struct {
	data string
	err  error
}

// ParseFunc implements the parser state machine (Python's Parser.parse
// generator method).
//
// It reads characters with p.Read1 / p.Peek1 and reports parsed tokens with
// emit. A nil return is a normal stop (Python's StopIteration); a non-nil
// return is propagated to Feed/Tick (the equivalent of an exception thrown
// into the Python generator). To catch end-of-stream, return nil when Read1
// returns a *ParseEOF error; to propagate it, return the error.
type ParseFunc[T any] func(p *Parser[T], emit func(T)) error

// Parser is the base class for a simple streaming parser (Python's Parser).
type Parser[T any] struct {
	requests  chan parserReadRequest
	responses chan parserReadResponse
	done      chan struct{}

	tokens      []T
	awaiting    *parserReadRequest
	finished    bool
	eof         bool
	timeoutTime *float64
	parseErr    error
}

// NewParser creates a Parser and starts its parse function, running it until
// its first read request (the equivalent of priming a Python generator with
// next()).
func NewParser[T any](parse ParseFunc[T]) *Parser[T] {
	parser := &Parser[T]{
		requests:  make(chan parserReadRequest),
		responses: make(chan parserReadResponse),
		done:      make(chan struct{}),
	}
	go func() {
		defer close(parser.done)
		defer func() {
			if recovered := recover(); recovered != nil {
				parser.parseErr = newParsePanicError(recovered)
			}
		}()
		if parse == nil {
			return
		}
		parser.parseErr = parse(parser, func(token T) {
			parser.tokens = append(parser.tokens, token)
		})
	}()
	parser.awaitNext()
	return parser
}

// newParsePanicError converts a panic recovered from the parse goroutine into
// a ParseError whose Cause is the panic carrier. errors.As still matches the
// ParseError and errors.Is reaches a recovered error through the carrier.
func newParsePanicError(recovered any) *ParseError {
	message := fmt.Sprint(recovered)
	if err, ok := recovered.(error); ok {
		message = err.Error()
	}
	parseErr := NewParseError(message)
	parseErr.Cause = txtexterrors.TextualPanicError(recovered)
	return parseErr
}

// awaitNext waits for the parse goroutine to request a character or finish.
func (p *Parser[T]) awaitNext() {
	select {
	case request := <-p.requests:
		p.awaiting = &request
	case <-p.done:
		p.awaiting = nil
		p.finished = true
	}
}

// requestRead is called from the parse goroutine to request a character.
func (p *Parser[T]) requestRead(kind parserReadKind, timeout []float64) (string, error) {
	request := parserReadRequest{kind: kind}
	if len(timeout) > 0 {
		value := timeout[0]
		request.timeout = &value
	}
	p.requests <- request
	response := <-p.responses
	return response.data, response.err
}

// Read1 reads a single character (Python's Parser.read1). The optional timeout
// is in seconds.
//
// When the parser reaches end of stream, Read1 returns a *ParseEOF error. When
// a timeout expires (see Tick), it returns a *ParseTimeout error.
func (p *Parser[T]) Read1(timeout ...float64) (string, error) {
	return p.requestRead(parserRead1, timeout)
}

// Peek1 reads a single character without advancing the parser position
// (Python's Parser.peek1). The optional timeout is in seconds.
func (p *Parser[T]) Peek1(timeout ...float64) (string, error) {
	return p.requestRead(parserPeek1, timeout)
}

// IsEOF reports whether the parser is at the end of the file (i.e. exhausted)
// (Python's Parser.is_eof property).
func (p *Parser[T]) IsEOF() bool { return p.eof }

// drainTokens returns the tokens emitted since the last call.
func (p *Parser[T]) drainTokens() []T {
	tokens := p.tokens
	p.tokens = nil
	return tokens
}

// parseError returns the error returned by the parse function, if any.
func (p *Parser[T]) parseError() error {
	if p.parseErr != nil {
		return p.parseErr
	}
	return nil
}

// Tick should be called at regular intervals to check for timeouts (Python's
// Parser.tick). It returns the tokens produced by any timeout handling.
func (p *Parser[T]) Tick() ([]T, error) {
	if p.timeoutTime == nil || GetTime() < *p.timeoutTime {
		return nil, nil
	}
	p.timeoutTime = nil
	if p.awaiting != nil {
		p.awaiting = nil
		p.responses <- parserReadResponse{err: NewParseTimeout()}
		p.awaitNext()
	}
	return p.drainTokens(), p.parseError()
}

// Feed feeds data to be parsed (Python's Parser.feed).
//
// An empty data string signals end of stream: the pending read receives a
// *ParseEOF error and the parser reaches EOF. Feeding data after EOF returns a
// *ParseError. It returns the tokens emitted by the parser.
func (p *Parser[T]) Feed(data string) ([]T, error) {
	if p.eof {
		return nil, NewParseError("end of file reached")
	}
	result := p.drainTokens()

	if data == "" {
		p.eof = true
		if p.awaiting != nil {
			p.awaiting = nil
			p.responses <- parserReadResponse{err: NewParseEOF()}
			p.awaitNext()
		} else {
			p.finished = true
		}
		result = append(result, p.drainTokens()...)
		return result, p.parseError()
	}

	runes := []rune(data)
	for position := 0; position < len(runes); {
		if p.finished || p.awaiting == nil {
			break
		}
		request := *p.awaiting
		p.awaiting = nil
		p.timeoutTime = nil
		p.responses <- parserReadResponse{data: string(runes[position])}
		p.awaitNext()
		if p.awaiting != nil && p.awaiting.timeout != nil {
			deadline := GetTime() + *p.awaiting.timeout
			p.timeoutTime = &deadline
		}
		if request.kind == parserRead1 {
			position++
		}
		result = append(result, p.drainTokens()...)
	}
	return result, p.parseError()
}

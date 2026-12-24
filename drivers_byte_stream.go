package textual

// drivers_byte_stream.go is a Go port of textual/drivers/_byte_stream.py.
//
// Python's ByteStreamParser is driven by a generator which yields read
// requests (`read(n)` / `read1()`) and receives bytes. Go has no generators,
// so (like parser.go) the parse routine runs in a goroutine and blocks in
// Read / Read1 until Feed supplies the requested bytes or end of file.
//
// The ParseError and ParseEOF types are shared with parser.go (Python's
// _byte_stream module defines its own copies; the Go port has a single set in
// the package).

import (
	"encoding/binary"
	"errors"
	"strings"
)

// ByteStreamReadKind identifies the kind of read requested by a parser.
type ByteStreamReadKind int

const (
	// ByteStreamRead1 reads a single byte.
	ByteStreamRead1 ByteStreamReadKind = iota
	// ByteStreamReadN reads a predefined number of bytes.
	ByteStreamReadN
)

type byteStreamReadRequest struct {
	kind  ByteStreamReadKind
	count int
}

type byteStreamReadResponse struct {
	data []byte
	err  error
}

// ByteStreamParseFunc implements the parse state machine of a
// ByteStreamParser (Python's ByteStreamParser.parse generator).
//
// It reads bytes with p.Read1 / p.Read and reports tokens with emit. A nil
// return stops the parser; a non-nil return is propagated to Feed.
type ByteStreamParseFunc[T any] func(p *ByteStreamParser[T], emit func(T)) error

// ByteStreamParser is a parser which is fed binary data and generates a
// sequence of tokens (Python's ByteStreamParser).
type ByteStreamParser[T any] struct {
	requests  chan byteStreamReadRequest
	responses chan byteStreamReadResponse
	done      chan struct{}

	buffer    []byte
	eof       bool
	tokens    []T
	awaiting  *byteStreamReadRequest
	finished  bool
	parseErr  error
	remaining int
}

// NewByteStreamParser creates a ByteStreamParser and starts its parse routine.
func NewByteStreamParser[T any](parse ByteStreamParseFunc[T]) *ByteStreamParser[T] {
	parser := &ByteStreamParser[T]{
		requests:  make(chan byteStreamReadRequest),
		responses: make(chan byteStreamReadResponse),
		done:      make(chan struct{}),
	}
	go func() {
		defer close(parser.done)
		if parse != nil {
			parser.parseErr = parse(parser, func(token T) {
				parser.tokens = append(parser.tokens, token)
			})
		}
	}()
	parser.awaitNext()
	return parser
}

// awaitNext waits for the parse routine to request a read or finish.
func (p *ByteStreamParser[T]) awaitNext() {
	select {
	case request := <-p.requests:
		p.awaiting = &request
	case <-p.done:
		p.awaiting = nil
		p.finished = true
	}
}

// IsEOF reports whether the parser is at the end of file (Python's is_eof).
func (p *ByteStreamParser[T]) IsEOF() bool { return p.eof }

// Read1 reads a single byte (Python's read1 awaitable).
func (p *ByteStreamParser[T]) Read1() (byte, error) {
	data, err := p.request(byteStreamReadRequest{kind: ByteStreamRead1})
	if err != nil {
		return 0, err
	}
	if len(data) == 0 {
		return 0, nil
	}
	return data[0], nil
}

// Read reads count bytes (Python's read(count) awaitable).
func (p *ByteStreamParser[T]) Read(count int) ([]byte, error) {
	return p.request(byteStreamReadRequest{kind: ByteStreamReadN, count: count})
}

// request performs a read request from the parse goroutine.
func (p *ByteStreamParser[T]) request(req byteStreamReadRequest) ([]byte, error) {
	p.requests <- req
	response := <-p.responses
	return response.data, response.err
}

// drainTokens returns the tokens emitted since the last call.
func (p *ByteStreamParser[T]) drainTokens() []T {
	tokens := p.tokens
	p.tokens = nil
	return tokens
}

// Feed feeds the parser some data, returning the tokens produced (Python's
// ByteStreamParser.feed). Passing an empty slice signals end of file.
func (p *ByteStreamParser[T]) Feed(data []byte) ([]T, error) {
	if p.eof {
		return nil, NewParseError("end of file reached")
	}
	var result []T
	if len(data) == 0 {
		p.eof = true
		if p.awaiting != nil {
			// Deliver whatever is buffered (possibly short), as Python sends
			// self._buffer.getvalue() into the generator on EOF.
			p.awaiting = nil
			remaining := append([]byte(nil), p.buffer...)
			p.buffer = nil
			p.responses <- byteStreamReadResponse{data: remaining}
			p.awaitNext()
			if p.finished && p.parseErr == nil {
				return nil, NewParseError("end of file reached")
			}
		} else if p.finished && p.parseErr == nil {
			return nil, NewParseError("end of file reached")
		}
		result = append(result, p.drainTokens()...)
		if p.parseErr != nil {
			return result, p.parseErr
		}
		return result, nil
	}

	result = append(result, p.drainTokens()...)
	position := 0
	dataSize := len(data)
	for position < dataSize {
		if p.finished || p.awaiting == nil {
			break
		}
		request := *p.awaiting
		switch request.kind {
		case ByteStreamRead1:
			p.awaiting = nil
			p.responses <- byteStreamReadResponse{data: data[position : position+1]}
			position++
			p.awaitNext()
		case ByteStreamReadN:
			remaining := request.count - len(p.buffer)
			if remaining < 0 {
				remaining = 0
			}
			chunkSize := dataSize - position
			if chunkSize > remaining {
				chunkSize = remaining
			}
			if chunkSize > 0 {
				p.buffer = append(p.buffer, data[position:position+chunkSize]...)
				position += chunkSize
			}
			if len(p.buffer) >= request.count {
				p.awaiting = nil
				payload := p.buffer
				p.buffer = nil
				p.responses <- byteStreamReadResponse{data: payload}
				p.awaitNext()
			}
		}
		result = append(result, p.drainTokens()...)
	}
	if p.parseErr != nil {
		return result, p.parseErr
	}
	return result, nil
}

// BytePacket is a packet type and payload (Python's BytePacket NamedTuple).
type BytePacket struct {
	// Type is the packet type (a single character, e.g. "D" for data).
	Type string
	// Payload is the packet payload.
	Payload []byte
}

// ByteStream is a stream of packets in the following format:
//
//   - 1 byte for the type
//   - 4 bytes for the big endian encoded size
//   - arbitrary payload
//
// (Python's ByteStream).
type ByteStream struct {
	parser *ByteStreamParser[BytePacket]
}

// NewByteStream creates a ByteStream.
func NewByteStream() *ByteStream {
	stream := &ByteStream{}
	stream.parser = NewByteStreamParser(stream.parse)
	return stream
}

// parse implements the packet state machine.
func (s *ByteStream) parse(p *ByteStreamParser[BytePacket], emit func(BytePacket)) error {
	for !p.IsEOF() {
		packetType, err := p.Read1()
		if err != nil {
			return err
		}
		sizeBytes, err := p.Read(4)
		if err != nil {
			return err
		}
		size := byteStreamFromBytes(sizeBytes)
		var payload []byte
		if size > 0 {
			payload, err = p.Read(size)
			if err != nil {
				return err
			}
		} else {
			payload = []byte{}
		}
		emit(BytePacket{Type: byteStreamDecodeType(packetType), Payload: payload})
	}
	return nil
}

// Feed feeds data to the stream, returning the complete packets (Python's
// ByteStream.feed).
func (s *ByteStream) Feed(data []byte) ([]BytePacket, error) {
	return s.parser.Feed(data)
}

// IsEOF reports whether the stream has reached end of file.
func (s *ByteStream) IsEOF() bool { return s.parser.IsEOF() }

// byteStreamFromBytes implements Python's int.from_bytes(data, "big").
func byteStreamFromBytes(data []byte) int {
	if len(data) > 4 {
		data = data[len(data)-4:]
	}
	if len(data) == 4 {
		return int(binary.BigEndian.Uint32(data))
	}
	size := 0
	for _, b := range data {
		size = size<<8 | int(b)
	}
	return size
}

// byteStreamDecodeType decodes a packet type byte like
// bytes.decode("utf-8", "ignore").
func byteStreamDecodeType(b byte) string {
	if b < 0x80 {
		return string(rune(b))
	}
	text := strings.ToValidUTF8(string([]byte{b}), "")
	return text
}

// byteStreamParseErrorIsEOF reports whether err is a ParseEOF.
func byteStreamParseErrorIsEOF(err error) bool {
	parseEOF := &ParseEOF{}
	ok := errors.As(err, &parseEOF)
	return ok
}

package textual

// Compatibility facade for package binaryencode.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txbinaryencode "github.com/chhongzh/go-textualize/internal/binaryencode"
)

// DecodeError is returned by Load when a problem is encountered decoding the
// data (the Go equivalent of the DecodeError exception in Python).
type DecodeError = txbinaryencode.DecodeError

// Dict is the Go equivalent of a Python dict in the binary encoding.
//
// It preserves insertion order and supports any decoded value as a key
// (including []byte and Tuple, which Go's map cannot use as keys). Keys are
// compared by value: nil, bool/int/uint numerically, strings, []byte
// byte-wise, Tuple element-wise, and anything else with reflect.DeepEqual.
type Dict = txbinaryencode.Dict

// DictEntry is a single key/value pair in a Dict.
type DictEntry = txbinaryencode.DictEntry

// Dump encodes a data structure into bytes.
//
// Dump is the Go equivalent of textual._binary_encode.dump. It returns an
// error wrapping ErrUnsupportedType when data (or a nested value) is not one
// of the supported types.
var Dump = txbinaryencode.Dump

// ErrUnsupportedType is wrapped by errors returned from Dump when a value has
// a type that cannot be encoded (the Go equivalent of the TypeError raised by
// Python's dump).
var ErrUnsupportedType = txbinaryencode.ErrUnsupportedType

// Load loads an encoded data structure from bytes.
//
// Load is the Go equivalent of textual._binary_encode.load. Problems in the
// encoded data are reported as *DecodeError values.
//
// Decoded values have the Go types: nil, bool, int (uint64 for positive
// integers that do not fit in an int), []byte, string, []any, Tuple, and *Dict.
var Load = txbinaryencode.Load

// NewDict returns a Dict containing the given entries, in order.
var NewDict = txbinaryencode.NewDict

// Tuple is the Go equivalent of a Python tuple in the binary encoding: it is
// encoded with the "t ... e" tag and decoded back to a Tuple value.
type Tuple = txbinaryencode.Tuple

package binaryencode

// binary_encode.go is a Go port of textual/_binary_encode.py.
//
// An encoding / decoding format suitable for serializing data structures to
// binary. This is based on https://en.wikipedia.org/wiki/Bencode with some
// extensions.
//
// The following data types may be encoded:
//
//   - nil (Python None)
//   - bool
//   - int (any Go integer type)
//   - []byte (bytes)
//   - string
//   - slices / arrays (list)
//   - Tuple (tuple)
//   - maps (dict)
//
// The Go mapping of Python types:
//
//	None  <-> nil                     bytes <-> []byte
//	bool  <-> bool                    str   <-> string
//	int   <-> int                     list  <-> []any (or any Go slice/array)
//	tuple <-> Tuple                   dict  <-> *Dict (or any Go map)
//
// Python dicts preserve insertion order and allow arbitrary hashable keys,
// including bytes and tuples. A Go map[any]any cannot hold []byte or Tuple
// keys, and is unordered, so decoded dictionaries are represented by *Dict:
// an insertion-ordered dictionary that supports any decoded value as a key.
// Dump also accepts any Go map; because Go maps are unordered, their entries
// are sorted by encoded key to produce deterministic output.

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// DecodeError is returned by Load when a problem is encountered decoding the
// data (the Go equivalent of the DecodeError exception in Python).
type DecodeError struct {
	Message string
}

// Error implements the error interface.
func (e *DecodeError) Error() string { return e.Message }

// ErrUnsupportedType is wrapped by errors returned from Dump when a value has
// a type that cannot be encoded (the Go equivalent of the TypeError raised by
// Python's dump).
var ErrUnsupportedType = errors.New("can't encode value of unsupported type")

// Tuple is the Go equivalent of a Python tuple in the binary encoding: it is
// encoded with the "t ... e" tag and decoded back to a Tuple value.
type Tuple []any

// DictEntry is a single key/value pair in a Dict.
type DictEntry struct {
	Key   any
	Value any
}

// Dict is the Go equivalent of a Python dict in the binary encoding.
//
// It preserves insertion order and supports any decoded value as a key
// (including []byte and Tuple, which Go's map cannot use as keys). Keys are
// compared by value: nil, bool/int/uint numerically, strings, []byte
// byte-wise, Tuple element-wise, and anything else with reflect.DeepEqual.
type Dict struct {
	EntriesSlice []DictEntry
}

// NewDict returns a Dict containing the given entries, in order.
func NewDict(entries ...DictEntry) *Dict {
	d := &Dict{}
	for _, entry := range entries {
		d.Set(entry.Key, entry.Value)
	}
	return d
}

// Set sets key to value, preserving the position of an existing key or
// appending a new entry (mirroring Python's dict[key] = value).
func (d *Dict) Set(key, value any) {
	for i := range d.EntriesSlice {
		if dictKeyEqual(d.EntriesSlice[i].Key, key) {
			d.EntriesSlice[i].Value = value
			return
		}
	}
	d.EntriesSlice = append(d.EntriesSlice, DictEntry{Key: key, Value: value})
}

// Get returns the value for key and whether the key was found.
func (d *Dict) Get(key any) (any, bool) {
	for _, entry := range d.EntriesSlice {
		if dictKeyEqual(entry.Key, key) {
			return entry.Value, true
		}
	}
	return nil, false
}

// Has reports whether key is present in the dict.
func (d *Dict) Has(key any) bool {
	_, ok := d.Get(key)
	return ok
}

// Delete removes key from the dict and reports whether it was present.
func (d *Dict) Delete(key any) bool {
	for i, entry := range d.EntriesSlice {
		if dictKeyEqual(entry.Key, key) {
			d.EntriesSlice = append(d.EntriesSlice[:i], d.EntriesSlice[i+1:]...)
			return true
		}
	}
	return false
}

// Len returns the number of entries in the dict.
func (d *Dict) Len() int { return len(d.EntriesSlice) }

// Entries returns a copy of the dict entries in insertion order.
func (d *Dict) Entries() []DictEntry {
	entries := make([]DictEntry, len(d.EntriesSlice))
	copy(entries, d.EntriesSlice)
	return entries
}

// Keys returns the dict keys in insertion order.
func (d *Dict) Keys() []any {
	keys := make([]any, len(d.EntriesSlice))
	for i, entry := range d.EntriesSlice {
		keys[i] = entry.Key
	}
	return keys
}

// Values returns the dict values in insertion order.
func (d *Dict) Values() []any {
	values := make([]any, len(d.EntriesSlice))
	for i, entry := range d.EntriesSlice {
		values[i] = entry.Value
	}
	return values
}

// Clear removes all entries from the dict.
func (d *Dict) Clear() { d.EntriesSlice = nil }

// Clone returns a shallow copy of the dict.
func (d *Dict) Clone() *Dict {
	return &Dict{EntriesSlice: d.Entries()}
}

// Equal reports whether d and other contain the same entries in the same
// order with deeply equal values.
func (d *Dict) Equal(other *Dict) bool {
	if d == nil || other == nil {
		return d == other
	}
	if len(d.EntriesSlice) != len(other.EntriesSlice) {
		return false
	}
	for i := range d.EntriesSlice {
		if !dictKeyEqual(d.EntriesSlice[i].Key, other.EntriesSlice[i].Key) {
			return false
		}
		if !reflect.DeepEqual(d.EntriesSlice[i].Value, other.EntriesSlice[i].Value) {
			return false
		}
	}
	return true
}

// dictKeyEqual compares two dict keys by value, mirroring Python's equality
// for hashable values (nil, numbers, strings, bytes, tuples).
func dictKeyEqual(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if an, ok := dictNumeric(a); ok {
		if bn, ok := dictNumeric(b); ok {
			return an == bn
		}
		return false
	}
	switch av := a.(type) {
	case string:
		bv, ok := b.(string)
		return ok && av == bv
	case []byte:
		bv, ok := b.([]byte)
		return ok && bytes.Equal(av, bv)
	case Tuple:
		bv, ok := b.(Tuple)
		if !ok || len(av) != len(bv) {
			return false
		}
		for i := range av {
			if !dictKeyEqual(av[i], bv[i]) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(a, b)
}

// dictNumeric converts a Go bool or integer to a numeric key value (Python
// compares bool and int keys numerically, e.g. True == 1).
func dictNumeric(v any) (int64, bool) {
	if b, ok := v.(bool); ok {
		if b {
			return 1, true
		}
		return 0, true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int(), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		if u := rv.Uint(); u <= 1<<63-1 {
			return int64(u), true
		}
	}
	return 0, false
}

var (
	tupleType = reflect.TypeOf(Tuple(nil))
	byteType  = reflect.TypeOf(byte(0))
)

// Dump encodes a data structure into bytes.
//
// Dump is the Go equivalent of textual._binary_encode.dump. It returns an
// error wrapping ErrUnsupportedType when data (or a nested value) is not one
// of the supported types.
func Dump(data any) ([]byte, error) {
	var buffer bytes.Buffer
	switch d := data.(type) {
	case *Dict:
		if d == nil {
			buffer.WriteString("de")
			return buffer.Bytes(), nil
		}
		if err := dumpDict(&buffer, d); err != nil {
			return nil, err
		}
		return buffer.Bytes(), nil
	case Dict:
		if err := dumpDict(&buffer, &d); err != nil {
			return nil, err
		}
		return buffer.Bytes(), nil
	}
	if err := dumpValue(&buffer, reflect.ValueOf(data)); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// dumpDict encodes a Dict in insertion order.
func dumpDict(buffer *bytes.Buffer, dict *Dict) error {
	buffer.WriteByte('d')
	for _, entry := range dict.EntriesSlice {
		if err := dumpValue(buffer, reflect.ValueOf(entry.Key)); err != nil {
			return err
		}
		if err := dumpValue(buffer, reflect.ValueOf(entry.Value)); err != nil {
			return err
		}
	}
	buffer.WriteByte('e')
	return nil
}

// dumpValue recursively encodes data into buffer.
func dumpValue(buffer *bytes.Buffer, value reflect.Value) error {
	if !value.IsValid() {
		// Python None.
		buffer.WriteByte('N')
		return nil
	}
	if value.Kind() == reflect.Interface {
		if value.IsNil() {
			buffer.WriteByte('N')
			return nil
		}
		return dumpValue(buffer, value.Elem())
	}
	if value.CanInterface() {
		switch d := value.Interface().(type) {
		case *Dict:
			if d == nil {
				buffer.WriteString("de")
				return nil
			}
			return dumpDict(buffer, d)
		case Dict:
			return dumpDict(buffer, &d)
		}
	}
	switch value.Kind() {
	case reflect.Bool:
		if value.Bool() {
			buffer.WriteByte('T')
		} else {
			buffer.WriteByte('F')
		}
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		buffer.WriteByte('i')
		buffer.WriteString(strconv.FormatInt(value.Int(), 10))
		buffer.WriteByte('e')
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		buffer.WriteByte('i')
		buffer.WriteString(strconv.FormatUint(value.Uint(), 10))
		buffer.WriteByte('e')
		return nil
	case reflect.String:
		s := value.String()
		buffer.WriteByte('s')
		buffer.WriteString(strconv.Itoa(len(s)))
		buffer.WriteByte(':')
		buffer.WriteString(s)
		return nil
	case reflect.Slice:
		if value.Type() == tupleType {
			return dumpSequence(buffer, value, 't', 'e')
		}
		if value.Type().Elem().Kind() == reflect.Uint8 && value.Type().Elem() == byteType {
			// Python bytes.
			data := value.Bytes()
			buffer.WriteString(strconv.Itoa(len(data)))
			buffer.WriteByte(':')
			buffer.Write(data)
			return nil
		}
		return dumpSequence(buffer, value, 'l', 'e')
	case reflect.Array:
		return dumpSequence(buffer, value, 'l', 'e')
	case reflect.Map:
		return dumpMap(buffer, value)
	default:
		var v any
		if value.CanInterface() {
			v = value.Interface()
		}
		return fmt.Errorf("%w: %T", ErrUnsupportedType, v)
	}
}

// dumpSequence encodes a list or tuple.
func dumpSequence(buffer *bytes.Buffer, value reflect.Value, open, end byte) error {
	buffer.WriteByte(open)
	for i := 0; i < value.Len(); i++ {
		if err := dumpValue(buffer, value.Index(i)); err != nil {
			return err
		}
	}
	buffer.WriteByte(end)
	return nil
}

// dumpMap encodes a dict. Entries are sorted by encoded key (then by encoded
// value) so that the output is deterministic despite Go's random map
// iteration order.
func dumpMap(buffer *bytes.Buffer, value reflect.Value) error {
	type entry struct {
		key   []byte
		value []byte
	}
	entries := make([]entry, 0, value.Len())
	iterator := value.MapRange()
	for iterator.Next() {
		var keyBuffer bytes.Buffer
		if err := dumpValue(&keyBuffer, iterator.Key()); err != nil {
			return err
		}
		var valueBuffer bytes.Buffer
		if err := dumpValue(&valueBuffer, iterator.Value()); err != nil {
			return err
		}
		entries = append(entries, entry{key: keyBuffer.Bytes(), value: valueBuffer.Bytes()})
	}
	sort.Slice(entries, func(i, j int) bool {
		if c := bytes.Compare(entries[i].key, entries[j].key); c != 0 {
			return c < 0
		}
		return bytes.Compare(entries[i].value, entries[j].value) < 0
	})
	buffer.WriteByte('d')
	for _, e := range entries {
		buffer.Write(e.key)
		buffer.Write(e.value)
	}
	buffer.WriteByte('e')
	return nil
}

// Load loads an encoded data structure from bytes.
//
// Load is the Go equivalent of textual._binary_encode.load. Problems in the
// encoded data are reported as *DecodeError values.
//
// Decoded values have the Go types: nil, bool, int (uint64 for positive
// integers that do not fit in an int), []byte, string, []any, Tuple, and *Dict.
func Load(encoded []byte) (any, error) {
	loader := &binaryLoader{data: encoded}
	return loader.decode()
}

// binaryLoader holds the state of a decode operation.
type binaryLoader struct {
	data []byte
	pos  int
}

// getByte returns the byte at the current position and advances position.
func (l *binaryLoader) getByte() (byte, error) {
	if l.pos >= len(l.data) {
		return 0, &DecodeError{Message: "More data expected"}
	}
	b := l.data[l.pos]
	l.pos++
	return b, nil
}

// peekByte returns the byte at the current position without advancing.
// At the end of the data it returns 0, which never equals the "e" terminator
// (mirroring Python returning b"").
func (l *binaryLoader) peekByte() byte {
	if l.pos >= len(l.data) {
		return 0
	}
	return l.data[l.pos]
}

// getBytes returns size bytes of encoded data.
func (l *binaryLoader) getBytes(size int) ([]byte, error) {
	if size < 0 || l.pos+size > len(l.data) || l.pos+size < l.pos {
		return nil, &DecodeError{Message: "Missing bytes in encoded data"}
	}
	result := make([]byte, size)
	copy(result, l.data[l.pos:l.pos+size])
	l.pos += size
	return result, nil
}

// decodeInt decodes an int from the encoded data (after the "i" tag has been
// consumed).
func (l *binaryLoader) decodeInt() (any, error) {
	var intBytes []byte
	for {
		byteValue, err := l.getByte()
		if err != nil {
			return nil, err
		}
		if byteValue == 'e' {
			break
		}
		intBytes = append(intBytes, byteValue)
	}
	text := strings.TrimSpace(string(intBytes))
	if value, err := strconv.Atoi(text); err == nil {
		return value, nil
	}
	// Python ints are unbounded; fall back to uint64 for large positive
	// values that do not fit in a Go int.
	if value, err := strconv.ParseUint(text, 10, 64); err == nil {
		return value, nil
	}
	return nil, &DecodeError{Message: "Invalid integer " + strconv.Quote(string(intBytes))}
}

// decodeBytes decodes a bytes value (after the first size byte has been
// consumed). The size may be split over several bytes until a ":".
func (l *binaryLoader) decodeBytes(initial byte) ([]byte, error) {
	sizeBytes := []byte{initial}
	for {
		byteValue, err := l.getByte()
		if err != nil {
			return nil, err
		}
		if byteValue == ':' {
			break
		}
		sizeBytes = append(sizeBytes, byteValue)
	}
	size, err := strconv.Atoi(strings.TrimSpace(string(sizeBytes)))
	if err != nil {
		return nil, &DecodeError{Message: "Invalid byte length " + strconv.Quote(string(sizeBytes))}
	}
	return l.getBytes(size)
}

// decodeString decodes a UTF-8 string from the encoded data (after the "s"
// tag has been consumed).
func (l *binaryLoader) decodeString() (any, error) {
	var sizeBytes []byte
	for {
		byteValue, err := l.getByte()
		if err != nil {
			return nil, err
		}
		if byteValue == ':' {
			break
		}
		sizeBytes = append(sizeBytes, byteValue)
	}
	size, err := strconv.Atoi(strings.TrimSpace(string(sizeBytes)))
	if err != nil {
		return nil, &DecodeError{Message: "Invalid string length " + strconv.Quote(string(sizeBytes))}
	}
	data, err := l.getBytes(size)
	if err != nil {
		return nil, err
	}
	return decodeUTF8Replace(data), nil
}

// decodeList decodes a list (after the "l" tag has been consumed).
func (l *binaryLoader) decodeList() (any, error) {
	elements := []any{}
	for l.peekByte() != 'e' {
		element, err := l.decode()
		if err != nil {
			return nil, err
		}
		elements = append(elements, element)
	}
	if _, err := l.getByte(); err != nil {
		return nil, err
	}
	return elements, nil
}

// decodeTuple decodes a tuple (after the "t" tag has been consumed).
func (l *binaryLoader) decodeTuple() (any, error) {
	elements := Tuple{}
	for l.peekByte() != 'e' {
		element, err := l.decode()
		if err != nil {
			return nil, err
		}
		elements = append(elements, element)
	}
	if _, err := l.getByte(); err != nil {
		return nil, err
	}
	return elements, nil
}

// decodeDict decodes a dict (after the "d" tag has been consumed).
func (l *binaryLoader) decodeDict() (any, error) {
	elements := &Dict{}
	for l.peekByte() != 'e' {
		key, err := l.decode()
		if err != nil {
			return nil, err
		}
		value, err := l.decode()
		if err != nil {
			return nil, err
		}
		elements.Set(key, value)
	}
	if _, err := l.getByte(); err != nil {
		return nil, err
	}
	return elements, nil
}

// decode decodes the next value.
func (l *binaryLoader) decode() (any, error) {
	initial, err := l.getByte()
	if err != nil {
		return nil, err
	}
	switch initial {
	case 'i':
		return l.decodeInt()
	case 's':
		return l.decodeString()
	case 'l':
		return l.decodeList()
	case 't':
		return l.decodeTuple()
	case 'd':
		return l.decodeDict()
	case 'T':
		return true, nil
	case 'F':
		return false, nil
	case 'N':
		//nolint:nilnil // Python None decodes to a nil value without error.
		return nil, nil
	default:
		// Anything else must be the start of the length prefix of a bytes
		// value.
		return l.decodeBytes(initial)
	}
}

// decodeUTF8Replace decodes UTF-8 bytes the way Python's
// bytes.decode("utf-8", errors="replace") does: every maximal subpart of an
// ill-formed subsequence is replaced with a single U+FFFD replacement
// character.
func decodeUTF8Replace(data []byte) string {
	var builder strings.Builder
	builder.Grow(len(data))
	i := 0
	for i < len(data) {
		lead := data[i]
		if lead < 0x80 {
			builder.WriteByte(lead)
			i++
			continue
		}
		var length int
		low := byte(0x80)
		high := byte(0xBF)
		switch {
		case lead >= 0xC2 && lead <= 0xDF:
			length = 2
		case lead == 0xE0:
			length = 3
			low = 0xA0
		case lead >= 0xE1 && lead <= 0xEC:
			length = 3
		case lead == 0xED:
			length = 3
			high = 0x9F
		case lead >= 0xEE && lead <= 0xEF:
			length = 3
		case lead == 0xF0:
			length = 4
			low = 0x90
		case lead >= 0xF1 && lead <= 0xF3:
			length = 4
		case lead == 0xF4:
			length = 4
			high = 0x8F
		default:
			builder.WriteRune(utf8.RuneError)
			i++
			continue
		}
		// Find the length of the maximal valid subpart starting at i.
		end := i + 1
		valid := end < len(data) && data[end] >= low && data[end] <= high
		if valid {
			end++
			for k := 2; k < length; k++ {
				if end >= len(data) || data[end] < 0x80 || data[end] > 0xBF {
					valid = false
					break
				}
				end++
			}
		}
		if valid {
			r, size := utf8.DecodeRune(data[i:end])
			if r != utf8.RuneError || size == length {
				builder.WriteRune(r)
				i = end
				continue
			}
		}
		builder.WriteRune(utf8.RuneError)
		i = end
	}
	return builder.String()
}

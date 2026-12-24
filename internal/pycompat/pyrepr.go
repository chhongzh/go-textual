package pycompat

// pyrepr.go holds Python repr() helpers shared by the binding, reactive and
// DOM error paths. They were moved out of the root package so that the
// reactive package can depend on them without importing textual.

import (
	"fmt"
	"strings"
	"unicode"
)

// pyStrRepr formats a string like Python's repr() (used in error messages).
func StrRepr(s string) string {
	quote := byte('\'')
	if strings.ContainsRune(s, '\'') && !strings.ContainsRune(s, '"') {
		quote = '"'
	}
	var builder strings.Builder
	builder.WriteByte(quote)
	for _, r := range s {
		switch r {
		case '\\':
			builder.WriteString(`\\`)
		case '\n':
			builder.WriteString(`\n`)
		case '\r':
			builder.WriteString(`\r`)
		case '\t':
			builder.WriteString(`\t`)
		case rune(quote):
			builder.WriteByte('\\')
			builder.WriteByte(quote)
		default:
			switch {
			case r < 0x20 || r == 0x7f:
				fmt.Fprintf(&builder, `\x%02x`, r)
			case unicode.IsPrint(r):
				builder.WriteRune(r)
			case r < 0x100:
				fmt.Fprintf(&builder, `\x%02x`, r)
			case r < 0x10000:
				fmt.Fprintf(&builder, `\u%04x`, r)
			default:
				fmt.Fprintf(&builder, `\U%08x`, r)
			}
		}
	}
	builder.WriteByte(quote)
	return builder.String()
}

// pyTupleRepr formats a slice of strings like a Python tuple repr, e.g.
//
//	[]string{"a"}                   -> "('a',)"
//	[]string{"a", "b"}              -> "('a', 'b')"
func TupleRepr(items []string) string {
	parts := make([]string, len(items))
	for index, item := range items {
		parts[index] = StrRepr(item)
	}
	if len(parts) == 1 {
		return "(" + parts[0] + ",)"
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

// Package py gives Go code the semantics of the Python values the server used to keep its data in: JSON
// values (nil, bool, int64, float64, string, []any, *ojson.Object) compared, tested and printed the way
// Python compares, tests and prints them. The map, drafts and tasks are stored as JSON documents whose
// fields change between versions, so the server works on these values rather than on fixed structs.
package py

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// Dict is a JSON object with ordered keys.
type Dict = *ojson.Object

// List is a JSON array.
type List = []any

// NewDict builds a dict from key, value pairs in order.
func NewDict(pairs ...any) Dict {
	d := ojson.NewObject()
	for i := 0; i+1 < len(pairs); i += 2 {
		d.Set(pairs[i].(string), pairs[i+1])
	}
	return d
}

// Number returns a numeric value as float64 and whether it is one (bool is not, unlike Python).
func Number(v any) (float64, bool) {
	switch t := v.(type) {
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case float64:
		return t, true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	}
	return 0, false
}

// Int returns a whole number (int64 or a float without a fraction) and whether it is one.
func Int(v any) (int64, bool) {
	switch t := v.(type) {
	case int:
		return int64(t), true
	case int64:
		return t, true
	}
	return 0, false
}

// IsInt is type(v) is int in Python: a whole number that was written without a fraction.
func IsInt(v any) bool {
	_, ok := Int(v)
	return ok
}

// IntOr is the whole number v, or def.
func IntOr(v any, def int64) int64 {
	if i, ok := Int(v); ok {
		return i
	}
	if f, ok := v.(float64); ok && f == math.Trunc(f) {
		return int64(f)
	}
	return def
}

// Equal is Python's ==: dicts regardless of key order, 1 == 1.0, True == 1.
func Equal(a, b any) bool {
	if fa, ok := numeric(a); ok {
		fb, ok := numeric(b)
		return ok && fa == fb
	}
	switch x := a.(type) {
	case nil:
		return b == nil
	case string:
		y, ok := b.(string)
		return ok && x == y
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !Equal(x[i], y[i]) {
				return false
			}
		}
		return true
	case []string:
		return Equal(Strings(x), b)
	case *ojson.Object:
		y, ok := b.(*ojson.Object)
		if !ok {
			return false
		}
		if x == nil || y == nil {
			// A typed nil object (e.g. ruleFields of an element added without a "before") equals only another nil.
			return x == y
		}
		if x.Len() != y.Len() {
			return false
		}
		for _, k := range x.Keys() {
			v, ok := y.Get(k)
			if !ok || !Equal(x.Value(k), v) {
				return false
			}
		}
		return true
	}
	return false
}

// numeric treats bools as 0 and 1, as Python does in comparisons.
func numeric(v any) (float64, bool) {
	if b, ok := v.(bool); ok {
		if b {
			return 1, true
		}
		return 0, true
	}
	return Number(v)
}

// Truthy is Python's bool().
func Truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case []any:
		return len(t) > 0
	case []string:
		return len(t) > 0
	case *ojson.Object:
		return t != nil && t.Len() > 0
	}
	if f, ok := Number(v); ok {
		return f != 0
	}
	return true
}

// Str is Python's str() of a JSON value.
func Str(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case bool:
		if t {
			return "True"
		}
		return "False"
	case string:
		return t
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		return Float(t)
	case json.Number:
		return t.String()
	case error:
		return t.Error()
	}
	return Repr(v)
}

// Float is Python's repr() of a float.
func Float(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	return ojson.PyFloat(f)
}

// Repr is Python's repr() of a JSON value.
func Repr(v any) string {
	switch t := v.(type) {
	case string:
		return reprString(t)
	case []any:
		parts := make([]string, len(t))
		for i, x := range t {
			parts[i] = Repr(x)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case []string:
		return Repr(Strings(t))
	case *ojson.Object:
		parts := make([]string, 0, t.Len())
		for _, k := range t.Keys() {
			parts = append(parts, reprString(k)+": "+Repr(t.Value(k)))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return Str(v)
}

func reprString(s string) string {
	quote := "'"
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		quote = `"`
	}
	var b strings.Builder
	b.WriteString(quote)
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case string(r) == quote:
			b.WriteString(`\` + quote)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case !IsPrintable(r):
			switch {
			case r < 0x100:
				fmt.Fprintf(&b, `\x%02x`, r)
			case r < 0x10000:
				fmt.Fprintf(&b, `\u%04x`, r)
			default:
				fmt.Fprintf(&b, `\U%08x`, r)
			}
		default:
			b.WriteRune(r)
		}
	}
	b.WriteString(quote)
	return b.String()
}

// Strings turns a []string into a JSON list.
func Strings(values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

// Len is len() of a string: the number of code points.
func Len(s string) int { return utf8.RuneCountInString(s) }

// Slice is s[start:end] in code points, with Python's clamping; end < 0 means the end of the string.
func Slice(s string, start, end int) string {
	r := []rune(s)
	if end < 0 || end > len(r) {
		end = len(r)
	}
	if start < 0 {
		start = 0
	}
	if start > end {
		return ""
	}
	return string(r[start:end])
}

// IsSpace is str.isspace() for one character.
func IsSpace(r rune) bool {
	switch r {
	case '\x1c', '\x1d', '\x1e', '\x1f', '\x85':
		return true
	}
	return unicode.IsSpace(r) || unicode.Is(unicode.Zs, r)
}

// Strip is str.strip().
func Strip(s string) string { return strings.TrimFunc(s, IsSpace) }

// Split is str.split() without arguments: runs of whitespace separate the words.
func Split(s string) []string { return strings.FieldsFunc(s, IsSpace) }

// IsPrintable is str.isprintable() for one character: not a control, format, surrogate, private,
// unassigned or separator character, except the space.
func IsPrintable(r rune) bool {
	if r == ' ' {
		return true
	}
	if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Cs, unicode.Co, unicode.Zl, unicode.Zp, unicode.Zs) {
		return false
	}
	return unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S)
}

// IsDigit is str.isdigit(): every character a digit, and at least one.
func IsDigit(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) && !unicode.Is(unicode.No, r) {
			return false
		}
	}
	return true
}

// Casefold is close to str.casefold(): lower case, with the full folds of the characters that have them.
func Casefold(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case 'ß', 'ẞ':
			b.WriteString("ss")
		case 'ς':
			b.WriteRune('σ')
		case 'ﬁ':
			b.WriteString("fi")
		case 'ﬂ':
			b.WriteString("fl")
		case 'ſ':
			b.WriteRune('s')
		case 'İ':
			b.WriteString("i̇")
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// Lower is str.lower().
func Lower(s string) string { return strings.ToLower(s) }

// SortStrings sorts strings by code point, as Python does.
func SortStrings(values []string) { sort.Strings(values) }

// Round is Python's round(x, n) for the scores the server reports: the decimal nearest to x, ties to even
// in the binary value as Python's repr-based rounding does.
func Round(x float64, digits int) float64 {
	text := strconv.FormatFloat(x, 'f', digits, 64)
	f, _ := strconv.ParseFloat(text, 64)
	return f
}

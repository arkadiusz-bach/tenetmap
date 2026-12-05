// Package ojson reads and writes JSON the way Python's json module does: objects keep the order of their
// keys, numbers keep their text, and Dumps matches json.dumps(value, indent=n, ensure_ascii=False).
// The Tenetmap command line rewrites files people keep in git (.claude/settings.json, .mcp.json), so a key
// that moves or a number that changes its form would show up as a needless change.
package ojson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Object is a JSON object with its keys in order. A key set again keeps its place, as in a Python dict.
type Object struct {
	keys   []string
	values map[string]any
}

// Value is one of: nil, bool, json.Number, string, []any, *Object.

func NewObject() *Object { return &Object{values: map[string]any{}} }

func (o *Object) Keys() []string { return append([]string(nil), o.keys...) }

func (o *Object) Len() int { return len(o.keys) }

func (o *Object) Get(key string) (any, bool) {
	v, ok := o.values[key]
	return v, ok
}

// Value returns the value or nil, like dict.get.
func (o *Object) Value(key string) any { return o.values[key] }

func (o *Object) Set(key string, value any) *Object {
	if _, ok := o.values[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.values[key] = value
	return o
}

func (o *Object) Delete(key string) {
	if _, ok := o.values[key]; !ok {
		return
	}
	delete(o.values, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			break
		}
	}
}

// String returns the value as a string, or "" when it is not one.
func (o *Object) String(key string) string {
	s, _ := o.values[key].(string)
	return s
}

// Int returns a whole number value, or 0.
func (o *Object) Int(key string) int {
	if n, ok := o.values[key].(json.Number); ok {
		if i, err := n.Int64(); err == nil {
			return int(i)
		}
		if f, err := n.Float64(); err == nil {
			return int(f)
		}
	}
	return 0
}

func (o *Object) Object(key string) *Object {
	v, _ := o.values[key].(*Object)
	return v
}

func (o *Object) List(key string) []any {
	v, _ := o.values[key].([]any)
	return v
}

// Clone copies a value deeply, like json.loads(json.dumps(value)).
func Clone(v any) any {
	switch t := v.(type) {
	case *Object:
		c := NewObject()
		for _, k := range t.keys {
			c.Set(k, Clone(t.values[k]))
		}
		return c
	case []any:
		c := make([]any, len(t))
		for i, x := range t {
			c[i] = Clone(x)
		}
		return c
	}
	return v
}

// Loads parses one JSON value. Like Python, it accepts surrounding whitespace only. Numbers stay json.Number.
func Loads(data []byte) (any, error) { return load(data, false) }

// LoadsPy parses like Python's json.loads: whole numbers become int64 (json.Number when too large), others
// float64.
func LoadsPy(data []byte) (any, error) { return load(data, true) }

func load(data []byte, typed bool) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := decode(dec, typed)
	if err == nil {
		if _, end := dec.Token(); end != io.EOF {
			err = errors.New("Extra data")
		}
	}
	if err != nil {
		return nil, positioned(data, err, dec.InputOffset())
	}
	return v, nil
}

// positioned adds where the error is, in Python's form: "line 1 column 7 (char 6)".
func positioned(data []byte, err error, offset int64) error {
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) {
		offset = syntax.Offset - 1
	}
	if offset < 0 {
		offset = 0
	}
	if offset > int64(len(data)) {
		offset = int64(len(data))
	}
	before := string(data[:offset])
	line := strings.Count(before, "\n") + 1
	column := utf8.RuneCountInString(before[strings.LastIndex(before, "\n")+1:]) + 1
	return fmt.Errorf("%v: line %d column %d (char %d)", err, line, column, utf8.RuneCountInString(before))
}

func decode(dec *json.Decoder, typed bool) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		if err == io.EOF {
			return nil, errors.New("Expecting value")
		}
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			o := NewObject()
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, ok := kt.(string)
				if !ok {
					return nil, errors.New("Expecting property name enclosed in double quotes")
				}
				v, err := decode(dec, typed)
				if err != nil {
					return nil, err
				}
				o.Set(key, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return o, nil
		case '[':
			list := []any{}
			for dec.More() {
				v, err := decode(dec, typed)
				if err != nil {
					return nil, err
				}
				list = append(list, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return list, nil
		}
		return nil, fmt.Errorf("unexpected %v", t)
	case json.Number:
		if typed {
			return typedNumber(t), nil
		}
		return t, nil
	default:
		return tok, nil
	}
}

func typedNumber(n json.Number) any {
	text := n.String()
	if !strings.ContainsAny(text, ".eE") {
		if i, err := strconv.ParseInt(text, 10, 64); err == nil {
			return i
		}
		return n
	}
	f, _ := strconv.ParseFloat(text, 64) // ±Inf for out of range, as Python's float()
	return f
}

// Dumps writes a value like Python's json.dumps(value, ensure_ascii=False) with the given indent;
// indent < 0 means the compact one-line form with ", " and ": " separators.
func Dumps(v any, indent int) string {
	var b strings.Builder
	write(&b, v, indent, 0, false)
	return b.String()
}

// DumpsASCII is json.dumps(value) with its default ensure_ascii=True, in the compact one-line form.
func DumpsASCII(v any) string {
	var b strings.Builder
	write(&b, v, -1, 0, true)
	return b.String()
}

// Number formats a JSON number as Python writes it after json.loads: whole numbers as they are,
// others through float, so 1e5 becomes 100000.0.
func Number(n string) string {
	if !strings.ContainsAny(n, ".eE") {
		if n == "-0" {
			return "0"
		}
		return n
	}
	f, err := strconv.ParseFloat(n, 64)
	if err != nil && !math.IsInf(f, 0) {
		return n
	}
	return PyFloat(f)
}

// PyFloat is Python's repr() of a float, as json.dumps writes it.
func PyFloat(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	}
	e := strconv.FormatFloat(f, 'e', -1, 64) // e.g. -1.2345e+17
	sign := ""
	if strings.HasPrefix(e, "-") {
		sign, e = "-", e[1:]
	}
	mant, expText, _ := strings.Cut(e, "e")
	exp, _ := strconv.Atoi(expText)
	digits := strings.Replace(mant, ".", "", 1)
	if exp >= -4 && exp < 16 {
		var out string
		if exp >= 0 {
			if len(digits) <= exp+1 {
				out = digits + strings.Repeat("0", exp+1-len(digits)) + ".0"
			} else {
				out = digits[:exp+1] + "." + digits[exp+1:]
			}
		} else {
			out = "0." + strings.Repeat("0", -exp-1) + digits
		}
		return sign + out
	}
	m := digits[:1]
	if len(digits) > 1 {
		m += "." + digits[1:]
	}
	es := "+"
	if exp < 0 {
		es, exp = "-", -exp
	}
	return fmt.Sprintf("%s%se%s%02d", sign, m, es, exp)
}

// DumpsCompact is json.dumps(value, ensure_ascii=False, separators=(",", ":")), the form stored in the database.
func DumpsCompact(v any) string {
	var b strings.Builder
	writeSep(&b, v, -1, 0, false, ",", ":")
	return b.String()
}

func write(b *strings.Builder, v any, indent, level int, ascii bool) {
	itemSep, keySep := ", ", ": "
	if indent >= 0 {
		itemSep = ","
	}
	writeSep(b, v, indent, level, ascii, itemSep, keySep)
}

func writeSep(b *strings.Builder, v any, indent, level int, ascii bool, itemSep, keySep string) {
	newline := func(l int) {
		if indent >= 0 {
			b.WriteByte('\n')
			b.WriteString(strings.Repeat(" ", indent*l))
		}
	}
	switch t := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if t {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case json.Number:
		b.WriteString(Number(t.String()))
	case int:
		b.WriteString(strconv.Itoa(t))
	case int64:
		b.WriteString(strconv.FormatInt(t, 10))
	case float64:
		b.WriteString(PyFloat(t))
	case string:
		writeString(b, t, ascii)
	case []string:
		list := make([]any, len(t))
		for i, s := range t {
			list[i] = s
		}
		writeSep(b, list, indent, level, ascii, itemSep, keySep)
	case []any:
		if len(t) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteByte('[')
		for i, x := range t {
			if i > 0 {
				b.WriteString(itemSep)
			}
			newline(level + 1)
			writeSep(b, x, indent, level+1, ascii, itemSep, keySep)
		}
		newline(level)
		b.WriteByte(']')
	case *Object:
		if t == nil { // a missing dict, None in Python
			b.WriteString("null")
			return
		}
		if t.Len() == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteByte('{')
		for i, k := range t.keys {
			if i > 0 {
				b.WriteString(itemSep)
			}
			newline(level + 1)
			writeString(b, k, ascii)
			b.WriteString(keySep)
			writeSep(b, t.values[k], indent, level+1, ascii, itemSep, keySep)
		}
		newline(level)
		b.WriteByte('}')
	default:
		panic(fmt.Sprintf("ojson: cannot write %T", v))
	}
}

// WriteString writes a JSON string as Python does with ensure_ascii=False: only the quote, the backslash
// and control characters are escaped.
func WriteString(b *strings.Builder, s string) { writeString(b, s, false) }

func writeString(b *strings.Builder, s string, ascii bool) {
	b.WriteByte('"')
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			b.WriteString(`�`)
			i++
			continue
		}
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if r < 0x20 || (ascii && r > 0x7e && r <= 0xffff) {
				fmt.Fprintf(b, `\u%04x`, r)
			} else if ascii && r > 0xffff {
				r -= 0x10000
				fmt.Fprintf(b, `\u%04x\u%04x`, 0xd800+(r>>10), 0xdc00+(r&0x3ff))
			} else {
				b.WriteString(s[i : i+size])
			}
		}
		i += size
	}
	b.WriteByte('"')
}

// Quote returns s as a JSON string, the TOML basic string form the CLI writes.
func Quote(s string) string {
	var b strings.Builder
	WriteString(&b, s)
	return b.String()
}

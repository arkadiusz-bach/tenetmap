// Package toml reads TOML 1.0 documents into maps, enough to check .codex/config.toml the way
// Python's tomllib does in the command line: a document either parses or gives an error.
// Dates and times are kept as their text; the command line never reads them.
package toml

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Table is a TOML table.
type Table = map[string]any

// Error is a parse error with its line.
type Error struct {
	Line int
	Msg  string
}

func (e *Error) Error() string { return fmt.Sprintf("%s (at line %d)", e.Msg, e.Line) }

type parser struct {
	src     string
	pos     int
	line    int
	root    Table
	headers map[string]bool // tables defined by a [header]
	dotted  map[string]bool // tables made by dotted keys
	inline  map[string]bool // inline tables and static arrays, which cannot be extended
}

// Parse parses a whole document.
func Parse(src string) (Table, error) {
	if !utf8.ValidString(src) {
		return nil, &Error{1, "invalid UTF-8"}
	}
	p := &parser{src: src, line: 1, root: Table{}, headers: map[string]bool{}, dotted: map[string]bool{}, inline: map[string]bool{}}
	if err := p.document(); err != nil {
		return nil, err
	}
	return p.root, nil
}

func (p *parser) fail(format string, args ...any) error {
	return &Error{p.line, fmt.Sprintf(format, args...)}
}

func (p *parser) peek() byte {
	if p.pos < len(p.src) {
		return p.src[p.pos]
	}
	return 0
}

func (p *parser) eof() bool { return p.pos >= len(p.src) }

func (p *parser) skipSpace() {
	for !p.eof() && (p.peek() == ' ' || p.peek() == '\t') {
		p.pos++
	}
}

// skipComment skips a comment up to the end of the line.
func (p *parser) skipComment() error {
	if p.peek() != '#' {
		return nil
	}
	for !p.eof() && p.peek() != '\n' {
		c := p.peek()
		if c == '\r' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '\n' {
			break
		}
		if (c < 0x20 && c != '\t') || c == 0x7f {
			return p.fail("invalid control character in comment")
		}
		p.pos++
	}
	return nil
}

// endOfLine expects only space, a comment and a newline (or the end).
func (p *parser) endOfLine() error {
	p.skipSpace()
	if err := p.skipComment(); err != nil {
		return err
	}
	if p.eof() {
		return nil
	}
	if p.peek() == '\r' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '\n' {
		p.pos += 2
		p.line++
		return nil
	}
	if p.peek() == '\n' {
		p.pos++
		p.line++
		return nil
	}
	return p.fail("expected the end of the line")
}

func (p *parser) document() error {
	current := p.root
	currentPath := ""
	for !p.eof() {
		p.skipSpace()
		switch c := p.peek(); {
		case c == '#' || c == '\n' || c == '\r':
			if err := p.endOfLine(); err != nil {
				return err
			}
			continue
		case c == 0:
			continue
		case c == '[':
			array := strings.HasPrefix(p.src[p.pos:], "[[")
			if array {
				p.pos += 2
			} else {
				p.pos++
			}
			p.skipSpace()
			keys, err := p.key()
			if err != nil {
				return err
			}
			p.skipSpace()
			closing := "]"
			if array {
				closing = "]]"
			}
			if !strings.HasPrefix(p.src[p.pos:], closing) {
				return p.fail("expected %s", closing)
			}
			p.pos += len(closing)
			if array {
				current, err = p.arrayTable(keys)
			} else {
				current, err = p.table(keys)
			}
			if err != nil {
				return err
			}
			currentPath = pathOf(keys)
			if err := p.endOfLine(); err != nil {
				return err
			}
		default:
			if err := p.keyValue(current, currentPath); err != nil {
				return err
			}
			if err := p.endOfLine(); err != nil {
				return err
			}
		}
	}
	return nil
}

func pathOf(keys []string) string {
	quoted := make([]string, len(keys))
	for i, k := range keys {
		quoted[i] = strconv.Quote(k)
	}
	return strings.Join(quoted, ".")
}

func join(base, key string) string {
	if base == "" {
		return strconv.Quote(key)
	}
	return base + "." + strconv.Quote(key)
}

// descend walks to the table at keys[:n], creating implicit tables; arrays of tables lead to their last table.
func (p *parser) descend(keys []string) (Table, string, error) {
	t := p.root
	path := ""
	for _, k := range keys {
		path = join(path, k)
		switch v := t[k].(type) {
		case nil:
			n := Table{}
			t[k] = n
			t = n
		case Table:
			if p.inline[path] {
				return nil, "", p.fail("cannot extend an inline table")
			}
			t = v
		case []any:
			if p.inline[path] || len(v) == 0 {
				return nil, "", p.fail("cannot extend a static array")
			}
			last, ok := v[len(v)-1].(Table)
			if !ok {
				return nil, "", p.fail("cannot extend a static array")
			}
			t = last
		default:
			return nil, "", p.fail("key %q is already a value", k)
		}
	}
	return t, path, nil
}

func (p *parser) table(keys []string) (Table, error) {
	parent, base, err := p.descend(keys[:len(keys)-1])
	if err != nil {
		return nil, err
	}
	last := keys[len(keys)-1]
	path := join(base, last)
	switch v := parent[last].(type) {
	case nil:
		t := Table{}
		parent[last] = t
		p.markHeader(path)
		return t, nil
	case Table:
		if p.headers[path] || p.inline[path] || p.dotted[path] {
			return nil, p.fail("table %s defined twice", path)
		}
		p.markHeader(path)
		return v, nil
	default:
		return nil, p.fail("key %s is already defined", path)
	}
}

func (p *parser) arrayTable(keys []string) (Table, error) {
	parent, base, err := p.descend(keys[:len(keys)-1])
	if err != nil {
		return nil, err
	}
	last := keys[len(keys)-1]
	path := join(base, last)
	t := Table{}
	switch v := parent[last].(type) {
	case nil:
		parent[last] = []any{t}
	case []any:
		if p.inline[path] {
			return nil, p.fail("cannot append to a static array")
		}
		parent[last] = append(v, t)
	default:
		return nil, p.fail("key %s is already defined", path)
	}
	// Tables below an element of an array of tables start fresh for each element.
	for k := range p.headers {
		if strings.HasPrefix(k, path+".") {
			delete(p.headers, k)
		}
	}
	for k := range p.dotted {
		if strings.HasPrefix(k, path+".") {
			delete(p.dotted, k)
		}
	}
	return t, nil
}

func (p *parser) markHeader(path string) {
	if p.headers == nil {
		p.headers = map[string]bool{}
	}
	p.headers[path] = true
}

func (p *parser) keyValue(t Table, base string) error {
	keys, err := p.key()
	if err != nil {
		return err
	}
	p.skipSpace()
	if p.peek() != '=' {
		return p.fail("expected '=' after a key")
	}
	p.pos++
	p.skipSpace()
	value, err := p.value(join(base, keys[0]))
	if err != nil {
		return err
	}
	path := base
	for _, k := range keys[:len(keys)-1] {
		path = join(path, k)
		switch v := t[k].(type) {
		case nil:
			n := Table{}
			t[k] = n
			p.markDotted(path)
			t = n
		case Table:
			if p.inline[path] || (p.headers[path] && !p.dotted[path]) {
				return p.fail("cannot extend table %s with a dotted key", path)
			}
			t = v
		default:
			return p.fail("key %s is already a value", path)
		}
	}
	last := keys[len(keys)-1]
	if _, ok := t[last]; ok {
		return p.fail("key %s defined twice", join(path, last))
	}
	full := join(path, last)
	if _, ok := value.(Table); ok {
		p.inline[full] = true
	}
	if _, ok := value.([]any); ok {
		p.inline[full] = true
	}
	t[last] = value
	return nil
}

func (p *parser) markDotted(path string) {
	if p.dotted == nil {
		p.dotted = map[string]bool{}
	}
	p.dotted[path] = true
}

func isBare(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}

func (p *parser) key() ([]string, error) {
	var keys []string
	for {
		p.skipSpace()
		var k string
		switch c := p.peek(); {
		case c == '"':
			s, err := p.basicString()
			if err != nil {
				return nil, err
			}
			k = s
		case c == '\'':
			s, err := p.literalString()
			if err != nil {
				return nil, err
			}
			k = s
		case isBare(c):
			start := p.pos
			for !p.eof() && isBare(p.peek()) {
				p.pos++
			}
			k = p.src[start:p.pos]
		default:
			return nil, p.fail("invalid key")
		}
		keys = append(keys, k)
		p.skipSpace()
		if p.peek() != '.' {
			return keys, nil
		}
		p.pos++
	}
}

func (p *parser) value(path string) (any, error) {
	switch c := p.peek(); {
	case strings.HasPrefix(p.src[p.pos:], `"""`):
		return p.multilineBasic()
	case strings.HasPrefix(p.src[p.pos:], "'''"):
		return p.multilineLiteral()
	case c == '"':
		return p.basicString()
	case c == '\'':
		return p.literalString()
	case c == '[':
		return p.array(path)
	case c == '{':
		return p.inlineTable(path)
	case strings.HasPrefix(p.src[p.pos:], "true"):
		p.pos += 4
		return true, nil
	case strings.HasPrefix(p.src[p.pos:], "false"):
		p.pos += 5
		return false, nil
	default:
		return p.scalar()
	}
}

// scalar reads a number or a date/time and checks its form.
func (p *parser) scalar() (any, error) {
	start := p.pos
	for !p.eof() {
		c := p.peek()
		if isBare(c) || c == '.' || c == '+' || c == ':' {
			p.pos++
			continue
		}
		// A space between a date and a time.
		if c == ' ' && p.pos-start == 10 && p.pos+1 < len(p.src) && p.src[p.pos+1] >= '0' && p.src[p.pos+1] <= '9' &&
			strings.Count(p.src[start:p.pos], "-") == 2 {
			p.pos++
			continue
		}
		break
	}
	text := p.src[start:p.pos]
	if text == "" {
		return nil, p.fail("invalid value")
	}
	switch text {
	case "inf", "+inf", "-inf", "nan", "+nan", "-nan":
		return text, nil
	}
	clean := strings.ReplaceAll(text, "_", "")
	if strings.Contains(text, "__") || strings.HasPrefix(text, "_") || strings.HasSuffix(text, "_") {
		return nil, p.fail("invalid number %s", text)
	}
	for _, prefix := range []string{"0x", "0o", "0b"} {
		if strings.HasPrefix(clean, prefix) {
			base := map[string]int{"0x": 16, "0o": 8, "0b": 2}[prefix]
			if n, err := strconv.ParseInt(clean[2:], base, 64); err == nil && clean[2:] != "" && clean[2] != '+' && clean[2] != '-' {
				return n, nil
			}
			return nil, p.fail("invalid number %s", text)
		}
	}
	if n, err := strconv.ParseInt(clean, 10, 64); err == nil {
		digits := strings.TrimLeft(clean, "+-")
		if len(digits) > 1 && digits[0] == '0' {
			return nil, p.fail("leading zero in %s", text)
		}
		return n, nil
	}
	if isFloat(clean) {
		f, _ := strconv.ParseFloat(clean, 64)
		return f, nil
	}
	if isDateTime(text) {
		return text, nil
	}
	return nil, p.fail("invalid value %s", text)
}

func isFloat(s string) bool {
	t := strings.TrimLeft(s, "+-")
	if len(s)-len(t) > 1 || t == "" || !(t[0] >= '0' && t[0] <= '9') {
		return false
	}
	intPart := t
	if i := strings.IndexAny(t, ".eE"); i >= 0 {
		intPart = t[:i]
	} else {
		return false
	}
	if len(intPart) > 1 && intPart[0] == '0' {
		return false
	}
	if strings.Contains(t, ".") {
		i := strings.Index(t, ".")
		if i+1 >= len(t) || !(t[i+1] >= '0' && t[i+1] <= '9') {
			return false
		}
	}
	_, err := strconv.ParseFloat(s, 64)
	return err == nil && !strings.ContainsAny(t, "xXpP")
}

func isDateTime(s string) bool {
	digits := func(t string) bool {
		for i := 0; i < len(t); i++ {
			if t[i] < '0' || t[i] > '9' {
				return false
			}
		}
		return t != ""
	}
	date := func(t string) bool {
		return len(t) == 10 && digits(t[0:4]) && t[4] == '-' && digits(t[5:7]) && t[7] == '-' && digits(t[8:10])
	}
	timeOf := func(t string) bool {
		if len(t) < 8 || !digits(t[0:2]) || t[2] != ':' || !digits(t[3:5]) || t[5] != ':' || !digits(t[6:8]) {
			return false
		}
		rest := t[8:]
		if strings.HasPrefix(rest, ".") {
			i := 1
			for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
				i++
			}
			if i == 1 {
				return false
			}
			rest = rest[i:]
		}
		switch {
		case rest == "", rest == "Z", rest == "z":
			return true
		case len(rest) == 6 && (rest[0] == '+' || rest[0] == '-') && digits(rest[1:3]) && rest[3] == ':' && digits(rest[4:6]):
			return true
		}
		return false
	}
	if date(s) {
		return true
	}
	if timeOf(s) && !strings.ContainsAny(s[8:], "Zz+-") {
		return true
	}
	if len(s) > 11 && date(s[:10]) && (s[10] == 'T' || s[10] == 't' || s[10] == ' ') {
		return timeOf(s[11:])
	}
	return false
}

func (p *parser) skipArraySpace() error {
	for !p.eof() {
		switch p.peek() {
		case ' ', '\t':
			p.pos++
		case '\n':
			p.pos++
			p.line++
		case '\r':
			if p.pos+1 < len(p.src) && p.src[p.pos+1] == '\n' {
				p.pos += 2
				p.line++
			} else {
				return p.fail("invalid carriage return")
			}
		case '#':
			if err := p.skipComment(); err != nil {
				return err
			}
		default:
			return nil
		}
	}
	return nil
}

func (p *parser) array(path string) (any, error) {
	p.pos++
	list := []any{}
	for {
		if err := p.skipArraySpace(); err != nil {
			return nil, err
		}
		if p.peek() == ']' {
			p.pos++
			return list, nil
		}
		v, err := p.value(path)
		if err != nil {
			return nil, err
		}
		list = append(list, v)
		if err := p.skipArraySpace(); err != nil {
			return nil, err
		}
		switch p.peek() {
		case ',':
			p.pos++
		case ']':
			p.pos++
			return list, nil
		default:
			return nil, p.fail("expected ',' or ']' in an array")
		}
	}
}

func (p *parser) inlineTable(path string) (any, error) {
	p.pos++
	t := Table{}
	p.skipSpace()
	if p.peek() == '}' {
		p.pos++
		return t, nil
	}
	for {
		p.skipSpace()
		if err := p.keyValue(t, path); err != nil {
			return nil, err
		}
		p.skipSpace()
		switch p.peek() {
		case ',':
			p.pos++
		case '}':
			p.pos++
			return t, nil
		default:
			return nil, p.fail("expected ',' or '}' in an inline table")
		}
	}
}

func (p *parser) literalString() (string, error) {
	p.pos++
	start := p.pos
	for !p.eof() && p.peek() != '\'' {
		c := p.peek()
		if c == '\n' || (c < 0x20 && c != '\t') || c == 0x7f {
			return "", p.fail("invalid character in a literal string")
		}
		p.pos++
	}
	if p.eof() {
		return "", p.fail("unterminated string")
	}
	s := p.src[start:p.pos]
	p.pos++
	return s, nil
}

func (p *parser) multilineLiteral() (string, error) {
	p.pos += 3
	p.skipFirstNewline()
	end := strings.Index(p.src[p.pos:], "'''")
	if end < 0 {
		return "", p.fail("unterminated string")
	}
	// Up to two quotes may stand right before the closing delimiter.
	for extra := 0; extra < 2 && p.pos+end+3 < len(p.src) && p.src[p.pos+end+3] == '\''; extra++ {
		end++
	}
	s := p.src[p.pos : p.pos+end]
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 0x20 && c != '\t' && c != '\n' && c != '\r') || c == 0x7f {
			return "", p.fail("invalid character in a string")
		}
	}
	p.line += strings.Count(s, "\n")
	p.pos += end + 3
	return s, nil
}

func (p *parser) skipFirstNewline() {
	if strings.HasPrefix(p.src[p.pos:], "\r\n") {
		p.pos += 2
		p.line++
	} else if p.peek() == '\n' {
		p.pos++
		p.line++
	}
}

func (p *parser) escape(b *strings.Builder) error {
	p.pos++ // the backslash
	if p.eof() {
		return p.fail("unterminated escape")
	}
	c := p.peek()
	p.pos++
	switch c {
	case 'b':
		b.WriteByte('\b')
	case 't':
		b.WriteByte('\t')
	case 'n':
		b.WriteByte('\n')
	case 'f':
		b.WriteByte('\f')
	case 'r':
		b.WriteByte('\r')
	case '"':
		b.WriteByte('"')
	case '\\':
		b.WriteByte('\\')
	case 'u', 'U':
		n := 4
		if c == 'U' {
			n = 8
		}
		if p.pos+n > len(p.src) {
			return p.fail("invalid unicode escape")
		}
		v, err := strconv.ParseUint(p.src[p.pos:p.pos+n], 16, 32)
		if err != nil || v > 0x10FFFF || (v >= 0xD800 && v <= 0xDFFF) {
			return p.fail("invalid unicode escape")
		}
		b.WriteRune(rune(v))
		p.pos += n
	default:
		return p.fail("invalid escape")
	}
	return nil
}

func (p *parser) basicString() (string, error) {
	p.pos++
	var b strings.Builder
	for {
		if p.eof() {
			return "", p.fail("unterminated string")
		}
		c := p.peek()
		switch {
		case c == '"':
			p.pos++
			return b.String(), nil
		case c == '\\':
			if err := p.escape(&b); err != nil {
				return "", err
			}
		case c == '\n' || (c < 0x20 && c != '\t') || c == 0x7f:
			return "", p.fail("invalid character in a string")
		default:
			b.WriteByte(c)
			p.pos++
		}
	}
}

func (p *parser) multilineBasic() (string, error) {
	p.pos += 3
	p.skipFirstNewline()
	var b strings.Builder
	for {
		if p.eof() {
			return "", p.fail("unterminated string")
		}
		if strings.HasPrefix(p.src[p.pos:], `"""`) {
			// Up to two quotes may stand right before the closing delimiter.
			extra := 0
			for extra < 2 && p.pos+3+extra < len(p.src) && p.src[p.pos+3+extra] == '"' {
				extra++
			}
			b.WriteString(strings.Repeat(`"`, extra))
			p.pos += 3 + extra
			return b.String(), nil
		}
		c := p.peek()
		switch {
		case c == '\\':
			// A line-ending backslash trims the newline and the whitespace after it.
			rest := p.pos + 1
			for rest < len(p.src) && (p.src[rest] == ' ' || p.src[rest] == '\t') {
				rest++
			}
			if rest < len(p.src) && (p.src[rest] == '\n' || strings.HasPrefix(p.src[rest:], "\r\n")) {
				p.pos = rest
				for !p.eof() {
					switch p.peek() {
					case ' ', '\t', '\r':
						p.pos++
						continue
					case '\n':
						p.pos++
						p.line++
						continue
					}
					break
				}
				continue
			}
			if err := p.escape(&b); err != nil {
				return "", err
			}
		case c == '\n':
			b.WriteByte(c)
			p.pos++
			p.line++
		case c == '\r' && strings.HasPrefix(p.src[p.pos:], "\r\n"):
			b.WriteString("\r\n")
			p.pos += 2
			p.line++
		case (c < 0x20 && c != '\t') || c == 0x7f:
			return "", p.fail("invalid character in a string")
		default:
			b.WriteByte(c)
			p.pos++
		}
	}
}

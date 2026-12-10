package logicgen

// The grammar of one @logic annotation (docs/logic-annotation-spec.md):
//
//	annotation = opener , { " " } , "@logic" , " " , body , [ closer ] ;
//	body       = "ignore" , [ ":" ] , { any } | kind , { " " , item } ;
//	item       = text | target | attribute | word ;
//	text       = '"' , { any - '"' } , '"' ;
//	target     = "->" , { " " } , ( name | text ) ;
//	attribute  = key , "=" , ( text | value ) ;
//
// What each kind takes (its words, its text, its target and its attributes) is the table specs below; parseLine
// reports every departure from it with the column and the syntax of the kind, so an agent sees at once what to fix.

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// need says whether a part of an annotation is not allowed, optional or required.
type need int

const (
	none need = iota
	optional
	required
)

// spec is what a kind of annotation takes.
type spec struct {
	word   need     // the bare word: the name of a function, an element or an error, ok/err of an end
	words  []string // when given, the only values the word may take
	flags  []string // bare words allowed besides it (fn: partial)
	text   need
	target need
	keys   []string // the attributes it takes; s.<scenario> is allowed wherever s is; nil with anyKey: any
	anyKey bool
	syntax string
}

var (
	nodeKeys = []string{"s", "only"}
	specs    = map[string]spec{
		"fn": {word: required, flags: []string{"partial"}, keys: []string{"start", "entry", "lane", "el", "partial"},
			syntax: `fn Name [start=ID[:N],…] [entry=KEY,…] [partial] [lane=NAME] [el=ELEMENT]`},
		"from": {word: required, text: required, keys: nodeKeys,
			syntax: `from Element "text" [s=N,…] [only=ID,…]`},
		"act": {text: required, keys: nodeKeys,
			syntax: `act "text" [s=N,…] [only=ID,…]`},
		"call": {text: required, target: required, keys: append([]string{"into"}, nodeKeys...),
			syntax: `call "text" -> Class.method|"contract:key" [into=NAME|none] [s=N,…] [only=ID,…]`},
		"if": {text: required, keys: append([]string{"then", "else", "v", "ev"}, nodeKeys...),
			syntax: `if "question" [then=GUARD] [else=GUARD] [v="variant"] [ev="variant"] [s=N,…] [only=ID,…]`},
		"else":  {syntax: `else`},
		"loop":  {text: required, keys: nodeKeys, syntax: `loop "condition" [s=N,…] [only=ID,…]`},
		"tx":    {text: required, keys: nodeKeys, syntax: `tx "text" [s=N,…] [only=ID,…]`},
		"catch": {keys: []string{"only"}, syntax: `catch [only=ID,…]`},
		"raise": {word: required, text: optional, keys: append([]string{"up"}, nodeKeys...),
			syntax: `raise ErrorName ["text"] [up=N,…] [s=N,…] [only=ID,…]`},
		"end": {word: optional, words: []string{"ok", "err"}, text: optional, keys: nodeKeys,
			syntax: `end ok|err ["text"] [s=N,…] [only=ID,…]`},
		"error":  {word: required, anyKey: true, syntax: `error ErrorName key=value …`},
		"ignore": {syntax: `ignore[: reason]`},
	}
)

// kindNames are the kinds in order, for the hints.
func kindNames() []string { return kindList }

var kindList = func() []string {
	out := make([]string, 0, len(specs))
	for k := range specs {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}()

// token is a piece of the text of an annotation and its byte offset in that text.
type token struct {
	s  string
	at int
}

// lex splits the text of an annotation: "quoted texts", key=value (the value may be quoted), -> and bare words. On
// an unclosed quote it gives the offset of the quote.
func lex(s string) ([]token, int, error) {
	var out []token
	for i := 0; i < len(s); {
		switch {
		case s[i] == ' ' || s[i] == '\t':
			i++
		case s[i] == '"':
			j := strings.IndexByte(s[i+1:], '"')
			if j < 0 {
				return out, i, fmt.Errorf("unclosed quote")
			}
			out = append(out, token{s[i : i+j+2], i})
			i += j + 2
		default:
			j := i
			for j < len(s) && s[j] != ' ' && s[j] != '\t' {
				if s[j] == '"' { // key="value with spaces"
					k := strings.IndexByte(s[j+1:], '"')
					if k < 0 {
						return out, j, fmt.Errorf("unclosed quote")
					}
					j += k + 2
					continue
				}
				j++
			}
			out = append(out, token{s[i:j], i})
			i = j
		}
	}
	return out, 0, nil
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

// parseLine reads the annotation c found in line into a, and reports what departs from the grammar: an error the
// annotation cannot be read past sets a.broken and leaves it out, the others leave it in so that one mistake does
// not orphan the annotations below it.
func (a *Ann) parseLine(line string, c comment) []Problem {
	var out []Problem
	col := func(offset int) int { return utf8.RuneCountInString(line[:min(offset, len(line))]) + 1 }
	report := func(offset int, hint, format string, args ...any) {
		out = append(out, Problem{File: a.File, Line: a.Line, Error: true, Col: col(offset), Msg: fmt.Sprintf(format, args...), Hint: hint})
	}
	if c.glued {
		a.broken = true
		report(c.at, "write a space after @logic: @logic "+strings.TrimPrefix(line[c.at+len("@logic"):], " "), "@logic is glued to the next word")
		return out
	}
	if c.unclosed != "" {
		closer := map[string]string{"/*": "*/", "<!--": "-->"}[c.unclosed]
		report(len(line), "close the comment on the same line: … "+closer, "the comment %s is not closed on the line of the annotation", c.unclosed)
	}
	text := c.text
	toks, bad, err := lex(text)
	if err != nil {
		a.broken = true
		report(c.textAt+bad, `close the text with "`, "%s", err.Error())
		return out
	}
	if len(toks) == 0 {
		a.broken = true
		report(c.at, "kinds: "+strings.Join(kindNames(), ", "), "no kind after @logic")
		return out
	}
	// "ignore: the reason" — a colon after the kind starts free text, kept as the reason
	first := toks[0].s
	a.Kind = strings.TrimSuffix(first, ":")
	sp, ok := specs[a.Kind]
	if !ok {
		a.broken = true
		hint := "kinds: " + strings.Join(kindNames(), ", ")
		if near := nearest(a.Kind, kindNames()); near != "" {
			hint = fmt.Sprintf("did you mean %q? %s", near, specs[near].syntax)
		}
		report(c.textAt+toks[0].at, hint, "unknown kind %q", a.Kind)
		a.Kind = ""
		return out
	}
	a.KV = map[string]string{}
	if a.Kind == "ignore" || strings.HasSuffix(first, ":") {
		_, a.Label, _ = strings.Cut(text, first)
		a.Label = strings.TrimSpace(a.Label)
		if a.Kind != "ignore" {
			report(c.textAt+toks[0].at, sp.syntax, "only ignore takes a colon and free text after its kind")
		}
		return out
	}
	at := func(t token) int { return c.textAt + t.at }
	for i := 1; i < len(toks); i++ {
		t := toks[i]
		switch {
		case t.s == "->" || strings.HasPrefix(t.s, "->"):
			target := strings.TrimPrefix(t.s, "->")
			if target == "" {
				if i+1 >= len(toks) {
					report(at(t), sp.syntax, "nothing after ->")
					continue
				}
				i++
				target = toks[i].s
			}
			if sp.target == none {
				report(at(t), sp.syntax, "%s takes no target (->)", a.Kind)
			} else if a.Target != "" {
				report(at(t), sp.syntax, "a second target %s", target)
			}
			a.Target = unquote(target) // a contract key may be quoted: -> "http:POST /v1/payments"
		case strings.HasPrefix(t.s, "\""):
			switch {
			case sp.text == none:
				report(at(t), sp.syntax, "%s takes no text", a.Kind)
			case a.Label != "":
				report(at(t), sp.syntax, "a second text %s: one annotation has one text", t.s)
			}
			if a.Label == "" {
				a.Label = unquote(t.s)
			}
		case strings.Contains(t.s, "="):
			k, v, _ := strings.Cut(t.s, "=")
			v = unquote(v)
			if _, dup := a.KV[k]; dup {
				report(at(t), sp.syntax, "the attribute %s is given twice", k)
			}
			a.KV[k] = v
			if msg, hint := checkKey(a.Kind, sp, k, v); msg != "" {
				report(at(t), hint, "%s", msg)
			}
		default:
			switch {
			case contains(sp.flags, t.s):
				a.Words = append(a.Words, t.s)
			case sp.word == none:
				hint := sp.syntax
				if strings.ContainsAny(t.s, " ") || sp.text != none {
					hint = fmt.Sprintf(`put the text in quotes: %s "%s"`, a.Kind, t.s)
				}
				report(at(t), hint, "%s takes no word %q", a.Kind, t.s)
			case len(a.Words) > 0 && !contains(sp.flags, a.Words[0]) || len(sp.words) > 0 && !contains(sp.words, t.s):
				hint := sp.syntax
				if len(a.Words) > 0 {
					hint = fmt.Sprintf(`put the text in quotes: "%s"`, t.s)
				}
				report(at(t), hint, "%s does not take the word %q here", a.Kind, t.s)
			default:
				// the name stands first: fn partial Name is fn Name partial
				a.Words = append([]string{t.s}, a.Words...)
			}
		}
	}
	end := len(line)
	if sp.word == required && a.Name() == "" {
		report(end, sp.syntax, "%s without its name", a.Kind)
	}
	if sp.text == required && a.Label == "" {
		report(end, sp.syntax, "%s without its \"text\"", a.Kind)
	}
	if sp.target == required && a.Target == "" {
		report(end, sp.syntax, "%s without its target (-> Class.method or -> \"contract:key\")", a.Kind)
	}
	return out
}

// checkKey tells what is wrong with the attribute k=v of an annotation of the given kind, and how to write it.
func checkKey(kind string, sp spec, k, v string) (msg, hint string) {
	if sp.anyKey {
		return "", ""
	}
	known := contains(sp.keys, k) || strings.HasPrefix(k, "s.") && contains(sp.keys, "s") && len(k) > 2
	if !known {
		hint = sp.syntax
		candidates := append([]string{}, sp.keys...)
		for alias, key := range keyAliases {
			if contains(sp.keys, key) {
				candidates = append(candidates, alias)
			}
		}
		if near := nearest(k, candidates); near != "" {
			if key, ok := keyAliases[near]; ok {
				near = key
			}
			hint = fmt.Sprintf("did you mean %s=? %s", near, sp.syntax)
		}
		return fmt.Sprintf("%s takes no attribute %s", kind, k), hint
	}
	if v == "" {
		return fmt.Sprintf("the attribute %s has no value", k), sp.syntax
	}
	switch {
	case k == "s" || k == "up" || strings.HasPrefix(k, "s."):
		for _, p := range strings.Split(v, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(p)); err != nil || n < 1 {
				return fmt.Sprintf("%s=%s: the steps are numbers from 1, separated by commas", k, v), k + "=4,5"
			}
		}
	case k == "start":
		for _, p := range splitList(v) {
			if _, n, ok := strings.Cut(p, ":"); ok {
				if i, err := strconv.Atoi(n); err != nil || i < 1 {
					return fmt.Sprintf("start=%s: the part after : is a number from 1", p), "start=ID or start=ID:2"
				}
			}
		}
	case k == "partial" && v != "true":
		return "partial takes no value other than true", "write partial alone"
	}
	return "", ""
}

// keyAliases are the words an agent may write for an attribute, for the hint: step=3 is s=3.
var keyAliases = map[string]string{"step": "s", "steps": "s", "krok": "s", "kroki": "s", "variant": "v",
	"wariant": "v", "yes": "then", "no": "else", "starts": "start", "entries": "entry", "lanes": "lane"}

// nearest is the candidate closest to s, when it is close enough to be a typo of it.
func nearest(s string, candidates []string) string {
	best, dist := "", 1<<30
	for _, c := range candidates {
		if d := distance(strings.ToLower(s), c); d < dist {
			best, dist = c, d
		}
	}
	if dist <= max(1, min(2, len(best)/2)) {
		return best
	}
	return ""
}

// distance is the Levenshtein distance of two words.
func distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

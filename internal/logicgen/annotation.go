// Package logicgen generates the logic of a scenario (the view Logic of the scenario map, src/scenarioLogic.mjs) from
// annotations @logic in comments of the code, and checks that the annotations and the stored logic still match the code.
//
// The annotations do not depend on the language: the scanner reads only comments (//, #, --, /* */, ;, %, ' and <!--),
// and takes the structure of the logic from the indentation of the annotations, never from a parser of the language.
// The lines are never written down: a standalone annotation stands for the next line of code below it, a trailing one
// for its own line, and the generator counts them anew on each run. docs/logic-from-annotations.md is the reference of
// the format.
package logicgen

import (
	"fmt"
	"strings"
)

// Kinds of annotations. fn opens a function, the others are the nodes and markers inside one; error declares the
// values an error gives the labels of a handler ({status}, {code}).
var kinds = map[string]bool{
	"fn": true, "act": true, "call": true, "if": true, "else": true, "loop": true, "tx": true, "catch": true,
	"raise": true, "end": true, "error": true, "ignore": true, "from": true,
}

// containers hold the annotations indented below them.
var containers = map[string]bool{"fn": true, "if": true, "loop": true, "tx": true, "catch": true}

// Ann is one @logic annotation.
type Ann struct {
	File     string
	Line     int    // the line of the comment, 1-based
	Anchor   int    // the line of code it stands for; 0 when there is none
	Code     string // that line, trimmed, without a trailing @logic comment
	Indent   int    // the indentation that nests it: the comment's own, or its line's when it trails code
	Trailing bool
	Kind     string
	Label    string            // the first quoted text
	Words    []string          // the bare words after the kind (the name of a function or an error, ok/err)
	Target   string            // after ->
	KV       map[string]string // key=value
	Kids     []*Ann            // the annotations nested in it (the then branch of an if)
	Else     []*Ann            // the else branch of an if
	Catch    *Ann              // of a call: the catch that handles its errors
	Fn       *Ann              // the function it is in
	lastCall *Ann              // of a fn: the last call seen, for the next catch
	used     bool              // reached from a scenario
}

func (a *Ann) Name() string {
	if len(a.Words) > 0 {
		return a.Words[0]
	}
	return ""
}

func (a *Ann) Where() string { return fmt.Sprintf("%s:%d", a.File, a.Line) }

// comment openers, longest first so that <!-- wins over --.
var openers = []string{"<!--", "//", "/*", "--", "#", ";", "%", "'", "*"}

// splitComment finds a @logic annotation in a line: the text of the code before its comment, the annotation's text
// and whether there is one. The opener must stand right before @logic, with spaces at most between.
func splitComment(line string) (code, text string, ok bool) {
	at := strings.Index(line, "@logic")
	if at < 0 {
		return "", "", false
	}
	before := strings.TrimRight(line[:at], " \t")
	for _, op := range openers {
		if strings.HasSuffix(before, op) {
			code = strings.TrimSpace(before[:len(before)-len(op)])
			text = strings.TrimSpace(line[at+len("@logic"):])
			for _, closer := range []string{"*/", "-->"} {
				text = strings.TrimSpace(strings.TrimSuffix(text, closer))
			}
			return code, text, true
		}
	}
	return "", "", false
}

// isComment tells a line that holds only a comment.
func isComment(line string) bool {
	t := strings.TrimSpace(line)
	if t == "" {
		return false
	}
	// Only the openers no line of code starts with: a ' or a * alone opens code often enough ('use strict', *p = x).
	for _, op := range []string{"<!--", "//", "/*", "--", "#", ";", "* ", "*/"} {
		if strings.HasPrefix(t, op) {
			return true
		}
	}
	return t == "*" || strings.HasPrefix(t, "\"\"\"")
}

func indentOf(line string) int {
	n := 0
	for _, r := range line {
		switch r {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
}

// tokens splits the text of an annotation: "quoted texts", key=value (the value may be quoted), -> and bare words.
func tokens(s string) ([]string, error) {
	var out []string
	for i := 0; i < len(s); {
		switch {
		case s[i] == ' ' || s[i] == '\t':
			i++
		case s[i] == '"':
			j := strings.IndexByte(s[i+1:], '"')
			if j < 0 {
				return nil, fmt.Errorf("unclosed quote")
			}
			out = append(out, s[i:i+j+2])
			i += j + 2
		default:
			j := i
			for j < len(s) && s[j] != ' ' && s[j] != '\t' {
				if s[j] == '"' { // key="value with spaces"
					k := strings.IndexByte(s[j+1:], '"')
					if k < 0 {
						return nil, fmt.Errorf("unclosed quote")
					}
					j += k + 2
					continue
				}
				j++
			}
			out = append(out, s[i:j])
			i = j
		}
	}
	return out, nil
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

// parse reads the text after @logic into the annotation.
func (a *Ann) parse(text string) error {
	toks, err := tokens(text)
	if err != nil {
		return err
	}
	if len(toks) == 0 {
		return fmt.Errorf("no kind after @logic")
	}
	// "ignore: the reason" — a colon after the kind starts free text, kept as the reason
	a.Kind = strings.TrimSuffix(toks[0], ":")
	if !kinds[a.Kind] {
		return fmt.Errorf("unknown kind %q", a.Kind)
	}
	a.KV = map[string]string{}
	if a.Kind == "ignore" || strings.HasSuffix(toks[0], ":") {
		_, a.Label, _ = strings.Cut(text, toks[0])
		a.Label = strings.TrimSpace(a.Label)
		if a.Kind == "ignore" {
			return nil
		}
		toks = toks[:1]
	}
	for i := 1; i < len(toks); i++ {
		t := toks[i]
		switch {
		case t == "->":
			if i+1 >= len(toks) {
				return fmt.Errorf("nothing after ->")
			}
			a.Target = unquote(toks[i+1]) // a contract key may be quoted: -> "http:POST /v1/payments"
			i++
		case strings.HasPrefix(t, "->"):
			a.Target = t[2:]
		case strings.HasPrefix(t, "\""):
			if a.Label == "" {
				a.Label = unquote(t)
			} else {
				return fmt.Errorf("a second text %s", t)
			}
		case strings.Contains(t, "="):
			k, v, _ := strings.Cut(t, "=")
			a.KV[k] = unquote(v)
		default:
			a.Words = append(a.Words, t)
		}
	}
	return nil
}

// File is a source file to scan.
type File struct {
	Path string // relative to the root, with slashes
	Text string
}

// Problem is something check reports.
type Problem struct {
	File  string
	Line  int
	Error bool // else a warning
	Msg   string
}

func (p Problem) String() string {
	level := "warning"
	if p.Error {
		level = "error"
	}
	if p.File == "" {
		return level + ": " + p.Msg
	}
	return fmt.Sprintf("%s:%d: %s: %s", p.File, p.Line, level, p.Msg)
}

// scan finds the annotations of a file, anchors them and nests them by indentation. It returns the top level
// annotations (functions and error declarations) and the problems of the file.
func scan(f File) (top []*Ann, all []*Ann, probs []Problem) {
	lines := strings.Split(strings.ReplaceAll(f.Text, "\r\n", "\n"), "\n")
	for i, line := range lines {
		code, text, ok := splitComment(line)
		if !ok {
			continue
		}
		a := &Ann{File: f.Path, Line: i + 1}
		if err := a.parse(text); err != nil {
			probs = append(probs, Problem{f.Path, i + 1, true, "@logic: " + err.Error()})
			continue
		}
		if code != "" {
			a.Trailing, a.Anchor, a.Code, a.Indent = true, i+1, code, indentOf(line)
		} else {
			a.Indent = indentOf(line)
			for j := i + 1; j < len(lines); j++ {
				if strings.TrimSpace(lines[j]) == "" || isComment(lines[j]) {
					continue
				}
				a.Anchor = j + 1
				a.Code = strings.TrimSpace(lines[j])
				if c, _, ok := splitComment(lines[j]); ok {
					a.Code = c
				}
				break
			}
		}
		all = append(all, a)
	}

	// scopeEnd is the first line of code after the anchor indented no deeper than the anchor's line: where the block
	// the anchor opens ends (a closing brace, an else, a case, a dedent). An annotation at or after it no longer
	// belongs to the container, however deep it is indented.
	scopeEnd := func(anchor int) int {
		if anchor == 0 {
			return 0
		}
		base := indentOf(lines[anchor-1])
		for j := anchor; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) == "" || isComment(lines[j]) {
				continue
			}
			if indentOf(lines[j]) <= base {
				return j + 1
			}
		}
		return len(lines) + 1
	}
	type frame struct {
		ann    *Ann
		list   *[]*Ann
		indent int
		end    int // the line the block ends at; 0 for the top
	}
	stack := []frame{{nil, &top, -1, 0}}
	fnOf := func() *Ann {
		for i := len(stack) - 1; i >= 0; i-- {
			if a := stack[i].ann; a != nil && a.Kind == "fn" {
				return a
			}
		}
		return nil
	}
	for _, a := range all {
		if a.Kind == "else" {
			for len(stack) > 1 && stack[len(stack)-1].indent > a.Indent {
				stack = stack[:len(stack)-1]
			}
			top := stack[len(stack)-1]
			if top.ann == nil || top.ann.Kind != "if" || top.indent != a.Indent || top.list == &top.ann.Else {
				probs = append(probs, Problem{a.File, a.Line, true, "else without an if at the same indentation above it"})
				continue
			}
			stack[len(stack)-1].list = &top.ann.Else
			stack[len(stack)-1].end = scopeEnd(a.Anchor)
			continue
		}
		for len(stack) > 1 && (stack[len(stack)-1].indent >= a.Indent || a.Line >= stack[len(stack)-1].end) {
			stack = stack[:len(stack)-1]
		}
		if a.Kind != "fn" {
			a.Fn = fnOf()
		}
		parent := stack[len(stack)-1]
		switch {
		case a.Kind == "fn" && parent.ann != nil:
			probs = append(probs, Problem{a.File, a.Line, true, "fn nested in " + parent.ann.Kind + "; a function opens at the top"})
			continue
		case a.Kind != "fn" && a.Kind != "error" && a.Kind != "ignore" && a.Fn == nil:
			probs = append(probs, Problem{a.File, a.Line, true, "orphaned annotation: no @logic fn above it"})
			continue
		}
		if a.Anchor == 0 && a.Kind != "error" {
			probs = append(probs, Problem{a.File, a.Line, true, "no line of code below the annotation"})
		}
		switch a.Kind {
		case "call":
			a.Fn.lastCall = a
		case "catch":
			if a.Fn.lastCall == nil {
				probs = append(probs, Problem{a.File, a.Line, true, "catch without a call above it in the function"})
			} else {
				a.Fn.lastCall.Catch = a
			}
		}
		*parent.list = append(*parent.list, a)
		if containers[a.Kind] {
			stack = append(stack, frame{a, &a.Kids, a.Indent, scopeEnd(a.Anchor)})
		}
	}
	return top, all, probs
}

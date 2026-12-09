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
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"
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
	Col      int    // the column of @logic in it, 1-based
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
	broken   bool              // the text could not be read: the annotation is left out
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
	c, ok := findComment(line)
	return c.code, c.text, ok
}

// comment is a @logic annotation found in a line: at is the byte offset of @logic, textAt that of its text, and
// unclosed names a block comment the line opens before @logic and does not close.
type comment struct {
	code, text, unclosed string
	at, textAt           int
	glued                bool // a letter follows the marker at once, not a space: "@logicfn"
}

func findComment(line string) (comment, bool) {
	at := strings.Index(line, "@logic")
	if at < 0 {
		return comment{}, false
	}
	before := strings.TrimRight(line[:at], " \t")
	for _, op := range openers {
		if !strings.HasSuffix(before, op) {
			continue
		}
		c := comment{code: strings.TrimSpace(before[:len(before)-len(op)]), at: at}
		rest := line[at+len("@logic"):]
		c.glued = rest != "" && rest[0] != ' ' && rest[0] != '\t' && rest[0] != ':'
		c.textAt = at + len("@logic") + len(rest) - len(strings.TrimLeft(rest, " \t"))
		text := strings.TrimSpace(rest)
		closer := map[string]string{"/*": "*/", "<!--": "-->"}[op]
		for _, cl := range []string{"*/", "-->"} {
			if strings.HasSuffix(text, cl) {
				text = strings.TrimSpace(strings.TrimSuffix(text, cl))
				if cl == closer {
					closer = ""
				}
			}
		}
		if closer != "" {
			c.unclosed = op
		}
		c.text = text
		return c, true
	}
	return comment{}, false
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

// File is a source file to scan.
type File struct {
	Path string // relative to the root, with slashes
	Text string
}

// Problem is something check reports. Col is the 1-based column in the line (0: the whole line), Hint the syntax
// or the fix that would make it right.
type Problem struct {
	File  string `json:"file,omitempty"`
	Line  int    `json:"line,omitempty"`
	Error bool   `json:"-"`
	Msg   string `json:"message"`
	Col   int    `json:"col,omitempty"`
	Hint  string `json:"hint,omitempty"`
}

// Level is "error" or "warning".
func (p Problem) Level() string {
	if p.Error {
		return "error"
	}
	return "warning"
}

func (p Problem) String() string {
	text := p.Level() + ": " + p.Msg
	if p.Hint != "" {
		text += " (" + p.Hint + ")"
	}
	switch {
	case p.File == "":
		return text
	case p.Col > 0:
		return fmt.Sprintf("%s:%d:%d: %s", p.File, p.Line, p.Col, text)
	}
	return fmt.Sprintf("%s:%d: %s", p.File, p.Line, text)
}

// scan finds the annotations of a file, anchors them and nests them by indentation. It returns the top level
// annotations (functions and error declarations) and the problems of the file.
func scan(f File) (top []*Ann, all []*Ann, probs []Problem) {
	s := scanFile(f)
	return s.top, s.all, s.probs
}

// scanned is a file read once: its lines, its annotations and their problems, shared by generating and checking.
type scanned struct {
	file     File
	lines    []string
	top, all []*Ann
	probs    []Problem
}

// scanAll scans the files in parallel, each alone, and keeps their order.
func scanAll(files []File) []scanned {
	out := make([]scanned, len(files))
	next := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < min(runtime.NumCPU(), max(1, len(files))); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				out[i] = scanFile(files[i])
			}
		}()
	}
	for i := range files {
		next <- i
	}
	close(next)
	wg.Wait()
	return out
}

func scanFile(f File) scanned {
	lines := strings.Split(strings.ReplaceAll(f.Text, "\r\n", "\n"), "\n")
	top, all, probs := scanLines(f, lines)
	return scanned{f, lines, top, all, probs}
}

func scanLines(f File, lines []string) (top []*Ann, all []*Ann, probs []Problem) {
	for i, line := range lines {
		c, ok := findComment(line)
		if !ok {
			continue
		}
		code := c.code
		a := &Ann{File: f.Path, Line: i + 1, Col: utf8.RuneCountInString(line[:c.at]) + 1}
		if bad := a.parseLine(line, c); len(bad) > 0 {
			probs = append(probs, bad...)
			if a.Kind == "" || bad[0].Error && a.broken {
				continue
			}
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
				probs = append(probs, Problem{File: a.File, Line: a.Line, Error: true, Msg: "else without an if at the same indentation above it", Col: a.Col, Hint: "write the else at the indentation of its if, on the line of the other branch"})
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
			probs = append(probs, Problem{File: a.File, Line: a.Line, Error: true, Msg: "fn nested in " + parent.ann.Kind + "; a function opens at the top", Col: a.Col, Hint: "a function inside a function is a call: @logic call \"text\" -> Name"})
			continue
		case a.Kind != "fn" && a.Kind != "error" && a.Kind != "ignore" && a.Fn == nil:
			probs = append(probs, Problem{File: a.File, Line: a.Line, Error: true, Msg: "orphaned annotation: no @logic fn above it", Col: a.Col, Hint: "open the function first, above its declaration: @logic fn Class.method"})
			continue
		}
		if a.Anchor == 0 && a.Kind != "error" {
			probs = append(probs, Problem{File: a.File, Line: a.Line, Error: true, Msg: "no line of code below the annotation", Col: a.Col, Hint: "an annotation stands for the next line of code, or trails its own line"})
		}
		switch a.Kind {
		case "call":
			a.Fn.lastCall = a
		case "catch":
			if a.Fn.lastCall == nil {
				probs = append(probs, Problem{File: a.File, Line: a.Line, Error: true, Msg: "catch without a call above it in the function", Col: a.Col, Hint: "catch handles the errors of the last @logic call above it"})
			} else {
				a.Fn.lastCall.Catch = a
			}
		}
		*parent.list = append(*parent.list, a)
		if containers[a.Kind] {
			stack = append(stack, frame{a, &a.Kids, a.Indent, scopeEnd(a.Anchor)})
		}
	}
	// A block with nothing in it: an annotation meant for it stands outside it (indented no deeper than its line,
	// or after the end of its block), or was never written.
	for _, a := range all {
		empty := len(a.Kids) == 0
		if a.Kind == "if" {
			empty = empty && len(a.Else) == 0
		}
		if containers[a.Kind] && a.Kind != "catch" && a.Kind != "fn" && empty && !a.broken && (a.Fn != nil) {
			probs = append(probs, Problem{File: a.File, Line: a.Line, Error: false, Col: a.Col,
				Msg:  a.Kind + " with no annotation inside its block",
				Hint: "indent the annotations of the block deeper than the line the " + a.Kind + " stands for"})
		}
	}
	return top, all, probs
}

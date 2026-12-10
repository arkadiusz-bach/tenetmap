package logicgen

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// CodeItem is an element of the code level of a units model: a class or a function with its methods, each at the
// line that declares it.
type CodeItem struct {
	Ref     string   // service/part#id
	ID      string   // Server, callTool
	Kind    string   // class, func
	File    string   // the item's file, or its part's
	Methods []string // the names of its methods (a function has one, of its own name)
}

// ReadCode reads the code items of a units model.
func ReadCode(path string) ([]CodeItem, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	items, err := codeItems(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return items, nil
}

func codeItems(b []byte) ([]CodeItem, error) {
	var m struct {
		Services []struct {
			ID    string `json:"id"`
			Parts []struct {
				ID   string `json:"id"`
				File string `json:"file"`
				Code []struct {
					ID   string `json:"id"`
					K    string `json:"k"`
					File string `json:"file"`
					M    []struct {
						N string `json:"n"`
					} `json:"m"`
				} `json:"code"`
			} `json:"parts"`
		} `json:"services"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	var out []CodeItem
	for _, s := range m.Services {
		for _, p := range s.Parts {
			for _, c := range p.Code {
				it := CodeItem{Ref: s.ID + "/" + p.ID + "#" + c.ID, ID: c.ID, Kind: c.K, File: c.File}
				if it.File == "" {
					it.File = p.File
				}
				for _, mm := range c.M {
					it.Methods = append(it.Methods, mm.N)
				}
				out = append(out, it)
			}
		}
	}
	return out, nil
}

// Defs finds, in the code under root, the line that declares each code item of a model and each of its methods,
// annotated or not, so that the code level of the model says the lines of the code as it is now. The keys are the
// item's id (its declaration: the type, the class, the function) and Class.method; a function's one method is its
// own id. What is not found is a warning: the model names code that is gone or was renamed.
func Defs(root string, items []CodeItem) (map[string]Symbol, []Problem) {
	return DefsFrom(func(file string) ([]byte, error) { return os.ReadFile(filepath.Join(root, filepath.FromSlash(file))) }, items)
}

// DefsFrom is Defs over files given by read (a path relative to the root of the code, with slashes), so that the
// server can count the lines in code it holds in memory.
func DefsFrom(read func(file string) ([]byte, error), items []CodeItem) (map[string]Symbol, []Problem) {
	out := map[string]Symbol{}
	var probs []Problem
	texts := map[string][]string{}
	lines := func(file string) []string {
		if l, ok := texts[file]; ok {
			return l
		}
		b, err := read(file)
		var l []string
		if err == nil {
			l = strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
		}
		texts[file] = l
		return l
	}
	for _, it := range items {
		if it.File == "" {
			continue
		}
		l := lines(it.File)
		if l == nil {
			probs = append(probs, Problem{File: it.File, Line: 0, Error: false, Msg: "code " + it.Ref + ": the file is not there"})
			continue
		}
		if n := declLine(l, it.ID, it.Kind != "func"); n > 0 {
			out[it.ID] = Symbol{it.File, n}
		} else {
			probs = append(probs, Problem{File: it.File, Line: 0, Error: false, Msg: "code " + it.Ref + ": no line declares " + it.ID})
		}
		for _, m := range it.Methods {
			key := it.ID + "." + m
			if m == it.ID && it.Kind == "func" {
				continue // a function: its declaration is its method
			}
			n := methodLine(l, it.ID, m)
			if n == 0 {
				probs = append(probs, Problem{File: it.File, Line: 0, Error: false, Msg: "code " + it.Ref + ": no line declares the method " + m})
				continue
			}
			out[key] = Symbol{it.File, n}
		}
	}
	return out, probs
}

// declLine is the line declaring a type, a class or a function named id, in the forms of the common languages.
func declLine(lines []string, id string, class bool) int {
	q := regexp.QuoteMeta(id)
	var res []*regexp.Regexp
	if class {
		res = []*regexp.Regexp{
			regexp.MustCompile(`^\s*type\s+` + q + `\b`),                                                     // Go
			regexp.MustCompile(`^\s*(export\s+)?(default\s+)?(abstract\s+)?(class|interface)\s+` + q + `\b`), // JS, TS, Python, Java
			regexp.MustCompile(`^\s*(pub\s+)?(struct|enum|trait)\s+` + q + `\b`),                             // Rust
		}
	} else {
		res = funcRes(q)
	}
	return first(lines, res)
}

func funcRes(q string) []*regexp.Regexp {
	return []*regexp.Regexp{
		regexp.MustCompile(`^\s*func\s+` + q + `\s*[\[(]`),                                                        // Go
		regexp.MustCompile(`^\s*(async\s+)?def\s+` + q + `\s*\(`),                                                 // Python
		regexp.MustCompile(`^\s*(export\s+)?(default\s+)?(async\s+)?function\s*\*?\s*` + q + `\s*[<(]`),           // JS, TS
		regexp.MustCompile(`^\s*(export\s+)?(const|let|var)\s+` + q + `\s*=\s*(async\s+)?(\(|function|\w+\s*=>)`), // JS arrow
		regexp.MustCompile(`^\s*(pub(\([^)]*\))?\s+)?(async\s+)?fn\s+` + q + `\s*[<(]`),                           // Rust
	}
}

// methodLine is the line declaring the method m of the class c: Go's func (r *C) m(, else a method or function
// named m after the line that declares c (a method in a class body), else anywhere.
func methodLine(lines []string, c, m string) int {
	q := regexp.QuoteMeta(m)
	goMethod := regexp.MustCompile(`^\s*func\s*\(\s*\w*\s*\*?\s*` + regexp.QuoteMeta(c) + `(\[[^\]]*\])?\s*\)\s*` + q + `\s*[\[(]`)
	if n := first(lines, []*regexp.Regexp{goMethod}); n > 0 {
		return n
	}
	res := append(funcRes(q),
		// a method in a class body: name(args) {, with modifiers before it
		regexp.MustCompile(`^\s*((public|private|protected|static|async|override|readonly)\s+)*`+q+`\s*(<[^>]*>)?\s*\([^;]*$`))
	if start := declLine(lines, c, true); start > 0 {
		if n := first(lines[start:], res); n > 0 {
			return start + n
		}
	}
	return first(lines, res[:len(res)-1])
}

func first(lines []string, res []*regexp.Regexp) int {
	for i, l := range lines {
		for _, re := range res {
			if re.MatchString(l) {
				return i + 1
			}
		}
	}
	return 0
}

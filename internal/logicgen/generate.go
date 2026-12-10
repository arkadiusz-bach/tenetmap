package logicgen

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Node is a node of the logic in the format of src/scenarioLogic.mjs.
type Node struct {
	T    string   `json:"t"`
	In   string   `json:"in"`
	L    string   `json:"l,omitempty"`
	C    string   `json:"c,omitempty"`
	To   string   `json:"to,omitempty"`
	K    string   `json:"k,omitempty"`
	Br   []Branch `json:"br,omitempty"`
	Do   []Node   `json:"do,omitempty"`
	Line int      `json:"line,omitempty"`
	Code string   `json:"code,omitempty"`
	File string   `json:"file,omitempty"`
	S    []int    `json:"s,omitempty"`
}

// Branch is a branch of a decision.
type Branch struct {
	G  string `json:"g"`
	V  string `json:"v,omitempty"`
	Do []Node `json:"do"`
}

// Lane is a column of the logic: el is an element of the map, n names it when there is none.
type Lane struct {
	ID string `json:"id"`
	El string `json:"el,omitempty"`
	N  string `json:"n,omitempty"`
}

// Logic is the logic of one scenario.
type Logic struct {
	Lanes []Lane `json:"lanes"`
	Nodes []Node `json:"nodes"`
}

// Symbol is where an annotated function starts, for the lines of the code level of the model.
type Symbol struct {
	File string `json:"file"`
	Line int    `json:"line"`
}

// Contract is an entry of the code under a key other code (often in another repository) calls it by, or such a call.
type Contract struct {
	Key  string `json:"key"`
	Fn   string `json:"fn,omitempty"` // the function: the entry, or the caller
	File string `json:"file"`
	Line int    `json:"line"`
	Into string `json:"into,omitempty"` // of a call: the entry it reached, empty when no code read has it
}

// Result is what a run gives: the logic of each scenario a function starts, the functions' lines, the entries and
// the calls by contract key (what joins the code of several repositories), and the problems.
type Result struct {
	Scenarios map[string]Logic  `json:"scenarios"`
	Symbols   map[string]Symbol `json:"symbols"`
	// Defs: with a model, the line declaring each of its code items and their methods, annotated or not (Defs)
	Defs     map[string]Symbol `json:"defs,omitempty"`
	Entries  []Contract        `json:"entries,omitempty"`
	Calls    []Contract        `json:"calls,omitempty"`
	Problems []Problem         `json:"-"`
}

// Element is an element of the code level of the model, which a lane can stand for.
type Element struct {
	Ref  string // 'api/zam-svc#OrderService'
	File string
}

// Elements maps the names of the code level (OrderService) to the elements of the model; nil without a model.
type Elements map[string]Element

type gen struct {
	fns      map[string]*Ann
	entries  map[string]*Ann // contract key → the function that takes it (entry=)
	errs     map[string]map[string]string
	elements Elements
	lanes    []Lane
	laneFile map[string]string
	probs    []Problem
}

type frame struct {
	fn    *Ann
	catch *Ann
}

type ctx struct {
	scenario string
	fn       *Ann
	stack    []frame
	vars     map[string]string // the values of the error being handled, for the labels of a handler
	up       *[]int            // the steps of the handler's nodes that give none, in order
	depth    int
}

// Generate reads the annotations of the files and builds the logic of every scenario a `@logic fn ... start=ID` opens.
func Generate(files []File, elements Elements) Result { return generate(scanAll(files), elements) }

func generate(files []scanned, elements Elements) Result {
	g := &gen{fns: map[string]*Ann{}, entries: map[string]*Ann{}, errs: map[string]map[string]string{}, elements: elements}
	var anns []*Ann
	for _, f := range files {
		top, all, probs := f.top, f.all, f.probs
		g.probs = append(g.probs, probs...)
		anns = append(anns, all...)
		for _, a := range top {
			switch a.Kind {
			case "fn":
				if prev, ok := g.fns[a.Name()]; ok {
					g.probs = append(g.probs, Problem{File: a.File, Line: a.Line, Error: true, Msg: "fn " + a.Name() + " is annotated twice (also " + prev.Where() + ")"})
					continue
				}
				if a.Name() == "" {
					g.probs = append(g.probs, Problem{File: a.File, Line: a.Line, Error: true, Msg: "fn without a name"})
					continue
				}
				g.fns[a.Name()] = a
				for _, key := range splitList(a.KV["entry"]) {
					if prev, ok := g.entries[key]; ok {
						g.probs = append(g.probs, Problem{File: a.File, Line: a.Line, Error: true, Msg: "entry " + key + " is taken twice (also " + prev.Where() + ")"})
						continue
					}
					g.entries[key] = a
				}
			}
		}
		for _, a := range all {
			if a.Kind == "error" {
				// an error may be declared in several places, each adding its values: the status where the
				// server answers, the message where the page shows it
				vals := g.errs[a.Name()]
				if vals == nil {
					vals = map[string]string{"err": a.Name()}
					g.errs[a.Name()] = vals
				}
				for k, v := range a.KV {
					vals[k] = v
				}
			}
		}
	}
	res := Result{Scenarios: map[string]Logic{}, Symbols: map[string]Symbol{}}
	names := make([]string, 0, len(g.fns))
	for n := range g.fns {
		names = append(names, n)
	}
	sort.Strings(names)
	// A scenario may start in several functions, one after another: start=szkic in the function that takes the
	// agent's draft and start=szkic:2 in the one that takes the owner's decision later. Their logic is drawn in the
	// order of the numbers (none is 1), in the same lanes.
	type part struct {
		n  int
		fn *Ann
	}
	parts := map[string][]part{}
	for _, n := range names {
		fn := g.fns[n]
		res.Symbols[n] = Symbol{fn.File, fn.Anchor}
		for _, s := range splitList(fn.KV["start"]) {
			id, num, _ := strings.Cut(s, ":")
			k := 1
			if num != "" {
				var err error
				if k, err = strconv.Atoi(num); err != nil || k < 1 {
					g.probs = append(g.probs, Problem{File: fn.File, Line: fn.Line, Error: true, Msg: "start=" + s + ": the part after : is a number from 1"})
					continue
				}
			}
			dup := false
			for _, p := range parts[id] {
				if p.n == k {
					g.probs = append(g.probs, Problem{File: fn.File, Line: fn.Line, Error: true, Msg: fmt.Sprintf("scenario %s part %d starts in two functions (also %s)", id, k, p.fn.Where())})
					dup = true
				}
			}
			if !dup {
				parts[id] = append(parts[id], part{k, fn})
			}
		}
	}
	ids := make([]string, 0, len(parts))
	for id := range parts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		ps := parts[id]
		sort.Slice(ps, func(i, j int) bool { return ps[i].n < ps[j].n })
		g.lanes, g.laneFile = nil, map[string]string{}
		var nodes []Node
		for _, p := range ps {
			p.fn.used = true
			more, _ := g.list(p.fn.Kids, ctx{scenario: id, fn: p.fn})
			nodes = append(nodes, more...)
		}
		res.Scenarios[id] = Logic{Lanes: g.lanes, Nodes: nonNil(nodes)}
	}
	g.lint(anns)
	keys := make([]string, 0, len(g.entries))
	for k := range g.entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fn := g.entries[k]
		res.Entries = append(res.Entries, Contract{Key: k, Fn: fn.Name(), File: fn.File, Line: fn.Anchor})
	}
	for _, a := range anns {
		if a.Kind == "call" && isContract(a.Target) && a.Fn != nil {
			c := Contract{Key: a.Target, Fn: a.Fn.Name(), File: a.File, Line: a.Anchor}
			if e := g.entries[a.Target]; e != nil {
				c.Into = e.Name()
			}
			res.Calls = append(res.Calls, c)
		}
	}
	res.Problems = g.probs
	return res
}

func nonNil(n []Node) []Node {
	if n == nil {
		return []Node{}
	}
	return n
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func ints(s string) []int {
	var out []int
	for _, p := range splitList(s) {
		if n, err := strconv.Atoi(p); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// laneOf registers the lane of a function: OrderService for OrderService.Create, decodeOrder for decodeOrder, or
// lane=; el= or the model names its element.
func (g *gen) laneOf(fn *Ann) string {
	name := fn.KV["lane"]
	if name == "" {
		name = fn.Name()
		if i := strings.LastIndex(name, "."); i > 0 {
			name = name[:i]
		}
	}
	if _, ok := g.laneFile[name]; ok {
		return name
	}
	lane := Lane{ID: name, El: fn.KV["el"]}
	file := fn.File
	if el, ok := g.elements[name]; ok && lane.El == "" {
		lane.El, file = el.Ref, el.File
	} else if lane.El == "" {
		lane.N = name
	}
	g.lanes = append(g.lanes, lane)
	g.laneFile[name] = file
	return name
}

func (g *gen) base(a *Ann, c ctx, t string) Node {
	lane := g.laneOf(c.fn)
	n := Node{T: t, In: lane, Line: a.Anchor, Code: a.Code}
	if a.File != g.laneFile[lane] {
		n.File = a.File
	}
	label := a.Label
	if c.vars != nil {
		for k, v := range c.vars {
			label = strings.ReplaceAll(label, "{"+k+"}", v)
		}
	}
	if t == "if" || t == "loop" || t == "tx" {
		n.C = label
	} else {
		n.L = label
	}
	if s, ok := a.KV["s."+c.scenario]; ok { // the steps in one scenario, where a function serves several
		n.S = ints(s)
	} else if s, ok := a.KV["s"]; ok {
		n.S = ints(s)
	} else if c.up != nil && len(*c.up) > 0 && t != "if" && t != "loop" && t != "tx" {
		n.S = []int{(*c.up)[0]}
		*c.up = (*c.up)[1:]
	}
	return n
}

// list turns the annotations of a block into nodes; it stops after an end or a raise, and tells whether it did.
func (g *gen) list(items []*Ann, c ctx) ([]Node, bool) {
	var out []Node
	for _, a := range items {
		if only := splitList(a.KV["only"]); len(only) > 0 && !contains(only, c.scenario) {
			continue // an annotation of another scenario, in a function several scenarios pass
		}
		a.used = true
		switch a.Kind {
		case "act":
			out = append(out, g.base(a, c, "act"))
		case "call":
			n := g.base(a, c, "call")
			n.To = a.Target
			out = append(out, n)
			// into: the function whose logic follows, when the line calls it through a wrapper not drawn
			into := or(a.KV["into"], a.Target)
			target := g.fns[into]
			if target == nil && g.entries[into] != nil {
				// a call by contract key: the entry of that key, maybe in the code of another repository
				target = g.entries[into]
				out[len(out)-1].To = target.Name()
			}
			switch {
			case a.Target == "":
				g.probs = append(g.probs, Problem{File: a.File, Line: a.Line, Error: true, Msg: "call without a target (-> Class.method)"})
			case target == nil || into == "none":
				// a call of a function without @logic fn (or with into=none) is drawn without its inside
			case c.depth > 32:
				g.probs = append(g.probs, Problem{File: a.File, Line: a.Line, Error: true, Msg: "calls nested deeper than 32: a cycle?"})
			default:
				target.used = true
				stack := append(append([]frame{}, c.stack...), frame{c.fn, a.Catch})
				sub, ended := g.list(target.Kids, ctx{scenario: c.scenario, fn: target, stack: stack, vars: c.vars, up: c.up, depth: c.depth + 1})
				out = append(out, sub...)
				if ended {
					return out, true
				}
			}
		case "if":
			yes, yesEnds := g.list(a.Kids, c)
			no, noEnds := g.list(a.Else, c)
			then := Branch{G: or(a.KV["then"], "tak"), V: a.KV["v"], Do: nonNil(yes)}
			other := Branch{G: or(a.KV["else"], "nie"), V: a.KV["ev"], Do: nonNil(no)}
			n := g.base(a, c, "if")
			// The branch that goes on stands first, straight down: the else, when the then branch leaves.
			if yesEnds && !noEnds {
				n.Br = []Branch{other, then}
			} else {
				n.Br = []Branch{then, other}
			}
			out = append(out, n)
			if yesEnds && noEnds {
				return out, true
			}
		case "loop", "tx":
			do, ended := g.list(a.Kids, c)
			n := g.base(a, c, a.Kind)
			n.Do = nonNil(do)
			out = append(out, n)
			if ended && a.Kind == "tx" {
				return out, true
			}
		case "end":
			n := g.base(a, c, "end")
			n.K = "ok"
			if len(a.Words) > 0 {
				n.K = a.Words[0]
			}
			out = append(out, n)
			return out, true
		case "raise":
			if a.Label != "" {
				out = append(out, g.base(a, c, "act"))
			}
			vars, ok := g.errs[a.Name()]
			if !ok {
				vars = map[string]string{"err": a.Name()}
			}
			up := ints(a.KV["up"])
			out = append(out, g.unwind(c, vars, &up)...)
			return out, true
		case "from":
			// where the request comes from: an actor or another system of the model calls this function
			el := a.Name()
			if el == "" {
				g.probs = append(g.probs, Problem{File: a.File, Line: a.Line, Error: true, Msg: "from without the element the request comes from"})
				continue
			}
			if _, ok := g.laneFile[el]; !ok {
				g.lanes = append(g.lanes, Lane{ID: el, El: el})
				g.laneFile[el] = ""
			}
			n := Node{T: "call", In: el, L: a.Label, To: c.fn.Name()}
			if s, ok := a.KV["s."+c.scenario]; ok {
				n.S = ints(s)
			} else if s, ok := a.KV["s"]; ok {
				n.S = ints(s)
			}
			out = append(out, n)
		case "catch", "ignore", "error", "else":
			// a catch runs only when a raise unwinds to it
		}
	}
	return out, false
}

// unwind runs the handlers of the callers, from the nearest, until one ends.
func (g *gen) unwind(c ctx, vars map[string]string, up *[]int) []Node {
	var out []Node
	for i := len(c.stack) - 1; i >= 0; i-- {
		f := c.stack[i]
		if f.catch == nil {
			continue
		}
		f.catch.used = true
		sub, ended := g.list(f.catch.Kids, ctx{scenario: c.scenario, fn: f.fn, stack: c.stack[:i], vars: vars, up: up, depth: c.depth + 1})
		out = append(out, sub...)
		if ended {
			break
		}
	}
	return out
}

// isContract tells a key other code calls an entry by (http:POST /v1/payments, mcp:put_units, queue:order-paid) from
// the name of a function.
func isContract(target string) bool {
	return strings.Contains(target, ":") || strings.Contains(target, " ")
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// lint reports what generating does not: annotations no scenario reaches, calls whose line no longer calls their
// target, decisions and loops on lines that are not one, errors no handler knows.
func (g *gen) lint(anns []*Ann) {
	for _, a := range anns {
		switch {
		case a.Kind == "fn" && !a.used:
			g.probs = append(g.probs, Problem{File: a.File, Line: a.Line, Error: false, Msg: "fn " + a.Name() + " is reached by no scenario (no start= and no call)"})
		case a.Kind == "call" && isContract(a.Target) && g.entries[a.Target] == nil:
			g.probs = append(g.probs, Problem{File: a.File, Line: a.Line, Error: false, Msg: "call of " + a.Target + ", which no entry= of the code read takes: " +
				"another repository, or a broken contract (check every repository together)"})
		case a.Kind == "call" && a.Target != "" && a.Anchor > 0 && !isContract(a.Target):
			m := a.Target
			if i := strings.LastIndex(m, "."); i >= 0 {
				m = m[i+1:]
			}
			if !strings.Contains(a.Code, m+"(") {
				g.probs = append(g.probs, Problem{File: a.File, Line: a.Line, Error: true, Msg: fmt.Sprintf("drift: the line %d no longer calls %s: %s", a.Anchor, m, a.Code)})
			}
		case a.Kind == "if" && !hasWord(a.Code, ifWords):
			g.probs = append(g.probs, Problem{File: a.File, Line: a.Line, Error: false, Msg: fmt.Sprintf("if stands for line %d, which is not a decision: %s", a.Anchor, a.Code)})
		case a.Kind == "loop" && !hasWord(a.Code, loopWords):
			g.probs = append(g.probs, Problem{File: a.File, Line: a.Line, Error: false, Msg: fmt.Sprintf("loop stands for line %d, which is not a loop: %s", a.Anchor, a.Code)})
		case a.Kind == "raise" && a.Name() == "":
			g.probs = append(g.probs, Problem{File: a.File, Line: a.Line, Error: true, Msg: "raise without the name of the error"})
		case a.Kind == "raise" && g.errs[a.Name()] == nil:
			g.probs = append(g.probs, Problem{File: a.File, Line: a.Line, Error: false, Msg: "raise " + a.Name() + ": no @logic error declares it, the handler's labels keep their {placeholders}"})
		}
	}
}

// The words that open a decision or a loop in the common languages; a heuristic of check, the generator needs none.
var (
	ifWords   = []string{"if", "elif", "elsif", "else if", "switch", "match", "case", "when", "unless", "select", "?"}
	loopWords = []string{"for", "foreach", "while", "loop", "until", "do", "each", "forEach", "map", "range", "repeat"}
)

func hasWord(code string, words []string) bool {
	for _, w := range words {
		for i := 0; ; {
			j := strings.Index(code[i:], w)
			if j < 0 {
				break
			}
			j += i
			left := j == 0 || !isIdent(code[j-1])
			right := j+len(w) >= len(code) || !isIdent(code[j+len(w)]) || w == "?"
			if left && right {
				return true
			}
			i = j + 1
		}
	}
	return false
}

func isIdent(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

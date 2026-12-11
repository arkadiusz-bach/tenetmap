// Command model builds examples/test-shop/units.json, the model of the test shop in English ("Test shop") for the
// scenario map (src/ScenarioMapPage.jsx).
//
// It is the twin of the builder of the Polish shop (examples/sklep-testowy) with every text and every id in English:
// the documentation shows this project in the English screenshots (README.md of the repository). The two models have
// the same structure, element for element and step for step; internal/logicgen/testshop_test.go compares them. Names
// that come from the code (classes, functions, tables, API paths, SQL) are the same in both.
//
// The model is an ordinary model by services (get_units / put_units) with the fields the scenario map reads:
//
//   - a service has c4 (person, ext or cont), sys (the system boundary a container belongs to) and parts, its
//     components and tables {id, n, k: comp|table, d, file, api, sql, test};
//   - the root names the systems: systems [{id, n, d}];
//   - a scenario has steps [{a, b, l, k: call|ret|async|self, d, http, sql, err, test}] where a and b are a service
//     or service/part, frames [{t: alt|opt|bg, c, a, b}] over the numbers of the steps (1-based, inclusive), and g,
//     the group the scenario picker lists it under.
//
// Run it from the root of the repository:
//
//	go run ./examples/test-shop/model
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// The Polish shop is the pattern the server embeds (internal/store/pattern); this copy is only an example, so its
// model stays beside its code.
var out = filepath.Join("examples", "test-shop", "units.json")

// The logic generated from the @logic annotations in code/ (docs/logic-from-annotations.md):
//
//	go run ./cmd/tenetmap-logic gen --root examples/test-shop/code --model examples/test-shop/units.json \
//	  --out examples/test-shop/logic.json
//
// Its scenarios take the place of the logic written by hand below, and the lines of its functions the lines of their
// methods on the code level.
var generatedFile = filepath.Join("examples", "test-shop", "logic.json")

var generated = ojson.NewObject().Set("scenarios", ojson.NewObject()).Set("symbols", ojson.NewObject())

// J is a JSON object with its keys in the order they are set.
type J = *ojson.Object

// obj builds an object from key, value pairs.
func obj(kv ...any) J {
	o := ojson.NewObject()
	for i := 0; i+1 < len(kv); i += 2 {
		o.Set(kv[i].(string), kv[i+1])
	}
	return o
}

// L builds a list.
func L(items ...any) []any {
	if items == nil {
		return []any{}
	}
	return items
}

func ptr[T any](v T) *T { return &v }

func ints(s []int) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

// sv are the optional fields of a service. x, y, w and h were the places of a manual layout; the scenario map lays
// the model out by itself (layout auto), so the model leaves them out, as put_units asks.
type sv struct {
	K, Sys string
	Parts  []any
}

func svc(id, n, c4, tech, d string, o ...sv) J {
	var opt sv
	if len(o) > 0 {
		opt = o[0]
	}
	k := opt.K
	if k == "" {
		k = "usluga"
	}
	s := obj("id", id, "n", n, "k", k, "c4", c4, "tech", tech, "d", d, "as", L(), "procs", L())
	if opt.Sys != "" {
		s.Set("sys", opt.Sys)
	}
	if len(opt.Parts) > 0 {
		s.Set("parts", opt.Parts)
	}
	return s
}

// cp are the optional fields of a component; Links are (a, b, kind) between its code items.
type cp struct {
	File, API, Test string
	Code            []any
	Links           [][3]string
}

func comp(id, n, d string, o ...cp) J {
	var opt cp
	if len(o) > 0 {
		opt = o[0]
	}
	p := obj("id", id, "n", n, "k", "comp", "d", d)
	if len(opt.Code) > 0 {
		p.Set("code", opt.Code)
	}
	if len(opt.Links) > 0 {
		links := L()
		for _, l := range opt.Links {
			links = append(links, obj("a", l[0], "b", l[1], "k", l[2]))
		}
		p.Set("links", links)
	}
	for _, f := range [][2]string{{"file", opt.File}, {"api", opt.API}, {"test", opt.Test}} {
		if f[1] != "" {
			p.Set(f[0], f[1])
		}
	}
	return p
}

type tb struct{ Cols []any }

func table(id, n, d, sql string, o ...tb) J {
	t := obj("id", id, "n", n, "k", "table", "d", d, "sql", sql, "file", "db/migrations/"+id+".sql")
	if len(o) > 0 && len(o[0].Cols) > 0 {
		t.Set("cols", o[0].Cols)
	}
	return t
}

// The code level (the fourth level of C4), for the components the orders go through: classes (class), interfaces
// (iface), functions (func) and entities (entity) with their methods (m), and the columns of the tables (cols).

// meth is a method: its name, signature and line.
type meth struct {
	N, Sig string
	Line   int
}

type cd struct {
	M    []meth
	File string
}

// lineOf gives the line the generated logic counted for a symbol, or the line given here.
func lineOf(set J, name string, fallback any) any {
	if set == nil {
		return fallback
	}
	if v, ok := set.Get(name); ok {
		if line, ok := v.(J).Get("line"); ok {
			return line
		}
	}
	return fallback
}

func code(id, k, d string, line int, o ...cd) J {
	// The lines come from the code when code/ has it (defs of `gen --model`: every class, function and method, with
	// @logic or without); the numbers given here stand for the code the example only describes.
	defs := generated.Object("defs")
	if defs == nil {
		defs = ojson.NewObject()
	}
	symbols := generated.Object("symbols")
	c := obj("id", id, "n", id, "k", k, "d", d, "line", lineOf(defs, id, line))
	var opt cd
	if len(o) > 0 {
		opt = o[0]
	}
	if len(opt.M) > 0 {
		m := L()
		for _, x := range opt.M {
			name := id + "." + x.N
			if x.N == id {
				name = id
			}
			var ln any = x.Line
			if _, ok := defs.Get(name); ok {
				ln = lineOf(defs, name, x.Line)
			} else {
				ln = lineOf(symbols, id+"."+x.N, x.Line)
			}
			m = append(m, obj("n", x.N, "sig", x.Sig, "line", ln))
		}
		c.Set("m", m)
	}
	if opt.File != "" {
		c.Set("file", opt.File)
	}
	return c
}

type cl struct {
	PK bool
	FK string
}

func col(n, t string, o ...cl) J {
	c := obj("n", n, "t", t)
	if len(o) > 0 && o[0].PK {
		c.Set("pk", true)
	}
	if len(o) > 0 && o[0].FK != "" {
		c.Set("fk", o[0].FK)
	}
	return c
}

// st are the optional fields of a step. AF / BF: the code at the ends on the code level, "Class.method" or
// "function" inside the component a / b.
type st struct {
	K, D, HTTP, SQL, Err, Test, AF, BF string
}

func step(a, b, l string, o ...st) J {
	var opt st
	if len(o) > 0 {
		opt = o[0]
	}
	k := opt.K
	if k == "" {
		k = "call"
	}
	s := obj("a", a, "b", b, "l", l, "k", k, "d", opt.D)
	for _, f := range [][2]string{{"http", opt.HTTP}, {"sql", opt.SQL}, {"err", opt.Err}, {"test", opt.Test},
		{"af", opt.AF}, {"bf", opt.BF}} {
		if f[1] != "" {
			s.Set(f[0], f[1])
		}
	}
	return s
}

func ret(a, b, l string, o ...st) J {
	var opt st
	if len(o) > 0 {
		opt = o[0]
	}
	opt.K, opt.Test, opt.SQL = "ret", "", ""
	return step(a, b, l, opt)
}

const (
	C, ST = "customer", "staff"
	Q     = "queue/topic"
)

func W(p string) string { return "web/" + p }
func A(p string) string { return "api/" + p }
func D(p string) string { return "db/" + p }
func R(p string) string { return "worker/" + p }

var groups = map[string]string{"sign-up": "Accounts", "log-in": "Accounts",
	"delete-account": "Accounts", "add-to-cart": "Cart", "place-order": "Orders", "payment-webhook": "Orders",
	"change-order": "Orders", "cancel-order": "Orders", "ship-order": "Staff"}

// The logic of three scenarios in the code (the view Logic on the code level): an activity diagram with a lane for
// each class or function, the nodes in the order of the code, each with its line (line), its text (code) and the
// steps of the scenario it belongs to (s, numbers in the whole scenario). See src/scenarioLogic.mjs.

// nd are the optional fields of a node of the logic.
type nd struct {
	Line              int
	Code, File, K, To string
	S                 []int
	Join              *bool
}

func node(n J, o nd, withS bool) J {
	if o.Line != 0 {
		n.Set("line", o.Line)
	}
	if o.Code != "" {
		n.Set("code", o.Code)
	}
	if o.File != "" {
		n.Set("file", o.File)
	}
	if withS && len(o.S) > 0 {
		n.Set("s", ints(o.S))
	}
	return n
}

func act(lane, l string, o ...nd) J {
	var opt nd
	if len(o) > 0 {
		opt = o[0]
	}
	k := opt.K
	if k == "" {
		k = "act"
	}
	n := obj("t", k, "in", lane, "l", l)
	if opt.To != "" {
		n.Set("to", opt.To)
	}
	return node(n, opt, true)
}

func call(lane, l, to string, o ...nd) J {
	var opt nd
	if len(o) > 0 {
		opt = o[0]
	}
	opt.K, opt.To = "call", to
	return act(lane, l, opt)
}

func end(lane, l string, o ...nd) J {
	var opt nd
	if len(o) > 0 {
		opt = o[0]
	}
	k := opt.K
	if k == "" {
		k = "ok"
	}
	opt.K, opt.To = "end", ""
	n := act(lane, l, opt)
	n.Set("k", k)
	return n
}

// split takes the options out of the items of when, br and region.
func split[T any](items []any) ([]any, T) {
	var opt T
	list := L()
	for _, it := range items {
		if o, ok := it.(T); ok {
			opt = o
			continue
		}
		list = append(list, it)
	}
	return list, opt
}

func when(lane, c string, items ...any) J {
	branches, opt := split[nd](items)
	n := obj("t", "if", "in", lane, "c", c, "br", branches)
	return node(n, nd{Line: opt.Line, Code: opt.Code, File: opt.File, S: opt.S}, true)
}

type bo struct{ V string }

func br(g string, items ...any) J {
	do, opt := split[bo](items)
	b := obj("g", g, "do", do)
	if opt.V != "" {
		b.Set("v", opt.V)
	}
	return b
}

func region(t, lane, c string, items ...any) J {
	do, opt := split[nd](items)
	key := "do"
	if t == "fork" {
		key = "br"
	}
	n := node(obj("t", t, "in", lane, "c", c, key, do), nd{Line: opt.Line, Code: opt.Code, File: opt.File}, false)
	if opt.Join != nil {
		n.Set("join", *opt.Join)
	}
	return n
}

const (
	H, S, RP, P, PC = "h", "s", "r", "p", "pc" // the lanes of the logic; C, ST and the rest above stay the ends of the steps
	W_, V_, K_      = "w", "v", "k"
)

// after names, for an error branch (err), the number of the main step the branch leaves the main path after; the
// first step of the branch carries it.
type after []struct {
	Err  string
	Step int
}

type sc struct {
	Frames []any
	After  after
	Logic  J
}

var scenarios = L()

func scenario(id, n, d string, steps []any, o ...sc) {
	var opt sc
	if len(o) > 0 {
		opt = o[0]
	}
	for _, a := range opt.After {
		for _, s := range steps {
			if e, _ := s.(J).Get("err"); e == a.Err {
				s.(J).Set("after", a.Step)
				break
			}
		}
	}
	frames := opt.Frames
	if frames == nil {
		frames = L()
	}
	// m stays empty: the messages between functions of the System's own scenario pages; the steps carry this one.
	s := obj("id", id, "n", n, "g", groups[id], "d", d, "v", "plan", "m", L(), "steps", steps, "frames", frames)
	var logic any = opt.Logic
	if gs := generated.Object("scenarios"); gs != nil {
		if g, ok := gs.Get(id); ok {
			logic = g
		}
	}
	if j, ok := logic.(J); ok && j != nil && j.Len() > 0 {
		s.Set("logic", j)
	}
	scenarios = append(scenarios, s)
}

func main() {
	if b, err := os.ReadFile(generatedFile); err == nil {
		v, err := ojson.Loads(b)
		if err != nil {
			fmt.Fprintln(os.Stderr, generatedFile+":", err)
			os.Exit(1)
		}
		generated = v.(J)
	}
	units := build()
	if err := os.WriteFile(out, []byte(ojson.Dumps(units, 1)+"\n"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	services := units.List("services")
	parts, steps := 0, 0
	for _, s := range services {
		parts += len(s.(J).List("parts"))
	}
	for _, s := range scenarios {
		steps += len(s.(J).List("steps"))
	}
	fmt.Println(len(services), "services,", parts, "parts,", len(scenarios), "scenarios,", steps, "steps")
}

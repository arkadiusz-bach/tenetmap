package store

// The elements of a model by services, one by one: each with its address, its kind, the element above it and the
// elements below it. The tools that read and change a single element (unitread.go, unitchange.go) work on this index
// instead of the whole model.
//
//	system              the root: what the model keeps beside its elements (commit, participants, areas…)
//	u-<service>         service
//	u-<service>/<id>    assumption of a service (its id; #<place> when it has none)
//	p-<service>-<proc>  process
//	t-<service>-<thr>   thread
//	f-<function>        function
//	k-<step>            step
//	x-<exchange>        exchange between services
//	s-<meeting>         meeting point of threads
//	w-<scenario>        scenario

import (
	"strconv"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// The kinds of elements of a model.
const (
	UnitSystem     = "system"
	UnitService    = "service"
	UnitAssumption = "assumption"
	UnitProcess    = "process"
	UnitThread     = "thread"
	UnitFunction   = "function"
	UnitStep       = "step"
	UnitExchange   = "exchange"
	UnitMeeting    = "meeting"
	UnitScenario   = "scenario"
)

// UnitKinds are the kinds a list of elements can ask for, in the order of the tree.
var UnitKinds = []string{UnitService, UnitAssumption, UnitProcess, UnitThread, UnitFunction, UnitStep, UnitExchange,
	UnitMeeting, UnitScenario}

// unitStructure are the keys of an element that hold other elements or say where it stands. A change of the element's
// own fields never names them: elements below it are added, removed and moved one by one.
var unitStructure = map[string][]string{
	UnitSystem:     {"services", "functions", "sync", "exchanges", "scenarios"},
	UnitService:    {"id", "procs", "as"},
	UnitAssumption: {"id"},
	UnitProcess:    {"id", "threads"},
	UnitThread:     {"id", "f"},
	UnitFunction:   {"id", "steps", "svc", "th"},
	UnitStep:       {"id"},
	UnitExchange:   {"id"},
	UnitMeeting:    {"id"},
	UnitScenario:   {"id"},
}

// unitTitles is the field that names an element of each kind.
var unitTitles = map[string]string{UnitService: "n", UnitAssumption: "t", UnitProcess: "n", UnitThread: "n",
	UnitFunction: "n", UnitStep: "n", UnitExchange: "pr", UnitMeeting: "k", UnitScenario: "n"}

// unitRef is one element of a model.
type unitRef struct {
	address, kind, parent string
	item                  jsonval.Dict // the element in the model; the model itself for the root
	children              []string     // the elements directly below it, in order
	assumptions           []string     // a service: the addresses of its own assumptions, in order
}

// unitTree is a model with its elements by address.
type unitTree struct {
	model jsonval.Dict
	refs  map[string]*unitRef
	order []string // the addresses in the order of the tree, the root first; assumptions stay out
}

// assumptionAddress is the address of an assumption of a service: its id, or its place (from 1) when it has none.
func assumptionAddress(service string, a any, i int) string {
	if d, ok := a.(jsonval.Dict); ok {
		if id, isText := d.Value("id").(string); isText && id != "" && !strings.ContainsAny(id, "/#") {
			return service + "/" + id
		}
	}
	return service + "/#" + strconv.Itoa(i+1)
}

// indexUnits finds every element of a model. A function that no thread lists has no place in the tree and stays out.
func indexUnits(model jsonval.Dict) *unitTree {
	tree := &unitTree{model: model, refs: map[string]*unitRef{}}
	add := func(address, kind, parent string, item jsonval.Dict) *unitRef {
		ref := &unitRef{address: address, kind: kind, parent: parent, item: item}
		if _, taken := tree.refs[address]; taken {
			return ref // the first element keeps an address two of them claim; the checks of a write refuse the model
		}
		tree.refs[address] = ref
		if kind == UnitAssumption {
			tree.refs[parent].assumptions = append(tree.refs[parent].assumptions, address)
			return ref
		}
		tree.order = append(tree.order, address)
		if p := tree.refs[parent]; p != nil {
			p.children = append(p.children, address)
		}
		return ref
	}
	add(SystemRoot, UnitSystem, "", model)
	functions := map[string]jsonval.Dict{}
	for _, f := range Dicts(List(model, "functions")) {
		functions[Str(f, "id")] = f
	}
	for _, s := range Dicts(List(model, "services")) {
		sid := Str(s, "id")
		service := "u-" + sid
		add(service, UnitService, SystemRoot, s)
		for i, a := range anyList(s.Value("as")) {
			if d, ok := a.(jsonval.Dict); ok {
				add(assumptionAddress(service, a, i), UnitAssumption, service, d)
			}
		}
		for _, p := range Dicts(List(s, "procs")) {
			process := "p-" + sid + "-" + Str(p, "id")
			add(process, UnitProcess, service, p)
			for _, th := range Dicts(List(p, "threads")) {
				thread := "t-" + sid + "-" + Str(th, "id")
				add(thread, UnitThread, process, th)
				for _, fid := range StrList(th.Value("f")) {
					f := functions[fid]
					if f == nil {
						continue
					}
					add("f-"+fid, UnitFunction, thread, f)
					for i, step := range Dicts(List(f, "steps")) {
						add(stepAddress(fid, step, i), UnitStep, "f-"+fid, step)
					}
				}
			}
		}
	}
	for _, x := range Dicts(List(model, "exchanges")) {
		add(Str(x, "id"), UnitExchange, SystemRoot, x)
	}
	for _, y := range Dicts(List(model, "sync")) {
		add("s-"+Str(y, "id"), UnitMeeting, SystemRoot, y)
	}
	for _, w := range Dicts(List(model, "scenarios")) {
		add("w-"+Str(w, "id"), UnitScenario, SystemRoot, w)
	}
	return tree
}

// node is the element of the map that keeps an element of the model: itself, or its service for an assumption.
func (ref *unitRef) node() string {
	if ref.kind == UnitAssumption {
		return ref.parent
	}
	return ref.address
}

// title is the name of an element.
func (ref *unitRef) title() string {
	if ref.kind == UnitSystem {
		return "System"
	}
	return jsonval.Str(getOr(ref.item, unitTitles[ref.kind], ""))
}

// below are the addresses under an element, in the order of the tree, without its assumptions.
func (tree *unitTree) below(address string) []string {
	var out []string
	var walk func(string)
	walk = func(a string) {
		for _, child := range tree.refs[a].children {
			out = append(out, child)
			walk(child)
		}
	}
	if tree.refs[address] != nil {
		walk(address)
	}
	return out
}

// path are the elements above one, the outermost first, without the root.
func (tree *unitTree) path(address string) []*unitRef {
	var out []*unitRef
	for ref := tree.refs[address]; ref != nil && ref.parent != "" && ref.parent != SystemRoot; {
		ref = tree.refs[ref.parent]
		if ref == nil {
			break
		}
		out = append([]*unitRef{ref}, out...)
	}
	return out
}

// service is the service an element belongs to: itself for a service, nil for an element beside the services.
func (tree *unitTree) service(address string) *unitRef {
	for ref := tree.refs[address]; ref != nil; ref = tree.refs[ref.parent] {
		if ref.kind == UnitService {
			return ref
		}
	}
	return nil
}

// plainAddress is an address without the prefix of a task anchor.
func plainAddress(address string) string { return strings.TrimPrefix(address, UnitAnchorPrefix) }

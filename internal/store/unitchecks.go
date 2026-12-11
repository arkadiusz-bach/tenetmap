package store

// Checks of a model by services before it becomes a draft of the map. A whole-model write must not remove or replace
// anything its writer did not mean to: a new step never takes the address of another step, a part the writer left out
// stays as the map has it, a list stays a list, a copy read at an older revision is refused, and the states, lanes and
// commit hold values the views understand.

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// stepIDForm is the form of a step's own id: k-, then letters, digits, _, . and -.
var stepIDForm = regexp.MustCompile(`^k-[A-Za-z0-9_.-]+$`)

// UnitStates are the states of an element of the model: in the code, planned, an assumption, missing.
var UnitStates = []string{"kod", "plan", "zal", "brak"}

var unitStates = set(UnitStates...)

// commitForm is the commit a model was checked at: 7 to 40 hexadecimal digits.
var commitForm = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

// stepPlace names a step in messages: its function and its place in the function, from 1.
func stepPlace(fn string, i int) string { return "f-" + fn + "/" + strconv.Itoa(i+1) }

// freeStepAddress is the first address k-<function>-<n> that taken does not hold.
func freeStepAddress(fn string, taken func(string) bool) string {
	for n := 1; ; n++ {
		if address := "k-" + fn + "-" + strconv.Itoa(n); !taken(address) {
			return address
		}
	}
}

// checkSteps: every step has an address of its own. A step without an id takes k-<function>-<place>, which must not
// be the id of another step of the model; an id a step gives itself has the form of a step address. With the nodes of
// the map, a step without an id also must not take the address of a step of the map with another name, which would
// hand that step's tasks and history to the new step. A suggested id is free in the model and on the map.
func checkSteps(ctx context.Context, units jsonval.Dict, nodes *ojson.Object) error {
	given := map[string]bool{}
	for _, f := range Dicts(List(units, "functions")) {
		for _, step := range Dicts(List(f, "steps")) {
			if id, ok := step.Value("id").(string); ok && id != "" {
				given[id] = true
			}
		}
	}
	owner := map[string]string{}
	free := func(fn string) string {
		return freeStepAddress(fn, func(a string) bool { return given[a] || owner[a] != "" || Has(nodes, a) })
	}
	for _, f := range Dicts(List(units, "functions")) {
		fn := Str(f, "id")
		for i, step := range Dicts(List(f, "steps")) {
			raw, has := step.Get("id")
			own := has && raw != nil && raw != ""
			if own {
				if id, ok := raw.(string); !ok || !stepIDForm.MatchString(id) {
					return invalid(ctx, "The id {id} of step {step} is no address of a step: it starts with k- and holds "+
						"only letters, digits, _, . and -.", i18n.P{"id": JSON(raw), "step": stepPlace(fn, i)})
				}
			}
			address := stepAddress(fn, step, i)
			if first, taken := owner[address]; taken || (!own && given[address]) {
				second := stepPlace(fn, i)
				if !taken { // a step further on names this address as its own id
					first = second
					for _, g := range Dicts(List(units, "functions")) {
						for j, other := range Dicts(List(g, "steps")) {
							if jsonval.Equal(other.Value("id"), address) {
								second = stepPlace(Str(g, "id"), j)
							}
						}
					}
				}
				return invalid(ctx, "Two steps would share the address {address}: {first} and {second}. Give the new "+
					"step its own id, for example {suggestion}.", i18n.P{"address": address, "first": first,
					"second": second, "suggestion": free(fn)})
			}
			owner[address] = stepPlace(fn, i)
			if own || nodes == nil {
				continue
			}
			if there := Item(nodes, address); there != nil && !jsonval.Equal(there.Value("label"), step.Value("n")) {
				return invalid(ctx, "Step {step} has no id, so it would take the address {address} of the step “{label}”. "+
					"Give the new step its own id, for example {suggestion}, or the id of the step it replaces.",
					i18n.P{"step": stepPlace(fn, i), "address": address, "label": there.Value("label"),
						"suggestion": free(fn)})
			}
		}
	}
	return nil
}

// checkUnitValues: the states are those of the views, a step runs on a lane of its function, and the commit is a hash.
func checkUnitValues(ctx context.Context, units jsonval.Dict) error {
	certainty := func(item jsonval.Dict, element string) error {
		v, has := item.Get("v")
		if !has || v == nil {
			return nil
		}
		if s, ok := v.(string); ok && unitStates[s] {
			return nil
		}
		return invalid(ctx, "The state v of {element} is {value}; it is one of {states}.",
			i18n.P{"element": element, "value": JSON(v), "states": strings.Join(UnitStates, ", ")})
	}
	// An element also says whether it exists (life); an assumption has only its state v.
	state := func(item jsonval.Dict, element string) error {
		if err := certainty(item, element); err != nil {
			return err
		}
		life, has := item.Get("life")
		if !has || life == nil {
			return nil
		}
		if s, ok := life.(string); ok && unitLives[s] {
			return nil
		}
		return invalid(ctx, "The life state of {element} is {value}; it is one of {states}.",
			i18n.P{"element": element, "value": JSON(life), "states": strings.Join(UnitLives, ", ")})
	}
	if c, has := units.Get("commit"); has && c != nil && c != "" {
		if s, ok := c.(string); !ok || !commitForm.MatchString(s) {
			return invalid(ctx, "The commit of the model is {value}; give the hash of the commit it describes, 7 to 40 "+
				"hexadecimal digits.", i18n.P{"value": JSON(c)})
		}
	}
	if p, ok := units.Value("project").(jsonval.Dict); ok {
		for _, field := range []string{"assumptions", "earlier_assumptions"} {
			for _, a := range Dicts(anyList(p.Value(field))) {
				if err := certainty(a, Str(a, "id")); err != nil {
					return err
				}
			}
		}
	}
	for _, s := range Dicts(List(units, "services")) {
		sid := "u-" + Str(s, "id")
		if err := state(s, sid); err != nil {
			return err
		}
		for _, a := range Dicts(anyList(s.Value("as"))) {
			if err := certainty(a, sid+" "+Str(a, "id")); err != nil {
				return err
			}
		}
		for _, p := range Dicts(List(s, "procs")) {
			for _, th := range Dicts(List(p, "threads")) {
				if err := state(th, "t-"+Str(s, "id")+"-"+Str(th, "id")); err != nil {
					return err
				}
			}
		}
	}
	for _, f := range Dicts(List(units, "functions")) {
		fn := Str(f, "id")
		if err := state(f, "f-"+fn); err != nil {
			return err
		}
		given, hasLanes := f.Get("lanes")
		hasLanes = hasLanes && given != nil
		lanes, isList := given.([]any)
		if hasLanes && !isList {
			return invalid(ctx, "The lanes of function {function} are {value}; give the list of its participants.",
				i18n.P{"function": "f-" + fn, "value": JSON(given)})
		}
		for i, step := range Dicts(List(f, "steps")) {
			if err := state(step, stepAddress(fn, step, i)); err != nil {
				return err
			}
			lane, has := step.Get("lane")
			if !has || lane == nil || containsValue(lanes, lane) {
				continue
			}
			if !hasLanes {
				return invalid(ctx, "Step {step} runs on the lane {lane}, but function {function} has no lanes; give "+
					"the function the list of its participants.", i18n.P{"step": stepAddress(fn, step, i),
					"lane": JSON(lane), "function": "f-" + fn})
			}
			return invalid(ctx, "Step {step} runs on the lane {lane}, which function {function} does not have; its "+
				"lanes are {lanes}.", i18n.P{"step": stepAddress(fn, step, i), "lane": JSON(lane), "function": "f-" + fn,
				"lanes": strings.Join(StrList(lanes), ", ")})
		}
	}
	for _, field := range []string{"exchanges", "sync", "scenarios"} {
		for _, item := range Dicts(List(units, field)) {
			if err := state(item, Str(item, "id")); err != nil {
				return err
			}
		}
	}
	return nil
}

func containsValue(values []any, v any) bool {
	for _, x := range values {
		if jsonval.Equal(x, v) {
			return true
		}
	}
	return false
}

// isList: the value is a JSON list.
func isList(v any) bool {
	switch v.(type) {
	case []any, []string:
		return true
	}
	return false
}

// notAList refuses a value that is no list where an element keeps a list. A reader of the model takes such a value
// for an empty list (List, Dicts), so letting it through would take everything the list holds off the map.
func notAList(ctx context.Context, element, key string, value any) error {
	shown := JSON(value)
	if jsonval.Len(shown) > 80 {
		shown = jsonval.Slice(shown, 0, 80) + "…"
	}
	return invalid(ctx, "The list {key} of {element} is {value}; send a list. A key you leave out keeps the list the "+
		"project has, and an empty list removes what it holds.", i18n.P{"key": key, "element": element, "value": shown})
}

// checkUnitLists: the lists of an element that the server reads itself are lists, and the elements below an element
// are objects: the assumptions (as) and the processes of a service, the threads of a process, the functions of a
// thread, the steps of a function with their assumptions, and the messages of a scenario. Anything else there would
// be read as nothing: a text in the place of the assumptions, or steps named by their ids, would take them all off
// the map. The lanes of a function have their own check (checkUnitValues).
func checkUnitLists(ctx context.Context, units jsonval.Dict) error {
	check := func(item jsonval.Dict, element string, objects bool, keys ...string) error {
		for _, key := range keys {
			value, has := item.Get(key)
			if !has || value == nil {
				continue
			}
			if !isList(value) {
				return notAList(ctx, element, key, value)
			}
			for _, x := range anyList(value) {
				if _, isObject := x.(jsonval.Dict); objects && !isObject {
					return invalid(ctx, "The list {key} of {element} holds {value}, which is no object; give every "+
						"element of the list as an object with its fields.", i18n.P{"key": key, "element": element,
						"value": JSON(x)})
				}
			}
		}
		return nil
	}
	for _, s := range Dicts(List(units, "services")) {
		sid := Str(s, "id")
		if err := check(s, "u-"+sid, false, "as"); err != nil {
			return err
		}
		if err := check(s, "u-"+sid, true, "procs"); err != nil {
			return err
		}
		for _, p := range Dicts(List(s, "procs")) {
			if err := check(p, "p-"+sid+"-"+Str(p, "id"), true, "threads"); err != nil {
				return err
			}
			for _, th := range Dicts(List(p, "threads")) {
				if err := check(th, "t-"+sid+"-"+Str(th, "id"), false, "f"); err != nil {
					return err
				}
			}
		}
	}
	for _, f := range Dicts(List(units, "functions")) {
		fn := Str(f, "id")
		if err := check(f, "f-"+fn, true, "steps"); err != nil {
			return err
		}
		for i, step := range Dicts(List(f, "steps")) {
			if err := check(step, stepAddress(fn, step, i), false, "as"); err != nil {
				return err
			}
		}
	}
	for _, w := range Dicts(List(units, "scenarios")) {
		if err := check(w, "w-"+Str(w, "id"), false, "m"); err != nil {
			return err
		}
	}
	return nil
}

// keepMissingParts fills in what a writer left out (a key absent or null) with what the map has, so a write does not
// remove it by accident: a part of the model, such as the scenarios, and a list of an element the map has, such as
// the assumptions of a service or of a step, the steps of a function or the processes of a service. An element is
// the one of the map with its address, wherever the writer put it: a step moved to another function and a thread
// moved to another process of its service keep their lists as well. An empty list still removes every element of a
// list. A value that is neither a list nor null where the map has a list is refused: it would be read as an empty
// list; and so is a part of the model that is no object where the map has one. It returns a copy and what it kept: a
// part by its key, a list of an element as <element>.<key>.
func keepMissingParts(ctx context.Context, units jsonval.Dict, data jsonval.Dict) (jsonval.Dict, []any, error) {
	current := ElementsToUnits(List(data, "nodes"), List(data, "edges"))
	if current == nil {
		return units, nil, nil
	}
	out := ojson.Clone(units).(jsonval.Dict)
	kept := []any{}
	for _, key := range current.Keys() {
		if key == "features" { // the product functions of the map, lent to the model
			continue
		}
		v, has := out.Get(key)
		if !has || v == nil {
			out.Set(key, ojson.Clone(current.Value(key)))
			kept = append(kept, key)
			continue
		}
		// A part keeps its kind: another value in the place of a list, or of an object such as the project with its
		// earlier assumptions, would wipe what the part holds.
		switch current.Value(key).(type) {
		case []any:
			if !isList(v) {
				return nil, nil, invalid(ctx, "The field {field} of the model must be a list.", i18n.P{"field": key})
			}
		case jsonval.Dict:
			if _, isObject := v.(jsonval.Dict); !isObject {
				return nil, nil, invalid(ctx, "The field {field} of the model must be an object.", i18n.P{"field": key})
			}
		}
	}
	var problem error
	// The lists of one element: item as the writer sent it, there as the map has it. The lists named in but are not
	// filled in.
	lists := func(item, there jsonval.Dict, name string, but ...string) {
		for _, key := range there.Keys() {
			if _, list := there.Value(key).([]any); !list {
				continue
			}
			v, has := item.Get(key)
			switch {
			case has && v != nil:
				if !isList(v) && problem == nil {
					problem = notAList(ctx, name, key, v)
				}
			case !contains(but, key):
				item.Set(key, ojson.Clone(there.Value(key)))
				kept = append(kept, name+"."+key)
			}
		}
	}
	// pairs calls with for every element the writer sent that the map has under the same id.
	pairs := func(sent, onMap any, id func(item jsonval.Dict, i int) string, with func(item, there jsonval.Dict, id string)) {
		index := map[string]jsonval.Dict{}
		for i, there := range Dicts(anyList(onMap)) {
			index[id(there, i)] = there
		}
		for i, item := range Dicts(anyList(sent)) {
			if key := id(item, i); key != "" && index[key] != nil {
				with(item, index[key], key)
			}
		}
	}
	own := func(item jsonval.Dict, _ int) string { return Str(item, "id") }
	if project, ok := out.Value("project").(jsonval.Dict); ok {
		if there, ok := current.Value("project").(jsonval.Dict); ok {
			// The assumptions of the project live on the map and are not written from the model. The earlier ones
			// stay when the writer left them out, unless the model brings assumptions of its own: those become the
			// earlier ones (rootUnit), as when the model first came.
			own := false
			for _, a := range anyList(project.Value("assumptions")) {
				if d, isDict := a.(jsonval.Dict); !isDict || d.Value("from") != "map" {
					own = true
				}
			}
			if own {
				lists(project, there, "project", "assumptions", "earlier_assumptions")
			} else {
				lists(project, there, "project", "assumptions")
			}
		}
	}
	pairs(out.Value("services"), current.Value("services"), own, func(s, there jsonval.Dict, sid string) {
		lists(s, there, "u-"+sid)
		pairs(s.Value("procs"), there.Value("procs"), own, func(p, there jsonval.Dict, pid string) {
			lists(p, there, "p-"+sid+"-"+pid)
		})
		// The address of a thread, t-<service>-<id>, does not name its process: a thread the writer moved to another
		// process of the service, a new one included, is still the thread the map has.
		threads := []any{}
		for _, p := range Dicts(anyList(there.Value("procs"))) {
			threads = append(threads, anyList(p.Value("threads"))...)
		}
		for _, p := range Dicts(anyList(s.Value("procs"))) {
			pairs(p.Value("threads"), threads, own, func(th, there jsonval.Dict, tid string) {
				lists(th, there, "t-"+sid+"-"+tid)
			})
		}
	})
	pairs(out.Value("functions"), current.Value("functions"), own, func(f, there jsonval.Dict, fn string) {
		lists(f, there, "f-"+fn)
	})
	// A step is the one of the map with its address, in whichever function the writer put it: the write moves the
	// element with that address (UnitsToElements), so its lists stay with it.
	steps := map[string]jsonval.Dict{}
	for _, f := range Dicts(anyList(current.Value("functions"))) {
		for i, step := range Dicts(anyList(f.Value("steps"))) {
			steps[stepAddress(Str(f, "id"), step, i)] = step
		}
	}
	for _, f := range Dicts(anyList(out.Value("functions"))) {
		for i, step := range Dicts(anyList(f.Value("steps"))) {
			if address := stepAddress(Str(f, "id"), step, i); steps[address] != nil {
				lists(step, steps[address], address)
			}
		}
	}
	for _, part := range []struct{ key, prefix string }{{"scenarios", "w-"}, {"exchanges", ""}, {"sync", "s-"},
		{"areas", "areas/"}, {"code_exchanges", "code_exchanges/"}} {
		pairs(out.Value(part.key), current.Value(part.key), own, func(item, there jsonval.Dict, id string) {
			lists(item, there, part.prefix+id)
		})
	}
	if problem != nil {
		return nil, nil, problem
	}
	return out, kept, nil
}

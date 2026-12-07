package store

// Checks of a model by services before it becomes a draft of the map. A whole-model write must not remove or replace
// anything its writer did not mean to: a new step never takes the address of another step, a part the writer left out
// stays as the map has it, a copy read at an older revision is refused, and the states, lanes and commit hold values
// the views understand.

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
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
func checkSteps(ctx context.Context, units py.Dict, nodes *ojson.Object) error {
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
							if py.Equal(other.Value("id"), address) {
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
			if there := Item(nodes, address); there != nil && !py.Equal(there.Value("label"), step.Value("n")) {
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
func checkUnitValues(ctx context.Context, units py.Dict) error {
	certainty := func(item py.Dict, element string) error {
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
	state := func(item py.Dict, element string) error {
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
	if p, ok := units.Value("project").(py.Dict); ok {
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
		lanes, hasLanes := f.Value("lanes").([]any)
		for i, step := range Dicts(List(f, "steps")) {
			if err := state(step, stepAddress(fn, step, i)); err != nil {
				return err
			}
			lane, has := step.Get("lane")
			if !hasLanes || !has || lane == nil || containsValue(lanes, lane) {
				continue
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
		if py.Equal(x, v) {
			return true
		}
	}
	return false
}

// keepMissingParts fills in the parts of the model a writer left out (a key absent or null) with those of the map, so
// a model sent without its scenarios does not remove them. An empty list still removes every element of a list. It
// returns a copy and the keys it kept.
func keepMissingParts(units py.Dict, data py.Dict) (py.Dict, []any) {
	current := ElementsToUnits(List(data, "nodes"), List(data, "edges"))
	if current == nil {
		return units, nil
	}
	out := ojson.Clone(units).(py.Dict)
	kept := []any{}
	for _, key := range current.Keys() {
		if key == "features" { // the product functions of the map, lent to the model
			continue
		}
		if v, has := out.Get(key); !has || v == nil {
			out.Set(key, ojson.Clone(current.Value(key)))
			kept = append(kept, key)
		}
	}
	return out, kept
}

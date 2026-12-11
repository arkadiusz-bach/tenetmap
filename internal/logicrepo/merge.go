package logicrepo

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/logicgen"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// Merge puts the generated logic into a copy of a project's model by services, as scripts/logic_for_model.py (removed in T-10) and
// the build scripts of the examples did: each scenario of the model the code opens (`@logic fn … start=ID`) takes
// the generated logic, and every code item a lane of those scenarios stands for takes the lines counted from the
// code (the line declaring it and those of its methods, annotated or not; a function keeps the line of its own
// declaration, not that of an annotated method inside it, as the build script of the test shop does). Scenarios of the code that the model
// does not have are returned in unknown: a scenario is added to the model by a person, not by the generator.
func Merge(units jsonval.Dict, res logicgen.Result) (merged jsonval.Dict, changed, unknown []string, err error) {
	merged = store.CopyDict(units)
	scenarios := map[string]jsonval.Dict{}
	for _, s := range store.Dicts(store.List(merged, "scenarios")) {
		scenarios[store.Str(s, "id")] = s
	}
	ids := make([]string, 0, len(res.Scenarios))
	for id := range res.Scenarios {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	used := map[string]bool{}
	for _, id := range ids {
		sc := scenarios[id]
		if sc == nil {
			unknown = append(unknown, id)
			continue
		}
		logic, err := toPy(res.Scenarios[id])
		if err != nil {
			return nil, nil, nil, err
		}
		if !jsonval.Equal(sc.Value("logic"), logic) {
			changed = append(changed, id)
		}
		sc.Set("logic", logic)
		for _, lane := range res.Scenarios[id].Lanes {
			if lane.El != "" {
				used[lane.El] = true
			}
		}
	}
	lines := map[string]logicgen.Symbol{}
	for k, v := range res.Symbols {
		lines[k] = v
	}
	for k, v := range res.Defs {
		lines[k] = v
	}
	for _, s := range store.Dicts(store.List(merged, "services")) {
		for _, p := range store.Dicts(store.List(s, "parts")) {
			for _, c := range store.Dicts(store.List(p, "code")) {
				id := store.Str(c, "id")
				if !used[store.Str(s, "id")+"/"+store.Str(p, "id")+"#"+id] {
					continue
				}
				// the line declaring the item; a function without one found takes the line of its own method
				if d, ok := lines[id]; ok {
					c.Set("line", int64(d.Line))
				}
				for _, m := range store.Dicts(store.List(c, "m")) {
					name := id + "." + store.Str(m, "n")
					if store.Str(m, "n") == id {
						name = id
					}
					if sym, ok := lines[name]; ok {
						m.Set("line", int64(sym.Line))
					}
				}
			}
		}
	}
	return merged, changed, unknown, nil
}

func toPy(v any) (any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return ojson.LoadsPy(b)
}

// NodeDiff is how the logic of one scenario differs between two versions: the nodes only in the new one, those
// only in the old one, and the number of nodes that stayed but moved to another line.
type NodeDiff struct {
	Scenario string   `json:"scenario"`
	Added    []string `json:"added,omitempty"`
	Removed  []string `json:"removed,omitempty"`
	Moved    int      `json:"moved,omitempty"`
}

type flat struct {
	key, text string
	line      int64
}

// flatten lists the nodes of a logic in the order of the code, each with a key of what it says (kind, lane, label,
// target, end) and its line.
func flatten(logic any, out *[]flat) {
	d, _ := logic.(jsonval.Dict)
	if d == nil {
		return
	}
	var walk func(nodes []any)
	walk = func(nodes []any) {
		for _, n := range store.Dicts(nodes) {
			t, l := store.Str(n, "t"), store.Str(n, "l")
			key := strings.Join([]string{t, store.Str(n, "in"), l, store.Str(n, "to"), store.Str(n, "k"),
				store.Str(n, "c")}, "\x1f")
			text := t
			if l != "" {
				text += " „" + l + "”"
			} else if c := store.Str(n, "c"); c != "" {
				text += " " + c
			}
			if to := store.Str(n, "to"); to != "" {
				text += " → " + to
			}
			line, _ := jsonval.Int(n.Value("line"))
			*out = append(*out, flat{key, text, line})
			walk(store.List(n, "do"))
			for _, b := range store.Dicts(store.List(n, "br")) {
				walk(store.List(b, "do"))
			}
		}
	}
	walk(store.List(d, "nodes"))
}

// Diff compares the logic of each scenario of two models (before: the accepted map, after: generated), for the
// scenarios named.
func Diff(before, after jsonval.Dict, scenarios []string) []NodeDiff {
	logicOf := func(units jsonval.Dict) map[string]any {
		out := map[string]any{}
		for _, s := range store.Dicts(store.List(units, "scenarios")) {
			out[store.Str(s, "id")] = s.Value("logic")
		}
		return out
	}
	old, now := logicOf(before), logicOf(after)
	var diffs []NodeDiff
	for _, id := range scenarios {
		var a, b []flat
		flatten(old[id], &a)
		flatten(now[id], &b)
		left := map[string][]int64{}
		for _, n := range a {
			left[n.key] = append(left[n.key], n.line)
		}
		d := NodeDiff{Scenario: id}
		for _, n := range b {
			if lines := left[n.key]; len(lines) > 0 {
				if lines[0] != n.line {
					d.Moved++
				}
				left[n.key] = lines[1:]
				continue
			}
			d.Added = append(d.Added, describe(n))
		}
		for _, n := range a {
			if lines := left[n.key]; len(lines) > 0 {
				left[n.key] = lines[1:]
				d.Removed = append(d.Removed, describe(n))
			}
		}
		if len(d.Added) > 0 || len(d.Removed) > 0 || d.Moved > 0 {
			diffs = append(diffs, d)
		}
	}
	return diffs
}

func describe(n flat) string {
	if n.line > 0 {
		return fmt.Sprintf("%s (line %d)", n.text, n.line)
	}
	return n.text
}

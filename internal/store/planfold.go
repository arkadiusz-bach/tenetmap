package store

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// The approved plans of open tasks stand in the System one on another: the plan of a task approved second was made
// on the System with the first plan in it. So a plan is laid on main's code in the order the plans were made, as the
// System is built after main's new code (TEN-103), and the places a plan touches are named in the paths of main's
// code, so that two plans made on different Systems still meet on the same step.

// PlanFold is one plan laid on main's code: what it stood on and gives (Before, After), what it is laid on (On: the
// code with the plans under it), the conflicts with that (then it is left out), whether it moved (it stood on
// something else), and the logic after it.
type PlanFold struct {
	Proposal  jsonval.Dict
	On        any
	Before    any
	After     any
	Conflicts []LogicTouch
	Moved     bool
	Landed    bool
	Next      any
}

// FoldPlans lays the plans of a scenario on its code, the newest plan of each task, oldest first. pinned is newest
// first, as Proposals lists them. The answer is the logic with every plan that fits, and each plan's fold. A plan of
// a task whose code is main's code now (landed: its branch is merged) is neither laid nor held: main has it.
func FoldPlans(code any, pinned []jsonval.Dict, scenario string, landed func(task string) bool) (any, []PlanFold) {
	var plans []jsonval.Dict
	seen := map[string]bool{}
	for _, d := range pinned {
		task := jsonval.Str(d.Value("task_id"))
		if _, ok := PlanLogic(d, scenario); !ok || seen[task] {
			continue
		}
		seen[task] = true
		plans = append([]jsonval.Dict{d}, plans...)
	}
	cur := ojson.Clone(code)
	var out []PlanFold
	for _, d := range plans {
		if landed != nil && landed(jsonval.Str(d.Value("task_id"))) {
			out = append(out, PlanFold{Proposal: d, Landed: true})
			continue
		}
		before := PlanBefore(d, scenario)
		after, _ := PlanLogic(d, scenario)
		next, conflicts := MergeLogic(before, after, cur)
		fold := PlanFold{Proposal: d, On: ojson.Clone(cur), Before: before, After: after, Conflicts: conflicts}
		if len(conflicts) == 0 {
			fold.Moved = !SameLogic(before, cur)
			fold.Next = next
			cur = next
		}
		out = append(out, fold)
	}
	return cur, out
}

var branchList = regexp.MustCompile(`/br[0-9]+$`)

// pathsOnto maps the paths of the nodes of a logic (b) to the paths of the same nodes in another logic (a), as
// logicAlign lays them over each other. A node b has and a does not maps to the place a new node takes in a: the
// anchor of an addition ("<path>/+", or "<list>/^" at the start of a list), with all the nodes under it.
func pathsOnto(parentA, parentB string, a, b []jsonval.Dict, same, added map[string]string, nodes map[string]jsonval.Dict) {
	pathsA, pathsB := logicPath(parentA, a), logicPath(parentB, b)
	pair, after := logicAlign(a, b)
	for i, j := range pair {
		if j < 0 {
			continue
		}
		same[pathsB[j]] = pathsA[i]
		nodes[pathsB[j]] = a[i]
		pathsOnto(pathsA[i]+"/do", pathsB[j]+"/do", validNodes(a[i].Value("do")), validNodes(b[j].Value("do")), same, added, nodes)
		ba, bb := Dicts(asList(a[i].Value("br"))), Dicts(asList(b[j].Value("br")))
		for bi := 0; bi < len(ba) && bi < len(bb); bi++ {
			s := "/br" + strconv.Itoa(bi)
			pathsOnto(pathsA[i]+s, pathsB[j]+s, validNodes(ba[bi].Value("do")), validNodes(bb[bi].Value("do")), same, added, nodes)
		}
	}
	for anchor, news := range after {
		key := parentA + "/^"
		if anchor >= 0 {
			key = pathsA[anchor] + "/+"
		}
		for _, k := range news {
			all := map[string]LogicTouch{}
			touchAll(pathsB[k], b[k], "", all)
			for p := range all {
				added[p] = key
			}
		}
	}
}

// TouchesOnto names the places a change (before → after) touches in the paths of another logic (onto): the touches
// of a plan made on a System with other plans in it, named as on main's code.
func TouchesOnto(onto, before, after any) map[string]LogicTouch {
	touches := LogicTouches(before, after)
	if onto == nil || before == nil || SameLogic(onto, before) {
		return touches
	}
	nodes := func(v any) []jsonval.Dict {
		if d, _ := v.(jsonval.Dict); d != nil {
			return validNodes(d.Value("nodes"))
		}
		return nil
	}
	same, added, named := map[string]string{}, map[string]string{}, map[string]jsonval.Dict{}
	pathsOnto("", "", nodes(onto), nodes(before), same, added, named)
	node := func(p string) (string, bool) {
		if m, ok := same[p]; ok {
			return m, true
		}
		if m, ok := added[p]; ok {
			return m, false
		}
		return p, true
	}
	list := func(p string) string {
		if p == "" {
			return ""
		}
		suffix := ""
		switch {
		case strings.HasSuffix(p, "/do"):
			suffix = "/do"
		case branchList.MatchString(p):
			suffix = branchList.FindString(p)
		default:
			return p
		}
		if m, ok := node(strings.TrimSuffix(p, suffix)); ok {
			return m + suffix
		} else {
			return m // a list inside a node the other logic does not have: the place that node takes
		}
	}
	out := map[string]LogicTouch{}
	for k, t := range touches {
		// the node a touch names, as the other logic names it: "z rabatem" of another plan is main's "Rozpocznij płatność"
		at := strings.TrimSuffix(k, "/+")
		if n := named[at]; n != nil && !strings.HasSuffix(k, "/^") {
			t.Label, t.Steps = nodeLabel(n), nodeSteps(n)
		}
		var key string
		switch {
		case strings.HasSuffix(k, "/^"):
			key = list(strings.TrimSuffix(k, "/^"))
			if !strings.HasSuffix(key, "/+") && !strings.HasSuffix(key, "/^") {
				key += "/^"
			}
		case strings.HasSuffix(k, "/+"):
			if m, ok := node(strings.TrimSuffix(k, "/+")); ok {
				key = m + "/+"
			} else {
				key = m
			}
		default:
			key, _ = node(k)
		}
		t.Key = key
		if old, ok := out[key]; ok && old.What != "" && t.What == "added" {
			continue // a change of a node outweighs an addition at the same place
		}
		out[key] = t
	}
	return out
}

// CodeLanded is whether main's code now holds every change the newest logic of a task's branch makes in a scenario,
// counted from the main the branch started from: the branch is merged, and main's change in its steps is the task's.
func CodeLanded(ctx context.Context, data jsonval.Dict, all []any, task, scenario string, code any) bool {
	if code == nil {
		return false
	}
	for _, p := range Dicts(all) {
		if !liveCode(ctx, data, p) || jsonval.Str(p.Value("task_id")) != task {
			continue
		}
		after, ok := PlanLogic(p, scenario)
		if !ok {
			return false
		}
		base := PlanBefore(p, scenario)
		if b, _ := p.Value("logic_base").(jsonval.Dict); b != nil {
			if v, has := b.Get(scenario); has && v != nil {
				base = v
			}
		}
		// main holds every change of the branch: merged with main, the branch adds nothing to it
		got, conflicts := MergeLogic(base, after, code)
		return len(conflicts) == 0 && SameLogic(got, code)
	}
	return false
}

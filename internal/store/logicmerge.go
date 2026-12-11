package store

import (
	"strconv"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// Steps that changes of a scenario's logic touch, and the merge of two such changes made on the same logic (TEN-103).
// Like git compares lines, the server compares the nodes of the logic: two tasks that touch the same node, or put a
// node after the same one, conflict; changes in different places merge, and a plan made on an older main moves onto the
// new main by itself. A node that only moved to another line (main's code read again) is no change.

// LogicTouch is one place a change of a scenario's logic touches: a node it changes or removes, or the node it puts
// new nodes after. Key names the place in the logic it was made on (the keys of the nodes above it and the node's),
// so two changes made on the same logic, or on two logics that share that place, name it alike.
type LogicTouch struct {
	Key   string       `json:"key"`
	Label string       `json:"label"`
	Steps []string     `json:"steps,omitempty"`
	What  string       `json:"what"`          // changed, removed, added
	New   string       `json:"new,omitempty"` // added: the first new node; Label then names the node it follows
	node  jsonval.Dict // the node of the logic it was made on: the one changed or removed, or the one new nodes follow
	gives string       // what the change leaves at the place, without lines: two sides that give the same agree
}

// nodeLabel is what a node is called in a message: its label, else its condition, else its kind.
func nodeLabel(n jsonval.Dict) string {
	if n == nil {
		return ""
	}
	if l := Str(n, "l"); l != "" {
		return l
	}
	if c := Str(n, "c"); c != "" {
		return c
	}
	return Str(n, "t")
}

// nodeSteps are the numbers of the steps of the scenario a node belongs to, as text.
func nodeSteps(n jsonval.Dict) []string {
	var out []string
	switch v := n.Value("s").(type) {
	case []any:
		for _, x := range v {
			out = append(out, jsonval.Str(x))
		}
	case nil:
	default:
		out = append(out, jsonval.Str(v))
	}
	return out
}

// logicPath names each node of a list by the path above it and its key, with a count for nodes of the same key.
func logicPath(parent string, nodes []jsonval.Dict) []string {
	seen := map[string]int{}
	out := make([]string, len(nodes))
	for i, n := range nodes {
		k := logicKey(n)
		seen[k]++
		out[i] = parent + "/" + k + "#" + strconv.Itoa(seen[k])
	}
	return out
}

// logicAlign lays two lists of nodes over each other as LogicDiff does: nodes with the same key in place, between them
// a node of the same kind in the same lane, else of the same kind and label. pair[i] is the node of b that node i of
// a became (-1: removed); after[k] are the nodes of b new after node k of a (-1: before the first).
func logicAlign(a, b []jsonval.Dict) (pair []int, after map[int][]int) {
	pair = make([]int, len(a))
	for i := range pair {
		pair[i] = -1
	}
	ka := make([]string, len(a))
	for i, n := range a {
		ka[i] = logicKey(n)
	}
	kb := make([]string, len(b))
	for i, n := range b {
		kb[i] = logicKey(n)
	}
	label := func(x jsonval.Dict) string {
		if l := Str(x, "l"); l != "" {
			return l
		}
		return Str(x, "c")
	}
	matched := make([]bool, len(b))
	i, j := 0, 0
	gap := func(ui, uj int) {
		used := map[int]bool{}
		wants := []func(x, y jsonval.Dict) bool{
			func(x, y jsonval.Dict) bool { return Str(x, "t") == Str(y, "t") && Str(x, "in") == Str(y, "in") },
			func(x, y jsonval.Dict) bool { return Str(x, "t") == Str(y, "t") && label(x) == label(y) },
		}
		for _, want := range wants {
			from := i
			for k := j; k < uj; k++ {
				if matched[k] {
					continue
				}
				for o := from; o < ui; o++ {
					if !used[o] && want(a[o], b[k]) {
						used[o] = true
						pair[o] = k
						matched[k] = true
						from = o + 1
						break
					}
				}
			}
		}
		i, j = ui, uj
	}
	for _, p := range lcsPairs(ka, kb) {
		gap(p[0], p[1])
		pair[p[0]] = p[1]
		matched[p[1]] = true
		i, j = p[0]+1, p[1]+1
	}
	gap(len(a), len(b))
	after = map[int][]int{}
	// each new node of b stands after the last node of a that came before it in b
	at := make([]int, len(b))
	for k := range at {
		at[k] = -2
	}
	for o, k := range pair {
		if k >= 0 {
			at[k] = o
		}
	}
	last := -1
	for k := range b {
		if at[k] >= 0 {
			last = at[k]
			continue
		}
		after[last] = append(after[last], k)
	}
	return pair, after
}

// ownChanged is whether a node's own fields changed, apart from the nodes under it and its line.
func ownChanged(a, b jsonval.Dict) bool {
	for _, f := range logicFields {
		if !sameJSON(a.Value(f), b.Value(f)) {
			return true
		}
	}
	return false
}

// branchKeys are the guards of a node's branches, in order.
func branchKeys(n jsonval.Dict) []string {
	var out []string
	for _, b := range Dicts(asList(n.Value("br"))) {
		out = append(out, Str(b, "g")+"\x1f"+JSON(b.Value("v")))
	}
	return out
}

// branchesChanged is whether the branches of a node came, went, changed their guard or their order.
func branchesChanged(a, b jsonval.Dict) bool {
	return strings.Join(branchKeys(a), "\x1e") != strings.Join(branchKeys(b), "\x1e")
}

// LogicTouches are the places a change of a scenario's logic touches, by key (LogicTouch). A node removed, or one
// whose branches changed, touches every node under it too.
func LogicTouches(before, after any) map[string]LogicTouch {
	out := map[string]LogicTouch{}
	nodes := func(v any) []jsonval.Dict {
		if d, _ := v.(jsonval.Dict); d != nil {
			return validNodes(d.Value("nodes"))
		}
		return nil
	}
	touchList("", nil, nodes(before), nodes(after), out)
	return out
}

func touchAll(path string, n jsonval.Dict, what string, out map[string]LogicTouch, gives ...string) {
	g := what
	if len(gives) > 0 {
		g = gives[0]
	}
	touch := LogicTouch{Key: path, Label: nodeLabel(n), Steps: nodeSteps(n), What: what, node: n, gives: g}
	out[path] = touch
	// the places inside the node too: an addition the other side makes in it meets this change
	lists := map[string][]jsonval.Dict{path + "/do": validNodes(n.Value("do"))}
	for bi, br := range Dicts(asList(n.Value("br"))) {
		lists[path+"/br"+strconv.Itoa(bi)] = validNodes(br.Value("do"))
	}
	for parent, list := range lists {
		inside := touch
		inside.Key = parent + "/^"
		out[inside.Key] = inside
		for i, p := range logicPath(parent, list) {
			after := touch
			after.Key = p + "/+"
			out[after.Key] = after
			touchAll(p, list[i], what, out, g)
		}
	}
}

// givesOf is what nodes say, without their lines, to compare what two changes leave at one place.
func givesOf(v any) string { return JSON(withoutLines(v)) }

// ownOf is a node's own fields, without the nodes under it.
func ownOf(n jsonval.Dict) jsonval.Dict {
	out := jsonval.NewDict()
	for _, k := range n.Keys() {
		if k != "do" && k != "br" {
			out.Set(k, n.Value(k))
		}
	}
	return out
}

func touchList(parent string, owner jsonval.Dict, a, b []jsonval.Dict, out map[string]LogicTouch) {
	paths := logicPath(parent, a)
	pair, after := logicAlign(a, b)
	for anchor, news := range after {
		key, ref := parent+"/^", owner
		if anchor >= 0 {
			key, ref = paths[anchor]+"/+", a[anchor]
		}
		var steps []string
		var added []any
		for _, k := range news {
			steps = append(steps, nodeSteps(b[k])...)
			added = append(added, b[k])
		}
		if len(steps) == 0 && ref != nil {
			steps = nodeSteps(ref)
		}
		out[key] = LogicTouch{Key: key, Label: nodeLabel(ref), Steps: steps, What: "added", New: nodeLabel(b[news[0]]), node: ref,
			gives: givesOf(added)}
	}
	for i, n := range a {
		if pair[i] < 0 {
			touchAll(paths[i], n, "removed", out)
			continue
		}
		m := b[pair[i]]
		if branchesChanged(n, m) {
			touchAll(paths[i], n, "changed", out, givesOf(m))
			continue
		}
		if ownChanged(n, m) {
			out[paths[i]] = LogicTouch{Key: paths[i], Label: nodeLabel(n), Steps: nodeSteps(n), What: "changed", node: n,
				gives: givesOf(ownOf(m))}
		}
		touchList(paths[i]+"/do", n, validNodes(n.Value("do")), validNodes(m.Value("do")), out)
		mb := Dicts(asList(m.Value("br")))
		for bi, br := range Dicts(asList(n.Value("br"))) {
			touchList(paths[i]+"/br"+strconv.Itoa(bi), n, validNodes(br.Value("do")), validNodes(mb[bi].Value("do")), out)
		}
	}
}

// LogicOverlap are the places both changes touch, in the order of the first.
func LogicOverlap(a, b map[string]LogicTouch) []LogicTouch {
	var out []LogicTouch
	for k, t := range a {
		if _, ok := b[k]; ok {
			out = append(out, t)
		}
	}
	sortTouches(out)
	return out
}

func sortTouches(list []LogicTouch) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j].Key < list[j-1].Key; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

// withoutLines is a logic with the lines and files of its nodes taken out, to compare two logics by what they say.
func withoutLines(v any) any {
	switch x := v.(type) {
	case jsonval.Dict:
		out := jsonval.NewDict()
		for _, k := range x.Keys() {
			if k == "line" || k == "file" {
				continue
			}
			out.Set(k, withoutLines(x.Value(k)))
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = withoutLines(e)
		}
		return out
	}
	return v
}

// SameLogic is whether two logics say the same, whatever lines their nodes stand on.
func SameLogic(a, b any) bool { return sameJSON(withoutLines(a), withoutLines(b)) }

// MergeLogic merges two changes of one scenario's logic made on the same logic (base): ours, a task's plan, and
// theirs, the logic of main now. Changes in different places merge into theirs, with the lines of theirs; places both
// touch are the conflicts, and then the merged logic is nil. Two changes that say the same are no conflict.
func MergeLogic(base, ours, theirs any) (any, []LogicTouch) {
	if SameLogic(ours, theirs) || SameLogic(base, ours) {
		return ojson.Clone(theirs), nil
	}
	if SameLogic(base, theirs) {
		return ojson.Clone(ours), nil
	}
	mine, other := LogicTouches(base, ours), LogicTouches(base, theirs)
	var conflicts []LogicTouch
	for _, t := range LogicOverlap(mine, other) {
		if t.gives == "" || t.gives != other[t.Key].gives { // both sides leaving the same at a place agree
			conflicts = append(conflicts, t)
		}
	}
	if len(conflicts) > 0 {
		return nil, conflicts
	}
	b, _ := base.(jsonval.Dict)
	o, _ := ours.(jsonval.Dict)
	t, _ := theirs.(jsonval.Dict)
	if b == nil || o == nil || t == nil {
		// a scenario one side gives logic first and the other changes: nothing to lay over each other
		return nil, []LogicTouch{{Key: "/", Label: "", What: "changed"}}
	}
	out := ojson.Clone(t).(jsonval.Dict)
	out.Set("nodes", mergeList(validNodes(b.Value("nodes")), validNodes(o.Value("nodes")), validNodes(t.Value("nodes"))))
	// the lanes of both: those ours added stay
	lanes := asList(ojson.Clone(t.Value("lanes")))
	have := map[string]bool{}
	for _, l := range Dicts(lanes) {
		have[Str(l, "id")] = true
	}
	for _, l := range Dicts(asList(o.Value("lanes"))) {
		if !have[Str(l, "id")] {
			lanes = append(lanes, ojson.Clone(l))
		}
	}
	if lanes != nil {
		out.Set("lanes", lanes)
	}
	return out, nil
}

// mergeList merges two changes of a list of nodes that touch different places (LogicTouches found no conflict).
func mergeList(base, ours, theirs []jsonval.Dict) []any {
	po, ao := logicAlign(base, ours)
	pt, at := logicAlign(base, theirs)
	out := []any{}
	emit := func(anchor int) {
		var mine, other []any
		for _, k := range at[anchor] {
			other = append(other, theirs[k])
			out = append(out, ojson.Clone(theirs[k]))
		}
		for _, k := range ao[anchor] {
			mine = append(mine, ours[k])
		}
		if len(mine) > 0 && givesOf(mine) == givesOf(other) {
			return // both added the same nodes here: once, with the lines of theirs
		}
		for _, n := range mine {
			out = append(out, ojson.Clone(n))
		}
	}
	emit(-1)
	for i, n := range base {
		o, t := po[i], pt[i]
		if o >= 0 && t >= 0 {
			out = append(out, mergeNode(n, ours[o], theirs[t]))
		}
		emit(i)
	}
	return out
}

// mergeNode merges one node both changes keep: its own fields from the side that changed them (theirs, with its line,
// when neither did), the nodes under it merged in turn.
func mergeNode(base, ours, theirs jsonval.Dict) jsonval.Dict {
	if branchesChanged(base, ours) {
		return ojson.Clone(ours).(jsonval.Dict)
	}
	if branchesChanged(base, theirs) {
		return ojson.Clone(theirs).(jsonval.Dict)
	}
	out := ojson.Clone(theirs).(jsonval.Dict)
	if ownChanged(base, ours) {
		for _, f := range append(append([]string{}, logicFields...), "line", "file") {
			if v, ok := ours.Get(f); ok {
				out.Set(f, ojson.Clone(v))
			} else {
				out.Delete(f)
			}
		}
	}
	if _, ok := base.Value("do").([]any); ok || ours.Value("do") != nil || theirs.Value("do") != nil {
		out.Set("do", mergeList(validNodes(base.Value("do")), validNodes(ours.Value("do")), validNodes(theirs.Value("do"))))
	}
	if br := Dicts(asList(base.Value("br"))); len(br) > 0 {
		ob, tb := Dicts(asList(ours.Value("br"))), Dicts(asList(theirs.Value("br")))
		list := []any{}
		for i, b := range br {
			x := ojson.Clone(tb[i]).(jsonval.Dict)
			x.Set("do", mergeList(validNodes(b.Value("do")), validNodes(ob[i].Value("do")), validNodes(tb[i].Value("do"))))
			list = append(list, x)
		}
		out.Set("br", list)
	}
	return out
}

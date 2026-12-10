package store

import (
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// logicNode is one node of a scenario's logic, flattened in the order of the code: what it says (key) and, for
// pairing a change, its kind and lane.
type logicNode struct {
	key, kind, lane string
}

func flattenLogic(logic any) []logicNode {
	d, _ := logic.(py.Dict)
	if d == nil {
		return nil
	}
	var out []logicNode
	var walk func(nodes []any)
	walk = func(nodes []any) {
		for _, n := range Dicts(nodes) {
			t, in := Str(n, "t"), Str(n, "in")
			out = append(out, logicNode{strings.Join([]string{t, in, Str(n, "l"), Str(n, "to"), Str(n, "k"), Str(n, "c")},
				"\x1f"), t, in})
			walk(List(n, "do"))
			for _, b := range Dicts(List(n, "br")) {
				walk(List(b, "do"))
			}
		}
	}
	walk(List(d, "nodes"))
	return out
}

// LogicCounts counts the nodes a change of a scenario's logic adds, changes and removes, as the view Logic marks
// them (src/logicDiff.mjs): a node that says the same is unchanged wherever its line is; a node that went and one
// that came of the same kind in the same lane are one changed node; the rest are added or removed.
func LogicCounts(before, after any) (added, changed, removed int64) {
	left := map[string]int{}
	for _, n := range flattenLogic(before) {
		left[n.key]++
	}
	var came []logicNode
	for _, n := range flattenLogic(after) {
		if left[n.key] > 0 {
			left[n.key]--
			continue
		}
		came = append(came, n)
	}
	var went []logicNode
	for _, n := range flattenLogic(before) {
		if left[n.key] > 0 {
			left[n.key]--
			went = append(went, n)
		}
	}
	used := make([]bool, len(came))
	for _, w := range went {
		paired := false
		for i, c := range came {
			if !used[i] && c.kind == w.kind && c.lane == w.lane {
				used[i], paired = true, true
				changed++
				break
			}
		}
		if !paired {
			removed++
		}
	}
	for i := range came {
		if !used[i] {
			added++
		}
	}
	return added, changed, removed
}

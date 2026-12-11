package store

import (
	"fmt"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// A draft of the whole model never overwrites in silence what changed in the System after the revision its writer
// read (TEN-103): an element someone changed since keeps its newer state, and the draft names it as a conflict when the
// writer changed it too.

// elementLabel is the name of a map element for a message.
func elementLabel(d jsonval.Dict) string {
	if d == nil {
		return ""
	}
	if l := Str(d, "label"); l != "" {
		return l
	}
	return Str(d, "id")
}

// withoutNewer leaves out of a draft's operations, written against the map at revision since, those on elements
// changed after it: each operation is the writer's own change, so each such element is a conflict, and it keeps its
// newer state. (A new draft is written against the map now: Propose refuses an older base.)
func withoutNewer(data jsonval.Dict, ops []any, since int64) ([]any, []any) {
	recent := changesAfter(data, since)
	current := map[string]jsonval.Dict{}
	for _, table := range []string{"nodes", "edges"} {
		for _, item := range Dicts(List(data, table)) {
			current[Str(item, "id")] = item
		}
	}
	var keep []any
	conflicts := []any{}
	for _, raw := range ops {
		op, _ := raw.(jsonval.Dict)
		id := Str(op, "id")
		revision, changed := recent.element[id]
		if op == nil || !changed || Str(op, "kind") == "task" {
			keep = append(keep, raw)
			continue
		}
		atBase := recent.first[id]
		if merged := mergedScenario(op, atBase, current[id]); merged != nil {
			keep = append(keep, merged)
			continue
		}
		label := elementLabel(current[id])
		if label == "" {
			label = elementLabel(atBase)
		}
		conflicts = append(conflicts, jsonval.NewDict("id", id, "label", label, "revision", revision, "op", Str(op, "op")))
	}
	return keep, conflicts
}

// modelConflicts are the conflicts a version of a draft keeps (withoutNewer), empty without them.
func modelConflicts(item jsonval.Dict) []any {
	list, _ := item.Value("conflicts").([]any)
	return list
}

// mergedScenario is the operation of a draft that changes only the logic of a scenario, written again on the scenario
// as it is now when the logic changed since in other steps (MergeLogic); nil when it is anything else or they meet.
func mergedScenario(op, atBase, now jsonval.Dict) jsonval.Dict {
	if Str(op, "op") != "update" || atBase == nil || now == nil {
		return nil
	}
	values, _ := op.Value("values").(jsonval.Dict)
	if values == nil || values.Len() != 1 {
		return nil
	}
	ours, _ := values.Value("unit").(jsonval.Dict)
	base, _ := atBase.Value("unit").(jsonval.Dict)
	cur, _ := now.Value("unit").(jsonval.Dict)
	if ours == nil || base == nil || cur == nil {
		return nil
	}
	strip := func(u jsonval.Dict) any {
		c := CopyDict(u)
		for _, k := range []string{"logic", "i", "o"} {
			c.Delete(k)
		}
		return JSON(c)
	}
	if strip(ours) != strip(base) || strip(cur) != strip(base) {
		return nil
	}
	logic, conflicts := MergeLogic(base.Value("logic"), ours.Value("logic"), cur.Value("logic"))
	if len(conflicts) > 0 {
		return nil
	}
	unit := ojson.Clone(cur).(jsonval.Dict)
	unit.Set("logic", logic)
	return jsonval.NewDict("op", "update", "kind", Str(op, "kind"), "id", Str(op, "id"), "values", jsonval.NewDict("unit", unit))
}

// conflictNames are the conflicts of withoutNewer for a message: each element's name with the revision that changed it.
func conflictNames(conflicts []any) string {
	names := make([]string, 0, len(conflicts))
	for _, c := range Dicts(conflicts) {
		names = append(names, fmt.Sprintf("%s (r%d)", Str(c, "label"), jsonval.IntOr(c.Value("revision"), 0)))
	}
	return strings.Join(names, ", ")
}

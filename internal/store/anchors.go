package store

// Task anchors. A task is pinned to elements of the map by their ids. An element of the System can also be named by
// its address as unit:<address>, the form the System view writes and shows. Once the map holds the System, every
// address is the id of a node or an edge of the map, so both forms name the same element and get the same
// protection: the assumptions an agent reads, the lock on a result after they change and the check before an element
// with open work is removed. A project whose model is still kept apart from the map (the table of models) has no such
// elements; there a unit anchor is checked only by the form of its address.
//
// The assumptions that bind work on an element of the System are those of the element, of the elements above it up
// to its service and of everything below it: a service assumption binds every step of the service, and a function is
// made of its steps. Elements of the map outside the System keep their own assumptions only.
//
// A result waits when that set is not the one its assignee worked from (ruleDrift): an assumption in it was written,
// changed or cleared, or an element with assumptions came into the set or went out of it. An element goes out when
// it is removed or moved elsewhere, and when the task loses the anchor that reached it; it comes in when it is added
// or moved here. What was in the set when the work began is read from the history of the map (boundChanges).

import (
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// lookup finds an element of the map by its id: a node or an edge, nil when there is none.
type lookup func(id string) jsonval.Dict

func inIndex(elements *ojson.Object) lookup {
	return func(id string) jsonval.Dict { return Item(elements, id) }
}

func inTables(nodes, edges *ojson.Object) lookup {
	return func(id string) jsonval.Dict {
		if item := Item(nodes, id); item != nil {
			return item
		}
		return Item(edges, id)
	}
}

// anchorTarget is the id of the map element an anchor names: the anchor itself, or the address of a unit anchor once
// the map holds the System. "" for a unit anchor of a project whose model is kept apart from the map.
func anchorTarget(find lookup, anchor string) string {
	if !IsUnitAnchor(anchor) {
		return anchor
	}
	if find(SystemRoot) == nil {
		return ""
	}
	return anchor[len(UnitAnchorPrefix):]
}

// anchorExists: an anchor names a node or an edge of the map, or, as unit:<address>, an element of the System on the
// map. While the model is kept apart from the map, any address of the right form is accepted.
func anchorExists(find lookup, anchor string) bool {
	if !IsUnitAnchor(anchor) {
		return find(anchor) != nil
	}
	key := anchorTarget(find, anchor)
	return key == "" || inSystem(find, key)
}

// inSystem: a node below the System root or an edge with a System relation.
func inSystem(find lookup, id string) bool {
	item := find(id)
	if item == nil || id == SystemRoot {
		return false
	}
	if _, edge := item.Get("source"); edge {
		return SystemRelations[Str(item, "relation")]
	}
	p := find(Str(item, "parent"))
	for depth := 0; p != nil && depth < 64; depth++ {
		if Str(p, "id") == SystemRoot {
			return true
		}
		p = find(Str(p, "parent"))
	}
	return false
}

// AnchorElement is the id of the map element a task anchor names, given the nodes and edges of the map by id (see
// anchorTarget).
func AnchorElement(elements *ojson.Object, anchor string) string {
	return anchorTarget(inIndex(elements), anchor)
}

// AnchorExists tells whether a task anchor names an element (see anchorExists).
func AnchorExists(elements *ojson.Object, anchor string) bool {
	return anchorExists(inIndex(elements), anchor)
}

// systemScope are the nodes of the System whose assumptions bind work on the node key: the node itself, the nodes
// above it below the System root, and every node below it, in the order of the map. Nil for a node outside the System.
func systemScope(list []any, nodes *ojson.Object, key string) []jsonval.Dict {
	if key != SystemRoot && !inSystem(inIndex(nodes), key) {
		return nil
	}
	above := set(ancestors(nodes, key)...)
	var out []jsonval.Dict
	for _, node := range Dicts(list) {
		id := Str(node, "id")
		if id == SystemRoot {
			continue
		}
		if id == key || above[id] || contains(ancestors(nodes, id), key) {
			out = append(out, node)
		}
	}
	return out
}

// assumptionsChanged tells whether a change of an element changed the assumptions written on it. An element that
// comes or goes without assumptions changes none.
func assumptionsChanged(change jsonval.Dict) bool {
	before, _ := change.Value("before").(jsonval.Dict)
	after, _ := change.Value("after").(jsonval.Dict)
	was, is := anyList(Get(before, "assumptions")), anyList(Get(after, "assumptions"))
	return (len(was) > 0 || len(is) > 0) && !jsonval.Equal(was, is)
}

// assumptionRevisions is, for every element, the last revision that changed the assumptions written on it (as
// elementAssumptions finds it for one element).
func assumptionRevisions(data jsonval.Dict) map[string]any {
	out := map[string]any{}
	for _, event := range Dicts(List(data, "history")) {
		for _, change := range Dicts(anyList(getOr(event, "changes", []any{}))) {
			if assumptionsChanged(change) {
				out[Str(change, "id")] = event.Value("revision")
			}
		}
	}
	return out
}

// removedBelow lists the nodes with assumptions that stood below the node key and left the map after the revision
// baseline: their assumptions bound work on key and no longer do. Each entry has the id and the label of the node
// and the revision that removed it, the last one for a node that left the map more than once.
func removedBelow(data jsonval.Dict, nodes *ojson.Object, key string, baseline int64) []jsonval.Dict {
	parent := map[string]string{} // where a removed node stood
	var gone []jsonval.Dict
	place := map[string]int{} // of a node in gone
	for _, event := range Dicts(List(data, "history")) {
		for _, change := range Dicts(anyList(getOr(event, "changes", []any{}))) {
			before, _ := change.Value("before").(jsonval.Dict)
			after, _ := change.Value("after").(jsonval.Dict)
			id := Str(change, "id")
			if change.Value("kind") != "node" || before == nil || after != nil || Has(nodes, id) {
				continue // not a removal, or the node is back on the map
			}
			parent[id] = jsonval.Str(getOr(before, "parent", ""))
			if r, _ := jsonval.Number(event.Value("revision")); r > float64(baseline) &&
				len(anyList(before.Value("assumptions"))) > 0 {
				item := jsonval.NewDict("id", id, "label", getOr(before, "label", ""), "revision", event.Value("revision"))
				if at, listed := place[id]; listed {
					gone[at] = item
				} else {
					place[id] = len(gone)
					gone = append(gone, item)
				}
			}
		}
	}
	var out []jsonval.Dict
	for _, item := range gone {
		at := parent[Str(item, "id")]
		for depth := 0; at != "" && depth < 64; depth++ {
			if at == key {
				out = append(out, item)
				break
			}
			if node := Item(nodes, at); node != nil {
				at = jsonval.Str(getOr(node, "parent", ""))
			} else {
				at = parent[at]
			}
		}
	}
	return out
}

// boundElements are the elements whose assumptions bind work pinned with anchor: the System scope of an element of
// the System, else the element itself. Nil when the anchor names no element of the map. list are the nodes of the map
// in their order, nodes the same by id and elements the nodes and the edges by id.
func boundElements(list []any, elements, nodes *ojson.Object, anchor string) []jsonval.Dict {
	key := AnchorElement(elements, anchor)
	item := Item(elements, key)
	if key == "" || item == nil {
		return nil
	}
	if Has(nodes, key) {
		if scope := systemScope(list, nodes, key); scope != nil {
			return scope
		}
	}
	return []jsonval.Dict{item}
}

// mapState is the map at one revision as the lock on a result reads it: the nodes in their order and by id, and the
// nodes and the edges together by id.
type mapState struct {
	list     []any
	nodes    *ojson.Object
	elements *ojson.Object
}

func stateOf(nodes, edges []any) mapState {
	return mapState{nodes, Index(nodes), Index(append(append([]any{}, nodes...), edges...))}
}

// bound are the elements whose assumptions bind work pinned with the anchors (boundElements of each anchor), every
// element once in the order they are found, and the same by id.
func (m mapState) bound(anchors []string) ([]jsonval.Dict, map[string]jsonval.Dict) {
	var order []jsonval.Dict
	byID := map[string]jsonval.Dict{}
	for _, anchor := range anchors {
		for _, element := range boundElements(m.list, m.elements, m.nodes, anchor) {
			if id := Str(element, "id"); byID[id] == nil {
				byID[id] = element
				order = append(order, element)
			}
		}
	}
	return order, byID
}

// mapChange is one approved change of the map: the revision it made and what it changed, element by element.
type mapChange struct {
	revision any
	changes  []jsonval.Dict
}

// approvedAfter are the approved changes of the map after a revision, newest first. ok is false when the history does
// not hold every one of them with what it changed.
func approvedAfter(data jsonval.Dict, revision int64) (found []mapChange, ok bool) {
	at := jsonval.IntOr(data.Value("revision"), 0)
	history := Dicts(List(data, "history"))
	for i := len(history) - 1; i >= 0 && at > revision; i-- {
		event := history[i]
		if event.Value("event") != "approved" {
			continue
		}
		if jsonval.IntOr(event.Value("revision"), -1) != at || !Has(event, "changes") {
			return nil, false
		}
		found = append(found, mapChange{event.Value("revision"), Dicts(List(event, "changes"))})
		at--
	}
	return found, at == revision
}

// across takes the nodes and the edges of the map and the anchors of one task across the change: forward to the map
// the change made, or back to the map before it. Of the anchors it moves what the change did to them: an anchor
// dropped with its element and a task pinned elsewhere by the draft. Anchors the owner set on the task itself are not
// part of a change of the map and stay as they are.
func (c mapChange) across(nodes, edges *ojson.Object, taskID string, anchors []string, forward bool) []string {
	put := func(table *ojson.Object, id string, item jsonval.Dict) {
		if item == nil {
			table.Delete(id)
		} else {
			table.Set(id, item)
		}
	}
	for _, change := range c.changes {
		from, _ := change.Value("before").(jsonval.Dict)
		to, _ := change.Value("after").(jsonval.Dict)
		if !forward {
			from, to = to, from
		}
		id := Str(change, "id")
		switch change.Value("kind") {
		case "node":
			put(nodes, id, to)
		case "edge":
			put(edges, id, to)
		case "task":
			if id == taskID {
				old, newer := StrList(Get(from, "anchors")), StrList(Get(to, "anchors"))
				var kept []string
				for _, anchor := range anchors {
					if !contains(old, anchor) || contains(newer, anchor) {
						kept = append(kept, anchor)
					}
				}
				for _, anchor := range newer {
					if !contains(old, anchor) && !contains(kept, anchor) {
						kept = append(kept, anchor)
					}
				}
				anchors = kept
			}
		}
	}
	return anchors
}

// reshapes tells whether a change of the map can take an element out of what binds the work of a task, or bring in
// one that the map already had: a node went or moved under another parent, or the anchors of the task changed. Any
// other change leaves the same elements around the task or adds new ones, and what it does to their assumptions the
// history tells element by element (assumptionRevisions).
func reshapes(change jsonval.Dict, taskID string) bool {
	before, _ := change.Value("before").(jsonval.Dict)
	after, _ := change.Value("after").(jsonval.Dict)
	switch change.Value("kind") {
	case "node":
		return after == nil || (before != nil && !jsonval.Equal(before.Value("parent"), after.Value("parent")))
	case "task":
		return Str(change, "id") == taskID && !jsonval.Equal(Get(before, "anchors"), Get(after, "anchors"))
	}
	return false
}

// boundChanges lists the elements with assumptions that went out of what binds a task, or came into it, between the
// revision baseline and now, as entries of rules_drift: an element that is no longer on the map (removed), one that
// is on the map but no longer binds the task because it was moved away or the task lost the anchor that reached it
// (binds false), and one that binds the task now and did not then, though its assumptions are as they were (binds
// true). changed_revision is the revision that removed the element, or the last one that took it out of the set or
// brought it in. listed are the elements the caller has named already. Nil when the history does not hold the changes
// since the baseline.
func boundChanges(data, task jsonval.Dict, baseline int64, listed map[string]bool) []jsonval.Dict {
	events, ok := approvedAfter(data, baseline)
	taskID := Str(task, "id")
	reshaped := false
	for _, event := range events {
		for _, change := range event.changes {
			reshaped = reshaped || reshapes(change, taskID)
		}
	}
	if !ok || !reshaped {
		return nil
	}
	now := stateOf(List(data, "nodes"), List(data, "edges"))
	here, is := now.bound(StrList(getOr(task, "anchors", []any{})))
	// The map and the anchors as they were at the baseline.
	nodes, edges := Index(List(data, "nodes")), Index(List(data, "edges"))
	anchors := StrList(getOr(task, "anchors", []any{}))
	removedAt := map[string]any{}
	for _, event := range events {
		for _, change := range event.changes {
			kind, id := change.Value("kind"), Str(change, "id")
			if _, known := removedAt[id]; !known && (kind == "node" || kind == "edge") && change.Value("after") == nil {
				removedAt[id] = event.revision
			}
		}
		anchors = event.across(nodes, edges, taskID, anchors, false)
	}
	then := stateOf(Values(nodes), Values(edges))
	there, was := then.bound(anchors)
	entry := func(element jsonval.Dict) jsonval.Dict {
		return jsonval.NewDict("id", element.Value("id"), "label", getOr(element, "label", ""), "scope", "element",
			"changed_revision", data.Value("revision"))
	}
	var out []jsonval.Dict
	moved := map[string]jsonval.Dict{} // on the map then and now: the second pass finds the revision
	for _, element := range there {
		id := Str(element, "id")
		if listed[id] || is[id] != nil || len(anyList(Get(element, "assumptions"))) == 0 {
			continue
		}
		item := entry(element)
		if Item(now.elements, id) == nil {
			if revision, known := removedAt[id]; known {
				item.Set("changed_revision", revision)
			}
			item.Set("removed", true)
		} else {
			item.Set("binds", false)
			moved[id] = item
		}
		out = append(out, item)
	}
	for _, element := range here {
		id := Str(element, "id")
		if listed[id] || was[id] != nil || len(anyList(Get(element, "assumptions"))) == 0 {
			continue
		}
		item := entry(element)
		item.Set("binds", true)
		moved[id] = item
		out = append(out, item)
	}
	if len(moved) == 0 {
		return out
	}
	// The same changes again, oldest first: the last revision at which each of them went out or came in.
	inside := map[string]bool{}
	for id := range moved {
		inside[id] = was[id] != nil
	}
	for i := len(events) - 1; i >= 0; i-- {
		anchors = events[i].across(nodes, edges, taskID, anchors, true)
		_, bound := stateOf(Values(nodes), Values(edges)).bound(anchors)
		for id, item := range moved {
			if in := bound[id] != nil; in != inside[id] {
				inside[id] = in
				item.Set("changed_revision", events[i].revision)
			}
		}
	}
	return out
}

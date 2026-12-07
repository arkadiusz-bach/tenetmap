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

import (
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// lookup finds an element of the map by its id: a node or an edge, nil when there is none.
type lookup func(id string) py.Dict

func inIndex(elements *ojson.Object) lookup {
	return func(id string) py.Dict { return Item(elements, id) }
}

func inTables(nodes, edges *ojson.Object) lookup {
	return func(id string) py.Dict {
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
func systemScope(list []any, nodes *ojson.Object, key string) []py.Dict {
	if key != SystemRoot && !inSystem(inIndex(nodes), key) {
		return nil
	}
	above := set(ancestors(nodes, key)...)
	var out []py.Dict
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
func assumptionsChanged(change py.Dict) bool {
	before, _ := change.Value("before").(py.Dict)
	after, _ := change.Value("after").(py.Dict)
	was, is := anyList(Get(before, "assumptions")), anyList(Get(after, "assumptions"))
	return (len(was) > 0 || len(is) > 0) && !py.Equal(was, is)
}

// assumptionRevisions is, for every element, the last revision that changed the assumptions written on it (as
// elementAssumptions finds it for one element).
func assumptionRevisions(data py.Dict) map[string]any {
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
// and the revision that removed it.
func removedBelow(data py.Dict, nodes *ojson.Object, key string, baseline int64) []py.Dict {
	parent := map[string]string{} // where a removed node stood
	var gone []py.Dict
	for _, event := range Dicts(List(data, "history")) {
		for _, change := range Dicts(anyList(getOr(event, "changes", []any{}))) {
			before, _ := change.Value("before").(py.Dict)
			after, _ := change.Value("after").(py.Dict)
			id := Str(change, "id")
			if change.Value("kind") != "node" || before == nil || after != nil || Has(nodes, id) {
				continue // not a removal, or the node is back on the map
			}
			parent[id] = py.Str(getOr(before, "parent", ""))
			if r, _ := py.Number(event.Value("revision")); r > float64(baseline) &&
				len(anyList(before.Value("assumptions"))) > 0 {
				gone = append(gone, py.NewDict("id", id, "label", getOr(before, "label", ""),
					"revision", event.Value("revision")))
			}
		}
	}
	var out []py.Dict
	for _, item := range gone {
		at := parent[Str(item, "id")]
		for depth := 0; at != "" && depth < 64; depth++ {
			if at == key {
				out = append(out, item)
				break
			}
			if node := Item(nodes, at); node != nil {
				at = py.Str(getOr(node, "parent", ""))
			} else {
				at = parent[at]
			}
		}
	}
	return out
}

// boundElements are the elements whose assumptions bind work pinned with anchor: the System scope of an element of
// the System, else the element itself. Nil when the anchor names no element of the map.
func boundElements(data py.Dict, elements, nodes *ojson.Object, anchor string) []py.Dict {
	key := AnchorElement(elements, anchor)
	item := Item(elements, key)
	if key == "" || item == nil {
		return nil
	}
	if Has(nodes, key) {
		if scope := systemScope(List(data, "nodes"), nodes, key); scope != nil {
			return scope
		}
	}
	return []py.Dict{item}
}

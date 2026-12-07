package store

// The map as an agent reads it. The whole map of a project can take over a million characters with its tasks and
// its history, so what a read tool answers by default is an outline of rows (MapOutline), one level with its whole
// elements (Submap) or one element with what is around it (ElementContext), each in pages or cut to what fits an
// answer (budget.go).

import (
	"context"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// rowText is the most a label, a condition or a note takes in a row.
const rowText = 160

// NodeRow is a node as an outline shows it: what names it and where it stands, with the number of nodes right below
// it.
func NodeRow(node py.Dict, children int) py.Dict {
	row := py.NewDict("id", node.Value("id"), "label", brief(Str(node, "label"), rowText), "type", node.Value("type"))
	for _, field := range []string{"diagram_kind", "parent", "owner", "status"} {
		if v := node.Value(field); py.Truthy(v) {
			row.Set(field, v)
		}
	}
	if children > 0 {
		row.Set("children", int64(children))
	}
	return row
}

// EdgeRow is an edge as an outline shows it: its ends and what the arrow says.
func EdgeRow(edge py.Dict) py.Dict {
	row := py.NewDict("id", edge.Value("id"), "source", edge.Value("source"), "target", edge.Value("target"))
	for _, field := range []string{"label", "condition"} {
		if text := Str(edge, field); text != "" {
			row.Set(field, brief(text, rowText))
		}
	}
	if relation := edge.Value("relation"); py.Truthy(relation) {
		row.Set("relation", relation)
	}
	return row
}

// tree is the nodes of a map in the order of an outline: every node right before the nodes below it, the nodes of
// one parent in the order of the map. A node whose parent the map does not hold stands at the root.
type tree struct {
	order    []py.Dict
	depth    map[string]int
	children map[string]int
}

func treeOf(nodes []any) *tree {
	all := Index(nodes)
	below := map[string][]py.Dict{}
	var roots []py.Dict
	for _, node := range Dicts(nodes) {
		if parent := Str(node, "parent"); parent != "" && Has(all, parent) && parent != Str(node, "id") {
			below[parent] = append(below[parent], node)
		} else {
			roots = append(roots, node)
		}
	}
	t := &tree{depth: map[string]int{}, children: map[string]int{}}
	var walk func(node py.Dict, depth int)
	walk = func(node py.Dict, depth int) {
		id := Str(node, "id")
		if _, seen := t.depth[id]; seen { // a loop of parents: every node once
			return
		}
		t.order = append(t.order, node)
		t.depth[id] = depth
		t.children[id] = len(below[id])
		for _, child := range below[id] {
			walk(child, depth+1)
		}
	}
	for _, root := range roots {
		walk(root, 0)
	}
	for _, node := range Dicts(nodes) { // what only a loop of parents holds
		walk(node, 0)
	}
	return t
}

// MapRead says which part of the outline of a map MapOutline gives. Nil fields are not given.
type MapRead struct {
	MaxDepth any // the levels of nodes below the root ones (0: the root nodes only); nil: every level
	Page
}

// MapOutline is the map of a project without its texts, for an agent to find its way: a row for each node, in the
// order of the tree, with the number of nodes right below it, and a row for each edge, which comes right after the
// later of its two ends, so a page never names an end the reader has not seen. Nodes and edges are read together,
// in pages (Page.Split). counts gives the numbers of what the project holds, also of what the outline leaves to
// other tools: the tasks, the assumptions, the questions and the history. With MaxDepth the outline stops at that
// level, and an edge with a hidden end is left out. An answer to a cursor holds only the next page.
func MapOutline(ctx context.Context, projectID string, q MapRead) (py.Dict, error) {
	depth := int64(-1)
	if q.MaxDepth != nil {
		n, ok := py.Int(q.MaxDepth)
		if !ok || n < 0 {
			return nil, invalid(ctx, "Invalid field “{field}”.", i18n.P{"field": "max_depth"})
		}
		depth = n
	}
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	t := treeOf(List(data, "nodes"))
	place := map[string]int{} // the visible nodes by their place in the outline
	var shown []py.Dict
	for _, node := range t.order {
		if id := Str(node, "id"); depth < 0 || int64(t.depth[id]) <= depth {
			place[id] = len(shown)
			shown = append(shown, node)
		}
	}
	after := map[int][]py.Dict{} // the edges that follow a node: those it is the later end of
	for _, edge := range Dicts(List(data, "edges")) {
		source, hasSource := place[Str(edge, "source")]
		target, hasTarget := place[Str(edge, "target")]
		if hasSource && hasTarget {
			after[max(source, target)] = append(after[max(source, target)], edge)
		}
	}
	entries := []Entry{}
	for i, node := range shown {
		entries = append(entries, Entry{"nodes", NodeRow(node, t.children[Str(node, "id")])})
		for _, edge := range after[i] {
			entries = append(entries, Entry{"edges", EdgeRow(edge)})
		}
	}
	out := py.NewDict("project_id", data.Value("id"), "name", data.Value("name"), "revision", data.Value("revision"))
	if q.Cursor == nil || q.Cursor == "" {
		out.Set("main_diagram_id", data.Value("main_diagram_id"))
		out.Set("counts", py.NewDict("nodes", int64(len(List(data, "nodes"))), "edges", int64(len(List(data, "edges"))),
			"tasks", int64(len(List(data, "tasks"))), "project_assumptions", int64(len(List(data, "project_assumptions"))),
			"questions", int64(len(List(data, "questions"))), "history", int64(len(List(data, "history")))))
	}
	return q.Page.Split(ctx, out, entries, PageBudget, "nodes", "edges")
}

// Submap is one level of the accepted map with its whole elements: the nodes right below a parent (nil: the root
// level) with local coordinates, the edges between them and the edges that cross the level (boundary_edges). An
// edge comes right after the later of its ends at this level, and all of them are read together, in pages
// (Page.Split); child_counts tells for each node of the page how many nodes stand right below it. The first page
// also carries the way up (breadcrumbs); an answer to a cursor holds only the next page.
func Submap(ctx context.Context, projectID string, parentID any, page Page) (py.Dict, error) {
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	all := Index(List(data, "nodes"))
	if parentID != nil {
		key, err := ID(ctx, parentID)
		if err != nil {
			return nil, err
		}
		if !Has(all, key) {
			return nil, notFound(ctx, "Parent node {id} not found.", i18n.P{"id": parentID})
		}
	}
	place := map[string]int{}
	var level []py.Dict
	counts := map[string]int64{}
	for _, k := range all.Keys() {
		if node := Item(all, k); py.Equal(node.Value("parent"), parentID) {
			place[k] = len(level)
			level = append(level, node)
		}
	}
	for _, k := range all.Keys() {
		if parent, ok := Item(all, k).Value("parent").(string); ok {
			if _, here := place[parent]; here {
				counts[parent]++
			}
		}
	}
	after := map[int][]Entry{}
	for _, edge := range Dicts(List(data, "edges")) {
		source, hasSource := place[Str(edge, "source")]
		target, hasTarget := place[Str(edge, "target")]
		switch {
		case hasSource && hasTarget:
			after[max(source, target)] = append(after[max(source, target)], Entry{"edges", edge})
		case hasSource:
			after[source] = append(after[source], Entry{"boundary_edges", edge})
		case hasTarget:
			after[target] = append(after[target], Entry{"boundary_edges", edge})
		}
	}
	entries := []Entry{}
	for i, node := range level {
		entries = append(entries, Entry{"nodes", node})
		entries = append(entries, after[i]...)
	}
	out := py.NewDict("project_id", projectID, "revision", data.Value("revision"), "parent_id", parentID)
	if page.Cursor == nil || page.Cursor == "" {
		breadcrumbs := []any{}
		key := parentID
		for key != nil && len(breadcrumbs) < 64 {
			node := Item(all, py.Str(key))
			breadcrumbs = append(breadcrumbs, py.NewDict("id", key, "label", Get(node, "label")))
			key = Get(node, "parent")
		}
		for i, j := 0, len(breadcrumbs)-1; i < j; i, j = i+1, j-1 {
			breadcrumbs[i], breadcrumbs[j] = breadcrumbs[j], breadcrumbs[i]
		}
		out.Set("breadcrumbs", breadcrumbs)
	}
	if _, err := page.Split(ctx, out, entries, max(PageBudget-Size(out), PageBudget/2), "nodes", "edges", "boundary_edges"); err != nil {
		return nil, err
	}
	childCounts := ojson.NewObject()
	for _, node := range Dicts(List(out, "nodes")) {
		childCounts.Set(Str(node, "id"), counts[Str(node, "id")])
	}
	next, more := out.Get("next_cursor") // the cursor stays the last field of the answer
	out.Delete("next_cursor")
	out.Set("child_counts", childCounts)
	if more {
		out.Set("next_cursor", next)
	}
	return out, nil
}

// ruleIndex is the assumptions of the project as an index: the id and the title of each, with the status of one that
// does not bind.
func ruleIndex(data py.Dict) []any {
	rows := []any{}
	for _, rule := range Dicts(List(data, "project_assumptions")) {
		row := py.NewDict("id", rule.Value("id"), "label", brief(Str(rule, "label"), rowText))
		if status := rule.Value("status"); py.Truthy(status) && status != "accepted" {
			row.Set("status", status)
		}
		rows = append(rows, row)
	}
	return rows
}

// elementAssumptions are the assumptions written on an element and the last revision that changed them.
func elementAssumptions(data py.Dict, key string, item py.Dict) py.Dict {
	var version any = int64(1)
	rules := getOr(item, "assumptions", []any{})
	for _, event := range Dicts(List(data, "history")) {
		for _, change := range Dicts(anyList(getOr(event, "changes", []any{}))) {
			if change.Value("id") == key && assumptionsChanged(change) {
				version = event.Value("revision")
			}
		}
	}
	return py.NewDict("revision", version, "values", rules)
}

// contextShare is the part of an answer about one element that each of its lists may take, in hundredths of what
// the element itself leaves; contextLeast is the least they share, beside a large element, and QuestionsBudget what
// the open questions about the element take, which the caller adds.
var contextShare = map[string]int{"tasks": 30, "neighbors": 20, "edges": 20, "project_assumptions": 20}

const contextLeast, QuestionsBudget = 2000, PageBudget / 8

// ElementContext is an element of the map with its neighbourhood. The element comes whole, with its own assumptions
// and the groups that hold it. What stands around it comes as rows: the nodes it connects to (NodeRow), its edges
// (EdgeRow with the start of the description as note and the number of assumptions), the tasks pinned to it
// (TaskRow, in the order of the board) and the assumptions of the project as an index (id and title). Each of these
// lists takes its share of what the element leaves of the answer, but always a row, and says under <list>_total how
// many it holds when it is cut; the whole of a neighbour is read as its own element, the tasks with ListWork and its
// anchor, the assumptions with ProjectRules. The element is never cut, so that it can be sent back in a change: one
// whose own texts take more than an answer is the only one that passes the budget. For an edge the neighbours are
// its two ends and edges holds the edge itself.
func ElementContext(ctx context.Context, projectID string, elementID any) (py.Dict, error) {
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	nodes, edges := Index(List(data, "nodes")), Index(List(data, "edges"))
	given, _ := elementID.(string)
	if _, err := ID(ctx, elementID); err != nil {
		return nil, err
	}
	find := inTables(nodes, edges)
	key := anchorTarget(find, given) // an element of the System also by its anchor unit:<address>
	kind := "edge"
	if Has(nodes, key) {
		kind = "node"
	}
	table := edges
	if kind == "node" {
		table = nodes
	}
	item := Item(table, key)
	if key == "" || item == nil {
		return nil, notFound(ctx, "Element {id} not found.", i18n.P{"id": given})
	}
	var connected []py.Dict
	var neighbors, groupNodes []py.Dict
	if kind == "edge" {
		connected = []py.Dict{item}
		source, target := Item(nodes, Str(item, "source")), Item(nodes, Str(item, "target"))
		neighbors = []py.Dict{source, target}
		groupNodes = []py.Dict{source, target}
	} else {
		var adjacent []string
		for _, k := range edges.Keys() {
			edge := Item(edges, k)
			if edge.Value("source") == key || edge.Value("target") == key {
				connected = append(connected, edge)
				for _, end := range []string{"source", "target"} {
					if n := Str(edge, end); n != key {
						adjacent = append(adjacent, n)
					}
				}
			}
		}
		for _, n := range unique(adjacent) {
			neighbors = append(neighbors, Item(nodes, n))
		}
		groupNodes = []py.Dict{item}
	}
	paths := ojson.NewObject()
	for _, node := range groupNodes {
		paths.Set(Str(node, "id"), py.Strings(ancestors(nodes, Str(node, "id"))))
	}
	below := map[string]int{}
	for _, k := range nodes.Keys() {
		if parent := Str(Item(nodes, k), "parent"); parent != "" {
			below[parent]++
		}
	}
	lists := map[string][]any{"tasks": {}, "neighbors": {}, "edges": {}, "project_assumptions": ruleIndex(data)}
	for _, node := range neighbors {
		if node != nil {
			lists["neighbors"] = append(lists["neighbors"], NodeRow(node, below[Str(node, "id")]))
		}
	}
	for _, edge := range connected {
		row := EdgeRow(edge)
		if note := py.Strip(Str(edge, "description")); note != "" {
			row.Set("note", brief(note, rowText))
		}
		if n := len(List(edge, "assumptions")); n > 0 {
			row.Set("assumptions", int64(n))
		}
		lists["edges"] = append(lists["edges"], row)
	}
	var pinned []py.Dict
	for _, task := range Dicts(TaskQueue(List(data, "tasks"))) {
		for _, anchor := range StrList(getOr(task, "anchors", []any{})) {
			if anchorTarget(find, anchor) == key {
				pinned = append(pinned, task)
				break
			}
		}
	}
	byColumn(pinned)
	for _, task := range pinned {
		lists["tasks"] = append(lists["tasks"], TaskRow(task))
	}
	out := py.NewDict("project_id", projectID, "revision", data.Value("revision"), "kind", kind, "element", item,
		"group_paths", paths)
	own := elementAssumptions(data, key, item)
	// What the element leaves of the answer, after the questions and the names of the fields; a small element does not
	// make the lists longer than a page.
	rest := min(max(ReadBudget-QuestionsBudget-1000-Size(out)-Size(own), contextLeast), PageBudget)
	for _, list := range []string{"neighbors", "edges"} {
		Shorten(out, list, lists[list], rest*contextShare[list]/100)
	}
	out.Set("assumptions", own)
	for _, list := range []string{"project_assumptions", "tasks"} {
		Shorten(out, list, lists[list], rest*contextShare[list]/100)
	}
	return out, nil
}

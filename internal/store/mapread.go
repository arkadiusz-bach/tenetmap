package store

// The map as an agent reads it. The whole map of a project can take over a million characters with its tasks and
// its history, so what a read tool answers by default is an outline of rows (MapOutline), one level with its whole
// elements (Submap) or one element with what is around it (ElementContext), each in pages or cut to what fits an
// answer (budget.go). An element comes as the map keeps it, but for the assumptions of a service of the System,
// which are elements of their own and come as rows (serviceRows).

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

// serviceRows is a node as a read of the map gives it. The map keeps the assumptions of a service of the System in
// two lists of one order: their titles (assumptions) and, in its unit, what else each of them holds (as_meta: the
// id, the source, the state and the text). The model reads each of them as an element of its own, whole by its
// address (GetUnit), and a change names it by that address, so here each comes as a row: with the address, and
// without the fields that take more than rowText characters, as a rule its text, which left_out names. So a
// service with many long assumptions still fits an answer. short says that a row leaves a field out. Any other node
// comes as the map keeps it.
func serviceRows(node py.Dict) (read py.Dict, short bool) {
	titles := anyList(getOr(node, "assumptions", []any{}))
	unit, _ := node.Value("unit").(py.Dict)
	if Str(node, "type") != "service" || (len(titles) == 0 && (unit == nil || !Has(unit, "as_meta"))) {
		return node, false
	}
	var meta []any
	if unit != nil {
		meta = anyList(unit.Value("as_meta"))
	}
	rows := []any{}
	for i := range titles { // an assumption is a title; what the unit keeps past the titles belongs to none
		var kept py.Dict
		var item any
		if i < len(meta) {
			if kept, _ = meta[i].(py.Dict); kept != nil {
				item = kept
			}
		}
		row := py.NewDict("address", assumptionAddress(Str(node, "id"), item, i))
		left := []any{}
		if kept != nil {
			for _, field := range kept.Keys() {
				if value := kept.Value(field); field == "address" || field == "left_out" || Size(value) > rowText {
					left = append(left, field)
				} else {
					row.Set(field, value)
				}
			}
		}
		if len(left) > 0 {
			row.Set("left_out", left)
			short = true
		}
		rows = append(rows, row)
	}
	read = ojson.NewObject()
	for _, field := range node.Keys() {
		read.Set(field, node.Value(field))
	}
	fields := ojson.NewObject()
	if unit != nil {
		for _, field := range unit.Keys() {
			fields.Set(field, unit.Value(field))
		}
	}
	fields.Set("as_meta", rows)
	read.Set("unit", fields)
	return read, short
}

// rowsNote tells the reader of an answer where the fields are that the rows of serviceRows leave out.
func rowsNote(ctx context.Context) string {
	return t(ctx, "The assumptions of a service come as rows (unit.as_meta, in the order of assumptions): left_out names "+
		"the fields a row leaves out, and get_unit with the address of the row gives that assumption whole.")
}

// Submap is one level of the accepted map with its whole elements: the nodes right below a parent (nil: the root
// level) with local coordinates, the edges between them and the edges that cross the level (boundary_edges). An
// edge comes right after the later of its ends at this level, and all of them are read together, in pages
// (Page.Split); child_counts tells for each node of the page how many nodes stand right below it. The first page
// also carries the way up (breadcrumbs); an answer to a cursor holds only the next page. A service comes with a row
// for each of its assumptions (serviceRows), and note says so on a page where a row leaves a field out.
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
	short := map[string]bool{} // the services with a row that leaves a field out
	for _, k := range all.Keys() {
		if node := Item(all, k); py.Equal(node.Value("parent"), parentID) {
			place[k] = len(level)
			read, left := serviceRows(node)
			short[k] = left
			level = append(level, read)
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
	left := false
	for _, node := range Dicts(List(out, "nodes")) {
		childCounts.Set(Str(node, "id"), counts[Str(node, "id")])
		left = left || short[Str(node, "id")]
	}
	next, more := out.Get("next_cursor") // the cursor stays the last field of the answer
	out.Delete("next_cursor")
	out.Set("child_counts", childCounts)
	if left {
		out.Set("note", rowsNote(ctx))
	}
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

// contextShare is the part of an answer about one element that each list around it may take, in hundredths of what
// the element itself leaves; assumptions is the share of the element's own assumptions, which the answer repeats
// beside it. contextAround is what the names of these lists, their totals and the note take, and QuestionsBudget
// what the open questions about the element take, which the caller adds.
var contextShare = map[string]int{"tasks": 30, "neighbors": 20, "edges": 20, "project_assumptions": 20, "assumptions": 10}

const contextAround, QuestionsBudget = 600, PageBudget / 8

// ElementContext is an element of the map with its neighbourhood. The element comes whole, with its own assumptions
// and the groups that hold it; a service of the System with a row for each of its assumptions (serviceRows), and
// note says so when a row leaves a field out. What stands around it comes as rows: the nodes it connects to
// (NodeRow), its edges (EdgeRow with the start of the description as note and the number of assumptions), the tasks
// pinned to it (TaskRow, in the order of the board) and the assumptions of the project as an index (id and title).
// Each of these lists takes its share of what the element leaves of the answer, and says under <list>_total how
// many it holds when it is cut; the whole of a neighbour is read as its own element, the tasks with ListWork and its
// anchor, the assumptions with ProjectRules. The element's own assumptions come once more beside it (assumptions,
// with the last revision that changed them) while they take a small part of the answer; longer ones only in the
// element, with values_total.
//
// The element is never cut, so that it can be sent back in a change, and the lists give way to it: a list has a
// row as long as the answer has room for that row, and none beside an element that leaves no room. So the answer
// passes the budget only when the element alone takes about as much as it. For an edge the neighbours are its two
// ends and edges holds the edge itself.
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
	element, short := item, false
	if kind == "node" {
		element, short = serviceRows(item)
	}
	out := py.NewDict("project_id", projectID, "revision", data.Value("revision"), "kind", kind, "element", element,
		"group_paths", paths)
	around(out, lists, elementAssumptions(data, key, item))
	if short {
		out.Set("note", rowsNote(ctx))
	}
	return out, nil
}

// around puts what stands around an element into the answer that holds it: the lists of ElementContext and own, the
// element's own assumptions with their revision. Each takes its share (contextShare) of what the element leaves of
// the answer after the questions the caller adds; a small element does not make the lists longer than a page. A
// list has a row also beside an element that leaves less than its share, as long as the answer has room for that
// row, and none where it has not. Assumptions that would take more than their share are not repeated: values is
// empty and values_total gives their number.
func around(out py.Dict, lists map[string][]any, own py.Dict) {
	spare := func() int { return ReadBudget - contextAround - Size(out) } // the room the answer still has
	rest := min(max(spare()-QuestionsBudget, 0), PageBudget)
	for _, list := range []string{"neighbors", "edges"} {
		Within(out, list, lists[list], rest*contextShare[list]/100, spare())
	}
	if values := anyList(own.Value("values")); len(values) > 0 && Size(values) > rest*contextShare["assumptions"]/100 {
		own = py.NewDict("revision", own.Value("revision"), "values", []any{}, "values_total", int64(len(values)))
	}
	out.Set("assumptions", own)
	for _, list := range []string{"project_assumptions", "tasks"} {
		Within(out, list, lists[list], rest*contextShare[list]/100, spare())
	}
}

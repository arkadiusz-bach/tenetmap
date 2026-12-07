package store

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// allPages reads every page of an answer and returns the pages; read gets a cursor (nil for the first page).
func allPages(t *testing.T, read func(cursor any) (py.Dict, error)) []py.Dict {
	t.Helper()
	var pages []py.Dict
	cursor := any(nil)
	for {
		page, err := read(cursor)
		if err != nil {
			t.Fatal(err)
		}
		if size := Size(page); size > ReadBudget {
			t.Fatalf("page %d takes %d characters, over the budget of %d", len(pages), size, ReadBudget)
		}
		pages = append(pages, page)
		next, more := page.Get("next_cursor")
		if !more {
			return pages
		}
		if len(pages) > 500 {
			t.Fatal("the pages do not end")
		}
		cursor = next
	}
}

// manyRules adds count binding assumptions with long texts to the project, and one that is only proposed.
func manyRules(t *testing.T, ctx context.Context, id string, count int) {
	t.Helper()
	data, err := MapData(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("Zdanie założenia, które zajmuje miejsce w odpowiedzi. ", 40) // about 2200 characters
	ops := []any{}
	for i := 0; i < count; i++ {
		ops = append(ops, py.NewDict("op", "add", "kind", "node", "id", fmt.Sprintf("z-%03d", i),
			"values", py.NewDict("label", fmt.Sprintf("Założenie %03d", i), "type", "assumption", "x", int64(i*10), "y", int64(900),
				"description", long, "assumptions", []any{"Pierwszy punkt.", "Drugi punkt."})))
	}
	ops = append(ops, py.NewDict("op", "add", "kind", "node", "id", "z-proposed",
		"values", py.NewDict("label", "Założenie do dyskusji", "type", "assumption", "x", int64(0), "y", int64(950),
			"description", long, "status", "proposed")))
	draft, err := Propose(ctx, id, data.Value("revision"), ops, "agent-a", "Many assumptions", ProposeArgs{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decide(ctx, draft.Value("id"), draft.Value("version"), "approve", "Ola", "", true); err != nil {
		t.Fatal(err)
	}
}

func TestTheMapComesAsAnOutlineInPages(t *testing.T) {
	ctx, id := systemProject(t)
	manyTasks(t, ctx, id, 30)
	data, err := MapData(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	nodes, edges := Index(List(data, "nodes")), Index(List(data, "edges"))
	if whole := Size(data); whole < 4*ReadBudget {
		t.Fatalf("the whole map takes %d characters: too small to show anything", whole)
	}

	// The default answer: rows without texts and places, within the budget, with the numbers of the rest.
	first, err := MapOutline(ctx, id, MapRead{})
	if err != nil {
		t.Fatal(err)
	}
	counts, _ := first.Value("counts").(py.Dict)
	if Size(first) > ReadBudget || counts == nil || py.IntOr(counts.Value("nodes"), 0) != int64(nodes.Len()) ||
		py.IntOr(counts.Value("edges"), 0) != int64(edges.Len()) || py.IntOr(counts.Value("tasks"), 0) < 30 ||
		Has(first, "tasks") || Has(first, "history") || Has(first, "project_assumptions") {
		t.Fatalf("the outline: %d characters, counts %v", Size(first), JSON(counts))
	}
	for _, row := range Dicts(List(first, "nodes")) {
		for _, field := range []string{"description", "unit", "x", "y", "assumptions"} {
			if Has(row, field) {
				t.Fatalf("the row of %v carries %s", row.Value("id"), field)
			}
		}
	}

	// Over its pages the outline names every node and every edge once; a node comes after the node that holds it,
	// an edge after both its ends.
	for _, limit := range []any{nil, int64(7)} {
		pages := allPages(t, func(cursor any) (py.Dict, error) {
			return MapOutline(ctx, id, MapRead{Page: Page{Limit: limit, Cursor: cursor}})
		})
		seen := map[string]bool{}
		edgesSeen := 0
		for i, page := range pages {
			if (i > 0) == Has(page, "counts") {
				t.Fatalf("page %d: the numbers of the project come with the first page only", i)
			}
			rows := int64(len(List(page, "nodes")) + len(List(page, "edges")))
			if py.IntOr(page.Value("count"), -1) != rows || py.IntOr(page.Value("total"), -1) != int64(nodes.Len()+edges.Len()) {
				t.Fatalf("page %d: count %v, total %v, %d rows", i, page.Value("count"), page.Value("total"), rows)
			}
			for _, row := range Dicts(List(page, "nodes")) {
				key := Str(row, "id")
				if parent := Str(row, "parent"); seen[key] || (parent != "" && !seen[parent]) {
					t.Fatalf("the node %s comes twice or before its parent %s", key, parent)
				}
				seen[key] = true
				below := 0
				for _, k := range nodes.Keys() {
					if Str(Item(nodes, k), "parent") == key {
						below++
					}
				}
				if py.IntOr(row.Value("children"), 0) != int64(below) {
					t.Fatalf("the node %s has %d nodes below it, the row says %v", key, below, row.Value("children"))
				}
			}
			for _, row := range Dicts(List(page, "edges")) {
				if !seen[Str(row, "source")] || !seen[Str(row, "target")] || Item(edges, Str(row, "id")) == nil {
					t.Fatalf("the edge %v comes before one of its ends", JSON(row))
				}
				edgesSeen++
			}
		}
		if len(seen) != nodes.Len() || edgesSeen != edges.Len() || (limit != nil && len(pages) < 10) {
			t.Fatalf("limit %v: %d of %d nodes and %d of %d edges on %d pages", limit, len(seen), nodes.Len(), edgesSeen,
				edges.Len(), len(pages))
		}
	}

	// max_depth 0: the root nodes with the number of what stands below, and only the edges between them.
	top, err := MapOutline(ctx, id, MapRead{MaxDepth: int64(0)})
	if err != nil {
		t.Fatal(err)
	}
	system := byID(List(top, "nodes"), SystemRoot)
	if system == nil || py.IntOr(system.Value("children"), 0) == 0 || len(List(top, "nodes")) >= nodes.Len() {
		t.Fatalf("the top level: %v", JSON(top.Value("nodes")))
	}
	for _, row := range Dicts(List(top, "nodes")) {
		if Has(row, "parent") {
			t.Fatalf("max_depth 0 gives the node %v, which is not at the root", row.Value("id"))
		}
	}
	for _, row := range Dicts(List(top, "edges")) {
		if byID(List(top, "nodes"), Str(row, "source")) == nil || byID(List(top, "nodes"), Str(row, "target")) == nil {
			t.Fatalf("max_depth 0 gives the edge %v with a hidden end", JSON(row))
		}
	}
	if _, err := MapOutline(ctx, id, MapRead{MaxDepth: "deep"}); err == nil {
		t.Fatal("a depth that is no number was accepted")
	}
	if _, err := MapOutline(ctx, id, MapRead{Page: Page{Cursor: "x"}}); err == nil {
		t.Fatal("a cursor that is no cursor was accepted")
	}
}

func TestALevelOfTheMapComesWholeInPages(t *testing.T) {
	ctx, id := systemProject(t)
	data, err := MapData(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var services, exchanges int
	for _, node := range Dicts(List(data, "nodes")) {
		if Str(node, "parent") == SystemRoot {
			services++
		}
	}
	for _, edge := range Dicts(List(data, "edges")) {
		if edge.Value("relation") == "exchange" {
			exchanges++
		}
	}
	if services < 5 || exchanges < 3 {
		t.Fatalf("the System of the test project: %d services, %d exchanges", services, exchanges)
	}
	for _, limit := range []any{nil, int64(4)} {
		pages := allPages(t, func(cursor any) (py.Dict, error) {
			return Submap(ctx, id, SystemRoot, Page{Limit: limit, Cursor: cursor})
		})
		seen := map[string]bool{}
		inner := 0
		for i, page := range pages {
			if (i > 0) == Has(page, "breadcrumbs") || Has(page, "project_assumptions") {
				t.Fatalf("page %d: the way up comes with the first page only, the assumptions of the project never", i)
			}
			counts, _ := page.Value("child_counts").(py.Dict)
			for _, node := range Dicts(List(page, "nodes")) {
				// A node of a level comes whole: with its place and with what the System keeps on it.
				if !Has(node, "x") || !Has(node, "unit") || !Has(counts, Str(node, "id")) {
					t.Fatalf("the node %v of the level: %v", node.Value("id"), JSON(node))
				}
				seen[Str(node, "id")] = true
			}
			if counts.Len() != len(List(page, "nodes")) {
				t.Fatalf("page %d counts the children of %d nodes and gives %d", i, counts.Len(), len(List(page, "nodes")))
			}
			for _, edge := range Dicts(List(page, "edges")) {
				if !seen[Str(edge, "source")] || !seen[Str(edge, "target")] || !Has(edge, "description") {
					t.Fatalf("the edge %v comes before one of its ends, or cut", JSON(edge))
				}
				inner++
			}
		}
		if len(seen) != services || inner != exchanges || (limit != nil && len(pages) < 3) {
			t.Fatalf("limit %v: %d of %d nodes and %d of %d edges on %d pages", limit, len(seen), services, inner, exchanges, len(pages))
		}
	}
	// The edges that leave a level come with their end at the level.
	service, err := Submap(ctx, id, "u-srv", Page{})
	if err != nil {
		t.Fatal(err)
	}
	crumbs := Dicts(List(service, "breadcrumbs"))
	if len(crumbs) != 2 || crumbs[0].Value("id") != SystemRoot || crumbs[1].Value("id") != "u-srv" || len(List(service, "nodes")) == 0 {
		t.Fatalf("the level of the server: %v", JSON(service.Value("breadcrumbs")))
	}
	if _, err := Submap(ctx, id, "no-such-node", Page{}); err == nil {
		t.Fatal("a level of a node the map does not hold was read")
	}
}

func TestAnElementComesWholeWithRowsAroundIt(t *testing.T) {
	ctx, id := systemProject(t)
	manyTasks(t, ctx, id, 90) // 60 of them pinned to the function that claims a task
	manyRules(t, ctx, id, 60)
	read, err := ElementContext(ctx, id, "unit:f-srv-http-claim")
	if err != nil {
		t.Fatal(err)
	}
	if size := Size(read); size > ReadBudget {
		t.Fatalf("the element with what is around it takes %d characters, over the budget of %d", size, ReadBudget)
	}
	element := read.Value("element").(py.Dict)
	if element.Value("id") != "f-srv-http-claim" || !Has(element, "unit") || !Has(element, "x") {
		t.Fatalf("the element does not come whole: %v", JSON(element))
	}
	// The tasks pinned to it: rows in the order of the board, cut, with the number of all.
	tasks := Dicts(List(read, "tasks"))
	if len(tasks) == 0 || len(tasks) >= 60 || py.IntOr(read.Value("tasks_total"), 0) != 60 || Has(tasks[0], "description") ||
		Has(tasks[0], "history") || !Has(tasks[0], "anchors") {
		t.Fatalf("the tasks of the element: %d rows, total %v, the first %v", len(tasks), read.Value("tasks_total"), JSON(tasks[0]))
	}
	// The assumptions of the project: an index of ids and titles; one that does not bind says so.
	rules := Dicts(List(read, "project_assumptions"))
	total := py.IntOr(read.Value("project_assumptions_total"), int64(len(rules)))
	if len(rules) == 0 || total < 61 || Has(rules[0], "description") || !Has(rules[0], "label") {
		t.Fatalf("the index of the assumptions: %d rows of %d, the first %v", len(rules), total, JSON(rules[0]))
	}
	index, err := ElementContext(ctx, id, "z-proposed")
	if err != nil {
		t.Fatal(err)
	}
	if row := byID(ruleIndex(mustData(t, ctx, id)), "z-proposed"); row == nil || row.Value("status") != "proposed" ||
		index.Value("element").(py.Dict).Value("description") == "" {
		t.Fatalf("the proposed assumption in the index: %v", JSON(row))
	}
	// The neighbours and the edges are rows; the whole of a neighbour is its own element.
	server, err := ElementContext(ctx, id, "u-srv")
	if err != nil {
		t.Fatal(err)
	}
	neighbors, connected := Dicts(List(server, "neighbors")), Dicts(List(server, "edges"))
	if len(neighbors) == 0 || len(connected) == 0 || Has(neighbors[0], "unit") || Has(neighbors[0], "x") ||
		Has(connected[0], "unit") || !Has(connected[0], "source") || Size(server) > ReadBudget {
		t.Fatalf("around the server: %d characters, %v, %v", Size(server), JSON(server.Value("neighbors")), JSON(server.Value("edges")))
	}
	// An edge has its two ends as neighbours.
	edge, err := ElementContext(ctx, id, Str(connected[0], "id"))
	if err != nil {
		t.Fatal(err)
	}
	if edge.Value("kind") != "edge" || len(List(edge, "neighbors")) != 2 || len(List(edge, "edges")) != 1 {
		t.Fatalf("an edge with what is around it: %v", JSON(edge))
	}
}

// An element is never cut, so the lists around a large one give way: a service whose own texts take most of an
// answer still comes whole and within the budget, with a row of each list and the number of all.
func TestTheListsAroundALargeElementGiveWay(t *testing.T) {
	ctx, id := systemProject(t)
	manyRules(t, ctx, id, 60)
	long := strings.Repeat("Zdanie długiego opisu usługi, którego nie wolno uciąć. ", 300) // about 16 thousand characters
	texts := values("description", py.Slice(long, 0, 15000), "rationale", py.Slice(long, 0, 6000))
	data := mustData(t, ctx, id)
	draft, err := Propose(ctx, id, data.Value("revision"), []any{py.NewDict("op", "update", "kind", "node", "id", "u-srv",
		"values", texts)}, "agent-a", "A long description of the server", ProposeArgs{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decide(ctx, draft.Value("id"), draft.Value("version"), "approve", "Ola", "", true); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 40; i++ {
		if _, err := CreateTask(ctx, id, fmt.Sprintf("t-srv-%02d", i), fmt.Sprintf("Zadanie przy serwerze %02d", i), "agent-a",
			NewTask{Anchors: []any{"unit:u-srv"}, Description: "Opis.", Criteria: "Kryterium."}); err != nil {
			t.Fatal(err)
		}
	}
	read, err := ElementContext(ctx, id, "u-srv")
	if err != nil {
		t.Fatal(err)
	}
	element := read.Value("element").(py.Dict)
	if Size(element) < 21000 || element.Value("description") != texts.Value("description") || element.Value("rationale") != texts.Value("rationale") {
		t.Fatalf("the large element: %d characters", Size(element))
	}
	// The answer leaves room for the questions the server adds beside it.
	if size := Size(read); size > ReadBudget-QuestionsBudget {
		t.Fatalf("the large element with what is around it takes %d characters; the budget is %d and the questions take up to %d",
			size, ReadBudget, QuestionsBudget)
	}
	for _, list := range []string{"neighbors", "edges", "tasks", "project_assumptions"} {
		if len(List(read, list)) == 0 {
			t.Fatalf("no row of %s beside the large element", list)
		}
	}
	if py.IntOr(read.Value("tasks_total"), 0) != 40 || py.IntOr(read.Value("project_assumptions_total"), 0) < 61 {
		t.Fatalf("the lists cut beside the large element: tasks %v, assumptions %v", read.Value("tasks_total"), read.Value("project_assumptions_total"))
	}
}

func mustData(t *testing.T, ctx context.Context, id string) py.Dict {
	t.Helper()
	data, err := MapData(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestTheAssumptionsComeInPages(t *testing.T) {
	ctx, id := systemProject(t)
	before, err := RulesPage(ctx, id, RulesQuery{}, Page{})
	if err != nil {
		t.Fatal(err)
	}
	had := py.IntOr(before.Value("binding"), 0)
	manyRules(t, ctx, id, 60)

	// The index: every binding assumption as a row without its text, then those that do not bind.
	index, err := RulesPage(ctx, id, RulesQuery{}, Page{Limit: int64(PageMax)})
	if err != nil {
		t.Fatal(err)
	}
	rows := Dicts(List(index, "rules"))
	if py.IntOr(index.Value("binding"), 0) != had+60 || int64(len(rows)) != had+60 || Has(rows[0], "description") ||
		byID(List(index, "not_binding"), "z-proposed") == nil || Size(index) > ReadBudget ||
		py.IntOr(index.Value("total"), 0) != had+61 {
		t.Fatalf("the index: %d rows, binding %v, total %v, %d characters", len(rows), index.Value("binding"), index.Value("total"), Size(index))
	}
	// The full texts: over 130 thousand characters, in pages that each fit, every assumption once.
	whole, err := ProjectRules(ctx, id, RulesQuery{Full: true})
	if err != nil || Size(whole) < 4*ReadBudget {
		t.Fatalf("the full texts take %d characters: %v", Size(whole), err)
	}
	pages := allPages(t, func(cursor any) (py.Dict, error) {
		return RulesPage(ctx, id, RulesQuery{Full: true}, Page{Limit: int64(PageMax), Cursor: cursor})
	})
	got := []string{}
	for _, page := range pages {
		for _, rule := range Dicts(List(page, "rules")) {
			if !strings.HasPrefix(Str(rule, "id"), "z-0") {
				continue
			}
			if py.Len(Str(rule, "description")) < 2000 || len(List(rule, "assumptions")) != 2 {
				t.Fatalf("the assumption %v does not come whole", rule.Value("id"))
			}
			got = append(got, Str(rule, "id"))
		}
	}
	if len(pages) < 5 || len(got) != 60 || got[0] != "z-000" || got[59] != "z-059" {
		t.Fatalf("%d pages hold %d of the 60 assumptions: %v", len(pages), len(got), got)
	}
	// By id an assumption comes whole in one answer; an address of the System brings the assumptions around it.
	one, err := RulesPage(ctx, id, RulesQuery{IDs: []any{"z-007"}}, Page{})
	if err != nil || len(List(one, "rules")) != 1 || py.IntOr(one.Value("total"), 0) != 1 || Has(one, "next_cursor") {
		t.Fatalf("one assumption: %v, %v", JSON(one), err)
	}
	placed := allPages(t, func(cursor any) (py.Dict, error) {
		return RulesPage(ctx, id, RulesQuery{IDs: []any{"unit:u-srv"}}, Page{Limit: int64(3), Cursor: cursor})
	})
	system := 0
	for _, page := range placed {
		if len(List(page, "rules")) != 0 {
			t.Fatalf("an address of the System selects no assumption of the project: %v", JSON(page.Value("rules")))
		}
		system += len(List(page, "system"))
	}
	if system == 0 || int64(system) != py.IntOr(placed[0].Value("total"), 0) || len(placed) < 2 {
		t.Fatalf("the assumptions around the server: %d on %d pages, total %v", system, len(placed), placed[0].Value("total"))
	}
}

func TestOneUnitAndTheOutlineKeepWithinAnAnswer(t *testing.T) {
	ctx, id := systemProject(t)
	// Long descriptions of the steps: a thread with its functions and their steps no longer fits an answer, so the
	// answer holds one level less and says so.
	model, revision := currentModel(t, ctx, id)
	for _, fn := range Dicts(List(model, "functions")) {
		for _, step := range Dicts(List(fn, "steps")) {
			step.Set("d", strings.Repeat("Długi opis kroku. ", 40))
		}
	}
	if _, err := ProposeUnits(ctx, id, model, "Ola", "Long steps", revision, true); err != nil {
		t.Fatal(err)
	}
	thread, err := GetUnit(ctx, id, "t-srv-http", int64(2))
	if err != nil {
		t.Fatal(err)
	}
	unit := thread.Value("unit").(py.Dict)
	functions := Dicts(List(unit, "children"))
	if size := Size(thread); size > ReadBudget || py.IntOr(thread.Value("depth"), 9) != 1 || !strings.Contains(Str(thread, "note"), "2") ||
		len(functions) == 0 || Has(functions[0], "children") || len(List(functions[0], "child_addresses")) == 0 {
		t.Fatalf("the thread with two levels: %d characters, depth %v, note %v", size, thread.Value("depth"), thread.Value("note"))
	}
	// A small element comes with the levels asked for and without a note.
	function, err := GetUnit(ctx, id, "f-srv-http-claim", int64(2))
	if err != nil {
		t.Fatal(err)
	}
	if py.IntOr(function.Value("depth"), 0) != 2 || Has(function, "note") ||
		len(List(function.Value("unit").(py.Dict), "children")) == 0 {
		t.Fatalf("a function with two levels: depth %v, %v", function.Value("depth"), function.Value("note"))
	}
	// A draft that touches a hundred elements under a service names twenty of them and says how many there are.
	model, revision = currentModel(t, ctx, id)
	for _, fn := range Dicts(List(model, "functions")) {
		for _, step := range Dicts(List(fn, "steps")) {
			step.Set("note", "Zmieniona notatka.")
		}
	}
	if _, err := ProposeUnits(ctx, id, model, "agent-a", strings.Repeat("Długie uzasadnienie szkicu. ", 40), revision, false); err != nil {
		t.Fatal(err)
	}
	server, err := GetUnit(ctx, id, "u-srv", int64(0))
	if err != nil {
		t.Fatal(err)
	}
	drafts := Dicts(List(server, "drafts"))
	if len(drafts) != 1 || len(List(drafts[0], "addresses")) != UnitWorkMax || py.IntOr(drafts[0].Value("addresses_total"), 0) <= UnitWorkMax ||
		py.Len(Str(drafts[0], "reason")) > 240 || Size(server) > ReadBudget {
		t.Fatalf("the draft at the server: %d characters, %v", Size(server), JSON(drafts))
	}
	// The outline of the model fits a page and leaves nothing out while the model is small.
	outline, err := UnitsOutline(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	body := outline.Value("outline").(py.Dict)
	if Size(outline) > ReadBudget || Has(body, "left_out") || len(List(body, "services")) == 0 {
		t.Fatalf("the outline: %d characters, %v", Size(outline), JSON(body.Value("left_out")))
	}
}

// bigModel is a model of services, each with one process, threads and functions of one step.
func bigModel(services, threads, functions int) py.Dict {
	var all, fns []any
	for s := 0; s < services; s++ {
		service := fmt.Sprintf("s%03d", s)
		var ths []any
		for th := 0; th < threads; th++ {
			thread := fmt.Sprintf("t%d", th)
			var ids []any
			for f := 0; f < functions; f++ {
				id := fmt.Sprintf("%s-%s-f%02d", service, thread, f)
				ids = append(ids, id)
				fns = append(fns, py.NewDict("id", id, "svc", service, "th", thread, "n", "Funkcjonalność o dość długiej nazwie "+id,
					"entry", "internal/pkg/file.go:Handler", "v", "plan", "steps", []any{py.NewDict("n", "Krok", "d", "Opis.", "v", "plan")}))
			}
			ths = append(ths, py.NewDict("id", thread, "n", "Wątek "+thread+" usługi "+service, "f", ids, "v", "plan"))
		}
		item := py.NewDict("id", service, "n", "Usługa o dość długiej nazwie "+service, "v", "plan")
		if len(ths) > 0 {
			item.Set("procs", []any{py.NewDict("id", "p", "n", "proces", "threads", ths)})
		}
		all = append(all, item)
	}
	if fns == nil {
		fns = []any{}
	}
	return py.NewDict("services", all, "functions", fns)
}

func TestTheOutlineOfALargeModelLeavesOutWhatDoesNotFit(t *testing.T) {
	for _, c := range []struct {
		name                         string
		services, threads, functions int
		leftOut                      string
		cut                          bool
	}{
		{"many functions", 8, 5, 12, `["function"]`, false},
		{"many threads", 20, 12, 2, `["function","thread"]`, false},
		{"many services", 400, 0, 0, `null`, true},
	} {
		ctx := unitsDB(t)
		projects, err := Projects(ctx)
		if err != nil || len(projects) == 0 {
			t.Fatalf("projects: %v %v", projects, err)
		}
		id := py.Str(projects[0].Value("id"))
		if _, err := ProposeUnits(ctx, id, bigModel(c.services, c.threads, c.functions), "Ola", "Model", nil, true); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		out, err := UnitsOutline(ctx, id)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		outline := out.Value("outline").(py.Dict)
		counts := outline.Value("counts").(py.Dict)
		if size := Size(out); size > ReadBudget || JSON(outline.Value("left_out")) != c.leftOut ||
			Has(outline, "services_total") != c.cut || py.IntOr(counts.Value("service"), 0) != int64(c.services) ||
			py.IntOr(counts.Value("function"), 0) != int64(c.services*c.threads*c.functions) ||
			!strings.Contains(Str(out, "note"), "list_units") {
			t.Fatalf("%s: %d characters, left out %v, services_total %v, counts %v", c.name, size, JSON(outline.Value("left_out")),
				outline.Value("services_total"), JSON(counts))
		}
		services := Dicts(List(outline, "services"))
		switch c.name {
		case "many functions": // the threads stay, each with the number of its functions
			threads := Dicts(List(services[0], "threads"))
			if len(services) != 8 || len(threads) != 5 || py.IntOr(threads[0].Value("functions_total"), 0) != 12 || Has(threads[0], "functions") {
				t.Fatalf("%s: %v", c.name, JSON(services[0]))
			}
		case "many threads": // the services stay, each with the number of its threads
			if len(services) != 20 || py.IntOr(services[0].Value("threads_total"), 0) != 12 || Has(services[0], "threads") {
				t.Fatalf("%s: %v", c.name, JSON(services[0]))
			}
		case "many services": // the list itself is cut and says how many it holds; list_units has the pages
			if len(services) == 0 || len(services) >= 400 || py.IntOr(outline.Value("services_total"), 0) != 400 {
				t.Fatalf("%s: %d services of %v", c.name, len(services), outline.Value("services_total"))
			}
			pages := allPages(t, func(cursor any) (py.Dict, error) {
				return ListUnits(ctx, id, UnitQuery{Kind: UnitService, Limit: int64(UnitsListMax), Cursor: cursor})
			})
			listed := 0
			for _, page := range pages {
				listed += len(List(page, "units"))
			}
			if listed != 400 || len(pages) < 2 {
				t.Fatalf("%s: list_units gives %d services on %d pages", c.name, listed, len(pages))
			}
		}
	}
}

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
// answer still comes whole and within the budget, with a row of each list and the number of all, as long as the
// answer has room for those rows (TestWhatStandsAroundAnElementNeverTakesItOverTheBudget goes past that).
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

// setAssumptions writes the assumptions of a service of the test project into its model, as the owner.
func setAssumptions(t *testing.T, ctx context.Context, id, service string, as []any) {
	t.Helper()
	model, revision := currentModel(t, ctx, id)
	found := false
	for _, s := range Dicts(List(model, "services")) {
		if Str(s, "id") == service {
			s.Set("as", as)
			found = true
		}
	}
	if !found {
		t.Fatalf("the test model has no service %s", service)
	}
	if _, err := ProposeUnits(ctx, id, model, "Ola", "Assumptions of a service", revision, true); err != nil {
		t.Fatal(err)
	}
}

// longText is a text of about size characters that differs with n.
func longText(n, size int) string {
	sentence := fmt.Sprintf("Zdanie numer %03d długiego tekstu, którego nie wolno uciąć. ", n)
	return py.Slice(strings.Repeat(sentence, size/py.Len(sentence)+1), 0, size)
}

// The assumptions of a service are elements of their own: get_unit reads one whole by its address and a change
// names it by that address. The map keeps them on the node of the service, their titles in assumptions and the rest
// in unit.as_meta, and a read of the map used to give that node as it is kept: a service with nine assumptions of
// three thousand characters took a whole answer, one with ten passed the budget on its level (the fourth review of
// the context budget, finding 2). Now a service comes with a row for each assumption.
func TestAServiceComesWithARowForEachAssumption(t *testing.T) {
	ctx, id := systemProject(t)
	// Before any long text: the rows hold what the map keeps for each assumption, and nothing says they were cut.
	plain, err := ElementContext(ctx, id, "u-srv")
	if err != nil {
		t.Fatal(err)
	}
	kept := Dicts(List(Item(Index(List(mustData(t, ctx, id), "nodes")), "u-srv").Value("unit").(py.Dict), "as_meta"))
	rows := Dicts(List(plain.Value("element").(py.Dict).Value("unit").(py.Dict), "as_meta"))
	if len(kept) != 5 || len(rows) != 5 || Has(plain, "note") {
		t.Fatalf("the server of the test model: %d assumptions kept, %d rows, note %v", len(kept), len(rows), plain.Value("note"))
	}
	for i, row := range rows {
		want := py.NewDict("address", "u-srv/"+Str(kept[i], "id"), "id", kept[i].Value("id"), "src", kept[i].Value("src"), "v", kept[i].Value("v"))
		if JSON(row) != JSON(want) {
			t.Fatalf("the row of a short assumption: %v, the map keeps %v", JSON(row), JSON(kept[i]))
		}
	}
	for _, page := range allPages(t, func(cursor any) (py.Dict, error) { return Submap(ctx, id, SystemRoot, Page{Cursor: cursor}) }) {
		if Has(page, "note") {
			t.Fatalf("a level whose services have only short assumptions says that fields were left out: %v", page.Value("note"))
		}
	}

	// Twenty assumptions with texts of about three thousand characters, and five that do not follow the rule: one
	// without an id, one that is only a text, one with a short text, one with a long source and one whose fields have
	// the names a row uses.
	as := []any{}
	for i := 1; i <= 20; i++ {
		as = append(as, py.NewDict("id", fmt.Sprintf("U-srv-%d", i), "t", fmt.Sprintf("Założenie %02d usługi Serwer mówi krótko, co obowiązuje.", i),
			"src", "internal/server/server.go:Server.route", "v", "kod", "d", longText(i, 3000)))
	}
	as = append(as, py.NewDict("t", "Założenie bez identyfikatora.", "d", longText(21, 3000)),
		"Założenie zapisane samym tekstem.",
		py.NewDict("id", "U-srv-krotkie", "t", "Założenie z krótkim opisem.", "d", "Zobacz decyzję z 7 grudnia.", "v", "plan"),
		py.NewDict("id", "U-srv-zrodlo", "t", "Założenie z długim źródłem.", "src", longText(24, 400), "v", "kod"),
		py.NewDict("id", "U-srv-pola", "t", "Założenie z polami o nazwach wiersza.", "address", "ulica Długa 1", "left_out", "nic", "v", "zal"))
	setAssumptions(t, ctx, id, "srv", as)
	leftOut := map[string][]string{"u-srv/#21": {"d"}, "u-srv/#22": nil, "u-srv/U-srv-krotkie": nil, "u-srv/U-srv-zrodlo": {"src"},
		"u-srv/U-srv-pola": {"address", "left_out"}}
	for i := 1; i <= 20; i++ {
		leftOut[fmt.Sprintf("u-srv/U-srv-%d", i)] = []string{"d"}
	}
	node := Item(Index(List(mustData(t, ctx, id), "nodes")), "u-srv")
	if size := Size(node); size < 2*ReadBudget {
		t.Fatalf("the server with its assumptions takes %d characters on the map: too few to pass the budget twice", size)
	}

	read, err := ElementContext(ctx, id, "u-srv")
	if err != nil {
		t.Fatal(err)
	}
	element := read.Value("element").(py.Dict)
	titles := StrList(element.Value("assumptions"))
	rows = Dicts(List(element.Value("unit").(py.Dict), "as_meta"))
	if size := Size(read); size > ReadBudget-QuestionsBudget || Size(element) > 9000 {
		t.Fatalf("the server with what is around it takes %d characters, the element %d; the budget is %d and the questions take up to %d",
			size, Size(element), ReadBudget, QuestionsBudget)
	}
	if len(titles) != len(as) || len(rows) != len(as) || JSON(element.Value("assumptions")) != JSON(node.Value("assumptions")) {
		t.Fatalf("%d assumptions: %d titles and %d rows", len(as), len(titles), len(rows))
	}
	if note := py.Str(read.Value("note")); !strings.Contains(note, "get_unit") || !strings.Contains(note, "left_out") {
		t.Fatalf("the answer does not say how to read what the rows leave out: %q", note)
	}
	// Every assumption is read whole with the address of its row, and the row holds every short field of it and names
	// every other one.
	for i, row := range rows {
		address := Str(row, "address")
		want, known := leftOut[address]
		if !known || JSON(py.Strings(want)) != JSON(getOr(row, "left_out", []any{})) {
			t.Fatalf("the row %d, %v: it leaves out %v, not %v", i, address, JSON(row.Value("left_out")), want)
		}
		whole, err := GetUnit(ctx, id, address, nil)
		if err != nil {
			t.Fatalf("the assumption %v of the row %d: %v", address, i, err)
		}
		fields := whole.Value("unit").(py.Dict).Value("fields").(py.Dict)
		if fields.Value("t") != titles[i] {
			t.Fatalf("the row %d, %v: the title beside it is %q, the assumption has %q", i, address, titles[i], fields.Value("t"))
		}
		given := 0
		for _, field := range fields.Keys() {
			switch value := fields.Value(field); {
			case field == "t":
			case contains(want, field):
				if Size(value) <= rowText && field != "address" && field != "left_out" {
					t.Fatalf("the row %d, %v leaves out the short field %s", i, address, field)
				}
			case !py.Equal(row.Value(field), value) || Size(value) > rowText:
				t.Fatalf("the row %d, %v: the field %s is %v, the assumption has %v", i, address, field, JSON(row.Value(field)), JSON(value))
			default:
				given++
			}
		}
		extra := 1 // the address, then the id that is its end and the names of what is left out
		if id, has := row.Get("id"); has {
			if extra++; address != "u-srv/"+py.Str(id) {
				t.Fatalf("the row %d has the id %v and the address %v", i, id, address)
			}
		}
		if Has(row, "left_out") {
			extra++
		}
		if row.Len() != given+extra {
			t.Fatalf("the row %d, %v holds more than the assumption has: %v", i, address, JSON(row))
		}
		if i < 20 && py.Len(py.Str(fields.Value("d"))) != 3000 {
			t.Fatalf("the assumption %v read whole has a text of %d characters, not the 3000 written", address, py.Len(py.Str(fields.Value("d"))))
		}
	}
	// The level of the System gives the same service, within the budget of a page, and says the same.
	var onLevel py.Dict
	for _, page := range allPages(t, func(cursor any) (py.Dict, error) { return Submap(ctx, id, SystemRoot, Page{Cursor: cursor}) }) {
		for _, service := range Dicts(List(page, "nodes")) {
			if Str(service, "id") != "u-srv" {
				continue
			}
			onLevel = service
			if page.Value("note") != read.Value("note") {
				t.Fatalf("the page with the server: note %v", page.Value("note"))
			}
			keys := page.Keys()
			if _, more := page.Get("next_cursor"); more && keys[len(keys)-1] != "next_cursor" {
				t.Fatalf("the cursor is not the last field of the page: %v", keys)
			}
		}
	}
	if onLevel == nil || JSON(onLevel) != JSON(element) {
		t.Fatalf("the level gives the server as %v", JSON(onLevel))
	}
	// In pages of two, the note comes with the page of the server only, and the cursor stays the last field.
	noted := 0
	for _, page := range allPages(t, func(cursor any) (py.Dict, error) {
		return Submap(ctx, id, SystemRoot, Page{Limit: int64(2), Cursor: cursor})
	}) {
		here := false
		for _, service := range Dicts(List(page, "nodes")) {
			here = here || Str(service, "id") == "u-srv"
		}
		keys := page.Keys()
		if _, more := page.Get("next_cursor"); here != Has(page, "note") || (more && keys[len(keys)-1] != "next_cursor") {
			t.Fatalf("a page of two with the server on it: %v; its fields: %v", here, keys)
		}
		if here {
			noted++
		}
	}
	if noted != 1 {
		t.Fatalf("the server stands on %d pages of two", noted)
	}
	if root, err := Submap(ctx, id, nil, Page{}); err != nil || Has(root, "note") {
		t.Fatalf("the root level, which has no service: %v, note %v", err, root.Value("note"))
	}
	// A read changes nothing of what the map keeps: the model still has every text.
	model, _ := currentModel(t, ctx, id)
	for _, s := range Dicts(List(model, "services")) {
		if Str(s, "id") == "srv" && (len(List(s, "as")) != len(as) || py.Len(Str(Dicts(List(s, "as"))[0], "d")) != 3000) {
			t.Fatalf("the model after the reads: %d assumptions, the first text %d characters", len(List(s, "as")), py.Len(Str(Dicts(List(s, "as"))[0], "d")))
		}
	}
	// A service whose titles outnumber what its unit keeps for them, as after a change of the map that added a title:
	// every title still has a row and an address.
	stored := py.NewDict("id", "u-x", "type", "service", "assumptions", []any{"Pierwsze.", "Drugie.", "Trzecie."},
		"unit", py.NewDict("sh", "X", "as_meta", []any{py.NewDict("id", "A-1", "d", longText(1, 500)), "tekst", py.NewDict("id", "z/ukośnikiem")}))
	before := JSON(stored)
	short, cut := serviceRows(stored)
	want := `{"sh":"X","as_meta":[{"address":"u-x/A-1","id":"A-1","left_out":["d"]},{"address":"u-x/#2"},{"address":"u-x/#3","id":"z/ukośnikiem"}]}`
	if got := JSON(short.Value("unit")); got != want || !cut || JSON(stored) != before {
		t.Fatalf("the rows of a service:\n%s\nwant\n%s\nthe node read: %s", got, want, JSON(stored))
	}
	// A field stays in the row while it takes up to rowText characters in the answer, its quotes with it.
	edge, cut := serviceRows(py.NewDict("id", "u-w", "type", "service", "assumptions", []any{"Jedno."}, "unit", py.NewDict("as_meta", []any{
		py.NewDict("src", longText(1, rowText-2), "d", longText(2, rowText-1), "refs", []any{longText(3, rowText-4)}, "more", []any{longText(4, rowText-3)})})))
	if row := Dicts(List(edge.Value("unit").(py.Dict), "as_meta"))[0]; !cut || JSON(row.Value("left_out")) != `["d","more"]` ||
		!Has(row, "src") || !Has(row, "refs") || row.Len() != 4 {
		t.Fatalf("the fields at the limit of a row: %v", JSON(row))
	}
	bare, cut := serviceRows(py.NewDict("id", "u-y", "type", "service", "assumptions", []any{"Jedno."}))
	if got := JSON(bare.Value("unit")); got != `{"as_meta":[{"address":"u-y/#1"}]}` || cut {
		t.Fatalf("the rows of a service that keeps only titles: %s", got)
	}
	for _, other := range []py.Dict{
		py.NewDict("id", "k-1", "type", "action", "assumptions", []any{"Jedno."}, "unit", py.NewDict("as_meta", []any{py.NewDict("d", longText(1, 500))})),
		py.NewDict("id", "u-z", "type", "service", "assumptions", []any{}, "unit", py.NewDict("sh", "Z")),
	} {
		if same, cut := serviceRows(other); same != other || cut {
			t.Fatalf("a node with no assumptions of a service comes changed: %v", JSON(same))
		}
	}
}

// A service whose rows alone come to the edge of what an answer has for an element: what the answer keeps for the
// names of the lists holds the note too, which says where the texts of the assumptions are, so the answer still fits
// the budget. A character more and the service alone takes more than that: the answer is then the service, the names
// of the lists and the note, without a row.
func TestAServiceAtTheEdgeOfTheBudgetKeepsItsNote(t *testing.T) {
	ctx, id := systemProject(t)
	read := func(last int) (py.Dict, int) {
		as := []any{}
		for i := 1; i <= 120; i++ {
			as = append(as, py.NewDict("id", fmt.Sprintf("U-srv-%d", i), "t", longText(i, 100), "v", "kod", "d", longText(i, 200)))
		}
		// The title of the last assumption makes the service as long as the test asks.
		setAssumptions(t, ctx, id, "srv", append(as, py.NewDict("id", "U-srv-ostatnie", "t", strings.Repeat("a", last), "v", "kod", "d", longText(0, 200))))
		out, err := ElementContext(ctx, id, "u-srv")
		if err != nil {
			t.Fatal(err)
		}
		return out, Size(py.NewDict("project_id", out.Value("project_id"), "revision", out.Value("revision"), "kind", out.Value("kind"),
			"element", out.Value("element"), "group_paths", out.Value("group_paths")))
	}
	edge := ReadBudget - contextAround
	last := 10
	for try := 0; ; try++ { // the revision in the head grows with every write, so the length is set until it agrees
		_, head := read(last)
		if head == edge {
			break
		}
		if last += edge - head; last < 1 || try > 4 {
			t.Fatalf("the service takes %d characters with a last title of %d: no title brings it to %d", head, last, edge)
		}
	}
	for _, more := range []int{0, 1} {
		out, head := read(last + more)
		if head != edge+more {
			t.Fatalf("the service with the head of the answer takes %d characters, the test set %d", head, edge+more)
		}
		rows := Dicts(List(out.Value("element").(py.Dict).Value("unit").(py.Dict), "as_meta"))
		if len(rows) != 121 || !Has(out, "note") || JSON(rows[120].Value("left_out")) != `["d"]` {
			t.Fatalf("the service at the edge: %d rows, note %v", len(rows), out.Value("note"))
		}
		given := 0
		for _, list := range []string{"neighbors", "edges", "project_assumptions", "tasks"} {
			given += len(List(out, list))
		}
		own := out.Value("assumptions").(py.Dict)
		if given != 0 || len(List(own, "values")) != 0 || !py.Equal(own.Value("values_total"), int64(121)) {
			t.Fatalf("the service leaves no room: %d rows beside it, its own assumptions %s", given, brief(JSON(own), 120))
		}
		if size := Size(out); size > head+contextAround || (more == 0 && size > ReadBudget) {
			t.Fatalf("the service with the head of the answer takes %d characters, and the answer %d: the budget is %d", head, size, ReadBudget)
		}
	}
}

// What stands around an element never takes its answer over the budget. The lists used to keep two thousand
// characters whatever the element took, and its own assumptions came a second time beside it whatever their length,
// so an element with fourteen thousand characters of assumptions, half of the budget, already passed it. Now the
// lists share what the element leaves, a row of each as long as there is room for the row, and long assumptions of
// the element are not repeated. Only an element that alone takes about as much as the budget passes it.
func TestWhatStandsAroundAnElementNeverTakesItOverTheBudget(t *testing.T) {
	ctx, id := systemProject(t)
	manyRules(t, ctx, id, 60)
	const step = "payment" // a decision of the map with three edges
	for i := 0; i < 40; i++ {
		if _, err := CreateTask(ctx, id, fmt.Sprintf("t-krok-%02d", i), fmt.Sprintf("Zadanie przy kroku %02d", i), "agent-a",
			NewTask{Anchors: []any{step}, Description: "Opis.", Criteria: "Kryterium."}); err != nil {
			t.Fatal(err)
		}
	}
	lists := []string{"neighbors", "edges", "project_assumptions", "tasks"}
	pinned := int64(0) // the tasks of the step: those above and the ones the project came with
	for _, task := range Dicts(List(mustData(t, ctx, id), "tasks")) {
		if contains(StrList(task.Value("anchors")), step) {
			pinned++
		}
	}
	closest, repeated, alone := ReadBudget, 0, 0
	// The assumptions of the step grow from nothing to more than an answer, in texts of up to 3900 characters.
	for _, own := range []int{0, 300, 2000, 2600, 6000, 14000, 20000, 24000, 25200, 26000, 27000, 27800, 28300, 28600, 28900, 29400, 31000, 45000} {
		texts := []any{}
		for n := 0; own-n*3900 > 0; n++ {
			texts = append(texts, longText(n, min(3900, own-n*3900)))
		}
		data := mustData(t, ctx, id)
		draft, err := Propose(ctx, id, data.Value("revision"), []any{py.NewDict("op", "update", "kind", "node", "id", step,
			"values", values("assumptions", texts))}, "agent-a", "Long assumptions of a step", ProposeArgs{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Decide(ctx, draft.Value("id"), draft.Value("version"), "approve", "Ola", "", true); err != nil {
			t.Fatal(err)
		}
		read, err := ElementContext(ctx, id, step)
		if err != nil {
			t.Fatal(err)
		}
		element := read.Value("element").(py.Dict)
		if JSON(element.Value("assumptions")) != JSON(texts) {
			t.Fatalf("%d characters of assumptions: the element does not come whole", own)
		}
		// The element with the head of the answer is what nothing can make smaller.
		head := Size(py.NewDict("project_id", read.Value("project_id"), "revision", read.Value("revision"), "kind", read.Value("kind"),
			"element", element, "group_paths", read.Value("group_paths")))
		size := Size(read)
		if size > max(ReadBudget, head+contextAround) {
			t.Fatalf("%d characters of assumptions: the answer takes %d, the element with the head of the answer %d", own, size, head)
		}
		if head+contextAround <= ReadBudget {
			closest = min(closest, ReadBudget-size)
		} else {
			alone++
		}
		t.Logf("%5d characters of assumptions: the element with the head %5d, the answer %5d; rows: neighbors %d, edges %d, assumptions of the project %d, tasks %d",
			own, head, size, len(List(read, "neighbors")), len(List(read, "edges")), len(List(read, "project_assumptions")), len(List(read, "tasks")))
		// A list gives rows or says how many it has; a row of each as long as the answer has room for rows.
		for _, list := range lists {
			rows, total := len(List(read, list)), py.IntOr(read.Value(list+"_total"), -1)
			if !Has(read, list) || (rows == 0 && total <= 0) || (total >= 0 && int64(rows) >= total) {
				t.Fatalf("%d characters of assumptions: %s has %d rows and says %d", own, list, rows, total)
			}
			room := ReadBudget - contextAround - head
			if (room > 2000 && rows == 0) || (room < 0 && rows > 0) {
				t.Fatalf("%d characters of assumptions: %s has %d rows where the element leaves %d characters", own, list, rows, room)
			}
			// A list keeps to its share of what the element leaves after the questions, but for one row.
			share := min(max(room-QuestionsBudget, 0), PageBudget) * contextShare[list] / 100
			if given := Size(read.Value(list)); rows > 1 && given > share+2 {
				t.Fatalf("%d characters of assumptions: the %d rows of %s take %d characters, its share is %d", own, rows, list, given, share)
			}
		}
		if pinned < 40 || py.IntOr(read.Value("tasks_total"), pinned) != pinned || py.IntOr(read.Value("project_assumptions_total"), 61) < 61 {
			t.Fatalf("%d characters of assumptions: %d tasks, the totals %v and %v", own, pinned, read.Value("tasks_total"),
				read.Value("project_assumptions_total"))
		}
		// Its own assumptions beside it: again whole while they are short, else only their number.
		beside := read.Value("assumptions").(py.Dict)
		switch total, cut := beside.Get("values_total"); {
		case !Has(beside, "revision"):
			t.Fatalf("%d characters of assumptions: no revision beside the element: %v", own, JSON(beside))
		case cut:
			if len(List(beside, "values")) != 0 || !py.Equal(total, int64(len(texts))) || own < 2500 {
				t.Fatalf("%d characters of assumptions: beside the element %d of them and the number %v", own, len(List(beside, "values")), total)
			}
		default:
			if JSON(beside.Value("values")) != JSON(texts) || own > 2500 {
				t.Fatalf("%d characters of assumptions: %d of them come again beside the element", own, len(List(beside, "values")))
			}
			repeated++
		}
	}
	// The sizes above reach from an element that leaves the lists a page to one that leaves them nothing.
	if closest > 400 || repeated != 3 || alone < 3 {
		t.Fatalf("the nearest an answer came to the budget is %d characters; %d answers repeat the assumptions, %d elements pass the budget alone",
			closest, repeated, alone)
	}
}

// The room of the lists to the character. An element grows a character at a time across the edge of the budget,
// with rows of each list waiting beside it: the answer keeps within the budget as long as the element leaves the
// names of the lists their room, and passes it by no more than those names where the element alone is too large.
func TestTheListsAroundAnElementTakeExactlyWhatItLeaves(t *testing.T) {
	rows := plainRows
	own := py.NewDict("revision", int64(7), "values", []any{"Krótkie założenie elementu."})
	text := []rune(longText(1, ReadBudget+1000)) // the description of the element is its start, as long as the size asks
	// Short rows, as a list of the map has them, read a character at a time where the answer comes to the edge of the
	// budget; and long ones, whose first rows take together more than the answer keeps for the names of the lists, so
	// that a list has to count what the lists before it took.
	for _, c := range []struct {
		name                     string
		lists                    map[string][]any
		fine, within, over, some int
	}{
		{"short rows", map[string][]any{"neighbors": rows(12, 90), "edges": rows(12, 130), "project_assumptions": rows(60, 30),
			"tasks": rows(40, 220)}, 1, 500, 150, 300},
		{"long rows", map[string][]any{"neighbors": rows(12, 450), "edges": rows(12, 520), "project_assumptions": rows(60, 380),
			"tasks": rows(40, 610)}, 7, 150, 30, 150},
	} {
		first := 0 // what the first row of every list takes
		for _, all := range c.lists {
			first += Size(all[0]) + 2
		}
		largest, within, over, some := 0, 0, 0, 0
		// Every size where the answer comes to the edge of the budget, and every few characters on both sides of that.
		step := func(filler int) int {
			if filler >= ReadBudget-contextAround-first-300 && filler < ReadBudget-contextAround+100 {
				return c.fine
			}
			return 17
		}
		for filler := ReadBudget - contextAround - first - 3000; filler < ReadBudget+400; filler += step(filler) {
			out := py.NewDict("project_id", "p", "revision", int64(7), "kind", "node",
				"element", py.NewDict("id", "e", "description", string(text[:filler]), "assumptions", own.Value("values")), "group_paths", py.NewDict())
			head := Size(out)
			around(out, c.lists, own)
			size := Size(out)
			given := 0
			for list, all := range c.lists {
				n, total := len(List(out, list)), out.Value(list+"_total")
				if !Has(out, list) || !py.Equal(total, int64(len(all))) {
					t.Fatalf("%s, an element of %d characters: %s has %d rows and says %v", c.name, head, list, n, total)
				}
				given += min(n, 1)
			}
			if !Has(out, "assumptions") || size-head-Size(out.Value("neighbors"))-Size(out.Value("edges"))-Size(out.Value("project_assumptions"))-
				Size(out.Value("tasks"))+8 > contextAround {
				t.Fatalf("%s, an element of %d characters: the names of the lists take more than %d characters of the %d", c.name, head, contextAround, size)
			}
			switch {
			case head <= ReadBudget-contextAround:
				if within++; size > ReadBudget {
					t.Fatalf("%s: an element of %d characters leaves room, and the answer takes %d", c.name, head, size)
				}
				largest = max(largest, size)
			case given > 0 || size > head+contextAround:
				t.Fatalf("%s: an element of %d characters leaves no room: %d lists with rows beside it, the answer takes %d", c.name, head, given, size)
			default:
				over++
			}
			// Beside an element that leaves room for the first row of every list and for the names of the lists, each
			// list has one; beside one that leaves less, some have a row and some have none.
			if head <= ReadBudget-contextAround-first-400 && given < len(c.lists) {
				t.Fatalf("%s, an element of %d characters: rows in %d of %d lists", c.name, head, given, len(c.lists))
			}
			if given > 0 && given < len(c.lists) {
				some++
			}
		}
		if within < c.within || over < c.over || some < c.some || largest < ReadBudget-contextAround-250 {
			t.Fatalf("%s: %d elements leave room and %d none, %d leave room for a part of the lists; the largest answer within the budget takes %d characters",
				c.name, within, over, some, largest)
		}
		t.Logf("%s: the first rows take %d characters; %d elements leave room, %d for a part of the lists, %d none; the largest answer within the budget %d",
			c.name, first, within, some, over, largest)
	}
}

// plainRows is a list of n rows whose label takes size characters.
func plainRows(n, size int) []any {
	out := []any{}
	for i := 0; i < n; i++ {
		out = append(out, py.NewDict("id", fmt.Sprintf("r-%03d", i), "label", longText(i, size)))
	}
	return out
}

// A small element leaves nearly a whole answer, and the lists around it still take no more than their shares of a
// page: each is cut where the next row would pass that share, and says how many rows it holds.
func TestASmallElementDoesNotMakeTheListsLongerThanAPage(t *testing.T) {
	lists := map[string][]any{}
	for _, list := range []string{"neighbors", "edges", "project_assumptions", "tasks"} {
		lists[list] = plainRows(200, 220)
	}
	out := py.NewDict("project_id", "p", "revision", int64(7), "kind", "node", "element", py.NewDict("id", "e"), "group_paths", py.NewDict())
	if left := ReadBudget - contextAround - Size(out) - QuestionsBudget; left <= PageBudget+1000 {
		t.Fatalf("the element leaves %d characters, no more than a page: the test needs a smaller one", left)
	}
	around(out, lists, py.NewDict("revision", int64(7), "values", []any{}))
	for list, all := range lists {
		share, given, taken := PageBudget*contextShare[list]/100, List(out, list), 0
		for _, row := range given {
			taken += Size(row) + 2
		}
		if len(given) == 0 || len(given) == len(all) || !py.Equal(out.Value(list+"_total"), int64(len(all))) {
			t.Fatalf("%s has %d rows of %d and says %v", list, len(given), len(all), out.Value(list+"_total"))
		}
		if next := Size(all[len(given)]) + 2; taken > share || taken+next <= share {
			t.Fatalf("%s takes %d characters, its share of a page is %d and the next row takes %d", list, taken, share, next)
		}
	}
	if size := Size(out); size > PageBudget {
		t.Fatalf("the answer about a small element takes %d characters, more than a page", size)
	}
}

// The answer repeats the element's own assumptions beside it while they take at most their share of what the element
// leaves, to the character; longer ones stand only in the element, and the answer says how many there are. An
// element without assumptions never says that some were left out, whatever room it leaves.
func TestTheCopyOfAnElementsOwnAssumptionsTakesItsShare(t *testing.T) {
	text := []rune(longText(1, ReadBudget+1000))
	lists := map[string][]any{"neighbors": plainRows(3, 90), "edges": plainRows(3, 130), "project_assumptions": plainRows(9, 30),
		"tasks": plainRows(3, 220)}
	// read gives what the answer holds under assumptions for an element with these assumptions and a description of
	// filler characters, and the share they had: a tenth of what the element left, counted here once more.
	read := func(filler int, values []any) (py.Dict, int) {
		out := py.NewDict("project_id", "p", "revision", int64(7), "kind", "node",
			"element", py.NewDict("id", "e", "description", string(text[:filler]), "assumptions", values), "group_paths", py.NewDict())
		share := min(max(ReadBudget-contextAround-Size(out)-QuestionsBudget, 0), PageBudget) * contextShare["assumptions"] / 100
		around(out, lists, py.NewDict("revision", int64(7), "values", values))
		return out.Value("assumptions").(py.Dict), share
	}
	pair := func(n int) []any { return []any{strings.Repeat("a", n), "b"} }
	repeated, left := 0, 0
	for _, filler := range []int{0, 5000, 20000, 26000, 26150, 26300, ReadBudget - 800, ReadBudget, ReadBudget + 900} {
		if own, _ := read(filler, []any{}); JSON(own) != `{"revision":7,"values":[]}` {
			t.Fatalf("an element of %d characters without assumptions: %s", filler, JSON(own))
		}
		fits := func(n int) bool {
			_, share := read(filler, pair(n))
			return Size(pair(n)) <= share
		}
		longest := -1 // the longest first assumption with which the two still take no more than their share
		if fits(0) {
			low, high := 0, 4000
			if fits(high) {
				t.Fatalf("an element of %d characters: assumptions of %d characters take no more than their share", filler, Size(pair(high)))
			}
			for high-low > 1 {
				if middle := (low + high) / 2; fits(middle) {
					low = middle
				} else {
					high = middle
				}
			}
			longest = low
			if own, share := read(filler, pair(longest)); !py.Equal(own.Value("values"), pair(longest)) || Has(own, "values_total") || !py.Equal(own.Value("revision"), int64(7)) {
				t.Fatalf("an element of %d characters, assumptions of %d characters with a share of %d: %s", filler, Size(pair(longest)), share, brief(JSON(own), 200))
			}
			repeated++
		} else {
			left++
		}
		if own, share := read(filler, pair(longest+1)); JSON(own) != `{"revision":7,"values":[],"values_total":2}` {
			t.Fatalf("an element of %d characters, assumptions of %d characters with a share of %d: %s", filler, Size(pair(longest+1)), share, brief(JSON(own), 200))
		}
	}
	if repeated != 5 || left != 4 {
		t.Fatalf("%d elements leave room for a copy of their assumptions and %d none", repeated, left)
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

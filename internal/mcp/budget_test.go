package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
	"github.com/arkadiusz-bach/tenetmap/internal/transfer"
)

func TestOptionalReadContextKeepsPrimaryAnswerWhole(t *testing.T) {
	reply := py.NewDict("task", strings.Repeat("x", store.ReadBudget-500))
	before := reply.Value("task")

	setReadExtra(reply, "plan", py.NewDict("milestone", "Release"))
	setReadExtra(reply, "knowledge", strings.Repeat("x", 1000))

	if reply.Value("task") != before || reply.Value("plan") == nil || reply.Value("knowledge") != nil ||
		reply.Value("knowledge_omitted") != true || store.Size(reply) > store.ReadBudget {
		t.Fatal("optional context displaced the task or exceeded the read budget")
	}
}

// What a read tool answers has to fit the context of an agent (store.ReadBudget), however large the project is. The
// test keeps that on a real project: the export of Tenetmap itself (examples/tenetmap), with a System of twelve
// services, over a hundred tasks with long work logs and thirty drafts, close to two million characters when read
// whole. It calls every read tool the way an agent does: with its default arguments, through all the pages of every
// list, and for every id the project holds (every tenth with -short). A read tool without a call here fails the
// test, so a new one cannot come without its budget.
//
// TENETMAP_BUDGET_PROJECT names the export of another project (the project.json that tenetmap export writes) to
// keep the budget on instead: TENETMAP_BUDGET_PROJECT=/path/project.json go test ./internal/mcp -run ReadTools -v.
func TestReadToolsAnswerWithinAnAgentsContext(t *testing.T) { readEveryTool(t, nil) }

// The same budget on the example project with a service that has many long assumptions: its server with twenty of
// them, each with a text of about three thousand characters, over sixty thousand on one element of the map. Before
// the assumptions of a service came as rows, the server with nine of them passed the budget in get_element_context
// and with ten on its level in get_submap. What reads the map, the assumptions and the System is called here; the
// tasks, the drafts and the questions are those of the test above.
func TestReadToolsAnswerWithinAnAgentsContextBesideALargeService(t *testing.T) {
	if os.Getenv("TENETMAP_BUDGET_PROJECT") != "" {
		t.Skip("the variant is one of the example project")
	}
	readEveryTool(t, func(document py.Dict) { manyAssumptions(t, document, 20) })
}

// readEveryTool keeps the budget on a project: the example, another one that TENETMAP_BUDGET_PROJECT names, or the
// example after change, a variant of it whose tasks and drafts are not read again.
func readEveryTool(t *testing.T, change func(document py.Dict)) {
	store.Close()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	t.Cleanup(store.Close)
	ctx := context.Background()
	path, example := os.Getenv("TENETMAP_BUDGET_PROJECT"), false
	if path == "" {
		path, example = "../../examples/tenetmap/project.json", true
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document, err := ojson.LoadsPy(raw)
	if err != nil {
		t.Fatal(err)
	}
	variant := change != nil
	if variant {
		change(document.(py.Dict))
	}
	imported, err := transfer.Import(ctx, document, nil, nil, false)
	if err != nil && !example { // a new database already holds the demo project under its id
		imported, err = transfer.Import(ctx, document, "budget-copy", nil, false)
	}
	if err != nil {
		t.Fatal(err)
	}
	project := py.Str(imported.Value("project_id"))
	whole, err := store.MapData(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if size := store.Size(whole); example && size < 30*store.ReadBudget {
		t.Fatalf("the example project takes %d characters: too small to keep the budget on", size)
	}

	calls, largest := map[string]int{}, map[string]int{}
	// read calls one tool as an agent and checks its answer against the budget.
	read := func(name string, pairs ...any) py.Dict {
		t.Helper()
		args := py.NewDict(pairs...)
		_, body, err := Handle(ctx, py.NewDict("jsonrpc", "2.0", "id", int64(1), "method", "tools/call",
			"params", py.NewDict("name", name, "arguments", args)), "Claude", "http://127.0.0.1:8765/", "")
		if err != nil {
			t.Fatal(err)
		}
		if failure, ok := body.Value("error").(py.Dict); ok {
			t.Fatalf("%s %s: %v", name, store.JSON(args), failure.Value("message"))
		}
		result := body.Value("result").(py.Dict)
		text := py.Str(result.Value("content").([]any)[0].(py.Dict).Value("text"))
		if py.Truthy(result.Value("isError")) {
			t.Fatalf("%s %s: %s", name, store.JSON(args), text)
		}
		size := utf8.RuneCountInString(text)
		calls[name]++
		largest[name] = max(largest[name], size)
		if size > store.ReadBudget {
			t.Errorf("%s %s answers %d characters, over the budget of %d", name, store.JSON(args), size, store.ReadBudget)
		}
		answer, err := ojson.LoadsPy([]byte(text))
		if err != nil {
			t.Fatalf("%s %s: %v", name, store.JSON(args), err)
		}
		parsed, isObject := answer.(py.Dict)
		if !isObject {
			t.Fatalf("%s answers a bare list: a list comes in a page with total, count and next_cursor", name)
		}
		return parsed
	}
	// pages reads a list through all its pages, under the given keys, and returns its rows: every page within the
	// budget, the rows adding up to total.
	pages := func(name string, keys []string, pairs ...any) []py.Dict {
		t.Helper()
		var rows []py.Dict
		args := pairs
		for n := 0; ; n++ {
			page := read(name, args...)
			count := 0
			for _, key := range keys {
				count += len(store.List(page, key))
				rows = append(rows, store.Dicts(store.List(page, key))...)
			}
			next, more := page.Get("next_cursor")
			if !py.Equal(page.Value("count"), int64(count)) || n > 400 {
				t.Fatalf("%s %s, page %d: count %v, %d rows", name, store.JSON(py.NewDict(pairs...)), n, page.Value("count"), count)
			}
			if !more {
				if total := py.IntOr(page.Value("total"), -1); total != int64(len(rows)) {
					t.Fatalf("%s %s: %d rows on %d pages, total %d", name, store.JSON(py.NewDict(pairs...)), len(rows), n+1, total)
				}
				return rows
			}
			args = append(append([]any{}, pairs...), "cursor", next)
		}
	}
	ids := func(rows []py.Dict, key string) []string {
		out := make([]string, len(rows))
		for i, row := range rows {
			out[i] = py.Str(row.Value(key))
		}
		return out
	}
	p := []any{"project_id", project}
	with := func(pairs ...any) []any { return append(append([]any{}, p...), pairs...) }
	// every is each row a sweep by id calls: all of them, or every tenth with -short.
	every := func(rows []py.Dict) []py.Dict {
		if !testing.Short() {
			return rows
		}
		var some []py.Dict
		for i := 0; i < len(rows); i += 10 {
			some = append(some, rows[i])
		}
		return some
	}

	// The lists, each through all its pages.
	pages("list_projects", []string{"projects"})
	pages("list_project_diagrams", []string{"diagrams"}, p...)
	outline := pages("get_project_map", []string{"nodes", "edges"}, p...)
	pages("get_project_map", []string{"nodes", "edges"}, with("max_depth", int64(1))...)
	rules := pages("get_rules", []string{"rules", "not_binding"}, p...)
	pages("get_rules", []string{"rules", "not_binding"}, with("full", true)...)
	pages("get_rules", []string{"rules", "removed"}, with("since_revision", int64(1), "full", true)...)
	pages("get_rules", []string{"rules"}, with("query", "zadanie")...)
	units := pages("list_units", []string{"units"}, with("limit", int64(200))...)
	pages("list_units", []string{"units"}, p...)
	tasks := pages("list_work", []string{"tasks"}, p...)
	pages("list_work", []string{"tasks"}, with("full", true)...)
	pages("list_work", []string{"tasks"}, with("status", "done")...)
	pages("list_work", []string{"tasks"}, with("mine", true)...)
	drafts := pages("list_change_proposals", []string{"proposals"}, p...)
	pages("list_change_proposals", []string{"proposals"})
	questions := pages("list_questions", []string{"questions"}, p...)
	pages("list_mentions", []string{"mentions"})
	pages("list_mentions", []string{"mentions"}, with("all", true)...)
	pages("get_inbox", []string{"items"}, p...)
	pages("list_reviews", []string{"items"})
	pages("list_reviews", []string{"items"}, p...)
	if example && (len(outline) < 250 || len(rules) < 30 || len(units) < 100 || len(tasks) < 100 || len(drafts) < 20) {
		t.Fatalf("the example project: %d nodes and edges, %d assumptions, %d units, %d tasks, %d drafts", len(outline),
			len(rules), len(units), len(tasks), len(drafts))
	}

	// The map: every level, and every node and edge with what is around it.
	levels := map[string]bool{}
	for _, row := range every(outline) {
		read("get_element_context", with("element_id", row.Value("id"))...)
		if parent := row.Value("parent"); parent != nil { // only a node has one
			levels[py.Str(parent)] = true
		}
	}
	pages("get_submap", []string{"nodes", "edges", "boundary_edges"}, p...)
	for level := range levels {
		pages("get_submap", []string{"nodes", "edges", "boundary_edges"}, with("parent_id", level)...)
	}

	// The assumptions: each by its id, and those around every service, thread and function of the System.
	for _, id := range ids(every(rules), "id") {
		read("get_rules", with("ids", []any{id})...)
	}
	read("check_change", with("description", "Zmiana odpowiedzi narzędzi do czytania zadań, mapy i założeń")...)
	read("check_change", with("description", "Zmiana odpowiedzi narzędzi do czytania zadań, mapy i założeń", "limit", int64(30))...)

	// The System: its outline, every element by its address, alone and with two levels below it. A project that has
	// not moved into the System has an empty outline and no element to read.
	read("get_units", p...)
	// The example of the System diagrams, the same for every project: its first answer and each of its scenarios.
	shopExample, _ := store.UnitsExample(ctx, nil)
	read("get_units_example")
	for _, id := range ids(store.Dicts(store.List(shopExample, "scenarios")), "id") {
		read("get_units_example", "scenario", id)
	}
	if len(units) > 0 {
		read("get_unit", with("address", store.SystemRoot)...)
	}
	thread := ""
	for _, unit := range every(units) {
		address := py.Str(unit.Value("address"))
		read("get_unit", with("address", address)...)
		kind := py.Str(unit.Value("kind"))
		if kind == store.UnitService || kind == store.UnitProcess || kind == store.UnitThread || kind == store.UnitFunction {
			read("get_unit", with("address", address, "depth", int64(2))...)
			pages("list_units", []string{"units"}, with("under", address, "limit", int64(200))...)
		}
		if kind == store.UnitThread && thread == "" {
			thread = address
		}
		if kind == store.UnitService || kind == store.UnitThread || kind == store.UnitFunction {
			pages("get_rules", []string{"rules", "system"}, with("ids", []any{"unit:" + address})...)
			read("check_change", with("description", "Zmiana kroku", "element_ids", []any{address})...)
			pages("list_work", []string{"tasks"}, with("anchor", "unit:"+address)...)
		}
	}

	if variant {
		t.Logf("%d calls on the variant; the largest answers, in characters: get_element_context %d, get_submap %d, get_unit %d, "+
			"list_units %d, get_units %d, get_rules %d, check_change %d", calls["get_element_context"]+calls["get_submap"]+calls["get_unit"]+
			calls["list_units"]+calls["get_units"]+calls["get_rules"]+calls["check_change"], largest["get_element_context"],
			largest["get_submap"], largest["get_unit"], largest["list_units"], largest["get_units"], largest["get_rules"], largest["check_change"])
		return
	}

	// The tasks: each with the end of its work log, the whole log of each through its earlier parts, each list
	// beside it through its pages, and the brief of each for a reviewer at both stages.
	for _, id := range ids(every(tasks), "id") {
		task := read("get_task", with("task_id", id)...)
		entries := len(store.List(task, "history"))
		for earlier, more := task.Get("earlier_cursor"); more; {
			part := read("get_task", with("task_id", id, "earlier_cursor", earlier)...)
			entries += len(store.List(part, "history"))
			earlier, more = part.Get("earlier_cursor")
		}
		if total := py.IntOr(task.Value("history_total"), -1); total != int64(entries) {
			t.Fatalf("get_task %s: %d entries of the work log, history_total %d", id, entries, total)
		}
		for _, part := range team.TaskParts {
			rows := pages("get_task", []string{part}, with("task_id", id, "part", part)...)
			// What the task shows of a list is its beginning; a list that was cut says how many rows it has.
			shown := int64(len(store.List(task, part)))
			if relations, ok := task.Value("relations").(py.Dict); ok && store.Has(relations, part) {
				shown = int64(len(store.List(relations, part)))
			}
			if total := py.IntOr(task.Value(part+"_total"), shown); total != int64(len(rows)) || shown > total {
				t.Fatalf("get_task %s: %s shows %d rows and says %d, its pages hold %d", id, part, shown, total, len(rows))
			}
		}
		read("get_review_brief", with("task_id", id, "stage", "plan")...)
		read("get_review_brief", with("task_id", id, "stage", "result")...)
	}

	// The drafts: each with its head, and each of its long lists through all its pages.
	for _, draft := range every(drafts) {
		id := draft.Value("id")
		head := read("get_change_proposal", "proposal_id", id)
		for _, part := range store.DraftParts {
			rows := pages("get_change_proposal", []string{part}, "proposal_id", id, "part", part)
			if part == "changes" && int64(len(rows)) != py.IntOr(draft.Value("changes"), -1) {
				t.Fatalf("the draft %v: %d changes on its pages, the list says %v", id, len(rows), draft.Value("changes"))
			}
		}
		if head.Value("status") != draft.Value("status") {
			t.Fatalf("the draft %v: status %v, the list says %v", id, head.Value("status"), draft.Value("status"))
		}
	}
	for _, id := range ids(questions, "id") {
		read("get_question", with("question_id", id)...)
	}
	if thread != "" {
		pages("list_questions", []string{"questions"}, with("element_id", "unit:"+thread)...)
	}

	// Every read tool of the server has been called: the example project has something for each of them.
	for _, tool := range Tools {
		tool := tool.(py.Dict)
		name := py.Str(tool.Value("name"))
		if hints, _ := tool.Value("annotations").(py.Dict); example && hints != nil && py.Truthy(hints.Value("readOnlyHint")) && calls[name] == 0 {
			t.Errorf("the read tool %s has no call in this test: add it with its default arguments, its pages and its ids", name)
		}
	}
	var report []string
	total := 0
	for _, tool := range Tools {
		if name := py.Str(tool.(py.Dict).Value("name")); calls[name] > 0 {
			report = append(report, name+" "+py.Str(int64(largest[name])))
			total += calls[name]
		}
	}
	t.Logf("%d calls; the largest answer of each tool, in characters: %s", total, strings.Join(report, ", "))
}

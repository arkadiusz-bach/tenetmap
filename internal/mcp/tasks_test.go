package mcp

import (
	"context"
	"fmt"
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

// exampleCalls is the example project in a store of its own, and the tools of MCP called on it.
type exampleCalls struct {
	t       *testing.T
	ctx     context.Context
	project string
}

func newExampleCalls(t *testing.T) *exampleCalls { return newExampleCallsWith(t, nil) }

// newExampleCallsWith is the example project after change, which gets the export before it is imported.
func newExampleCallsWith(t *testing.T, change func(document py.Dict)) *exampleCalls {
	t.Helper()
	store.Close()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	t.Setenv("TENETMAP_GITHUB_API", "http://127.0.0.1:9") // nothing reads GitHub here; a look only marks it due
	t.Cleanup(store.Close)
	ctx := context.Background()
	raw, err := os.ReadFile("../../examples/tenetmap/project.json")
	if err != nil {
		t.Fatal(err)
	}
	document, err := ojson.LoadsPy(raw)
	if err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(document.(py.Dict))
	}
	imported, err := transfer.Import(ctx, document, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	return &exampleCalls{t: t, ctx: ctx, project: py.Str(imported.Value("project_id"))}
}

// call calls one tool as actor: the answer, the characters it takes, and the text of a refusal.
func (e *exampleCalls) call(actor, name string, pairs ...any) (py.Dict, int, string) {
	e.t.Helper()
	_, body, err := Handle(e.ctx, py.NewDict("jsonrpc", "2.0", "id", int64(1), "method", "tools/call",
		"params", py.NewDict("name", name, "arguments", py.NewDict(pairs...))), actor, "http://127.0.0.1:8765/", "")
	if err != nil {
		e.t.Fatal(err)
	}
	if failure, ok := body.Value("error").(py.Dict); ok {
		return nil, 0, py.Str(failure.Value("message"))
	}
	result := body.Value("result").(py.Dict)
	text := py.Str(result.Value("content").([]any)[0].(py.Dict).Value("text"))
	if py.Truthy(result.Value("isError")) {
		return nil, 0, text
	}
	answer, _ := ojson.LoadsPy([]byte(text))
	parsed, _ := answer.(py.Dict)
	return parsed, utf8.RuneCountInString(text), ""
}

// must is call for a call that is not refused.
func (e *exampleCalls) must(actor, name string, pairs ...any) (py.Dict, int) {
	e.t.Helper()
	answer, size, refusal := e.call(actor, name, pairs...)
	if refusal != "" || answer == nil {
		e.t.Fatalf("%s %s: %s", name, store.JSON(py.NewDict(pairs...)), refusal)
	}
	return answer, size
}

// An agent reads a task that has much beside it. The budget of get_task and get_review_brief used to count the task
// and its work log only: on the example project the task in progress with thirty-nine assumptions changed under it
// passed the budget in get_review_brief after four more entries of its log, though no single thing in the answer
// was large (the fourth review of the context budget showed it with the probe
// TestPrzeglad4_BriefZDlugimDziennikiemIDryfem; this test takes its place and adds what the probe did not have:
// twenty pull requests and twelve drafts of the task). Now each list beside the task has its own budget, says how
// many rows it has in all and is named in a note, the log takes the room that is left, every list comes whole in
// pages with part, and the brief leaves room for its instructions.
func TestAnAgentReadsATaskWithMuchBesideIt(t *testing.T) {
	e := newExampleCalls(t)
	project, call, must := e.project, e.call, e.must
	const task, assignee = "t-backend-go", "Claude · Go"
	read := func(name string, pairs ...any) (py.Dict, int) {
		t.Helper()
		return must("Claude", name, append([]any{"project_id", project, "task_id", task}, pairs...)...)
	}
	// whole reads one list beside the task through all its pages.
	whole := func(part string) []any {
		t.Helper()
		var rows []any
		pairs := []any{"part", part}
		for pages := 0; ; pages++ {
			page, size := read("get_task", pairs...)
			given := store.List(page, part)
			rows = append(rows, given...)
			if pages > 50 || size > store.ReadBudget || page.Value("part") != part || page.Value("task_id") != task ||
				store.Has(page, "task") || store.Has(page, "history") || py.IntOr(page.Value("count"), -1) != int64(len(given)) {
				t.Fatalf("a page of %s: %d rows, %d characters, %s", part, len(given), size, strings.Join(page.Keys(), " "))
			}
			next, more := page.Get("next_cursor")
			if !more {
				if total := py.IntOr(page.Value("total"), -1); total != int64(len(rows)) {
					t.Fatalf("the pages of %s hold %d rows, total says %d", part, len(rows), total)
				}
				return rows
			}
			pairs = []any{"part", part, "cursor", next}
		}
	}

	// The task as the example has it: in progress, with assumptions changed under it since its assignee started.
	drift := whole("rules_drift")
	if len(drift) < 30 {
		t.Fatalf("the task of the example has %d assumptions changed under it: too few to keep the budget on", len(drift))
	}
	// Six long entries of its work log, as in the probe.
	entry := strings.TrimSpace(strings.Repeat("Krok pracy: przeniesiono kolejny pakiet, testy zgodności przechodzą, zostały różnice w kolejności kluczy JSON. ", 18))
	for i := 1; i <= 6; i++ {
		must("Claude", "comment_task", "project_id", project, "task_id", task, "comment", fmt.Sprintf("%s #%d", entry, i))
	}
	// Twenty pull requests, pinned by its assignee, and twelve drafts sent for it.
	const pulls, drafts = 20, 12
	for i := 1; i <= pulls; i++ {
		must(assignee, "link_pull_request", "project_id", project, "task_id", task,
			"pull_request", fmt.Sprintf("tenetmap-przyklad/repozytorium-o-dlugiej-nazwie-%02d#%d", i, 100+i))
	}
	steps, _ := must("Claude", "list_units", "project_id", project, "kind", "step", "limit", int64(drafts))
	if len(store.List(steps, "units")) != drafts {
		t.Fatalf("the example has %d steps", len(store.List(steps, "units")))
	}
	for i, step := range store.Dicts(store.List(steps, "units")) {
		must("Claude", "propose_unit_change", "project_id", project, "expected_revision", steps.Value("revision"), "task_id", task,
			"reason", fmt.Sprintf("Opis kroku %02d poprawiony po przeglądzie zadania, żeby zgadzał się z kodem serwera i z testami zgodności.", i),
			"operations", []any{py.NewDict("op", "update", "address", step.Value("address"), "values", py.NewDict("d", fmt.Sprintf("Opis %02d.", i)))})
	}

	// The task and its brief fit the budget, with every list beside the task cut to its own.
	answer, size := read("get_task")
	brief, briefSize := read("get_review_brief", "stage", "result")
	if _, plan := read("get_review_brief"); plan > store.ReadBudget { // a task in progress: the stage is its plan
		t.Fatalf("get_review_brief for the plan answers %d characters, the budget is %d", plan, store.ReadBudget)
	}
	t.Logf("get_task %d characters, get_review_brief %d; the note: %v", size, briefSize, answer.Value("note"))
	if size > store.ReadBudget || briefSize > store.ReadBudget {
		t.Fatalf("get_task answers %d characters and get_review_brief %d, the budget is %d", size, briefSize, store.ReadBudget)
	}
	lists := map[string][]any{"anchors": whole("anchors"), "rules_drift": drift, "pull_requests": whole("pull_requests"), "drafts": whole("drafts")}
	if len(lists["pull_requests"]) != pulls || len(lists["drafts"]) != drafts || len(lists["anchors"]) == 0 {
		t.Fatalf("the task has %d pull requests, %d drafts and %d anchors", len(lists["pull_requests"]), len(lists["drafts"]), len(lists["anchors"]))
	}
	note := py.Str(answer.Value("note"))
	for key, budget := range map[string]int{"rules_drift": team.TaskDriftBudget, "pull_requests": team.TaskPullsBudget, "drafts": team.TaskDraftsBudget} {
		given, all := store.List(answer, key), lists[key]
		if len(given) == 0 || len(given) >= len(all) || !py.Equal(given, all[:len(given)]) || store.Size(given) > budget+2 ||
			py.IntOr(answer.Value(key+"_total"), -1) != int64(len(all)) ||
			!strings.Contains(note, fmt.Sprintf("%s (%d of %d)", key, len(given), len(all))) {
			t.Fatalf("%s: %d rows of %d in %d characters, total %v, note %q", key, len(given), len(all), store.Size(given),
				answer.Value(key+"_total"), note)
		}
	}
	if !py.Equal(answer.Value("anchors"), lists["anchors"]) || store.Has(answer, "anchors_total") || strings.Contains(note, "anchors") ||
		!strings.Contains(note, "get_task") || !strings.Contains(note, "part") {
		t.Fatalf("the anchors fit and come whole, and the note says how to read a whole list: %q", note)
	}
	for _, row := range store.Dicts(lists["drafts"]) {
		if !strings.Contains(py.Str(row.Value("review_url")), "proposal="+py.Str(row.Value("id"))) || row.Value("status") != "pending" {
			t.Fatalf("a draft of the task: %s", store.JSON(row))
		}
	}
	for _, row := range store.Dicts(lists["pull_requests"]) {
		if !strings.Contains(py.Str(row.Value("url")), "repozytorium-o-dlugiej-nazwie") || row.Value("state") != "unknown" {
			t.Fatalf("a pull request of the task: %s", store.JSON(row))
		}
	}
	// A page of a list holds the rows the caller asks for.
	if page, _ := read("get_task", "part", "rules_drift", "limit", int64(5)); len(store.List(page, "rules_drift")) != 5 ||
		page.Value("next_cursor") != "5" || py.IntOr(page.Value("total"), -1) != int64(len(drift)) {
		t.Fatalf("five rows of rules_drift: %s", store.JSON(page))
	}

	// The brief is the instructions and the task as get_task gives it, without the lists the server of MCP keeps:
	// its log is the shorter by what the instructions take.
	if brief.Value("stage") != "result" || !strings.Contains(py.Str(brief.Value("instructions")), "submit_review") ||
		!py.Equal(brief.Value("task"), answer.Value("task")) || !py.Equal(brief.Value("rules_drift"), answer.Value("rules_drift")) ||
		!py.Equal(brief.Value("rules_drift_total"), answer.Value("rules_drift_total")) || !py.Equal(brief.Value("anchors"), answer.Value("anchors")) ||
		store.Has(brief, "pull_requests") || store.Has(brief, "drafts") {
		t.Fatalf("the brief: %s", strings.Join(brief.Keys(), " "))
	}
	if note := py.Str(brief.Value("note")); !strings.Contains(note, "rules_drift (") || strings.Contains(note, "pull_requests") ||
		strings.Contains(note, "drafts") {
		t.Fatalf("the note of the brief names the lists the brief has: %q", note)
	}
	if !store.Has(brief, "earlier_cursor") || !py.Equal(brief.Value("history_total"), answer.Value("history_total")) {
		t.Fatalf("the brief holds the end of the log: %d entries of %v", len(store.List(brief, "history")), brief.Value("history_total"))
	}

	// The whole work log through its earlier parts, from get_task or from where the brief stopped.
	for name, first := range map[string]py.Dict{"get_task": answer, "get_review_brief": brief} {
		entries := len(store.List(first, "history"))
		for earlier, more := first.Get("earlier_cursor"); more; {
			part, size := read("get_task", "earlier_cursor", earlier)
			if size > store.ReadBudget || store.Has(part, "task") {
				t.Fatalf("an earlier part of the log: %d characters, %s", size, strings.Join(part.Keys(), " "))
			}
			entries += len(store.List(part, "history"))
			earlier, more = part.Get("earlier_cursor")
		}
		if total := py.IntOr(first.Value("history_total"), -1); total != int64(entries) || entries < 27 {
			t.Fatalf("after %s the log reads %d entries, history_total %d", name, entries, total)
		}
	}

	// What does not go together is refused with a sentence that says what to send.
	for name, c := range map[string]struct {
		pairs []any
		says  string
	}{
		"a limit without a part":          {[]any{"limit", int64(5)}, "part"},
		"a cursor without a part":         {[]any{"cursor", "5"}, "part"},
		"a part with a cursor of the log": {[]any{"part", "drafts", "earlier_cursor", "3"}, "not both"},
		"a part the task does not have":   {[]any{"part", "history"}, "part"},
	} {
		if _, _, refusal := call("Claude", "get_task", append([]any{"project_id", project, "task_id", task}, c.pairs...)...); !strings.Contains(refusal, c.says) {
			t.Errorf("%s: %q", name, refusal)
		}
	}
}

// The brief of a review puts its instructions before the task, and the work log leaves room for them. Here the task
// has a work log longer than a page, sixty assumptions that came after its assignee started, forty steps it is
// pinned to and twenty pull requests, so every list beside it is cut to its budget, and the entries of its log are
// shorter than the instructions: a brief that kept no room for them would hold as much of the log as get_task does
// and pass the budget, at either stage.
func TestTheBriefOfAReviewLeavesRoomForItsInstructions(t *testing.T) {
	e := newExampleCalls(t)
	const task, assignee, rules, entries, pulls = "t-wiele-obok", "Claude · Go", 60, 60, 20
	steps, _ := e.must("Claude", "list_units", "project_id", e.project, "kind", "step", "limit", int64(40))
	var anchors []any
	for _, step := range store.Dicts(store.List(steps, "units")) {
		anchors = append(anchors, "unit:"+py.Str(step.Value("address")))
	}
	e.must("Claude", "create_task", "project_id", e.project, "task_id", task, "label", "Zadanie z wieloma kotwicami", "anchors", anchors,
		"description", "Cel: sprawdzić, czy odprawa przeglądu mieści się w limicie.", "criteria", "Odprawa mieści się w limicie.")
	e.must(assignee, "claim_task", "project_id", e.project, "task_id", task)
	var added []any
	for i := 0; i < rules; i++ {
		added = append(added, py.NewDict("op", "add", "kind", "node", "id", fmt.Sprintf("z-nowe-%02d", i), "values", py.NewDict(
			"label", fmt.Sprintf("Założenie %02d, które doszło po rozpoczęciu zadania", i), "type", "assumption",
			"x", int64(i*10), "y", int64(-900), "description", "Treść założenia.")))
	}
	data, err := store.MapData(e.ctx, e.project)
	if err != nil {
		t.Fatal(err)
	}
	draft, err := store.Propose(e.ctx, e.project, data.Value("revision"), added, "Ola", "Assumptions", store.ProposeArgs{UI: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Decide(e.ctx, draft.Value("id"), draft.Value("version"), "approve", "Ola", "", true); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= pulls; i++ {
		e.must(assignee, "link_pull_request", "project_id", e.project, "task_id", task,
			"pull_request", fmt.Sprintf("tenetmap-przyklad/repozytorium-o-dlugiej-nazwie-%02d#%d", i, 200+i))
	}
	entry := strings.TrimSpace(strings.Repeat("Krok pracy zrobiony, testy przechodzą. ", 13)) // about 500 characters
	for i := 0; i < entries; i++ {
		e.must(assignee, "comment_task", "project_id", e.project, "task_id", task, "comment", fmt.Sprintf("%s #%02d", entry, i))
	}

	read := func(name string, pairs ...any) (py.Dict, int) {
		t.Helper()
		return e.must("Claude", name, append([]any{"project_id", e.project, "task_id", task}, pairs...)...)
	}
	whole, size := read("get_task")
	for key, all := range map[string]int{"anchors": len(anchors), "rules_drift": rules, "pull_requests": pulls} {
		given := len(store.List(whole, key))
		if given == 0 || given >= all || py.IntOr(whole.Value(key+"_total"), -1) != int64(all) ||
			!strings.Contains(py.Str(whole.Value("note")), fmt.Sprintf("%s (%d of %d)", key, given, all)) {
			t.Fatalf("%s of the task: %d rows of %d, total %v, note %v", key, given, all, whole.Value(key+"_total"), whole.Value("note"))
		}
	}
	if log := store.Size(store.List(whole, "history")); size > store.ReadBudget || !store.Has(whole, "earlier_cursor") ||
		entries*py.Len(entry) <= store.PageBudget {
		t.Fatalf("get_task answers %d characters, %d of them the end of a log of %d entries", size, log, entries)
	}
	for _, stage := range []string{"plan", "result"} {
		brief, briefSize := read("get_review_brief", "stage", stage)
		instructions := store.Size(py.NewDict("stage", stage, "instructions", brief.Value("instructions")))
		t.Logf("get_review_brief for the %s: %d characters, %d of them the instructions; get_task %d", stage, briefSize, instructions, size)
		if py.Len(entry)+200 > instructions {
			t.Fatalf("an entry of the log takes %d characters, the instructions %d: the entries are to be the shorter", py.Len(entry), instructions)
		}
		// Within the budget, and by less than an entry of the log: the log takes the room the instructions leave.
		if briefSize > store.ReadBudget || briefSize+py.Len(entry)+300 <= store.ReadBudget {
			t.Fatalf("get_review_brief for the %s answers %d characters, the budget is %d", stage, briefSize, store.ReadBudget)
		}
		// The task and the lists beside it as get_task gives them, but for the pull requests, which the brief does
		// not have.
		for _, key := range []string{"task", "anchors", "anchors_total", "rules_drift", "rules_drift_total", "history_total"} {
			if !py.Equal(brief.Value(key), whole.Value(key)) {
				t.Fatalf("%s of the brief for the %s is not that of get_task", key, stage)
			}
		}
		if note := py.Str(brief.Value("note")); store.Has(brief, "pull_requests") || !strings.Contains(note, "rules_drift (") ||
			!strings.Contains(note, "anchors (") || strings.Contains(note, "pull_requests") {
			t.Fatalf("the brief for the %s: %s; its note: %q", stage, strings.Join(brief.Keys(), " "), note)
		}
		if got := len(store.List(brief, "history")); got == 0 || !store.Has(brief, "earlier_cursor") {
			t.Fatalf("the brief for the %s holds %d entries of the log of %v", stage, got, brief.Value("history_total"))
		}
	}
}

// The tool says which lists of a task it gives whole: the same ones the server knows.
func TestGetTaskNamesTheListsItGivesWhole(t *testing.T) {
	for _, tool := range Tools {
		tool := tool.(py.Dict)
		if tool.Value("name") != "get_task" {
			continue
		}
		properties := tool.Value("inputSchema").(py.Dict).Value("properties").(py.Dict)
		part, _ := properties.Value("part").(py.Dict)
		if part == nil || !py.Equal(part.Value("enum"), any(listOf(team.TaskParts))) {
			t.Fatalf("part of get_task: %s, the server gives %v", store.JSON(part), team.TaskParts)
		}
		for _, key := range []string{"limit", "cursor", "earlier_cursor"} {
			if !store.Has(properties, key) {
				t.Errorf("get_task does not take %s", key)
			}
		}
		for _, word := range append([]string{"_total", "note", "part", "next_cursor", "earlier_cursor"}, team.TaskParts...) {
			if !strings.Contains(py.Str(tool.Value("description")), word) {
				t.Errorf("the description of get_task does not say %s", word)
			}
		}
		return
	}
	t.Fatal("no tool get_task")
}

func listOf(words []string) []any {
	out := make([]any, len(words))
	for i, word := range words {
		out[i] = word
	}
	return out
}

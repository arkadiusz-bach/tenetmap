package server

// Tests of the owner's routes for the task model: the status a new board task starts in, canceling a task as a
// duplicate, and the project options under /api/project/meta, which only the owner's browser may change.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

// port only names the address requests are sent to; nothing listens on it.
const port = 8899

func newTestServer(t *testing.T) *Server {
	t.Helper()
	t.Setenv("MAP_STATE_DIR", t.TempDir())
	t.Setenv("MAP_DB", "")
	t.Setenv("TENETMAP_GITHUB", "off")
	s := New(t.TempDir(), port)
	t.Cleanup(store.Close)
	if err := s.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s
}

// post sends a JSON body as the owner's browser does, or with an agent's token when token is not empty.
func post(t *testing.T, s *Server, path, token string, body jsonval.Dict) (int, jsonval.Dict) {
	t.Helper()
	return postIn(t, s, "en", path, token, body)
}

// postIn is post from a browser that asks for the language lang.
func postIn(t *testing.T, s *Server, lang, path, token string, body jsonval.Dict) (int, jsonval.Dict) {
	t.Helper()
	r := httptest.NewRequest("POST", path, strings.NewReader(ojson.DumpsCompact(body)))
	r.Host = "127.0.0.1:8899"
	r.Header.Set("Origin", "http://127.0.0.1:8899")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept-Language", lang)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	value, err := ojson.LoadsPy(w.Body.Bytes())
	if err != nil {
		t.Fatalf("%s answered %d with %q", path, w.Code, w.Body.String())
	}
	return w.Code, value.(jsonval.Dict)
}

// get reads a path as the owner's browser does, or with an agent's token when token is not empty.
func get(t *testing.T, s *Server, path, token string) (int, jsonval.Dict) {
	t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	r.Host = "127.0.0.1:8899"
	r.Header.Set("Accept-Language", "en")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	value, err := ojson.LoadsPy(w.Body.Bytes())
	if err != nil {
		t.Fatalf("%s answered %d with %q", path, w.Code, w.Body.String())
	}
	return w.Code, value.(jsonval.Dict)
}

func agentToken(t *testing.T, s *Server) string {
	t.Helper()
	token, err := s.secret(Agents[0][0])
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(token)
}

func TestProjectOptionsAreTheOwnersAlone(t *testing.T) {
	s := newTestServer(t)
	body := jsonval.NewDict("project_id", "orders", "action", "options", "values",
		jsonval.NewDict("key", "SHOP", "triage", true))
	status, answer := post(t, s, "/api/project/meta", "", body)
	if status != http.StatusOK || ojson.DumpsCompact(answer) != `{"wip":{},"wip_per_owner":null,"key":"SHOP","triage":true}` {
		t.Fatalf("options: %d %s", status, ojson.DumpsCompact(answer))
	}
	token, err := s.secret(Agents[0][0])
	if err != nil {
		t.Fatal(err)
	}
	if status, answer := post(t, s, "/api/project/meta", strings.TrimSpace(token), body); status != http.StatusForbidden {
		t.Fatalf("an agent's token changed the options: %d %s", status, ojson.DumpsCompact(answer))
	}
	status, answer = post(t, s, "/api/project/meta", "", jsonval.NewDict("project_id", "orders", "action", "rename"))
	if status != http.StatusBadRequest || answer.Value("error") != "Unknown operation on a project." {
		t.Fatalf("unknown action: %d %s", status, ojson.DumpsCompact(answer))
	}
	status, answer = post(t, s, "/api/project/meta", "", jsonval.NewDict("project_id", "orders", "action", "options",
		"values", jsonval.NewDict("key", "shop")))
	if status != http.StatusBadRequest || !strings.Contains(jsonval.Str(answer.Value("error")), "capital letters") {
		t.Fatalf("a lower-case key: %d %s", status, ojson.DumpsCompact(answer))
	}
}

func TestTheBoardCreatesATaskInTheAskedStatusAndCancelsItAsADuplicate(t *testing.T) {
	s := newTestServer(t)
	status, created := post(t, s, "/api/task", "", jsonval.NewDict("project_id", "orders", "action", "create",
		"label", "Retry a declined card", "anchors", []any{"cart"}, "status", "backlog", "estimate", int64(5)))
	if status != http.StatusOK || created.Value("id") != "ORD-1" || created.Value("status") != "backlog" ||
		created.Value("estimate") != int64(5) {
		t.Fatalf("create: %d %s", status, ojson.DumpsCompact(created))
	}
	status, answer := post(t, s, "/api/task", "", jsonval.NewDict("project_id", "orders", "action", "create",
		"label", "Started at once", "anchors", []any{"cart"}, "status", "in_progress"))
	if status != http.StatusBadRequest || answer.Value("error") != "A new task starts in triage, backlog or todo." {
		t.Fatalf("create in progress: %d %s", status, ojson.DumpsCompact(answer))
	}
	status, canceled := post(t, s, "/api/task", "", jsonval.NewDict("project_id", "orders", "action", "move",
		"task_id", "ORD-1", "status", "canceled", "duplicate_of", "t-retry", "feedback", "Same as t-retry"))
	if status != http.StatusOK || canceled.Value("status") != "canceled" || canceled.Value("duplicate_of") != "t-retry" {
		t.Fatalf("cancel: %d %s", status, ojson.DumpsCompact(canceled))
	}
}

func TestTheOwnerPlansAProjectThroughItsMetaRoute(t *testing.T) {
	s := newTestServer(t)
	meta := func(pairs ...any) (int, jsonval.Dict) {
		t.Helper()
		return post(t, s, "/api/project/meta", "", jsonval.NewDict(append([]any{"project_id", "orders"}, pairs...)...))
	}
	status, cycle := meta("action", "cycle_save", "values", jsonval.NewDict("start", "2026-01-05", "end", "2026-01-18"))
	if status != http.StatusOK || cycle.Value("number") != int64(1) {
		t.Fatalf("cycle_save: %d %s", status, ojson.DumpsCompact(cycle))
	}
	status, overlap := meta("action", "cycle_save", "values", jsonval.NewDict("start", "2026-01-10", "end", "2026-01-20"))
	if status != http.StatusConflict || overlap.Value("error") != "This iteration overlaps iteration 1." {
		t.Fatalf("an overlapping cycle: %d %s", status, ojson.DumpsCompact(overlap))
	}
	status, milestone := meta("action", "milestone_save", "values", jsonval.NewDict("name", "Beta"))
	if status != http.StatusOK || milestone.Value("name") != "Beta" {
		t.Fatalf("milestone_save: %d %s", status, ojson.DumpsCompact(milestone))
	}
	status, about := meta("action", "about_save", "values", jsonval.NewDict("summary", "Orders", "status", "started"))
	if status != http.StatusOK || ojson.DumpsCompact(about) != `{"summary":"Orders","status":"started"}` {
		t.Fatalf("about_save: %d %s", status, ojson.DumpsCompact(about))
	}
	status, update := meta("action", "update_post", "values", jsonval.NewDict("health", "on_track", "text", "Fine."))
	if status != http.StatusOK || update.Value("author") != "Local reviewer" {
		t.Fatalf("update_post: %d %s", status, ojson.DumpsCompact(update))
	}
	status, view := meta("action", "view_save", "values", jsonval.NewDict("name", "Mine", "layout", "list"))
	if status != http.StatusOK || view.Value("layout") != "list" {
		t.Fatalf("view_save: %d %s", status, ojson.DumpsCompact(view))
	}
	for _, c := range []struct{ action, field, id string }{
		{"cycle_delete", "cycle_id", jsonval.Str(cycle.Value("id"))},
		{"milestone_delete", "milestone_id", jsonval.Str(milestone.Value("id"))},
		{"update_delete", "update_id", jsonval.Str(update.Value("id"))},
		{"view_delete", "view_id", jsonval.Str(view.Value("id"))},
	} {
		status, deleted := meta("action", c.action, c.field, c.id)
		if status != http.StatusOK || deleted.Value("deleted") != c.id {
			t.Fatalf("%s: %d %s", c.action, status, ojson.DumpsCompact(deleted))
		}
	}
	status, answer := post(t, s, "/api/project/meta", agentToken(t, s), jsonval.NewDict("project_id", "orders",
		"action", "about_save", "values", jsonval.NewDict("summary", "Taken over")))
	if status != http.StatusForbidden {
		t.Fatalf("an agent's token saved the about card: %d %s", status, ojson.DumpsCompact(answer))
	}
}

func TestTheOwnerCompletesAnIterationThroughTheMetaRoute(t *testing.T) {
	s := newTestServer(t)
	prev := team.Today
	t.Cleanup(func() { team.Today = prev })
	team.Today = func() string { return "2026-12-13" }
	meta := func(lang string, pairs ...any) (int, jsonval.Dict) {
		t.Helper()
		return postIn(t, s, lang, "/api/project/meta", "", jsonval.NewDict(append([]any{"project_id", "orders"}, pairs...)...))
	}
	var ids []any
	for _, days := range [][2]string{{"2026-11-30", "2026-12-13"}, {"2026-12-14", "2026-12-27"}, {"2026-12-28", "2027-01-10"}} {
		_, cycle := meta("en", "action", "cycle_save", "values", jsonval.NewDict("start", days[0], "end", days[1]))
		ids = append(ids, cycle.Value("id"))
	}
	for task, cycle := range map[string]any{"t-retry": ids[0], "t-auth": ids[0], "t-copy": ids[1]} {
		if status, answer := post(t, s, "/api/task", "", jsonval.NewDict("project_id", "orders", "action", "edit",
			"task_id", task, "values", jsonval.NewDict("cycle", cycle))); status != http.StatusOK {
			t.Fatalf("edit %s: %d %s", task, status, ojson.DumpsCompact(answer))
		}
	}
	// to: null leaves the tasks without an iteration, not in the next one; the summary speaks the language of the
	// request.
	status, answer := meta("pl", "action", "cycle_complete", "cycle_id", ids[0], "to", nil,
		"moves", jsonval.NewDict("t-auth", ids[1]))
	if status != http.StatusOK || ojson.DumpsCompact(answer.Value("moved")) != `["t-retry","t-auth"]` ||
		answer.Value("cycle").(jsonval.Dict).Value("closed").(jsonval.Dict).Value("by") != "Local reviewer" {
		t.Fatalf("cycle_complete: %d %s", status, ojson.DumpsCompact(answer))
	}
	if text := answer.Value("update").(jsonval.Dict).Value("text"); text !=
		"Iteracja 1 zakończona: zrobione 0, przeniesione 2 — 1 do iteracji 2, 1 bez iteracji." {
		t.Fatalf("the summary in Polish: %v", text)
	}
	status, answer = meta("en", "action", "cycle_complete", "cycle_id", ids[0])
	if status != http.StatusConflict || answer.Value("error") != "Iteration 1 is completed." {
		t.Fatalf("completed twice: %d %s", status, ojson.DumpsCompact(answer))
	}
	// Without to, the unfinished tasks go to the next iteration.
	team.Today = func() string { return "2026-12-27" }
	status, answer = meta("en", "action", "cycle_complete", "cycle_id", ids[1])
	if status != http.StatusOK || answer.Value("update").(jsonval.Dict).Value("text") !=
		"Iteration 2 completed: 0 done, 2 carried over to Iteration 3." {
		t.Fatalf("cycle_complete without to: %d %s", status, ojson.DumpsCompact(answer))
	}
	project, err := store.MapData(context.Background(), "orders")
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range store.Dicts(store.List(project, "tasks")) {
		want := map[string]any{"t-retry": nil, "t-auth": ids[2], "t-copy": ids[2]}
		if cycle, listed := want[jsonval.Str(task.Value("id"))]; listed && task.Value("cycle") != cycle {
			t.Errorf("%s is in %v, want %v", task.Value("id"), task.Value("cycle"), cycle)
		}
	}
	status, answer = post(t, s, "/api/project/meta", agentToken(t, s), jsonval.NewDict("project_id", "orders",
		"action", "cycle_complete", "cycle_id", ids[2]))
	if status != http.StatusForbidden {
		t.Fatalf("an agent's token completed an iteration: %d %s", status, ojson.DumpsCompact(answer))
	}
}

func TestTheWorkspaceListIsTheOwnersAlone(t *testing.T) {
	s := newTestServer(t)
	if status, answer := get(t, s, "/api/projects", agentToken(t, s)); status != http.StatusForbidden ||
		answer.Value("error") != "Only the owner sees the list of projects." {
		t.Fatalf("an agent's token read the projects: %d %s", status, ojson.DumpsCompact(answer))
	}
	status, list := get(t, s, "/api/projects", "")
	items := store.Dicts(store.List(list, "items"))
	if status != http.StatusOK || len(items) != 1 {
		t.Fatalf("projects: %d %s", status, ojson.DumpsCompact(list))
	}
	if got := ojson.DumpsCompact(items[0]); got != `{"id":"orders","name":"Order system","key":"ORD","revision":1,`+
		`"counts":{"todo":1,"in_progress":1,"blocked":1,"review":1,"done":1},"open":4,"waiting":1}` {
		t.Fatalf("the demo project: %s", got)
	}
}

func TestWorkAcrossProjectsIsTheOwnersAlone(t *testing.T) {
	s := newTestServer(t)
	if status, answer := get(t, s, "/api/work", agentToken(t, s)); status != http.StatusForbidden ||
		answer.Value("error") != "Only the owner sees the work across projects." {
		t.Fatalf("an agent's token read the work: %d %s", status, ojson.DumpsCompact(answer))
	}
	status, all := get(t, s, "/api/work", "")
	if status != http.StatusOK || len(store.List(all, "items")) != 5 {
		t.Fatalf("all work: %d %s", status, ojson.DumpsCompact(all))
	}
	first := store.Dicts(store.List(all, "items"))[0]
	if got := ojson.DumpsCompact(first.Value("project")); got != `{"id":"orders","name":"Order system","key":"ORD"}` {
		t.Fatalf("the project of an item: %s", got)
	}
	status, codex := get(t, s, "/api/work?assignee=Codex&open=1", "")
	if status != http.StatusOK || len(store.List(codex, "items")) != 1 {
		t.Fatalf("open work of Codex: %d %s", status, ojson.DumpsCompact(codex))
	}
	if _, mine := get(t, s, "/api/work?assignee=me", ""); len(store.List(mine, "items")) != 0 {
		t.Fatalf("the owner has no tasks in the demo: %s", ojson.DumpsCompact(mine))
	}
}

func TestOnlyTheOwnersBrowserClosesATaskWithAResult(t *testing.T) {
	s := newTestServer(t)
	body := jsonval.NewDict("project_id", "orders", "action", "close", "task_id", "t-retry", "result", "Done outside MCP.")
	if status, answer := post(t, s, "/api/task", agentToken(t, s), body); status != http.StatusForbidden {
		t.Fatalf("an agent's token closed a task: %d %s", status, ojson.DumpsCompact(answer))
	}
	status, answer := post(t, s, "/api/task", "", jsonval.NewDict("project_id", "orders", "action", "close",
		"task_id", "t-retry", "result", " "))
	if status != http.StatusBadRequest || answer.Value("error") != "Write the result the task closes with." {
		t.Fatalf("an empty result: %d %s", status, ojson.DumpsCompact(answer))
	}
	status, closed := post(t, s, "/api/task", "", body)
	if status != http.StatusOK || closed.Value("status") != "done" || closed.Value("result") != "Done outside MCP." ||
		closed.Value("closed_by_owner") != true {
		t.Fatalf("close: %d %s", status, ojson.DumpsCompact(closed))
	}
	status, again := post(t, s, "/api/task", "", body)
	if status != http.StatusConflict || again.Value("error") != "This task is already closed." {
		t.Fatalf("closing twice: %d %s", status, ojson.DumpsCompact(again))
	}
}

// Without logging in the local browser still decides on drafts and results as before TEN-89, and an agent's token
// still decides nothing there.
func TestTheLocalBrowserStillDecidesOnDraftsAndResults(t *testing.T) {
	s := newTestServer(t)
	token := agentToken(t, s)
	accept := jsonval.NewDict("project_id", "orders", "action", "review", "task_id", "t-copy", "decision", "accept")
	if status, answer := post(t, s, "/api/task", token, accept); status != http.StatusForbidden {
		t.Fatalf("an agent's token accepted a result: %d %s", status, ojson.DumpsCompact(answer))
	}
	status, accepted := post(t, s, "/api/task", "", accept)
	if status != http.StatusOK || accepted.Value("status") != "done" {
		t.Fatalf("the local browser accepts a result: %d %s", status, ojson.DumpsCompact(accepted))
	}
	data, err := store.MapData(context.Background(), "orders")
	if err != nil {
		t.Fatal(err)
	}
	status, draft := post(t, s, "/api/propose", "", jsonval.NewDict("project_id", "orders", "task_id", "t-retry",
		"base_revision", data.Value("revision"), "reason", "Rename the first step", "operations",
		[]any{jsonval.NewDict("op", "update", "kind", "node", "id", "order", "values", jsonval.NewDict("label", "A new order"))}))
	if status != http.StatusOK {
		t.Fatalf("the local browser writes a draft: %d %s", status, ojson.DumpsCompact(draft))
	}
	approve := jsonval.NewDict("id", draft.Value("id"), "version", draft.Value("version"), "action", "approve")
	if status, answer := post(t, s, "/api/decision", token, approve); status != http.StatusForbidden {
		t.Fatalf("an agent's token approved a draft: %d %s", status, ojson.DumpsCompact(answer))
	}
	if status, answer := post(t, s, "/api/decision", "", approve); status != http.StatusOK {
		t.Fatalf("the local browser approves a draft: %d %s", status, ojson.DumpsCompact(answer))
	}
}

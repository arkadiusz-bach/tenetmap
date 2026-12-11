package mcp

// Tests of the task model as an agent meets it through the tools: the schema, numbering by request ID, triage, the
// statuses only the owner sets, Canceled tasks in list_work and the relations get_task shows.

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

const owner = "Local reviewer"

func openDemo(t *testing.T) context.Context {
	t.Helper()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "x.sqlite3"))
	t.Cleanup(store.Close)
	return i18n.With(context.Background(), "en")
}

// tool calls one tool the way a client does, schema check included, and returns the text of the answer and whether
// it is an error.
func tool(t *testing.T, ctx context.Context, actor, name string, pairs ...any) (string, bool) {
	t.Helper()
	arguments := jsonval.NewDict("project_id", "orders")
	for i := 0; i < len(pairs); i += 2 {
		arguments.Set(pairs[i].(string), pairs[i+1])
	}
	_, body, err := Handle(ctx, jsonval.NewDict("jsonrpc", "2.0", "id", int64(1), "method", "tools/call",
		"params", jsonval.NewDict("name", name, "arguments", arguments)), actor, "http://127.0.0.1:9", "")
	if err != nil {
		t.Fatal(err)
	}
	result := body.Value("result").(jsonval.Dict)
	text := result.Value("content").([]any)[0].(jsonval.Dict).Value("text").(string)
	return text, jsonval.Truthy(result.Value("isError"))
}

// answer is the JSON answer of a tool that must succeed.
func answer(t *testing.T, ctx context.Context, actor, name string, pairs ...any) jsonval.Dict {
	t.Helper()
	text, failed := tool(t, ctx, actor, name, pairs...)
	if failed {
		t.Fatalf("%s failed: %s", name, text)
	}
	value, err := ojson.LoadsPy([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return value.(jsonval.Dict)
}

func refused(t *testing.T, ctx context.Context, actor, name, want string, pairs ...any) {
	t.Helper()
	text, failed := tool(t, ctx, actor, name, pairs...)
	if !failed || !strings.Contains(text, want) {
		t.Fatalf("%s: expected an error with %q, got %s", name, want, text)
	}
}

func setOptions(t *testing.T, ctx context.Context, pairs ...any) {
	t.Helper()
	if _, err := team.SetProjectOptions(ctx, "orders", owner, jsonval.NewDict(pairs...)); err != nil {
		t.Fatal(err)
	}
}

func TestTheSchemaGivesTheLimitsOfEstimateAndRelated(t *testing.T) {
	// An agent reads the limits in tools/list instead of learning them from a refused call.
	for name, properties := range map[string]jsonval.Dict{
		"create_task":         byName["create_task"].Value("inputSchema").(jsonval.Dict).Value("properties").(jsonval.Dict),
		"propose_task_change": byName["propose_task_change"].Value("inputSchema").(jsonval.Dict).Value("properties").(jsonval.Dict).Value("values").(jsonval.Dict).Value("properties").(jsonval.Dict),
	} {
		estimate, related := properties.Value("estimate").(jsonval.Dict), properties.Value("related").(jsonval.Dict)
		if estimate.Value("minimum") != int64(0) || estimate.Value("maximum") != int64(store.MaxEstimate) ||
			related.Value("maxItems") != int64(store.MaxTaskRelated) {
			t.Errorf("%s: estimate %s, related %s", name, ojson.DumpsCompact(estimate), ojson.DumpsCompact(related))
		}
	}
}

func TestCreateTaskNumbersATaskFromItsRequestID(t *testing.T) {
	ctx := openDemo(t)
	created := answer(t, ctx, "Codex", "create_task", "label", "Retry declined cards", "request_id", "retry-1",
		"anchors", []any{"cart"}, "estimate", int64(3))
	if created.Value("id") != "ORD-1" || created.Value("created_request_id") != "retry-1" ||
		created.Value("estimate") != int64(3) {
		t.Fatalf("created: %s", ojson.DumpsCompact(created))
	}
	again := answer(t, ctx, "Codex", "create_task", "label", "Retry declined cards", "request_id", "retry-1",
		"anchors", []any{"cart"}, "estimate", int64(3))
	if again.Value("id") != "ORD-1" {
		t.Fatalf("the same request made another task: %s", ojson.DumpsCompact(again))
	}
	refused(t, ctx, "Codex", "create_task", "This request ID was used for another task.", "label", "Other",
		"request_id", "retry-1", "anchors", []any{"cart"})
	// A request ID belongs to the agent that sent it, so another agent's request with the same ID is a new task.
	other := answer(t, ctx, "Claude", "create_task", "label", "Other", "request_id", "retry-1", "anchors",
		[]any{"cart"})
	if other.Value("id") != "ORD-2" {
		t.Fatalf("another agent's request: %s", ojson.DumpsCompact(other))
	}
	refused(t, ctx, "Codex", "create_task", "Give task_id, or request_id", "label", "No ID", "anchors",
		[]any{"cart"})
	refused(t, ctx, "Codex", "create_task", "arguments.estimate: too small", "label", "Bad estimate",
		"request_id", "retry-2", "anchors", []any{"cart"}, "estimate", int64(-1))
	refused(t, ctx, "Codex", "create_task", "arguments.status: choose one of triage, backlog, todo",
		"label", "Started", "request_id", "retry-3", "anchors", []any{"cart"}, "status", "in_progress")
}

func TestAnAgentCannotBypassTriage(t *testing.T) {
	ctx := openDemo(t)
	setOptions(t, ctx, "triage", true)
	asked := answer(t, ctx, "Codex", "create_task", "label", "Ready now", "request_id", "r1", "anchors",
		[]any{"cart"}, "status", "todo")
	if asked.Value("status") != "triage" {
		t.Fatalf("an agent's new task skipped triage: %s", asked.Value("status"))
	}
	refused(t, ctx, "Codex", "claim_task", "The task is not available to claim.", "task_id", asked.Value("id"))
	refused(t, ctx, "Codex", "update_task", "arguments.status: choose one of todo, in_progress, blocked",
		"task_id", asked.Value("id"), "status", "backlog")
	if err := team.RegisterBuiltin(ctx, "planner", "Planner", "secret-token-of-the-planner", true); err != nil {
		t.Fatal(err)
	}
	planned := answer(t, ctx, "Planner", "create_task", "label", "Planned by the panel", "request_id", "r2",
		"anchors", []any{"cart"})
	if planned.Value("status") != "todo" {
		t.Fatalf("the panel planner's task went to triage: %s", planned.Value("status"))
	}
	// A parent nobody is assigned to does not let a subtask past triage; the agent's own task in progress does.
	unassigned := answer(t, ctx, "Codex", "create_task", "label", "Part of the plan", "request_id", "r3",
		"parent", planned.Value("id"))
	if unassigned.Value("status") != "triage" {
		t.Fatalf("a subtask of an unassigned task skipped triage: %s", unassigned.Value("status"))
	}
	own := answer(t, ctx, "Codex", "create_task", "label", "Part of my work", "request_id", "r4", "parent", "t-auth")
	if own.Value("status") != "todo" {
		t.Fatalf("a subtask of the agent's own task in progress went to triage: %s", own.Value("status"))
	}
	other := answer(t, ctx, "Claude", "create_task", "label", "Part of Codex's work", "request_id", "r5",
		"parent", "t-auth")
	if other.Value("status") != "triage" {
		t.Fatalf("a subtask of another agent's task skipped triage: %s", other.Value("status"))
	}
}

func TestFreeTasksNeedNoAnchors(t *testing.T) {
	ctx := openDemo(t)
	refused(t, ctx, "Codex", "create_task", "Pin the task", "label", "Write the release notes",
		"request_id", "notes")
	setOptions(t, ctx, "free_tasks", true)
	created := answer(t, ctx, "Codex", "create_task", "label", "Write the release notes", "request_id", "notes")
	if got := ojson.DumpsCompact(created.Value("anchors")); got != "[]" {
		t.Fatalf("a free task keeps an empty anchors list, got %s", got)
	}
	claimed := answer(t, ctx, "Codex", "claim_task", "task_id", created.Value("id"))
	if claimed.Value("status") != "in_progress" {
		t.Fatalf("claimed: %s", ojson.DumpsCompact(claimed))
	}
}

func TestListWorkShowsCanceledTasksOnlyWhenAsked(t *testing.T) {
	ctx := openDemo(t)
	if _, err := team.MoveTask(ctx, "orders", "t-retry", owner, "canceled", nil, "Not needed", nil, nil); err != nil {
		t.Fatal(err)
	}
	ids := func(items any) string {
		var out []string
		list, _ := items.([]any)
		for _, item := range store.Dicts(list) {
			out = append(out, jsonval.Str(item.Value("id")))
		}
		return strings.Join(out, ",")
	}
	text, failed := tool(t, ctx, "Codex", "list_work")
	if failed {
		t.Fatal(text)
	}
	all, _ := ojson.LoadsPy([]byte(text))
	if got := ids(all); strings.Contains(got, "t-retry") {
		t.Fatalf("list_work without a status listed a canceled task: %s", got)
	}
	text, _ = tool(t, ctx, "Codex", "list_work", "status", "canceled")
	canceled, _ := ojson.LoadsPy([]byte(text))
	if got := ids(canceled); got != "t-retry" {
		t.Fatalf("list_work with status canceled: %s", got)
	}
}

func TestGetTaskShowsRelations(t *testing.T) {
	ctx := openDemo(t)
	result := answer(t, ctx, "Codex", "get_task", "task_id", "t-auth")
	if got := ojson.DumpsCompact(result.Value("relations")); got != `{"blocks":[{"id":"t-ship","label":"Check the handover to fulfillment","status":"blocked"}]}` {
		t.Fatalf("relations of t-auth: %s", got)
	}
	if _, has := answer(t, ctx, "Codex", "get_task", "task_id", "t-cart").Get("relations"); has {
		t.Fatal("a task without relations got the key")
	}
}

func TestListWorkTakesACycleAndAMilestone(t *testing.T) {
	ctx := openDemo(t)
	today := time.Now()
	cycle, err := team.SaveCycle(ctx, "orders", owner, jsonval.NewDict("start", today.AddDate(0, 0, -3).Format("2006-01-02"),
		"end", today.AddDate(0, 0, 3).Format("2006-01-02")))
	if err != nil {
		t.Fatal(err)
	}
	milestone, err := team.SaveMilestone(ctx, "orders", owner, jsonval.NewDict("name", "Beta"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := team.EditTask(ctx, "orders", "t-auth", owner, jsonval.NewDict("cycle", cycle.Value("id"),
		"milestone", milestone.Value("id")), nil); err != nil {
		t.Fatal(err)
	}
	for _, filter := range [][]any{{"cycle", "current"}, {"cycle", cycle.Value("id")}, {"milestone", milestone.Value("id")}} {
		text, failed := tool(t, ctx, "Codex", "list_work", filter...)
		if failed || !strings.Contains(text, `"id": "t-auth"`) || strings.Contains(text, `"id": "t-retry"`) {
			t.Fatalf("list_work with %v: %s", filter, text)
		}
	}
	refused(t, ctx, "Codex", "list_work", "Milestone ms-00000000 not found.", "milestone", "ms-00000000")
}

// An iteration completed on its last day still holds its finished tasks, but it is no longer the current one.
func TestListWorkNeverTakesACompletedIterationAsTheCurrentOne(t *testing.T) {
	ctx := openDemo(t)
	today := time.Now()
	cycle, err := team.SaveCycle(ctx, "orders", owner, jsonval.NewDict("start", today.AddDate(0, 0, -3).Format("2006-01-02"),
		"end", today.Format("2006-01-02")))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"t-auth", "t-cart"} {
		if _, err := team.EditTask(ctx, "orders", id, owner, jsonval.NewDict("cycle", cycle.Value("id")), nil); err != nil {
			t.Fatal(err)
		}
	}
	if text, _ := tool(t, ctx, "Codex", "list_work", "cycle", "current"); !strings.Contains(text, `"id": "t-auth"`) {
		t.Fatalf("before the close: %s", text)
	}
	if _, err := team.CompleteCycle(ctx, "orders", owner, jsonval.NewDict("cycle_id", cycle.Value("id"))); err != nil {
		t.Fatal(err)
	}
	if text, failed := tool(t, ctx, "Codex", "list_work", "cycle", "current"); failed || text != "[]" {
		t.Fatalf("a completed iteration is current: %s", text)
	}
	text, _ := tool(t, ctx, "Codex", "list_work", "cycle", cycle.Value("id"))
	if !strings.Contains(text, `"id": "t-cart"`) || strings.Contains(text, `"id": "t-auth"`) {
		t.Fatalf("the completed iteration by its id: %s", text)
	}
}

// An agent proposes the iteration of a task like any other field; the owner's acceptance moves the task.
func TestAnAgentProposesAnIteration(t *testing.T) {
	fields := byName["propose_task_change"].Value("inputSchema").(jsonval.Dict).Value("properties").(jsonval.Dict).
		Value("values").(jsonval.Dict).Value("properties").(jsonval.Dict)
	if got := ojson.DumpsCompact(fields.Value("cycle")); got != `{"type":["string","null"],`+
		`"description":"The iteration (cycle id) or null for none."}` {
		t.Fatalf("the schema of cycle: %s", got)
	}
	ctx := openDemo(t)
	fixToday(t, "2026-12-13")
	second := planned(team.SaveCycle(ctx, "orders", owner, jsonval.NewDict("start", "2026-11-30", "end", "2026-12-13")))(t)
	third := planned(team.SaveCycle(ctx, "orders", owner, jsonval.NewDict("start", "2026-12-14", "end", "2026-12-27")))(t)
	proposal := answer(t, ctx, "Codex", "propose_task_change", "task_id", "t-retry",
		"values", jsonval.NewDict("cycle", third.Value("id")), "reason", "It waits for the new payment provider.")
	if got := ojson.DumpsCompact(proposal.Value("changes")); got != `{"cycle":[null,"`+jsonval.Str(third.Value("id"))+`"]}` {
		t.Fatalf("the proposal: %s", got)
	}
	planned(team.DecideTaskChange(ctx, "orders", "t-retry", proposal.Value("id"), owner, true, nil))(t)
	data, err := store.MapData(ctx, "orders")
	if err != nil {
		t.Fatal(err)
	}
	if got := store.Item(store.Index(store.List(data, "tasks")), "t-retry").Value("cycle"); got != third.Value("id") {
		t.Fatalf("the accepted proposal left t-retry in %v", got)
	}
	// null proposes taking the task out of its iteration.
	out := answer(t, ctx, "Codex", "propose_task_change", "task_id", "t-retry", "values", jsonval.NewDict("cycle", nil))
	if got := ojson.DumpsCompact(out.Value("changes")); got != `{"cycle":["`+jsonval.Str(third.Value("id"))+`",null]}` {
		t.Fatalf("the proposal to take it out: %s", got)
	}
	// A completed iteration takes no more tasks, and an unknown one is no iteration.
	planned(team.CompleteCycle(ctx, "orders", owner, jsonval.NewDict("cycle_id", second.Value("id"))))(t)
	refused(t, ctx, "Codex", "propose_task_change", "Iteration 1 is completed.", "task_id", "t-auth",
		"values", jsonval.NewDict("cycle", second.Value("id")))
	refused(t, ctx, "Codex", "propose_task_change", "Iteration cy-00000000 not found.", "task_id", "t-auth",
		"values", jsonval.NewDict("cycle", "cy-00000000"))
}

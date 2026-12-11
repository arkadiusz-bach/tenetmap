package store

// Tests of the task model: the statuses besides To do, the project options in body.board, the IDs the app gives new
// tasks and the fields estimate and related, as agents meet them in this package.

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

func openDemo(t *testing.T) context.Context {
	t.Helper()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "x.sqlite3"))
	t.Cleanup(Close)
	return i18n.With(context.Background(), "en")
}

// changeProject edits the stored document of the demo project directly, as an owner's earlier actions would have.
func changeProject(t *testing.T, ctx context.Context, fn func(data jsonval.Dict)) {
	t.Helper()
	err := Transaction(ctx, true, func(tx *Tx) error {
		data, err := Project(tx, "orders")
		if err != nil {
			return err
		}
		fn(data)
		return Save(tx, data)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func setOptions(t *testing.T, ctx context.Context, pairs ...any) {
	t.Helper()
	changeProject(t, ctx, func(data jsonval.Dict) {
		board := jsonval.NewDict("wip", ojson.NewObject(), "wip_per_owner", nil)
		for i := 0; i+1 < len(pairs); i += 2 {
			board.Set(pairs[i].(string), pairs[i+1])
		}
		data.Set("board", board)
	})
}

func setStatus(t *testing.T, ctx context.Context, taskID, status string) {
	t.Helper()
	changeProject(t, ctx, func(data jsonval.Dict) {
		Item(Index(List(data, "tasks")), taskID).Set("status", status)
	})
}

func storedTask(t *testing.T, ctx context.Context, taskID string) jsonval.Dict {
	t.Helper()
	data, err := MapData(ctx, "orders")
	if err != nil {
		t.Fatal(err)
	}
	task := Item(Index(List(data, "tasks")), taskID)
	if task == nil {
		t.Fatalf("task %s not found", taskID)
	}
	return task
}

func wantError(t *testing.T, err error, kind apperr.Kind, text string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected the error %q", text)
	}
	if !apperr.Is(err, kind) || !strings.Contains(err.Error(), text) {
		t.Fatalf("expected %q, got %v", text, err)
	}
}

func must[T any](value T, err error) func(t *testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
}

func TestTaskStatusOrderListsEveryStatusOnce(t *testing.T) {
	want := []string{"triage", "backlog", "todo", "in_progress", "blocked", "review", "done", "canceled"}
	if strings.Join(TaskStatusOrder, ",") != strings.Join(want, ",") {
		t.Fatalf("TaskStatusOrder is %v", TaskStatusOrder)
	}
	if len(TaskStates) != len(want) {
		t.Fatalf("TaskStates has %d statuses", len(TaskStates))
	}
	for _, s := range want {
		if !TaskStates[s] {
			t.Fatalf("%s is not in TaskStates", s)
		}
		if TaskClosed(s) != (s == "done" || s == "canceled") {
			t.Fatalf("TaskClosed(%s) is %v", s, TaskClosed(s))
		}
	}
	if TaskClosed(nil) {
		t.Fatal("a task without a status is not closed")
	}
}

func TestTaskKeyComesFromTheBoardOrTheProjectID(t *testing.T) {
	for id, want := range map[string]string{"orders": "ORD", "a1": "A1", "x-y.z": "XYZ", "1abc": "T", "_-": "T", "ab": "AB"} {
		if got := TaskKey(jsonval.NewDict("id", id)); got != want {
			t.Errorf("TaskKey of %q is %q, want %q", id, got, want)
		}
	}
	data := jsonval.NewDict("id", "orders", "board", jsonval.NewDict("wip", ojson.NewObject(), "wip_per_owner", nil, "key", "SHOP"))
	if got := TaskKey(data); got != "SHOP" {
		t.Fatalf("TaskKey with a key on the board is %q", got)
	}
}

func TestNumberTaskSeedsTheCounterOnlyFromOldBoardIDs(t *testing.T) {
	// The old board gave T-<n>; agents choose any ID, and gh-4521 or fix-20261206 must not push the numbers into the
	// thousands. The counter starts from the highest T-<n> in the tasks, the trash or the history.
	data := jsonval.NewDict("id", "orders",
		"tasks", []any{jsonval.NewDict("id", "gh-4521"), jsonval.NewDict("id", "fix-20261206"), jsonval.NewDict("id", "t-retry")},
		"trash", []any{jsonval.NewDict("id", "T-7")},
		"history", []any{jsonval.NewDict("event", "task_created", "task_id", "pr-1234")})
	if got := NumberTask(data); got != "ORD-8" {
		t.Fatalf("after T-7 in the trash the next ID is %q", got)
	}
	if got := ojson.DumpsCompact(data.Value("board")); got != `{"last_number":8}` {
		t.Fatalf("the board keeps the number it gave: %s", got)
	}
	if got := NumberTask(data); got != "ORD-9" {
		t.Fatalf("the counter goes on, got %q", got)
	}
	if got := ojson.DumpsCompact(BoardSettings(data)); got != `{"wip":{},"wip_per_owner":null}` {
		t.Fatalf("the board settings leave the counter out: %s", got)
	}
	empty := jsonval.NewDict("id", "orders", "tasks", []any{jsonval.NewDict("id", "gh-4521")},
		"history", []any{jsonval.NewDict("event", "task_created", "task_id", "T-x")})
	if got := NumberTask(empty); got != "ORD-1" {
		t.Fatalf("without an old board ID the count starts at 1, got %q", got)
	}
}

func TestNumberTaskSkipsTakenIDsWithoutCountingFromThem(t *testing.T) {
	// An agent took ORD-3, and a map element has ORD-5; the interface names new nodes n-<8 hex digits>, which are
	// sometimes all digits. The app skips a taken ID and never counts from one.
	data := jsonval.NewDict("id", "orders", "tasks", []any{jsonval.NewDict("id", "ORD-3")},
		"nodes", []any{jsonval.NewDict("id", "n-12345678"), jsonval.NewDict("id", "ORD-5")},
		"edges", []any{jsonval.NewDict("id", "e-87654321")})
	var got []string
	for range 4 {
		id := NumberTask(data)
		data.Set("tasks", append(List(data, "tasks"), jsonval.NewDict("id", id)))
		got = append(got, id)
	}
	if strings.Join(got, ",") != "ORD-1,ORD-2,ORD-4,ORD-6" {
		t.Fatalf("the app gave %v", got)
	}
	if n := Get(data.Value("board").(jsonval.Dict), "last_number"); n != int64(6) {
		t.Fatalf("the counter is %v", n)
	}
}

func TestNumberTaskGoesOnFromTheCounterWhateverTheKey(t *testing.T) {
	data := jsonval.NewDict("id", "orders", "board", jsonval.NewDict("wip", ojson.NewObject(), "wip_per_owner", nil, "key", "SHOP",
		"last_number", int64(8)), "tasks", []any{jsonval.NewDict("id", "T-20")})
	if got := NumberTask(data); got != "SHOP-9" {
		t.Fatalf("a set counter is never seeded again, got %q", got)
	}
}

func TestAnIDAnAgentChoosesNeverMovesTheCount(t *testing.T) {
	ctx := openDemo(t)
	must(CreateTask(ctx, "orders", "gh-4521", "Mirror the issue", "Codex", NewTask{Anchors: []any{"payment"}}))(t)
	must(CreateTask(ctx, "orders", "ORD-3", "Take a number", "Codex", NewTask{Anchors: []any{"payment"}}))(t)
	data := must(MapData(ctx, "orders"))(t)
	if board := Get(data, "board"); board != nil {
		t.Fatalf("a task with its own ID wrote the board: %s", ojson.DumpsCompact(board))
	}
	var got []string
	for _, request := range []string{"r-1", "r-2", "r-3"} {
		task := must(CreateTask(ctx, "orders", nil, "Numbered "+request, "Codex",
			NewTask{Anchors: []any{"payment"}, RequestID: request}))(t)
		got = append(got, Str(task, "id"))
	}
	if strings.Join(got, ",") != "ORD-1,ORD-2,ORD-4" {
		t.Fatalf("after gh-4521 and ORD-3 the app gave %v", got)
	}
}

func TestBoardSettingsOfAnOldDocumentAreUnchanged(t *testing.T) {
	got := BoardSettings(jsonval.NewDict("id", "orders"))
	if ojson.DumpsCompact(got) != `{"wip":{},"wip_per_owner":null}` {
		t.Fatalf("board settings without a board: %s", ojson.DumpsCompact(got))
	}
	data := jsonval.NewDict("board", jsonval.NewDict("wip", jsonval.NewDict("todo", int64(3)), "wip_per_owner", int64(2),
		"triage", true, "key", "SHOP", "free_tasks", true))
	if got := ojson.DumpsCompact(BoardSettings(data)); got !=
		`{"wip":{"todo":3},"wip_per_owner":2,"key":"SHOP","free_tasks":true,"triage":true}` {
		t.Fatalf("board settings with options: %s", got)
	}
}

func TestCreateTaskWithoutIDNumbersItFromTheRequest(t *testing.T) {
	ctx := openDemo(t)
	_, err := CreateTask(ctx, "orders", nil, "Retry later", "Codex", NewTask{Anchors: []any{"payment"}})
	wantError(t, err, apperr.Invalid, "Give task_id, or request_id")

	first := must(CreateTask(ctx, "orders", nil, "Retry later", "Codex",
		NewTask{Anchors: []any{"payment"}, RequestID: "req-1"}))(t)
	if first.Value("id") != "ORD-1" || first.Value("created_request_id") != "req-1" {
		t.Fatalf("a numbered task: %s", ojson.DumpsCompact(first))
	}
	again := must(CreateTask(ctx, "orders", nil, "Retry later", "Codex",
		NewTask{Anchors: []any{"payment"}, RequestID: "req-1"}))(t)
	if again.Value("id") != "ORD-1" {
		t.Fatalf("a repeated request made %s", again.Value("id"))
	}
	_, err = CreateTask(ctx, "orders", nil, "Something else", "Codex", NewTask{Anchors: []any{"payment"}, RequestID: "req-1"})
	wantError(t, err, apperr.Conflict, "This request ID was used for another task.")

	other := must(CreateTask(ctx, "orders", nil, "Retry later", "Claude",
		NewTask{Anchors: []any{"payment"}, RequestID: "req-1"}))(t)
	if other.Value("id") != "ORD-2" {
		t.Fatalf("another author's request made %s", other.Value("id"))
	}
	named := must(CreateTask(ctx, "orders", "t-named", "Named", "Codex",
		NewTask{Anchors: []any{"payment"}, RequestID: "req-2"}))(t)
	if named.Value("id") != "t-named" || Has(named, "created_request_id") {
		t.Fatalf("with task_id nothing changes: %s", ojson.DumpsCompact(named))
	}
	data := must(MapData(ctx, "orders"))(t)
	if n := len(List(data, "tasks")); n != 8 {
		t.Fatalf("%d tasks after three new ones", n)
	}
}

func TestCreateTaskStartsInTheAskedStatusOrInTriage(t *testing.T) {
	ctx := openDemo(t)
	task := must(CreateTask(ctx, "orders", "t-later", "Later", "Codex", NewTask{Anchors: []any{"payment"}, Status: "backlog"}))(t)
	if task.Value("status") != "backlog" {
		t.Fatalf("status %v", task.Value("status"))
	}
	for _, status := range []any{"in_progress", "canceled", "done", int64(1)} {
		_, err := CreateTask(ctx, "orders", "t-bad", "Bad", "Codex", NewTask{Anchors: []any{"payment"}, Status: status})
		wantError(t, err, apperr.Invalid, "A new task starts in triage, backlog or todo.")
	}

	setOptions(t, ctx, "triage", true)
	asked := must(CreateTask(ctx, "orders", "t-asked", "Asked", "Codex", NewTask{Anchors: []any{"payment"}, Status: "todo"}))(t)
	if asked.Value("status") != "triage" {
		t.Fatalf("with triage on a new task waits in triage, not %v", asked.Value("status"))
	}
	planned := must(CreateTask(ctx, "orders", "t-plan", "Plan", "Panel", NewTask{Anchors: []any{"payment"},
		Status: "backlog", Internal: true}))(t)
	if planned.Value("status") != "backlog" {
		t.Fatalf("the built-in planner skips triage, status %v", planned.Value("status"))
	}
}

func TestOnlyASubtaskOfTheCreatorsOwnOpenWorkSkipsTriage(t *testing.T) {
	ctx := openDemo(t)
	setOptions(t, ctx, "triage", true)
	// The demo's t-auth is in progress and t-ship blocked, assigned to Codex and Marek; t-copy waits in review with
	// Claude; t-retry is in todo without an assignee.
	changeProject(t, ctx, func(data jsonval.Dict) {
		tasks := Index(List(data, "tasks"))
		Item(tasks, "t-cart").Set("owner", "Codex") // done
		Item(tasks, "t-retry").Set("status", "triage").Set("owner", "Codex")
	})
	cases := []struct {
		parent, author, asked, want, why string
	}{
		{"t-retry", "Codex", "", "triage", "a parent that waits in triage itself"},
		{"t-cart", "Codex", "", "triage", "a parent that is done"},
		{"t-auth", "Claude", "", "triage", "another agent's task in progress"},
		{"t-auth", "Codex", "", "todo", "the creator's own task in progress"},
		{"t-auth", "Codex", "backlog", "backlog", "the creator's own task in progress, with a status asked for"},
		{"t-ship", "Marek", "", "todo", "the creator's own blocked task"},
		{"t-copy", "Claude", "", "todo", "the creator's own task in review"},
	}
	for i, c := range cases {
		var status any
		if c.asked != "" {
			status = c.asked
		}
		sub := must(CreateTask(ctx, "orders", "sub-"+strconv.Itoa(i), "Part", c.author,
			NewTask{Parent: c.parent, Status: status}))(t)
		if sub.Value("status") != c.want {
			t.Fatalf("a subtask under %s: status %v, want %s", c.why, sub.Value("status"), c.want)
		}
	}
	changeProject(t, ctx, func(data jsonval.Dict) {
		Item(Index(List(data, "tasks")), "t-retry").Set("status", "todo").Set("owner", nil)
	})
	sub := must(CreateTask(ctx, "orders", "sub-nobody", "Part", "Codex", NewTask{Parent: "t-retry"}))(t)
	if sub.Value("status") != "triage" {
		t.Fatalf("a subtask under a task nobody is assigned to skipped triage: %v", sub.Value("status"))
	}
	planned := must(CreateTask(ctx, "orders", "sub-planner", "Part", "Panel", NewTask{Parent: "t-retry", Internal: true}))(t)
	if planned.Value("status") != "todo" {
		t.Fatalf("the built-in planner skips triage, status %v", planned.Value("status"))
	}
}

func TestCreateTaskChecksEstimateAndRelated(t *testing.T) {
	ctx := openDemo(t)
	task := must(CreateTask(ctx, "orders", "t-est", "Estimated", "Codex", NewTask{Anchors: []any{"payment"},
		Estimate: int64(5), Related: []any{"t-retry", "t-auth"}}))(t)
	if task.Value("estimate") != int64(5) || ojson.DumpsCompact(task.Value("related")) != `["t-retry","t-auth"]` {
		t.Fatalf("estimate and related: %s", ojson.DumpsCompact(task))
	}
	zero := must(CreateTask(ctx, "orders", "t-zero", "Zero", "Codex", NewTask{Anchors: []any{"payment"}, Estimate: int64(0)}))(t)
	if v, ok := zero.Get("estimate"); !ok || v != int64(0) {
		t.Fatalf("an estimate of 0 is kept: %s", ojson.DumpsCompact(zero))
	}
	for _, estimate := range []any{int64(-1), int64(101), 2.5, "3", true} {
		_, err := CreateTask(ctx, "orders", "t-bad", "Bad", "Codex", NewTask{Anchors: []any{"payment"}, Estimate: estimate})
		wantError(t, err, apperr.Invalid, "The estimate is a whole number from 0 to 100.")
	}
	many := []any{}
	for i := range 21 {
		many = append(many, "t-"+string(rune('a'+i)))
	}
	cases := []struct {
		related any
		message string
	}{
		{[]any{"t-bad"}, "A task cannot be related to itself."},
		{[]any{"t-nope"}, "These related tasks do not exist: t-nope."},
		{[]any{"t-retry", "t-retry"}, "Repeated IDs."},
		{many, "A task relates to at most 20 other tasks."},
		{"t-retry", "A task relates to at most 20 other tasks."},
	}
	for _, c := range cases {
		_, err := CreateTask(ctx, "orders", "t-bad", "Bad", "Codex", NewTask{Anchors: []any{"payment"}, Related: c.related})
		wantError(t, err, apperr.Invalid, c.message)
	}
}

func TestFreeTasksLetAnAgentCreateATaskWithoutAnchors(t *testing.T) {
	ctx := openDemo(t)
	_, err := CreateTask(ctx, "orders", "t-free", "Free", "Codex", NewTask{})
	wantError(t, err, apperr.Invalid, "Pin the task to at least one System element (anchors: the ID of a node or an "+
		"arrow). A task without a System element cannot be created.")

	setOptions(t, ctx, "free_tasks", true)
	task := must(CreateTask(ctx, "orders", "t-free", "Free", "Codex", NewTask{}))(t)
	if ojson.DumpsCompact(task.Value("anchors")) != "[]" {
		t.Fatalf("a free task keeps an empty list of anchors: %s", ojson.DumpsCompact(task))
	}
	_, err = CreateTask(ctx, "orders", "t-lost", "Lost", "Codex", NewTask{Anchors: []any{"nowhere"}})
	wantError(t, err, apperr.Invalid, "These elements are not in the project: nowhere.")

	claimed := must(ClaimTask(ctx, "orders", "t-free", "Codex"))(t)
	if claimed.Value("status") != "in_progress" {
		t.Fatalf("claiming a free task: %s", ojson.DumpsCompact(claimed))
	}
	done := must(RecordResult(ctx, "orders", "t-free", "Codex", "Done.", "r-1", nil, nil))(t)
	if done.Value("status") != "review" {
		t.Fatalf("submitting a free task: %s", ojson.DumpsCompact(done))
	}
}

func TestListWorkLeavesCanceledTasksOutUnlessAsked(t *testing.T) {
	ctx := openDemo(t)
	setStatus(t, ctx, "t-ship", "canceled")
	setStatus(t, ctx, "t-cart", "backlog")
	ids := func(items []any) string {
		var out []string
		for _, task := range Dicts(items) {
			out = append(out, Str(task, "id"))
		}
		return strings.Join(out, ",")
	}
	if got := ids(must(ListWork(ctx, "orders", nil, nil))(t)); got != "t-retry,t-auth,t-copy,t-cart" {
		t.Fatalf("list_work without a status: %s", got)
	}
	if got := ids(must(ListWork(ctx, "orders", "canceled", nil))(t)); got != "t-ship" {
		t.Fatalf("list_work of canceled tasks: %s", got)
	}
	if got := ids(must(ListWork(ctx, "orders", "backlog", nil))(t)); got != "t-cart" {
		t.Fatalf("list_work of the backlog: %s", got)
	}
}

func TestListWorkFiltersByCycleAndMilestone(t *testing.T) {
	ctx := openDemo(t)
	today := time.Now()
	day := func(offset int) string { return today.AddDate(0, 0, offset).Format("2006-01-02") }
	changeProject(t, ctx, func(data jsonval.Dict) {
		data.Set("cycles", []any{
			jsonval.NewDict("id", "cy-past0001", "number", int64(1), "start", day(-20), "end", day(-6)),
			jsonval.NewDict("id", "cy-now00002", "number", int64(2), "start", day(-5), "end", day(5)),
		})
		data.Set("milestones", []any{jsonval.NewDict("id", "ms-beta0001", "name", "Beta")})
		tasks := Index(List(data, "tasks"))
		Item(tasks, "t-retry").Set("cycle", "cy-past0001")
		Item(tasks, "t-auth").Set("cycle", "cy-now00002").Set("milestone", "ms-beta0001")
		Item(tasks, "t-ship").Set("cycle", "cy-now00002")
	})
	ids := func(items []any) string {
		var out []string
		for _, task := range Dicts(items) {
			out = append(out, Str(task, "id"))
		}
		return strings.Join(out, ",")
	}
	for _, c := range []struct {
		filter WorkFilter
		want   string
	}{
		{WorkFilter{Cycle: "current"}, "t-auth,t-ship"},
		{WorkFilter{Cycle: "cy-past0001"}, "t-retry"},
		{WorkFilter{Milestone: "ms-beta0001"}, "t-auth"},
		{WorkFilter{Cycle: "current", Status: "blocked"}, "t-ship"},
	} {
		if got := ids(must(FilterWork(ctx, "orders", c.filter))(t)); got != c.want {
			t.Fatalf("list_work with %+v: %s, want %s", c.filter, got, c.want)
		}
	}
	_, err := FilterWork(ctx, "orders", WorkFilter{Cycle: "cy-missing1"})
	wantError(t, err, apperr.Invalid, "Iteration cy-missing1 not found.")
	_, err = FilterWork(ctx, "orders", WorkFilter{Milestone: "ms-missing1"})
	wantError(t, err, apperr.Invalid, "Milestone ms-missing1 not found.")
	changeProject(t, ctx, func(data jsonval.Dict) { data.Delete("cycles") })
	if got := must(FilterWork(ctx, "orders", WorkFilter{Cycle: "current"}))(t); len(got) != 0 {
		t.Fatalf("without a current cycle list_work lists %s", ids(got))
	}
}

func TestAnAgentCannotTakeOrMoveTasksTheOwnerHasNotPlanned(t *testing.T) {
	ctx := openDemo(t)
	for _, status := range []string{"triage", "backlog", "canceled"} {
		changeProject(t, ctx, func(data jsonval.Dict) {
			task := Item(Index(List(data, "tasks")), "t-retry")
			task.Set("status", status)
			task.Set("owner", nil)
		})
		_, err := ClaimTask(ctx, "orders", "t-retry", "Codex")
		wantError(t, err, apperr.Conflict, "The task is not available to claim.")

		changeProject(t, ctx, func(data jsonval.Dict) { Item(Index(List(data, "tasks")), "t-retry").Set("owner", "Codex") })
		for _, target := range []any{"todo", "in_progress", "blocked", nil} {
			_, err := UpdateTask(ctx, "orders", "t-retry", "Codex", target, "On it.")
			if status == "canceled" {
				wantError(t, err, apperr.Conflict, "The task was canceled.")
			} else {
				wantError(t, err, apperr.Conflict, "The owner has not planned this task for work yet.")
			}
		}
		if got := storedTask(t, ctx, "t-retry").Value("status"); got != status {
			t.Fatalf("the task moved from %s to %v", status, got)
		}
	}
	for _, status := range []string{"triage", "backlog", "canceled"} {
		_, err := UpdateTask(ctx, "orders", "t-auth", "Codex", status, nil)
		wantError(t, err, apperr.Forbidden, "Only the owner moves a task to triage, backlog or canceled.")
	}
}

// A result for a task the owner canceled, moved back to triage or backlog, or already accepted says why, as a status
// change of the task does: claiming it again is no way out for the agent.
func TestRecordResultSaysWhyATaskTakesNoResult(t *testing.T) {
	ctx := openDemo(t)
	for status, want := range map[string]string{
		"canceled": "The task was canceled.",
		"triage":   "The owner has not planned this task for work yet.",
		"backlog":  "The owner has not planned this task for work yet.",
		"done":     "A person has already accepted the result of this task.",
		"todo":     "Claim the task before you submit a result.",
	} {
		changeProject(t, ctx, func(data jsonval.Dict) {
			Item(Index(List(data, "tasks")), "t-retry").Set("status", status).Set("owner", "Codex")
		})
		_, err := RecordResult(ctx, "orders", "t-retry", "Codex", "Done.", "r-"+status, nil, nil)
		wantError(t, err, apperr.Conflict, want)
		if got := storedTask(t, ctx, "t-retry").Value("status"); got != status {
			t.Fatalf("a refused result moved the task from %s to %v", status, got)
		}
	}
}

func TestPrerequisitesCountACanceledTaskAsFinished(t *testing.T) {
	ctx := openDemo(t)
	must(CreateTask(ctx, "orders", "t-next", "Next", "Codex", NewTask{Anchors: []any{"payment"}, Depends: []any{"t-retry"}}))(t)
	_, err := ClaimTask(ctx, "orders", "t-next", "Codex")
	wantError(t, err, apperr.Conflict, "Finish these tasks first: t-retry.")
	setStatus(t, ctx, "t-retry", "canceled")
	if got := must(ClaimTask(ctx, "orders", "t-next", "Codex"))(t); got.Value("status") != "in_progress" {
		t.Fatalf("claim after the prerequisite was canceled: %s", ojson.DumpsCompact(got))
	}
}

func TestMapChangesLeaveClosedAndFreeTasksWithoutAnchors(t *testing.T) {
	ctx := openDemo(t)
	document := func(status string, free bool) jsonval.Dict {
		data := jsonval.NewDict("id", "orders", "nodes", []any{
			jsonval.NewDict("id", "a", "label", "A", "type", "action", "x", int64(0), "y", int64(0)),
			jsonval.NewDict("id", "b", "label", "B", "type", "action", "x", int64(0), "y", int64(0))},
			"edges", []any{}, "tasks", []any{jsonval.NewDict("id", "t1", "label", "T", "status", status, "anchors", []any{"a"})})
		if free {
			data.Set("board", jsonval.NewDict("wip", ojson.NewObject(), "wip_per_owner", nil, "free_tasks", true))
		}
		return data
	}
	remove := []any{jsonval.NewDict("kind", "node", "id", "a", "op", "remove")}
	_, err := Apply(ctx, document("todo", false), remove)
	wantError(t, err, apperr.Invalid, "Tasks t1 would lose their System element.")
	for _, data := range []jsonval.Dict{document("canceled", false), document("done", false), document("todo", true)} {
		if _, err := Apply(ctx, data, remove); err != nil {
			t.Fatalf("status %v: %v", Item(Index(List(data, "tasks")), "t1").Value("status"), err)
		}
	}
}

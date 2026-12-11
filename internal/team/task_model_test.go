package team

// Tests of the owner's side of the task model: project options, the IDs the board gives, moves into and out of
// Canceled, the fields estimate and related, and tasks without a place on the map.

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

const me = "Local reviewer"

func openDemo(t *testing.T) context.Context {
	t.Helper()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "x.sqlite3"))
	t.Cleanup(store.Close)
	return i18n.With(context.Background(), "en")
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

func wantError(t *testing.T, err error, kind apperr.Kind, text string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected the error %q", text)
	}
	if !apperr.Is(err, kind) || !strings.Contains(err.Error(), text) {
		t.Fatalf("expected %q, got %v", text, err)
	}
}

func document(t *testing.T, ctx context.Context) jsonval.Dict {
	t.Helper()
	return must(store.MapData(ctx, "orders"))(t)
}

func task(t *testing.T, ctx context.Context, id string) jsonval.Dict {
	t.Helper()
	found := store.Item(store.Index(store.List(document(t, ctx), "tasks")), id)
	if found == nil {
		t.Fatalf("task %s not found", id)
	}
	return found
}

func lastEvent(t *testing.T, ctx context.Context) jsonval.Dict {
	t.Helper()
	history := store.Dicts(store.List(document(t, ctx), "history"))
	return history[len(history)-1]
}

func values(pairs ...any) jsonval.Dict { return jsonval.NewDict(pairs...) }

func move(ctx context.Context, taskID, status string, duplicateOf any, feedback string) (jsonval.Dict, error) {
	return MoveTask(ctx, "orders", taskID, me, status, nil, feedback, duplicateOf, nil)
}

func TestSetProjectOptionsKeepsOnlyWhatIsSet(t *testing.T) {
	ctx := openDemo(t)
	settings := must(SetProjectOptions(ctx, "orders", me, values("key", "SHOP", "free_tasks", true, "triage", true)))(t)
	if got := ojson.DumpsCompact(settings); got != `{"wip":{},"wip_per_owner":null,"key":"SHOP","free_tasks":true,"triage":true}` {
		t.Fatalf("settings: %s", got)
	}
	limits := must(SetBoard(ctx, "orders", me, jsonval.NewDict("todo", int64(4)), int64(2)))(t)
	if got := ojson.DumpsCompact(limits); got != `{"wip":{"todo":4},"wip_per_owner":2,"key":"SHOP","free_tasks":true,"triage":true}` {
		t.Fatalf("saving the limits dropped the options: %s", got)
	}
	settings = must(SetProjectOptions(ctx, "orders", me, values("triage", false, "key", nil)))(t)
	if got := ojson.DumpsCompact(settings); got != `{"wip":{"todo":4},"wip_per_owner":2,"free_tasks":true}` {
		t.Fatalf("false and null remove an option: %s", got)
	}
	if got := ojson.DumpsCompact(document(t, ctx).Value("board")); got != `{"wip":{"todo":4},"wip_per_owner":2,"free_tasks":true}` {
		t.Fatalf("stored board: %s", got)
	}
	settings = must(SetProjectOptions(ctx, "orders", me, values("stale_hours", int64(48))))(t)
	if got := ojson.DumpsCompact(settings); got != `{"wip":{"todo":4},"wip_per_owner":2,"free_tasks":true,"stale_hours":48}` {
		t.Fatalf("stale_hours is kept as a number of hours: %s", got)
	}
	settings = must(SetProjectOptions(ctx, "orders", me, values("stale_hours", nil)))(t)
	if got := ojson.DumpsCompact(settings); got != `{"wip":{"todo":4},"wip_per_owner":2,"free_tasks":true}` {
		t.Fatalf("null removes stale_hours, so the default applies again: %s", got)
	}
	for _, bad := range []struct {
		values  jsonval.Dict
		message string
	}{
		{values("key", "shop"), "A project key has 1 to 7 capital letters or digits and starts with a letter."},
		{values("key", "ABCDEFGH"), "A project key has 1 to 7 capital letters or digits and starts with a letter."},
		{values("key", "1AB"), "A project key has 1 to 7 capital letters or digits and starts with a letter."},
		{values("free_tasks", "yes"), "The option free_tasks is true or false."},
		{values("triage", int64(1)), "The option triage is true or false."},
		{values("stale_hours", int64(0)), "The option stale_hours is a whole number of hours from 1 to 8760."},
		{values("stale_hours", int64(8761)), "The option stale_hours is a whole number of hours from 1 to 8760."},
		{values("stale_hours", "24"), "The option stale_hours is a whole number of hours from 1 to 8760."},
		{values("stale_hours", true), "The option stale_hours is a whole number of hours from 1 to 8760."},
		{values("wip", int64(3)), "The project options are key, free_tasks, triage, keep_iterations_open and stale_hours."},
		{nil, "The project options are key, free_tasks, triage, keep_iterations_open and stale_hours."},
	} {
		_, err := SetProjectOptions(ctx, "orders", me, bad.values)
		wantError(t, err, apperr.Invalid, bad.message)
	}
}

func TestSetBoardOnAnOldDocumentWritesOnlyTheLimits(t *testing.T) {
	ctx := openDemo(t)
	must(SetBoard(ctx, "orders", me, jsonval.NewDict("review", int64(3)), nil))(t)
	if got := ojson.DumpsCompact(document(t, ctx).Value("board")); got != `{"wip":{"review":3},"wip_per_owner":null}` {
		t.Fatalf("stored board: %s", got)
	}
	for _, status := range store.TaskStatusOrder {
		must(SetBoard(ctx, "orders", me, jsonval.NewDict(status, int64(3)), nil))(t)
	}
}

func TestBoardNumbersTasksWithTheProjectKeyAndNeverReusesAnID(t *testing.T) {
	ctx := openDemo(t)
	add := func(label string) string {
		t.Helper()
		return jsonval.Str(must(AddTask(ctx, "orders", me, label, []any{"payment"}, nil, nil))(t).Value("id"))
	}
	must(store.CreateTask(ctx, "orders", "T-7", "Made by an agent", "Codex", store.NewTask{Anchors: []any{"payment"}}))(t)
	if id := add("First"); id != "ORD-8" {
		t.Fatalf("after T-7 the board gave %s", id)
	}
	must(SetProjectOptions(ctx, "orders", me, values("key", "SHOP")))(t)
	if id := add("Second"); id != "SHOP-9" {
		t.Fatalf("a new key continues the count, got %s", id)
	}
	must(DeleteTask(ctx, "orders", "SHOP-9", me, nil))(t)
	must(DeleteTask(ctx, "orders", "ORD-8", me, nil))(t)
	if id := add("Third"); id != "SHOP-10" {
		t.Fatalf("the trash keeps SHOP-9 taken, got %s", id)
	}
	must(SetProjectOptions(ctx, "orders", me, values("key", "ORD")))(t)
	if id := add("Fourth"); id != "ORD-11" {
		t.Fatalf("going back to an old key never reuses ORD-8, got %s", id)
	}
	// Once the trash forgets a task, the history still names it.
	changeDocument(t, ctx, func(data jsonval.Dict) { data.Set("trash", []any{}) })
	if id := add("Fifth"); id != "ORD-12" {
		t.Fatalf("the history keeps the IDs taken, got %s", id)
	}
}

func TestTheBoardNumbersFromItsCounterNotFromAgentIDs(t *testing.T) {
	ctx := openDemo(t)
	add := func(label string) string {
		t.Helper()
		return jsonval.Str(must(AddTask(ctx, "orders", me, label, []any{"payment"}, nil, nil))(t).Value("id"))
	}
	must(store.CreateTask(ctx, "orders", "gh-4521", "Mirror the issue", "Codex", store.NewTask{Anchors: []any{"payment"}}))(t)
	if id := add("First"); id != "ORD-1" {
		t.Fatalf("after an agent's gh-4521 the board gave %s", id)
	}
	if id := add("Second"); id != "ORD-2" {
		t.Fatalf("the second board task is %s", id)
	}
	// Deleting the newest numbered task never gives its number out again, even once nothing else names it.
	must(DeleteTask(ctx, "orders", "ORD-2", me, nil))(t)
	changeDocument(t, ctx, func(data jsonval.Dict) {
		data.Set("trash", []any{})
		data.Set("history", []any{})
	})
	if id := add("Third"); id != "ORD-3" {
		t.Fatalf("after deleting ORD-2 the board gave %s", id)
	}
}

func TestTheBoardKeepsItsCounterThroughLimitsAndOptions(t *testing.T) {
	ctx := openDemo(t)
	must(AddTask(ctx, "orders", me, "First", []any{"payment"}, nil, nil))(t)
	settings := must(SetBoard(ctx, "orders", me, jsonval.NewDict("todo", int64(4)), nil))(t)
	if store.Has(settings, "last_number") {
		t.Fatalf("the settings show the counter: %s", ojson.DumpsCompact(settings))
	}
	must(SetProjectOptions(ctx, "orders", me, values("key", "SHOP")))(t)
	if got := ojson.DumpsCompact(document(t, ctx).Value("board")); got !=
		`{"wip":{"todo":4},"wip_per_owner":null,"key":"SHOP","last_number":1}` {
		t.Fatalf("stored board: %s", got)
	}
	if id := jsonval.Str(must(AddTask(ctx, "orders", me, "Second", []any{"payment"}, nil, nil))(t).Value("id")); id != "SHOP-2" {
		t.Fatalf("the key changed and the count goes on, got %s", id)
	}
}

func changeDocument(t *testing.T, ctx context.Context, fn func(data jsonval.Dict)) {
	t.Helper()
	err := write(ctx, "orders", func(tx *store.Tx, data jsonval.Dict) error {
		fn(data)
		return store.Save(tx, data)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAddTaskStartsInTheChosenStatus(t *testing.T) {
	ctx := openDemo(t)
	must(SetProjectOptions(ctx, "orders", me, values("triage", true)))(t)
	plain := must(AddTask(ctx, "orders", me, "Plain", []any{"payment"}, nil, nil))(t)
	if plain.Value("status") != "todo" {
		t.Fatalf("the owner's task skips triage: %v", plain.Value("status"))
	}
	later := must(AddTask(ctx, "orders", me, "Later", []any{"payment"}, nil, values("status", "backlog", "estimate", int64(3))))(t)
	if later.Value("status") != "backlog" || later.Value("estimate") != int64(3) {
		t.Fatalf("a task for later: %s", ojson.DumpsCompact(later))
	}
	_, err := AddTask(ctx, "orders", me, "Bad", []any{"payment"}, nil, values("status", "in_progress"))
	wantError(t, err, apperr.Invalid, "A new task starts in triage, backlog or todo.")
}

func TestMoveIntoCanceledAndBack(t *testing.T) {
	ctx := openDemo(t)
	canceled := must(move(ctx, "t-retry", "canceled", "t-auth", "Already handled by the authorization."))(t)
	if canceled.Value("status") != "canceled" || canceled.Value("canceled_by") != me || !jsonval.Truthy(canceled.Value("canceled_at")) ||
		canceled.Value("duplicate_of") != "t-auth" {
		t.Fatalf("a canceled task: %s", ojson.DumpsCompact(canceled))
	}
	event := lastEvent(t, ctx)
	event.Delete("time")
	if got := ojson.DumpsCompact(event); got != `{"event":"task_canceled","actor":"Local reviewer","revision":1,`+
		`"task_id":"t-retry","label":"Handle a payment retry","before":"todo","duplicate_of":"t-auth",`+
		`"reason":"Already handled by the authorization."}` {
		t.Fatalf("event: %s", got)
	}
	for target, message := range map[string]string{
		"review": "Only the assignee submits a result for review.",
		"done":   "A person closes a task by accepting its result in To review, or with a result of their own in the task window.",
	} {
		_, err := move(ctx, "t-retry", target, nil, "")
		wantError(t, err, apperr.Conflict, message)
	}
	reopened := must(move(ctx, "t-retry", "backlog", nil, ""))(t)
	for _, field := range []string{"canceled_by", "canceled_at", "duplicate_of"} {
		if store.Has(reopened, field) {
			t.Fatalf("reopening kept %s: %s", field, ojson.DumpsCompact(reopened))
		}
	}
	if e := lastEvent(t, ctx); e.Value("event") != "task_reopened" || e.Value("before") != "canceled" || e.Value("after") != "backlog" {
		t.Fatalf("event: %s", ojson.DumpsCompact(e))
	}
	plain := must(move(ctx, "t-retry", "canceled", nil, ""))(t)
	if store.Has(plain, "duplicate_of") {
		t.Fatalf("a cancel without a duplicate: %s", ojson.DumpsCompact(plain))
	}
	if e := lastEvent(t, ctx); store.Has(e, "duplicate_of") || store.Has(e, "reason") {
		t.Fatalf("event: %s", ojson.DumpsCompact(e))
	}
	_, err := move(ctx, "t-copy", "canceled", nil, "")
	wantError(t, err, apperr.Conflict, "A result waits for review: accept it or ask for changes.")
	_, err = move(ctx, "t-cart", "canceled", nil, "")
	wantError(t, err, apperr.Conflict, "A task that is done cannot be canceled. Reopen it first.")
	_, err = move(ctx, "t-ship", "canceled", "t-ship", "")
	wantError(t, err, apperr.Invalid, "A task cannot be a duplicate of itself.")
	_, err = move(ctx, "t-ship", "canceled", "t-gone", "")
	wantError(t, err, apperr.Invalid, "The task it duplicates does not exist: t-gone.")
	_, err = move(ctx, "t-ship", "todo", "t-auth", "")
	wantError(t, err, apperr.Invalid, "Only a task moved to Canceled is marked as a duplicate.")
}

func TestACanceledTaskReopensIntoInProgressOnlyAfterTheUsualChecks(t *testing.T) {
	ctx := openDemo(t)
	must(move(ctx, "t-retry", "canceled", nil, ""))(t)
	_, err := move(ctx, "t-retry", "in_progress", nil, "")
	wantError(t, err, apperr.Conflict, "Assign the task to someone before it moves to In progress.")
	// t-ship (Marek's) depends on t-auth, which is still in progress.
	must(move(ctx, "t-ship", "canceled", nil, ""))(t)
	_, err = move(ctx, "t-ship", "in_progress", nil, "")
	wantError(t, err, apperr.Conflict, "Finish these tasks first: t-auth.")
	if status := task(t, ctx, "t-ship").Value("status"); status != "canceled" {
		t.Fatalf("a refused move changed the status to %v", status)
	}
	must(move(ctx, "t-auth", "canceled", nil, ""))(t)
	reopened := must(move(ctx, "t-ship", "in_progress", nil, ""))(t)
	if reopened.Value("status") != "in_progress" || store.Has(reopened, "canceled_at") {
		t.Fatalf("reopened after its prerequisite was canceled: %s", ojson.DumpsCompact(reopened))
	}
}

func TestOwnerMovesFreelyAmongTriageBacklogTodoAndBlocked(t *testing.T) {
	ctx := openDemo(t)
	for _, status := range []string{"triage", "backlog", "blocked", "todo", "backlog", "triage", "todo"} {
		got := must(move(ctx, "t-retry", status, nil, ""))(t)
		if got.Value("status") != status {
			t.Fatalf("moved to %s, got %v", status, got.Value("status"))
		}
	}
	_, err := move(ctx, "t-retry", "in_progress", nil, "")
	wantError(t, err, apperr.Conflict, "Assign the task to someone before it moves to In progress.")
	reopened := must(move(ctx, "t-cart", "backlog", nil, ""))(t)
	if reopened.Value("status") != "backlog" || store.Has(reopened, "accepted_by") {
		t.Fatalf("reopening a done task: %s", ojson.DumpsCompact(reopened))
	}
}

func TestCancelingATaskUnblocksItsDependentsAndReopeningBlocksThem(t *testing.T) {
	ctx := openDemo(t)
	for _, id := range []string{"t-a", "t-b"} {
		must(store.CreateTask(ctx, "orders", id, "Depends on the retry", "Codex",
			store.NewTask{Anchors: []any{"payment"}, Depends: []any{"t-retry"}}))(t)
	}
	_, err := store.ClaimTask(ctx, "orders", "t-a", "Codex")
	wantError(t, err, apperr.Conflict, "Finish these tasks first: t-retry.")
	must(move(ctx, "t-retry", "canceled", nil, "Not needed."))(t)
	must(store.ClaimTask(ctx, "orders", "t-a", "Codex"))(t)
	must(move(ctx, "t-retry", "todo", nil, ""))(t)
	_, err = store.ClaimTask(ctx, "orders", "t-b", "Codex")
	wantError(t, err, apperr.Conflict, "Finish these tasks first: t-retry.")
	_, err = store.RecordResult(ctx, "orders", "t-a", "Codex", "Done.", "r-1", nil, nil)
	wantError(t, err, apperr.Conflict, "Finish these tasks first: t-retry.")
}

func TestEstimateAndRelatedAreEditedLikeOtherFields(t *testing.T) {
	ctx := openDemo(t)
	edited := must(EditTask(ctx, "orders", "t-retry", me, values("estimate", int64(3), "related", []any{"t-auth"}), nil))(t)
	if edited.Value("estimate") != int64(3) || ojson.DumpsCompact(edited.Value("related")) != `["t-auth"]` {
		t.Fatalf("edited: %s", ojson.DumpsCompact(edited))
	}
	if got := ojson.DumpsCompact(lastEvent(t, ctx).Value("before_after")); got != `{"estimate":[null,3],"related":[null,["t-auth"]]}` {
		t.Fatalf("before_after: %s", got)
	}
	cleared := must(EditTask(ctx, "orders", "t-retry", me, values("estimate", nil, "related", []any{}), nil))(t)
	if store.Has(cleared, "estimate") || store.Has(cleared, "related") {
		t.Fatalf("cleared: %s", ojson.DumpsCompact(cleared))
	}
	_, err := EditTask(ctx, "orders", "t-retry", me, values("related", []any{"t-retry"}), nil)
	wantError(t, err, apperr.Invalid, "A task cannot be related to itself.")
	_, err = EditTask(ctx, "orders", "t-retry", me, values("related", []any{"t-gone"}), nil)
	wantError(t, err, apperr.Invalid, "These related tasks do not exist: t-gone.")
	_, err = EditTask(ctx, "orders", "t-retry", me, values("estimate", int64(101)), nil)
	wantError(t, err, apperr.Invalid, "The estimate is a whole number from 0 to 100.")
	_, err = EditTask(ctx, "orders", "t-retry", me, values("duplicate_of", "t-auth"), nil)
	wantError(t, err, apperr.Invalid, "Fields not allowed for task.")

	proposal := must(ProposeTaskChange(ctx, "orders", "t-retry", "Codex", values("estimate", int64(8), "related", []any{"t-copy"}),
		"Bigger than it looks."))(t)
	accepted := must(DecideTaskChange(ctx, "orders", "t-retry", proposal.Value("id"), me, true, ""))(t)
	if accepted.Value("estimate") != int64(8) || ojson.DumpsCompact(accepted.Value("related")) != `["t-copy"]` {
		t.Fatalf("accepted proposal: %s", ojson.DumpsCompact(accepted))
	}
}

func TestDeletingATaskLeavesNoRelationPointingAtIt(t *testing.T) {
	ctx := openDemo(t)
	must(store.CreateTask(ctx, "orders", "t-old", "Old", "Codex", store.NewTask{Anchors: []any{"payment"}}))(t)
	must(EditTask(ctx, "orders", "t-retry", me, values("related", []any{"t-old", "t-auth"}), nil))(t)
	must(move(ctx, "t-ship", "canceled", "t-old", ""))(t)
	must(DeleteTask(ctx, "orders", "t-old", me, nil))(t)
	if got := ojson.DumpsCompact(task(t, ctx, "t-retry").Value("related")); got != `["t-auth"]` {
		t.Fatalf("related after the delete: %s", got)
	}
	if store.Has(task(t, ctx, "t-ship"), "duplicate_of") {
		t.Fatalf("duplicate_of after the delete: %s", ojson.DumpsCompact(task(t, ctx, "t-ship")))
	}
	must(EditTask(ctx, "orders", "t-cart", me, values("related", []any{"t-retry"}), nil))(t)
	must(DeleteTask(ctx, "orders", "t-retry", me, nil))(t)
	if store.Has(task(t, ctx, "t-cart"), "related") {
		t.Fatalf("an empty related list stays out: %s", ojson.DumpsCompact(task(t, ctx, "t-cart")))
	}
}

func TestGetTaskShowsRelationsOnlyWhenThereAreSome(t *testing.T) {
	ctx := openDemo(t)
	if detail := must(GetTask(ctx, "orders", "t-retry"))(t); store.Has(detail, "relations") {
		t.Fatalf("a task without relations: %s", ojson.DumpsCompact(detail.Value("relations")))
	}
	must(store.CreateTask(ctx, "orders", "t-next", "Next", "Codex", store.NewTask{Anchors: []any{"payment"}, Depends: []any{"t-retry"}}))(t)
	must(EditTask(ctx, "orders", "t-retry", me, values("related", []any{"t-auth"}), nil))(t)
	must(EditTask(ctx, "orders", "t-copy", me, values("related", []any{"t-retry", "t-auth"}), nil))(t)
	must(EditTask(ctx, "orders", "t-auth", me, values("related", []any{"t-retry"}), nil))(t)
	must(move(ctx, "t-ship", "canceled", "t-retry", ""))(t)
	relations := must(GetTask(ctx, "orders", "t-retry"))(t).Value("relations")
	want := `{"blocks":[{"id":"t-next","label":"Next","status":"todo"}],` +
		`"related":[{"id":"t-auth","label":"Check the authorization result","status":"in_progress"},` +
		`{"id":"t-copy","label":"Prepare the refusal message","status":"review"}],` +
		`"duplicated_by":[{"id":"t-ship","label":"Check the handover to fulfillment","status":"canceled"}]}`
	if got := ojson.DumpsCompact(relations); got != want {
		t.Fatalf("relations:\n%s\nwant\n%s", got, want)
	}
	if got := ojson.DumpsCompact(must(GetTask(ctx, "orders", "t-next"))(t).Value("relations")); got != `null` {
		t.Fatalf("a task that only depends on another: %s", got)
	}
}

func TestAFreeTaskGoesThroughTheWholeLifecycle(t *testing.T) {
	ctx := openDemo(t)
	_, err := AddTask(ctx, "orders", me, "Free", []any{}, nil, nil)
	wantError(t, err, apperr.Invalid, "Pin the task to at least one System element.")
	if err.Error() != "Pin the task to at least one System element." {
		t.Fatalf("the old error changed: %v", err)
	}
	_, err = EditTask(ctx, "orders", "t-retry", me, values("anchors", []any{}), nil)
	wantError(t, err, apperr.Invalid, "Pin the task to at least one System element.")

	must(SetProjectOptions(ctx, "orders", me, values("free_tasks", true)))(t)
	free := must(AddTask(ctx, "orders", me, "Free", nil, nil, nil))(t)
	id := free.Value("id")
	if ojson.DumpsCompact(free.Value("anchors")) != "[]" {
		t.Fatalf("a free task: %s", ojson.DumpsCompact(free))
	}
	_, err = AddTask(ctx, "orders", me, "Lost", []any{"nowhere"}, nil, nil)
	wantError(t, err, apperr.Invalid, "These elements are not in the project: nowhere.")
	must(EditTask(ctx, "orders", "t-retry", me, values("anchors", []any{}), nil))(t)

	must(store.ClaimTask(ctx, "orders", id, "Codex"))(t)
	must(store.RecordResult(ctx, "orders", id, "Codex", "Done.", "r-1", nil, nil))(t)
	if brief := must(GetTask(ctx, "orders", id))(t); ojson.DumpsCompact(brief.Value("anchors")) != "[]" {
		t.Fatalf("get_task of a free task: %s", ojson.DumpsCompact(brief))
	}
	accepted := must(ReviewTask(ctx, "orders", id, me, "accept", "", nil))(t)
	if accepted.Value("status") != "done" {
		t.Fatalf("accepting a free task: %s", ojson.DumpsCompact(accepted))
	}
	must(DeleteTask(ctx, "orders", id, me, nil))(t)
	if restored := must(RestoreTask(ctx, "orders", id, me))(t); restored.Value("status") != "done" {
		t.Fatalf("restoring a free task: %s", ojson.DumpsCompact(restored))
	}
}

func TestIsInternalTellsThePanelPlannerFromOtherMembers(t *testing.T) {
	ctx := openDemo(t)
	if err := RegisterBuiltin(ctx, "planner", "Planner", "secret-token-of-the-planner", true); err != nil {
		t.Fatal(err)
	}
	if err := RegisterBuiltin(ctx, "codex-cli", "Codex CLI", "secret-token-of-codex", false); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"Planner": true, "Codex CLI": false, "Nobody": false} {
		if got := must(IsInternal(ctx, name))(t); got != want {
			t.Fatalf("IsInternal(%s) is %v", name, got)
		}
	}
}

func TestTheOwnerClosesAnOpenTaskInAnyStateWithAResultOfTheirOwn(t *testing.T) {
	ctx := openDemo(t)
	closed := must(CloseTask(ctx, "orders", "t-retry", me, "  Done outside MCP: commit abc123.  ", nil))(t)
	if closed.Value("status") != "done" || closed.Value("result") != "Done outside MCP: commit abc123." ||
		closed.Value("accepted_by") != me || !jsonval.Truthy(closed.Value("accepted_at")) || closed.Value("closed_by_owner") != true {
		t.Fatalf("a task without an assignee closed by the owner: %s", ojson.DumpsCompact(closed))
	}
	event := lastEvent(t, ctx)
	event.Delete("time")
	if got := ojson.DumpsCompact(event); got != `{"event":"task_accepted","actor":"Local reviewer","revision":1,`+
		`"task_id":"t-retry","label":"Handle a payment retry","before":"todo","after":"done",`+
		`"result":"Done outside MCP: commit abc123.","closed_by_owner":true}` {
		t.Fatalf("event: %s", got)
	}
	// The task of an agent that no longer runs, and one blocked by a prerequisite, close the same way.
	for _, id := range []string{"t-auth", "t-ship"} {
		task := must(CloseTask(ctx, "orders", id, me, "Closed by hand.", nil))(t)
		if task.Value("status") != "done" || task.Value("result") != "Closed by hand." {
			t.Fatalf("%s: %s", id, ojson.DumpsCompact(task))
		}
	}
	// A result waiting for review is replaced by the owner's.
	copied := must(CloseTask(ctx, "orders", "t-copy", me, "My own result.", nil))(t)
	if copied.Value("status") != "done" || copied.Value("result") != "My own result." {
		t.Fatalf("t-copy: %s", ojson.DumpsCompact(copied))
	}
	// A closed task stays closed; reopening forgets that the owner closed it.
	_, err := CloseTask(ctx, "orders", "t-cart", me, "Again.", nil)
	wantError(t, err, apperr.Conflict, "This task is already closed.")
	reopened := must(move(ctx, "t-retry", "todo", nil, ""))(t)
	if store.Has(reopened, "closed_by_owner") || store.Has(reopened, "accepted_by") {
		t.Fatalf("reopened: %s", ojson.DumpsCompact(reopened))
	}
}

func TestClosingATaskNeedsAResultAndTheCurrentVersion(t *testing.T) {
	ctx := openDemo(t)
	for _, result := range []any{nil, "", "   "} {
		_, err := CloseTask(ctx, "orders", "t-retry", me, result, nil)
		wantError(t, err, apperr.Invalid, "Write the result the task closes with.")
	}
	_, err := CloseTask(ctx, "orders", "t-retry", me, "Done.", "2000-01-01T00:00:00.000+00:00")
	wantError(t, err, apperr.Conflict, changedElsewhere)
	if task(t, ctx, "t-retry").Value("status") != "todo" {
		t.Fatal("a refused close changed the task")
	}
}

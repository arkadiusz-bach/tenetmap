package inbox

// A task in triage waits for the owner's decision, so the owner's inbox lists it until the owner accepts it (to do or
// backlog) or cancels it.

import (
	"context"
	"path/filepath"
	"testing"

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

func must[T any](value T, err error) func(t *testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
}

// triageTask is a task an agent files in a project with triage on.
func triageTask(t *testing.T, ctx context.Context, label, request string) string {
	t.Helper()
	task := must(store.CreateTask(ctx, "orders", nil, label, "Codex",
		store.NewTask{Anchors: []any{"payment"}, RequestID: request}))(t)
	if task.Value("status") != "triage" {
		t.Fatalf("the task did not wait in triage: %s", ojson.DumpsCompact(task))
	}
	return jsonval.Str(task.Value("id"))
}

func triageItems(t *testing.T, waiting jsonval.Dict) []jsonval.Dict {
	t.Helper()
	var found []jsonval.Dict
	for _, item := range store.Dicts(store.List(waiting, "items")) {
		if item.Value("kind") == "triage" {
			found = append(found, item)
		}
	}
	return found
}

func count(waiting jsonval.Dict, field string) int64 {
	if field == "total" {
		return waiting.Value("total").(int64)
	}
	n, _ := waiting.Value("counts").(jsonval.Dict).Value(field).(int64)
	return n
}

func TestATriageTaskWaitsForTheOwner(t *testing.T) {
	ctx := openDemo(t)
	before := must(Waiting(ctx, owner))(t)
	if len(triageItems(t, before)) != 0 {
		t.Fatal("the demo has no task in triage")
	}
	must(team.SetProjectOptions(ctx, "orders", owner, jsonval.NewDict("triage", true)))(t)
	id := triageTask(t, ctx, "Mirror the issue", "r-1")
	var created, updated any
	data := must(store.MapData(ctx, "orders"))(t)
	for _, event := range store.Dicts(store.List(data, "history")) {
		if event.Value("event") == "task_created" && event.Value("task_id") == id {
			created = event.Value("time")
		}
	}
	updated = store.Item(store.Index(store.List(data, "tasks")), id).Value("updated_at")
	if updated == nil {
		t.Fatal("the task has no updated_at")
	}
	after := must(Waiting(ctx, owner))(t)
	items := triageItems(t, after)
	if len(items) != 1 {
		t.Fatalf("triage items: %s", ojson.DumpsCompact(after.Value("items")))
	}
	// The item carries the task's version, which Accept and Decline in the inbox send back (expected_updated_at).
	want := `{"project_id":"orders","project_name":"Order system","kind":"triage","id":"ORD-1","task_id":"ORD-1",` +
		`"label":"Mirror the issue","actor":"Codex","at":` + ojson.DumpsCompact(created) +
		`,"updated_at":` + ojson.DumpsCompact(updated) + `}`
	if got := ojson.DumpsCompact(items[0]); got != want {
		t.Fatalf("the triage item:\n%s\nwant\n%s", got, want)
	}
	if count(after, "total") != count(before, "total")+1 || count(after, "orders") != count(before, "orders")+1 {
		t.Fatalf("counts before %s, after %s", ojson.DumpsCompact(before.Value("counts")),
			ojson.DumpsCompact(after.Value("counts")))
	}
}

func TestTriageItemsFollowTheInboxOrderByCreationTime(t *testing.T) {
	ctx := openDemo(t)
	must(team.SetProjectOptions(ctx, "orders", owner, jsonval.NewDict("triage", true)))(t)
	older := triageTask(t, ctx, "Older", "r-1")
	newer := triageTask(t, ctx, "Newer", "r-2")
	times := map[string]string{older: "2026-01-05T10:00:00", newer: "2026-01-06T10:00:00"}
	err := store.Transaction(ctx, true, func(tx *store.Tx) error {
		data, err := store.Project(tx, "orders")
		if err != nil {
			return err
		}
		for _, event := range store.Dicts(store.List(data, "history")) {
			if at, ok := times[store.Str(event, "task_id")]; ok && event.Value("event") == "task_created" {
				event.Set("time", at)
			}
		}
		// A later change of the task does not move it: the item keeps the time the task was filed.
		store.Item(store.Index(store.List(data, "tasks")), older).Set("updated_at", "2026-02-01T10:00:00")
		return store.Save(tx, data)
	})
	if err != nil {
		t.Fatal(err)
	}
	items := triageItems(t, must(Waiting(ctx, owner))(t))
	if len(items) != 2 || items[0].Value("task_id") != newer || items[0].Value("at") != "2026-01-06T10:00:00" ||
		items[1].Value("task_id") != older || items[1].Value("at") != "2026-01-05T10:00:00" {
		list := []any{}
		for _, item := range items {
			list = append(list, item)
		}
		t.Fatalf("triage items: %s", ojson.DumpsCompact(list))
	}
}

func TestAcceptingOrCancelingATriageTaskTakesItOut(t *testing.T) {
	ctx := openDemo(t)
	before := must(Waiting(ctx, owner))(t)
	must(team.SetProjectOptions(ctx, "orders", owner, jsonval.NewDict("triage", true)))(t)
	targets := map[string]string{}
	for i, status := range []string{"todo", "backlog", "canceled"} {
		targets[triageTask(t, ctx, "Filed "+status, "r-"+jsonval.Str(i))] = status
	}
	if n := len(triageItems(t, must(Waiting(ctx, owner))(t))); n != 3 {
		t.Fatalf("%d triage items", n)
	}
	for id, status := range targets {
		must(team.MoveTask(ctx, "orders", id, owner, status, nil, "", nil, nil))(t)
	}
	after := must(Waiting(ctx, owner))(t)
	if len(triageItems(t, after)) != 0 || count(after, "total") != count(before, "total") {
		t.Fatalf("after the decisions: %s", ojson.DumpsCompact(after))
	}
}

// The history of a task in its inbox entry is newest first and has its comments (TEN-72).
func TestTheTimelineOfATaskIsNewestFirst(t *testing.T) {
	ctx := openDemo(t)
	task := must(store.CreateTask(ctx, "orders", nil, "Rabat", "Codex", store.NewTask{Anchors: []any{"payment"}, RequestID: "timeline-1"}))(t)
	id := jsonval.Str(task.Value("id"))
	must(store.CommentTask(ctx, "orders", id, "Codex", "Zrobione: plan rabatu", store.Comment{Kind: "decision"}))(t)
	list := must(TaskTimeline(ctx, "orders", id))(t)
	if len(list) < 2 {
		t.Fatalf("too short: %s", ojson.DumpsCompact(list))
	}
	first, lastOne := list[0].(jsonval.Dict), list[len(list)-1].(jsonval.Dict)
	if first.Value("event") != "task_comment" || first.Value("kind") != "decision" || first.Value("text") != "Zrobione: plan rabatu" {
		t.Errorf("the comment is not first: %s", ojson.DumpsCompact(first))
	}
	if lastOne.Value("event") != "task_created" {
		t.Errorf("the filing is not last: %s", ojson.DumpsCompact(lastOne))
	}
	if _, err := TaskTimeline(ctx, "orders", "T-999"); err == nil {
		t.Error("a task that is not there has a timeline")
	}
}

package inbox

import (
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// The logic of a task's branch waits for the owner once the task waits for review; other drafts at once (TEN-72).
func TestDraftOfLogicWaitsForTheReviewOfItsTask(t *testing.T) {
	p := project{id: "p", data: py.NewDict("tasks", []any{py.NewDict("id", "T-1", "status", "in_progress"),
		py.NewDict("id", "T-2", "status", "review"), py.NewDict("id", "T-3", "status", "done")})}
	cases := []struct {
		row  py.Dict
		want bool
	}{
		{py.NewDict("logic", int64(1), "task_id", "T-1"), false},
		{py.NewDict("logic", int64(1), "task_id", "T-2"), true},
		{py.NewDict("logic", int64(1), "task_id", "T-9"), true},
		{py.NewDict("logic", int64(1), "task_id", "T-3"), true},
		{py.NewDict("logic", int64(1), "task_id", nil), true},
		{py.NewDict("logic", int64(0), "task_id", "T-1"), true},
	}
	for i, c := range cases {
		if got := decidable(c.row, p); got != c.want {
			t.Errorf("case %d: %v", i, got)
		}
	}
}

// Every draft of a task is decided in the task's window: its item says so (in_task), so it opens the task; a draft
// without a task, or of a task that is gone, keeps its own page (TEN-72, assumption z-plan-z-zadania).
func TestDraftOfATaskOpensTheTask(t *testing.T) {
	p := project{id: "p", data: py.NewDict("tasks", []any{py.NewDict("id", "T-2", "label", "Rabat", "status", "review"),
		py.NewDict("id", "T-4", "label", "Usunięte", "status", "todo", "deleted_at", "2026-12-10")})}
	in := func(row py.Dict) bool {
		facts := draftFacts(row, p)
		for i := 0; i+1 < len(facts); i += 2 {
			if facts[i] == "in_task" {
				return facts[i+1] == true
			}
		}
		return false
	}
	if !in(py.NewDict("logic", int64(1), "logic_ref", int64(0), "task_id", "T-2")) {
		t.Error("the logic of a task's branch is decided in the task")
	}
	if !in(py.NewDict("logic", int64(0), "task_id", "T-2")) {
		t.Error("a draft of the plan of a task is decided in the task")
	}
	if in(py.NewDict("logic", int64(1), "task_id", nil)) || in(py.NewDict("logic", int64(0), "task_id", nil)) {
		t.Error("a draft without a task has its own page")
	}
	if in(py.NewDict("logic", int64(1), "task_id", "T-9")) || in(py.NewDict("logic", int64(0), "task_id", "T-4")) {
		t.Error("the draft of a task that is gone keeps its own page, to be decided there")
	}
}

// One entry for a task: its drafts go into the entry of its result when the result waits for review (TEN-72).
func TestTheDraftsOfATaskInReviewJoinItsResult(t *testing.T) {
	tasks := []any{py.NewDict("id", "T-2", "label", "Rabat", "status", "review"),
		py.NewDict("id", "T-3", "label", "Kod", "status", "in_progress")}
	p := project{id: "p", row: py.NewDict("name", "Sklep"), data: py.NewDict("tasks", tasks)}
	drafts := []py.Dict{
		py.NewDict("project_id", "p", "id", "d1", "reason", "Logika", "logic", int64(1), "task_id", "T-2", "changes", int64(1)),
		py.NewDict("project_id", "p", "id", "d2", "reason", "Plan", "logic", int64(0), "task_id", "T-3", "changes", int64(1)),
		py.NewDict("project_id", "p", "id", "d3", "reason", "Bez zadania", "logic", int64(0), "changes", int64(1)),
	}
	items, counts := waitingItems([]project{p}, drafts, "")
	kinds := map[string]py.Dict{}
	for _, it := range items {
		d := it.(py.Dict)
		kinds[py.Str(d.Value("kind"))+":"+py.Str(d.Value("id"))] = d
	}
	if _, ok := kinds["draft:d1"]; ok {
		t.Error("the draft of a task in review is an entry of its own")
	}
	result := kinds["result:T-2"]
	if result == nil || len(anyList(result.Value("drafts"))) != 1 {
		t.Fatalf("the result does not carry its draft: %s", ojson.DumpsCompact(items))
	}
	if kinds["draft:d2"] == nil || kinds["draft:d3"] == nil {
		t.Errorf("the other drafts are gone: %v", items)
	}
	if n, _ := counts.Value("p").(int64); n != int64(len(items)) {
		t.Errorf("count %d for %d entries", n, len(items))
	}
}

// One entry for a task also while it is in progress: its drafts, questions and proposed changes go into one entry,
// the most urgent first, and the task counts once (TEN-72).
func TestOneEntryForATaskInProgress(t *testing.T) {
	tasks := []any{py.NewDict("id", "T-3", "label", "Kod", "status", "in_progress",
		"proposals", []any{py.NewDict("id", "tp-1", "state", "pending", "author", "agent", "time", "2026-12-10T10:00:00Z")})}
	p := project{id: "p", row: py.NewDict("name", "Sklep"), data: py.NewDict("tasks", tasks,
		"questions", []any{py.NewDict("id", "q1", "status", "open", "task_id", "T-3", "question", "Ile?", "asked_at", "2026-12-10T12:00:00Z")})}
	drafts := []py.Dict{
		py.NewDict("project_id", "p", "id", "d2", "reason", "Plan", "logic", int64(0), "task_id", "T-3", "changes", int64(1), "updated", "2026-12-10T11:00:00Z"),
	}
	items, counts := waitingItems([]project{p}, drafts, "")
	if len(items) != 1 {
		t.Fatalf("not one entry: %s", ojson.DumpsCompact(items))
	}
	head := items[0].(py.Dict)
	if head.Value("kind") != "task_change" || len(anyList(head.Value("also"))) != 2 || len(anyList(head.Value("drafts"))) != 1 {
		t.Errorf("the entry is not the change with the rest beside it: %s", ojson.DumpsCompact(head))
	}
	if head.Value("at") != "2026-12-10T12:00:00Z" {
		t.Errorf("the entry is not as new as its newest part: %v", head.Value("at"))
	}
	if n, _ := counts.Value("p").(int64); n != 1 {
		t.Errorf("the task counts %d times", n)
	}
}

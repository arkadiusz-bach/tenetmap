package inbox

import (
	"testing"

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

// The logic of a task's branch is decided in the task's window: its item says so (in_task), so it opens the task; the
// logic of another ref, or a draft without a task, keeps its own page (TEN-72).
func TestDraftOfATasksLogicOpensTheTask(t *testing.T) {
	p := project{id: "p", data: py.NewDict("tasks", []any{py.NewDict("id", "T-2", "label", "Rabat", "status", "review")})}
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
	if in(py.NewDict("logic", int64(1), "logic_ref", int64(1), "task_id", "T-2")) {
		t.Error("the logic of another ref has its own page")
	}
	if in(py.NewDict("logic", int64(0), "task_id", "T-2")) || in(py.NewDict("logic", int64(1), "task_id", nil)) {
		t.Error("an element change or main's logic has its own page")
	}
	if in(py.NewDict("logic", int64(1), "logic_ref", int64(0), "task_id", "T-9")) {
		t.Error("the logic of a task that is gone keeps its own page, to be decided there")
	}
}

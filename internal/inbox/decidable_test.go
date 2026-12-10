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

package inbox

import (
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// Items waiting for the owner come newest first; items of the same time come in one order, by project, kind and id,
// whatever order they were read in (TEN-150).
func TestNewestFirstOrdersItemsOfTheSameTime(t *testing.T) {
	item := func(project, kind, id, at string) any {
		return jsonval.NewDict("project_id", project, "kind", kind, "id", id, "at", at)
	}
	same := "2026-12-11T10:00:00.001+00:00"
	want := "b/result/t-1 a/task_change/tp-2 b/question/q-1 b/task_change/tp-1 b/task_change/tp-2 a/draft/d-1 "
	orders := [][]int{{0, 1, 2, 3, 4, 5}, {5, 4, 3, 2, 1, 0}, {3, 0, 5, 1, 4, 2}}
	for _, order := range orders {
		all := []any{
			item("b", "result", "t-1", "2026-12-11T10:00:00.002+00:00"),
			item("a", "task_change", "tp-2", same),
			item("b", "question", "q-1", same),
			item("b", "task_change", "tp-1", same),
			item("b", "task_change", "tp-2", same),
			item("a", "draft", "d-1", ""),
		}
		items := make([]any, len(all))
		for i, k := range order {
			items[i] = all[k]
		}
		newestFirst(items)
		got := ""
		for _, it := range items {
			d := it.(jsonval.Dict)
			got += jsonval.Str(d.Value("project_id")) + "/" + jsonval.Str(d.Value("kind")) + "/" + jsonval.Str(d.Value("id")) + " "
		}
		if got != want {
			t.Fatalf("read in order %v: %q, want %q", order, got, want)
		}
	}
}

package team

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// A task with a long work log reads within the budget of an answer: the task with the last entries, and the earlier
// ones in parts, back to the first.
func TestTheWorkLogOfATaskComesFromItsEndInParts(t *testing.T) {
	store.Close()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	t.Cleanup(store.Close)
	ctx := context.Background()
	projects, err := store.Projects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	id := py.Str(projects[0].Value("id"))
	data, err := store.MapData(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	anchor := store.Str(store.Dicts(store.List(data, "nodes"))[0], "id")
	task, err := AddTask(ctx, id, "Ola", "A long piece of work", []any{anchor}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	taskID := task.Value("id")
	const entries = 40
	for i := 0; i < entries; i++ {
		text := fmt.Sprintf("Wpis %02d. ", i) + strings.Repeat("Co zrobiłem i co dalej. ", 80) // about 1900 characters
		if _, err := AddComment(ctx, id, taskID, "Ola", text, "progress", nil, nil); err != nil {
			t.Fatal(err)
		}
	}

	first, err := GetTask(ctx, id, taskID, TaskRead{})
	if err != nil {
		t.Fatal(err)
	}
	total := int(py.IntOr(first.Value("history_total"), 0))
	page := store.Dicts(store.List(first, "history"))
	if total != entries+1 || len(page) == 0 || len(page) >= total || !store.Has(first, "earlier_cursor") {
		t.Fatalf("the first answer: %d entries of %d, cursor %v", len(page), total, first.Value("earlier_cursor"))
	}
	if size := store.Size(first); size > store.ReadBudget {
		t.Fatalf("the task takes %d characters, over the budget of %d", size, store.ReadBudget)
	}
	// The task and the end of its log take a page, as they always did, also when nothing stands beside the task: the
	// rest of the budget is for the lists beside it.
	if size := store.Size(first.Value("task")) + store.Size(store.List(first, "history")); size > store.PageBudget || size+2100 <= store.PageBudget {
		t.Fatalf("the task and the end of its log take %d characters, a page is %d", size, store.PageBudget)
	}
	if last := page[len(page)-1]; !strings.HasPrefix(py.Str(last.Value("comment")), fmt.Sprintf("Wpis %02d.", entries-1)) {
		t.Fatalf("the answer does not end with the last entry: %s", py.Str(last.Value("comment"))[:20])
	}
	if store.Has(first.Value("task").(py.Dict), "claimed_assumptions") {
		t.Fatal("the task carries what the server keeps for itself")
	}

	// Going back by the cursor gives every entry once, and the parts put together are the log in its order.
	all := append([]py.Dict{}, page...)
	cursor := first.Value("earlier_cursor")
	for steps := 0; cursor != nil; steps++ {
		part, err := GetTask(ctx, id, taskID, TaskRead{Earlier: cursor})
		if err != nil || steps > entries {
			t.Fatalf("part %d: %v", steps, err)
		}
		if store.Has(part, "task") || part.Value("task_id") != taskID || store.Size(part) > store.ReadBudget {
			t.Fatalf("an earlier part: task %v, %d characters", store.Has(part, "task"), store.Size(part))
		}
		all = append(store.Dicts(store.List(part, "history")), all...)
		cursor = part.Value("earlier_cursor")
	}
	if len(all) != total || all[0].Value("event") != "task_created" {
		t.Fatalf("the parts hold %d entries of %d, the first is %v", len(all), total, all[0].Value("event"))
	}
	for i := 1; i < len(all); i++ {
		if want := fmt.Sprintf("Wpis %02d.", i-1); !strings.HasPrefix(py.Str(all[i].Value("comment")), want) {
			t.Fatalf("entry %d is %q", i, py.Str(all[i].Value("comment"))[:12])
		}
	}
	// A short log comes whole and names no cursor; a cursor that is not one is refused.
	short, err := AddTask(ctx, id, "Ola", "A short piece of work", []any{anchor}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	read, err := GetTask(ctx, id, short.Value("id"), TaskRead{})
	if err != nil || store.Has(read, "earlier_cursor") || py.IntOr(read.Value("history_total"), 0) != 1 {
		t.Fatalf("a short log: %v %s", err, store.JSON(read))
	}
	if _, err := GetTask(ctx, id, taskID, TaskRead{Earlier: "x"}); err == nil {
		t.Fatal("a cursor that is not a number was accepted")
	}
}

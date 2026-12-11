package inbox

// A result waits for the owner from the last change of its task, so it takes its place in the newest-first list.

import (
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

func TestAResultWaitsFromTheLastChangeOfItsTask(t *testing.T) {
	ctx := openDemo(t)
	must(team.SetProjectOptions(ctx, "orders", owner, jsonval.NewDict("triage", true)))(t)
	filed := triageTask(t, ctx, "Mirror the issue", "r-1")
	err := store.Transaction(ctx, true, func(tx *store.Tx) error {
		data, err := store.Project(tx, "orders")
		if err != nil {
			return err
		}
		for _, event := range store.Dicts(store.List(data, "history")) {
			if event.Value("event") == "task_created" && event.Value("task_id") == filed {
				event.Set("time", "2026-01-05T10:00:00.000+00:00")
			}
		}
		// The demo's result in review was handed in after the task in triage was filed.
		store.Item(store.Index(store.List(data, "tasks")), "t-copy").Set("updated_at", "2026-01-06T10:00:00.000+00:00")
		return store.Save(tx, data)
	})
	if err != nil {
		t.Fatal(err)
	}
	items := store.Dicts(store.List(must(Waiting(ctx, owner))(t), "items"))
	var order []string
	for _, item := range items {
		order = append(order, jsonval.Str(item.Value("kind"))+" "+jsonval.Str(item.Value("task_id"))+" "+jsonval.Str(item.Value("at")))
	}
	if got := ojson.DumpsCompact(jsonval.Strings(order)); got != `["result t-copy 2026-01-06T10:00:00.000+00:00",`+
		`"triage `+filed+` 2026-01-05T10:00:00.000+00:00"]` {
		t.Fatalf("the owner's inbox, newest first: %s", got)
	}
}

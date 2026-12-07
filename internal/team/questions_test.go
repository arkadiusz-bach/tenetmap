package team

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// An answer to a question without an element on the map becomes a draft of a new project assumption (task T-22).
func TestAnAnswerWithoutAnElementBecomesAProjectAssumption(t *testing.T) {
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
	element := store.Dicts(store.List(data, "nodes"))[0].Value("id")
	task, err := AddTask(ctx, id, "Ola", "Retry payments", []any{element}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, answer := range []string{"Retry a declined card once.\nNever more, the bank blocks the card.", "Log every retry."} {
		q, err := AskOwner(ctx, id, "Codex", "How often may a card be retried?", "r"+string(rune('a'+i)), Question{TaskID: task.Value("id")})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := AnswerQuestion(ctx, id, q.Value("id"), "Ola", "answer", answer); err != nil {
			t.Fatal(err)
		}
		draft, err := DraftRule(ctx, id, q.Value("id"), "Ola", answer)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.Decide(ctx, draft.Value("id"), draft.Value("version"), "approve", "Ola", "", true); err != nil {
			t.Fatal(err)
		}
		data, err = store.MapData(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		var hubs int
		for _, n := range store.Dicts(store.List(data, "nodes")) {
			if n.Value("parent") == nil && store.IsAssumptionCollection(n) {
				hubs++
			}
		}
		if hubs != 1 {
			t.Fatalf("after answer %d the project has %d groups of assumptions, want 1", i+1, hubs)
		}
		found := false
		for _, a := range store.Dicts(store.ProjectAssumptions(store.List(data, "nodes"), store.List(data, "edges"))) {
			if a.Value("description") == answer || a.Value("label") == answer {
				found = true
			}
		}
		if !found {
			t.Fatalf("answer %d is not an assumption of the project", i+1)
		}
	}
}

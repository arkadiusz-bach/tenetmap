package team

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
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
	id := jsonval.Str(projects[0].Value("id"))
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
		// the draft says in words what it adds and where from (TEN-72)
		from, _ := draft.Value("from_question").(jsonval.Dict)
		if from == nil || from.Value("assumption") != answer || from.Value("question") != "How often may a card be retried?" ||
			from.Value("answer") != answer || store.Str(from, "group") == "" {
			t.Fatalf("the draft does not say where its assumption comes from: %s", store.JSON(draft.Value("from_question")))
		}
		// it has no task: the task's plan, its block on closing and its cancelling never touch it
		if draft.Value("task_id") != nil || !jsonval.Equal(from.Value("task_id"), task.Value("id")) || store.TaskPlan(draft) {
			t.Fatalf("the assumption belongs to a task: %v, from %v", draft.Value("task_id"), from.Value("task_id"))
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

// A question may name an element of the System the way a task does, as unit:<address>. It is the same element as
// the bare address, so the question keeps the id of the element on the map: the owner sees it at the element, a
// repeated request finds it under either form, and an address outside the System is refused.
func TestAQuestionPinnedByAUnitAnchorKeepsTheElementOfTheMap(t *testing.T) {
	store.Close()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	t.Cleanup(store.Close)
	ctx := context.Background()
	projects, err := store.Projects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	id := jsonval.Str(projects[0].Value("id"))
	raw, err := os.ReadFile("../store/testdata/units-tenetmap.json")
	if err != nil {
		t.Fatal(err)
	}
	units, _ := ojson.Loads(raw)
	if _, err := store.ProposeUnits(ctx, id, units, "Ola", "Model", nil, true); err != nil {
		t.Fatal(err)
	}
	asked, err := AskOwner(ctx, id, "Codex", "Do the session hooks belong to this service?", "r1", Question{ElementID: "unit:u-hdr"})
	if err != nil {
		t.Fatalf("a question pinned by a unit anchor: %v", err)
	}
	if asked.Value("element_id") != "u-hdr" {
		t.Fatalf("the question keeps the id of the element on the map, got %v", asked.Value("element_id"))
	}
	for _, form := range []string{"unit:u-hdr", "u-hdr"} {
		again, err := AskOwner(ctx, id, "Codex", "Do the session hooks belong to this service?", "r1", Question{ElementID: form})
		if err != nil {
			t.Fatalf("the same request with the element as %s: %v", form, err)
		}
		if again.Value("id") != asked.Value("id") {
			t.Fatalf("the same request with the element as %s made another question: %v", form, again.Value("id"))
		}
	}
	read, err := GetQuestion(ctx, id, asked.Value("id"))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := store.MapData(ctx, id)
	label := store.Get(store.Item(store.Index(store.List(data, "nodes")), "u-hdr"), "label")
	element, _ := read.Value("element").(jsonval.Dict)
	if element == nil || element.Value("id") != "u-hdr" || !jsonval.Truthy(label) || !jsonval.Equal(element.Value("label"), label) {
		t.Fatalf("the question names its element: %s", store.JSON(read.Value("element")))
	}
	listed, err := ListQuestions(ctx, id, nil, nil, "u-hdr", nil)
	if err != nil || len(listed) != 1 {
		t.Fatalf("the questions of the element: %d, %v", len(listed), err)
	}
	for _, missing := range []string{"unit:f-no-such-function", "f-no-such-function"} {
		if _, err := AskOwner(ctx, id, "Codex", "Where is it?", "r-"+missing, Question{ElementID: missing}); err == nil {
			t.Fatalf("a question pinned to %s, which is not on the map, was stored", missing)
		}
	}
}

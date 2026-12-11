package inbox

import (
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// facts reads the pairs draftFacts gives into a dictionary.
func facts(row jsonval.Dict, p project) jsonval.Dict {
	list := draftFacts(row, p)
	out := jsonval.NewDict()
	for i := 0; i+1 < len(list); i += 2 {
		out.Set(jsonval.Str(list[i]), list[i+1])
	}
	return out
}

// Drafts of one task are told apart without opening them: by the title the author gave and by the names of what they
// change (TEN-125).
func TestADraftShowsItsTitleAndWhatItChanges(t *testing.T) {
	p := project{id: "p", row: jsonval.NewDict("revision", int64(48)), data: jsonval.NewDict("tasks", []any{})}
	got := facts(jsonval.NewDict("logic", int64(0), "changes", int64(6), "rules", int64(6), "title", "Grupa Agenci",
		"rule_labels", `["Narzędzia MCP","Klucze API","Plan na starcie","Eksport"]`, "change_labels", `["x"]`,
		"base_revision", int64(48)), p)
	if got.Value("title") != "Grupa Agenci" {
		t.Errorf("title: %v", got.Value("title"))
	}
	if s := jsonval.Str(got.Value("subjects")); s != jsonval.Str([]any{"Narzędzia MCP", "Klucze API", "Plan na starcie", "+3"}) {
		t.Errorf("subjects: %s", s)
	}
	if got.Value("base_revision") != nil {
		t.Error("a draft on the current revision is not marked")
	}
	elements := facts(jsonval.NewDict("logic", int64(0), "changes", int64(1), "rules", int64(0),
		"change_labels", `["Krok 1"]`), p)
	if s := jsonval.Str(elements.Value("subjects")); s != jsonval.Str([]any{"Krok 1"}) || elements.Value("title") != nil {
		t.Errorf("a draft of elements names them: %s", s)
	}
}

// A draft read on an older revision of the map is marked with both revisions (TEN-125); a logic draft follows its
// code, not the map, and is not.
func TestADraftOnAnOlderRevisionIsMarked(t *testing.T) {
	p := project{id: "p", row: jsonval.NewDict("revision", int64(48)), data: jsonval.NewDict("tasks", []any{})}
	got := facts(jsonval.NewDict("logic", int64(0), "base_revision", int64(27)), p)
	if got.Value("base_revision") != int64(27) || got.Value("revision") != int64(48) {
		t.Errorf("stale draft: %v %v", got.Value("base_revision"), got.Value("revision"))
	}
	if facts(jsonval.NewDict("logic", int64(1), "base_revision", int64(27)), p).Value("base_revision") != nil {
		t.Error("a logic draft is not marked")
	}
}

// The draft of a task in the trash says so, and is not decided in the task's window (TEN-125).
func TestADraftOfATaskInTheTrashSaysSo(t *testing.T) {
	p := project{id: "p", row: jsonval.NewDict("revision", int64(3)), data: jsonval.NewDict("tasks", []any{
		jsonval.NewDict("id", "T-4", "label", "Usunięte", "status", "todo", "deleted_at", "2026-12-09")})}
	got := facts(jsonval.NewDict("logic", int64(0), "task_id", "T-4"), p)
	if got.Value("task_deleted") != true || got.Value("in_task") != nil {
		t.Errorf("draft of a deleted task: %v %v", got.Value("task_deleted"), got.Value("in_task"))
	}
	// a task deleted now leaves the list of tasks for the trash of the project
	p.data.Set("trash", []any{jsonval.NewDict("id", "T-5", "label", "W koszu", "status", "todo", "deleted_at", "2026-12-10")})
	got = facts(jsonval.NewDict("logic", int64(0), "task_id", "T-5"), p)
	if got.Value("task_deleted") != true || got.Value("in_task") != nil || got.Value("task_label") == nil {
		t.Errorf("draft of a task in the trash: %v", got)
	}
}

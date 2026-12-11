package logicrepo

import (
	"slices"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

// The server keeps the logic fresh by itself (TEN-72): a push to a task's branch revises the draft of that branch,
// whoever generated it first; a round without a push does nothing; a merge into main generates main again and
// writes it into the plan without a draft; the draft of a closed task is closed. A project that never generated
// logic is left alone.
func TestWatchFollowsThePushes(t *testing.T) {
	ctx, id, f := setup(t)
	if done, err := Watch(ctx, id); err != nil || len(done) != 0 {
		t.Fatalf("a project without logic: %v %v", done, err)
	}
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	task, err := store.CreateTask(ctx, id, nil, "Rabat", "Claude", store.NewTask{RequestID: "r1",
		Anchors: []any{store.SystemRoot}, Code: store.CodeGiven{Branch: "claude/rabat"}})
	if err != nil {
		t.Fatal(err)
	}
	taskID := jsonval.Str(task.Value("id"))
	// main read already, the branch not pushed yet: nothing to do
	if done, err := Watch(ctx, id); err != nil || len(done) != 0 {
		t.Fatalf("before a push: %v %v", done, err)
	}
	// a branch made at an older commit of main, nothing pushed: main holds it, so the task stays in To do
	f.refs["anna/sklep@claude/rabat"] = sha('0')
	f.holds[f.refs["anna/sklep@main"]+"..."+sha('0')] = true
	if done, _ := Watch(ctx, id); len(done) != 0 {
		t.Fatalf("a branch main holds started the task: %v", done)
	}
	delete(f.refs, "anna/sklep@claude/rabat")
	edit := func(c string) func(string, string) string {
		return func(path, text string) string {
			if path != "api/orders/service.go" {
				return text
			}
			at := strings.Index(text, "\t// @logic call \"Wczytaj koszyk\"")
			return text[:at] + "\t// @logic act \"" + c + "\"\n\t_ = 0\n" + text[at:]
		}
	}
	// the agent generates its branch, then pushes again: the server revises the same draft
	f.add("anna/sklep", "claude/rabat", sha('b'), tarball(t, dirEntries(t, shopCode, "anna-sklep-bbb", edit("Policz rabat"))))
	out, err := Generate(ctx, Request{ProjectID: id, TaskID: task.Value("id"), Actor: "Claude"}, false)
	if err != nil || out.Value("status") != "proposed" {
		t.Fatalf("branch: %v %v", out, err)
	}
	draft := out.Value("proposal").(jsonval.Dict)
	// the branch has a commit main has not: the first push moves the task in To do to In progress (TEN-103)
	if done, _ := Watch(ctx, id); len(done) != 1 || done[0] != "started "+taskID {
		t.Fatalf("the first push starts the task: %v", done)
	}
	data, _ := store.MapData(ctx, id)
	if started, _ := store.Task(ctx, data, taskID); started.Value("status") != "in_progress" {
		t.Fatalf("the task after its first push: %v", started.Value("status"))
	}
	// the note keeps its template, so the interface shows it in the reader's language (TEN-103)
	for _, e := range store.Dicts(store.List(data, "history")) {
		if e.Value("event") == "task_updated" && jsonval.Equal(e.Value("task_id"), taskID) {
			local, _ := e.Value("i18n").(jsonval.Dict)
			if local == nil || !strings.Contains(jsonval.Str(local.Value("text")), "{branch}") ||
				!strings.Contains(jsonval.Str(e.Value("note")), "claude/rabat") {
				t.Fatalf("the note of the first push: %s", store.JSON(e))
			}
		}
	}
	if done, _ := Watch(ctx, id); len(done) != 0 {
		t.Fatalf("no push, yet: %v", done)
	}
	// the owner asks for changes: the next push still revises that draft, not a second one
	if _, err := store.Decide(ctx, draft.Value("id"), draft.Value("version"), "request_changes", "Owner", "Popraw", false); err != nil {
		t.Fatal(err)
	}
	// a generation of another ref without a task only checks it: every draft belongs to a task
	f.add("anna/sklep", "eksperyment", sha('e'), tarball(t, dirEntries(t, shopCode, "anna-sklep-eee", edit("Próba"))))
	other, err := Generate(ctx, Request{ProjectID: id, Ref: "eksperyment", Actor: "Codex"}, false)
	if err != nil || other.Value("status") != "checked" || other.Value("proposal") != nil {
		t.Fatalf("other ref: %v %v", other, err)
	}
	if p, _ := openLogicDraft(ctx, id, nil); p != nil {
		t.Fatalf("a draft without a task: %s", store.JSON(p))
	}
	f.add("anna/sklep", "claude/rabat", sha('c'), tarball(t, dirEntries(t, shopCode, "anna-sklep-ccc", edit("Policz rabat 10%"))))
	if done, err := Watch(ctx, id); err != nil || !slices.Equal(done, []string{taskID}) {
		t.Fatalf("after a push: %v %v", done, err)
	}
	p, err := store.Proposal(ctx, draft.Value("id"), nil, false)
	if err != nil || !jsonval.Equal(p.Value("version"), int64(2)) || p.Value("status") != "pending" {
		t.Fatalf("not the same draft revised: %v %v", p, err)
	}
	if !strings.Contains(store.JSON(p.Value("logic_source")), sha('c')) {
		t.Fatalf("sources %s", store.JSON(p.Value("logic_source")))
	}

	// the branch is merged: main moves, the task is done
	f.add("anna/sklep", "main", sha('d'), tarball(t, dirEntries(t, shopCode, "anna-sklep-ddd", edit("Policz rabat 10%"))))
	// the task is not closed while its draft waits for a decision: the owner approves it first
	if _, err := team.CloseTask(ctx, id, task.Value("id"), "Owner", "Scalone", nil); err == nil ||
		!strings.Contains(err.Error(), "waits for a decision") {
		t.Fatalf("closed with its draft waiting: %v", err)
	}
	if _, err := store.Decide(ctx, p.Value("id"), p.Value("version"), "approve", "Owner", "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := team.CloseTask(ctx, id, task.Value("id"), "Owner", "Scalone", nil); err != nil {
		t.Fatal(err)
	}
	done, err := Watch(ctx, id)
	if err != nil || !slices.Equal(done, []string{"main"}) {
		t.Fatalf("after the merge: %v %v", done, err)
	}
	if p, _ := store.Proposal(ctx, draft.Value("id"), nil, false); p.Value("status") != "approved" {
		t.Fatalf("the draft of the closed task is %v", p.Value("status"))
	}
	if p, _ := openLogicDraft(ctx, id, nil); p != nil {
		t.Fatalf("main left a draft to decide: %s", store.JSON(p))
	}
	main, err := MainLogic(ctx, id)
	if err != nil || main == nil || !strings.Contains(store.JSON(main.Value("sources")), sha('d')) ||
		!strings.Contains(store.JSON(main.Value("logic")), "Policz rabat 10%") {
		t.Fatalf("main was not generated again: %v %v", main, err)
	}
	units, err := store.Units(ctx, id)
	if err != nil || !strings.Contains(store.JSON(units.Value("units")), "Policz rabat 10%") {
		t.Fatalf("the plan did not take main's logic: %v", err)
	}
	if done, _ := Watch(ctx, id); len(done) != 0 {
		t.Fatalf("a quiet round did %v", done)
	}
}

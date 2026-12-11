package logicrepo

import (
	"context"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// taskComments counts the comments on a task whose text holds the given text.
func taskComments(t *testing.T, ctx context.Context, id string, task jsonval.Dict, text string) int {
	t.Helper()
	data, err := store.MapData(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range store.Dicts(store.List(data, "history")) {
		if e.Value("event") == "task_comment" && jsonval.Equal(e.Value("task_id"), task.Value("id")) &&
			strings.Contains(jsonval.Str(e.Value("comment")), text) {
			n++
		}
	}
	return n
}

// waitingPlan sends, for a new task, a plan of single elements (unit_operations) that waits for a decision: the logic
// of the scenario with a new act inserted before the step at.
func waitingPlan(t *testing.T, ctx context.Context, id, request, scenario, at, label string) (jsonval.Dict, jsonval.Dict) {
	t.Helper()
	task, err := store.CreateTask(ctx, id, nil, label, "Claude", store.NewTask{RequestID: request,
		Anchors: []any{store.SystemRoot}})
	if err != nil {
		t.Fatal(err)
	}
	units, _ := store.Units(ctx, id)
	var logic jsonval.Dict
	for _, sc := range store.Dicts(store.List(units.Value("units").(jsonval.Dict), "scenarios")) {
		if store.Str(sc, "id") == scenario {
			logic = store.CopyDict(sc.Value("logic").(jsonval.Dict))
		}
	}
	if logic == nil {
		t.Fatalf("no logic of scenario %s", scenario)
	}
	nodes, ok := insertBefore(store.List(logic, "nodes"), at, jsonval.NewDict("t", "act", "l", label))
	if !ok {
		t.Fatalf("no step %q in %s", at, scenario)
	}
	logic.Set("nodes", nodes)
	answer, err := store.ProposeUnitChange(ctx, id, "Claude", store.UnitChange{Reason: "Plan", Expected: units.Value("revision"),
		TaskID: task.Value("id"), NeedTask: true, Operations: []any{jsonval.NewDict("op", "update", "address", "w-"+scenario,
			"values", jsonval.NewDict("logic", logic))}})
	if err != nil {
		t.Fatal(err)
	}
	return task, answer.Value("proposal").(jsonval.Dict)
}

// mainWith puts on main the shop's code with a new act inserted before the line at of the orders service.
func mainWith(t *testing.T, f *fakeGitHub, c byte, edits ...[2]string) {
	t.Helper()
	edit := func(path, text string) string {
		if path != "api/orders/service.go" {
			return text
		}
		for _, e := range edits {
			i := strings.Index(text, e[0])
			if i < 0 {
				t.Fatalf("the shop's code changed: no %q", e[0])
			}
			text = text[:i] + "\t// @logic act \"" + e[1] + "\"\n\t_ = 0\n" + text[i:]
		}
		return text
	}
	f.add("anna/sklep", "main", sha(c), tarball(t, dirEntries(t, shopCode, "anna-sklep-"+string(c), edit)))
}

const (
	atCart = "\t// @logic call \"Wczytaj koszyk\""
	atLoop = "\t// @logic loop \"dla każdej pozycji koszyka\""
)

// After main is merged every waiting plan of single elements is written again on the new System, but its task is
// told so only when main changed one of the plan's scenarios: a plan of a scenario main's code left as it was moves
// silently (TEN-103, 65724a7).
func TestAWaitingPlanIsToldOfItsMoveOnlyWhenMainChangedItsScenario(t *testing.T) {
	ctx, id, f := setup(t)
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	// zamowienie is a scenario main's code opens; platnosc has logic in the System that the code does not open
	touched, touchedDraft := waitingPlan(t, ctx, id, "r-z", "zamowienie", "Rozpocznij płatność", "Sprawdź bramkę")
	other, otherDraft := waitingPlan(t, ctx, id, "r-p", "platnosc", "Sprawdź podpis", "Zapisz zdarzenie")
	mainWith(t, f, 'e', [2]string{atCart, "Policz rabat"})
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	data, _ := store.MapData(ctx, id)
	for _, d := range []jsonval.Dict{touchedDraft, otherDraft} {
		moved, err := store.Proposal(ctx, d.Value("id"), nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if jsonval.IntOr(moved.Value("version"), 0) != 2 || !jsonval.Equal(moved.Value("base_revision"), data.Value("revision")) {
			t.Fatalf("the waiting plan %v was not written again on main: version %v base %v now %v", d.Value("id"),
				moved.Value("version"), moved.Value("base_revision"), data.Value("revision"))
		}
	}
	const told = "was written again on the System after main's new code"
	if n := taskComments(t, ctx, id, touched, told); n != 1 {
		t.Fatalf("the task whose scenario main changed got %d comments of its moved plan, want 1", n)
	}
	if n := taskComments(t, ctx, id, other, told); n != 0 {
		t.Fatalf("the task whose scenario main did not change got %d comments of its moved plan, want 0", n)
	}
}

// A waiting plan of single elements that changes a step main changed too is not written again: it keeps its version
// and base, its approval waits, and its task is told of the conflict once for each revision of the System; a second
// generation of the same main tells it nothing new (TEN-103).
func TestAWaitingPlanThatMeetsMainIsHeldAndToldOnce(t *testing.T) {
	ctx, id, f := setup(t)
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	task, sent := waitingPlan(t, ctx, id, "r-c", "zamowienie", "Wczytaj koszyk", "Sprawdź limit")
	draft, err := store.Proposal(ctx, sent.Value("id"), nil, false)
	if err != nil || draft.Value("base_revision") == nil {
		t.Fatalf("the waiting plan: %v %v", draft, err)
	}
	mainWith(t, f, 'e', [2]string{atCart, "Policz rabat"})
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	held, err := store.Proposal(ctx, draft.Value("id"), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if !jsonval.Equal(held.Value("version"), draft.Value("version")) || !jsonval.Equal(held.Value("base_revision"), draft.Value("base_revision")) {
		t.Fatalf("a plan that meets main was written again: version %v → %v, base %v → %v", draft.Value("version"),
			held.Value("version"), draft.Value("base_revision"), held.Value("base_revision"))
	}
	const told = "conflicts with the System after main's new code"
	if n := taskComments(t, ctx, id, task, told); n != 1 {
		t.Fatalf("the task of the held plan got %d comments of its conflict, want 1", n)
	}
	if n := taskComments(t, ctx, id, task, "was written again on the System"); n != 0 {
		t.Fatalf("the task of the held plan is told its plan moved (%d)", n)
	}
	if _, err := store.Decide(ctx, held.Value("id"), held.Value("version"), "approve", "Owner", "", true); !apperr.Is(err, apperr.Conflict) {
		t.Fatalf("the held plan was approved: %v", err)
	}
	// the same main again: the revision is the same, so the task hears nothing new
	before, _ := store.MapData(ctx, id)
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	after, _ := store.MapData(ctx, id)
	if !jsonval.Equal(before.Value("revision"), after.Value("revision")) {
		t.Fatalf("the same main changed the System: %v → %v", before.Value("revision"), after.Value("revision"))
	}
	if n := taskComments(t, ctx, id, task, told); n != 1 {
		t.Fatalf("the same conflict was told again: %d comments", n)
	}
}

// A task's branch is taken as merged when main's code holds every change the branch makes, counted from the main
// it started from, also after another change was merged to main later: its approved plan is then neither laid over
// main nor held as a conflict with main (TEN-103, cd387c8).
func TestABranchStaysMergedAfterLaterMerges(t *testing.T) {
	ctx, id, f := setup(t)
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	task, err := store.CreateTask(ctx, id, nil, "Rabat", "Claude", store.NewTask{RequestID: "r-l",
		Anchors: []any{store.SystemRoot}, Code: store.CodeGiven{Branch: "claude/rabat"}})
	if err != nil {
		t.Fatal(err)
	}
	// the approved plan puts a step where the branch's code puts one under another name
	units, _ := store.Units(ctx, id)
	plan := store.CopyDict(units.Value("units").(jsonval.Dict))
	for _, sc := range store.Dicts(store.List(plan, "scenarios")) {
		if store.Str(sc, "id") == "zamowienie" {
			logic := sc.Value("logic").(jsonval.Dict)
			nodes, _ := insertBefore(store.List(logic, "nodes"), "Wczytaj koszyk", jsonval.NewDict("t", "act", "l", "Zaplanowany rabat"))
			logic.Set("nodes", nodes)
		}
	}
	answer, err := store.ProposeUnits(ctx, id, plan, "Claude", "Plan", units.Value("revision"), false,
		store.ProposeArgs{TaskID: task.Value("id"), NeedTask: true})
	if err != nil {
		t.Fatal(err)
	}
	p := answer.Value("proposal").(jsonval.Dict)
	if _, err := store.Decide(ctx, p.Value("id"), p.Value("version"), "approve", "Owner", "", true); err != nil {
		t.Fatal(err)
	}
	branch := func(path, text string) string {
		if path != "api/orders/service.go" {
			return text
		}
		i := strings.Index(text, atCart)
		return text[:i] + "\t// @logic act \"Policz rabat\"\n\t_ = 0\n" + text[i:]
	}
	f.add("anna/sklep", "claude/rabat", sha('b'), tarball(t, dirEntries(t, shopCode, "anna-sklep-bbb", branch)))
	out, err := Generate(ctx, Request{ProjectID: id, TaskID: task.Value("id"), Actor: "Claude"}, false)
	if err != nil {
		t.Fatal(err)
	}
	code, _ := out.Value("proposal").(jsonval.Dict)
	if code == nil {
		t.Fatalf("the branch gave no draft: %s", store.JSON(out))
	}
	check := func(step string) {
		t.Helper()
		u, _ := store.Units(ctx, id)
		got := store.JSON(u.Value("units"))
		if !strings.Contains(got, "Policz rabat") || strings.Contains(got, "Zaplanowany rabat") {
			t.Fatalf("%s: the merged task's plan is laid over main's code (or main's code is missing)", step)
		}
		work, _ := store.ProjectConflicts(ctx, id)
		if strings.Contains(store.JSON(work), `"main":true`) {
			t.Fatalf("%s: the merged task conflicts with main: %s", step, store.JSON(work))
		}
		if n := taskComments(t, ctx, id, task, "Conflict with main"); n != 0 {
			t.Fatalf("%s: the merged task is told of a conflict with main", step)
		}
		main, _ := MainLogic(ctx, id)
		if pins := store.JSON(main.Value("pins")); strings.Contains(pins, store.Str(p, "id")) {
			t.Fatalf("%s: main keeps the merged task's plan as a pin: %s", step, pins)
		}
	}
	// the branch is merged: main is the branch's code
	mainWith(t, f, 'c', [2]string{atCart, "Policz rabat"})
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	check("after the merge")
	// another change is merged later: main holds the branch's change and one more
	mainWith(t, f, 'd', [2]string{atCart, "Policz rabat"}, [2]string{atLoop, "Sprawdź adres"})
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	check("after a later merge")
	if u, _ := store.Units(ctx, id); !strings.Contains(store.JSON(u.Value("units")), "Sprawdź adres") {
		t.Fatal("the later merge did not reach the System")
	}
	if _, err := store.Decide(ctx, code.Value("id"), code.Value("version"), "approve", "Owner", "", true); err != nil {
		t.Fatalf("the merged task's code cannot be approved: %v", err)
	}
}

// A task's branch generated before main had any Logic is counted from the System: the generation succeeds, its draft
// keeps no base of main, and the card counts only what the branch adds to the System's logic (TEN-103, 50dda3b).
func TestABranchBeforeMainHasLogicCountsFromTheSystem(t *testing.T) {
	ctx, id, f := setup(t)
	if main, err := MainLogic(ctx, id); err != nil || main != nil {
		t.Fatalf("main has logic before its first generation: %v %v", main, err)
	}
	task, err := store.CreateTask(ctx, id, nil, "Rabat", "Claude", store.NewTask{RequestID: "r-n",
		Anchors: []any{store.SystemRoot}, Code: store.CodeGiven{Branch: "claude/rabat"}})
	if err != nil {
		t.Fatal(err)
	}
	edit := func(path, text string) string {
		if path != "api/orders/service.go" {
			return text
		}
		i := strings.Index(text, atCart)
		return text[:i] + "\t// @logic act \"Policz rabat\"\n\t_ = 0\n" + text[i:]
	}
	f.add("anna/sklep", "claude/rabat", sha('b'), tarball(t, dirEntries(t, shopCode, "anna-sklep-bbb", edit)))
	out, err := Generate(ctx, Request{ProjectID: id, TaskID: task.Value("id"), Actor: "Claude"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if out.Value("status") != "proposed" {
		t.Fatalf("the branch gave no draft: %s", store.JSON(out))
	}
	draft, err := store.Proposal(ctx, out.Value("proposal").(jsonval.Dict).Value("id"), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if v, has := draft.Get("logic_base"); has && v != nil {
		t.Fatalf("a draft made before main had logic keeps a base of main: %s", store.JSON(v))
	}
	listed, err := store.UnitsDrafts(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var counted jsonval.Dict
	for _, d := range store.Dicts(store.List(listed, "drafts")) {
		if jsonval.Equal(d.Value("task_id"), task.Value("id")) {
			for _, sc := range store.Dicts(store.List(d, "scenarios")) {
				if store.Str(sc, "id") == "zamowienie" {
					counted = sc
				}
			}
		}
	}
	if counted == nil || jsonval.IntOr(counted.Value("added"), -1) != 1 || jsonval.IntOr(counted.Value("removed"), -1) != 0 ||
		jsonval.IntOr(counted.Value("changed"), -1) != 0 {
		t.Fatalf("the branch is not counted from the System: %s", store.JSON(counted))
	}
}

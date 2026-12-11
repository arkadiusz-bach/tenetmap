package store

import (
	"context"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// The rules of the logic of scenarios that tasks change and where those changes meet (TEN-103, TEN-136): each test
// names one rule and fails when it is broken.

// shopProject is a project with the test shop of the scenario map in its map, approved by the owner; change, when
// given, edits the model before it goes in.
func shopProject(t *testing.T, change func(m jsonval.Dict)) (context.Context, string) {
	t.Helper()
	ctx := unitsDB(t)
	projects, err := Projects(ctx)
	if err != nil || len(projects) == 0 {
		t.Fatalf("projects: %v %v", projects, err)
	}
	id := jsonval.Str(projects[0].Value("id"))
	m := shopModel(t)
	if change != nil {
		change(m)
	}
	if _, err := ProposeUnits(ctx, id, m, "Ola", "Model", nil, true); err != nil {
		t.Fatal(err)
	}
	return ctx, id
}

// scenarioLogic is the logic of a scenario of a model.
func scenarioLogic(t *testing.T, m jsonval.Dict, scenario string) jsonval.Dict {
	t.Helper()
	sc := byID(List(m, "scenarios"), scenario)
	if sc == nil {
		t.Fatalf("no scenario %s", scenario)
	}
	logic, _ := sc.Value("logic").(jsonval.Dict)
	if logic == nil {
		t.Fatalf("scenario %s has no logic", scenario)
	}
	return logic
}

// logicNode is the node of a logic labelled label, wherever it stands.
func logicNode(t *testing.T, logic jsonval.Dict, label string) jsonval.Dict {
	t.Helper()
	var found jsonval.Dict
	walkNodes(validNodes(logic.Value("nodes")), func(n jsonval.Dict) {
		if found == nil && nodeLabel(n) == label {
			found = n
		}
	})
	if found == nil {
		t.Fatalf("no node %q in the logic", label)
	}
	return found
}

// relabel gives the node labelled from in a scenario of the model the label to.
func relabel(t *testing.T, m jsonval.Dict, scenario, from, to string) {
	t.Helper()
	logicNode(t, scenarioLogic(t, m, scenario), from).Set("l", to)
}

// planTask is an open task of the project, a subtask of parent when parent is given.
func planTask(t *testing.T, ctx context.Context, id, request string, parent any) string {
	t.Helper()
	task, err := CreateTask(ctx, id, nil, "Task "+request, "Claude", NewTask{RequestID: request,
		Anchors: []any{SystemRoot}, Parent: parent})
	if err != nil {
		t.Fatal(err)
	}
	return jsonval.Str(task.Value("id"))
}

// sendPlan sends the model as it is now, edited by change, as the plan of a task; approve approves it at once.
func sendPlan(t *testing.T, ctx context.Context, id, task string, approve bool, change func(m jsonval.Dict)) jsonval.Dict {
	t.Helper()
	m, revision := currentModel(t, ctx, id)
	change(m)
	answer, err := ProposeUnits(ctx, id, m, "Claude", "Plan of "+task, revision, false,
		ProposeArgs{TaskID: task, NeedTask: true})
	if err != nil {
		t.Fatal(err)
	}
	draft := answer.Value("proposal").(jsonval.Dict)
	if approve {
		if _, err := Decide(ctx, draft.Value("id"), draft.Value("version"), "approve", "Owner", "", true); err != nil {
			t.Fatal(err)
		}
	}
	return draft
}

// changePlan is a task's plan draft, as the server keeps it, that changes the logic of a scenario from before to after.
func changePlan(id, task, scenario string, before, after any) jsonval.Dict {
	side := func(logic any) any {
		if logic == nil {
			return nil
		}
		return jsonval.NewDict("id", "w-"+scenario, "unit", jsonval.NewDict("id", scenario, "logic", logic))
	}
	return jsonval.NewDict("id", id, "status", "pending", "task_id", task, "changes", []any{
		jsonval.NewDict("kind", "node", "id", "w-"+scenario, "before", side(before), "after", side(after))})
}

// conflictOthers are the tasks a task conflicts with in an answer of ProjectConflicts.
func conflictOthers(work jsonval.Dict, task string) []string {
	entry, _ := work.Value("tasks").(jsonval.Dict).Value(task).(jsonval.Dict)
	var out []string
	for _, c := range Dicts(List(entry, "conflicts")) {
		out = append(out, Str(c, "other"))
	}
	return out
}

// A task and its subtask, and two subtasks of one task, are one change (related): they never conflict, even when
// they change the same step; two unrelated tasks that change it do.
func TestRelatedTasksNeverConflictOnTheSameStep(t *testing.T) {
	ctx := context.Background()
	task := func(id, parent string) jsonval.Dict {
		out := jsonval.NewDict("id", id, "label", "Task "+id, "status", "todo")
		if parent != "" {
			out.Set("parent", parent)
		}
		return out
	}
	data := jsonval.NewDict("nodes", []any{}, "edges", []any{}, "tasks", []any{
		task("a", ""), task("a-1", "a"), task("a-2", "a"), task("b", "")})
	base := logicOf(t, mergeBase)
	step := func(label string) jsonval.Dict { // the same step, "Policz sumę", changed in each task's own way
		after := logicOf(t, mergeBase)
		Dicts(List(after, "nodes"))[1].Set("l", label)
		return after
	}
	all := []any{
		changePlan("p-a", "a", "zamowienie", base, step("Sum in task a")),
		changePlan("p-a1", "a-1", "zamowienie", base, step("Sum in subtask a-1")),
		changePlan("p-a2", "a-2", "zamowienie", base, step("Sum in subtask a-2")),
		changePlan("p-b", "b", "zamowienie", base, step("Sum in task b")),
	}
	work := projectConflicts(ctx, data, all, nil)
	for _, pair := range [][2]string{{"a", "a-1"}, {"a-1", "a"}, {"a", "a-2"}, {"a-1", "a-2"}, {"a-2", "a-1"}} {
		if contains(conflictOthers(work, pair[0]), pair[1]) {
			t.Fatalf("related tasks %s and %s conflict: %s", pair[0], pair[1], JSON(work))
		}
	}
	for _, other := range []string{"a", "a-1", "a-2"} {
		if !contains(conflictOthers(work, "b"), other) || !contains(conflictOthers(work, other), "b") {
			t.Fatalf("unrelated tasks b and %s that change the same step do not conflict: %s", other, JSON(work))
		}
	}
}

// A plan draft names the other scenarios that run a step it changes (shared code), and never a scenario the plan
// changes itself.
func TestAPlanNamesTheOtherScenariosThatShareAStep(t *testing.T) {
	ctx, id := shopProject(t, func(m jsonval.Dict) {
		// edycja runs the same "Wczytaj koszyk" of OrderService as zamowienie
		shared := ojson.Clone(logicNode(t, scenarioLogic(t, m, "zamowienie"), "Wczytaj koszyk")).(jsonval.Dict)
		shared.Set("in", "s")
		shared.Delete("s")
		shared.Delete("line")
		logic := scenarioLogic(t, m, "edycja")
		logic.Set("nodes", append(List(logic, "nodes"), shared))
	})
	only := sendPlan(t, ctx, id, planTask(t, ctx, id, "r-only", nil), false, func(m jsonval.Dict) {
		relabel(t, m, "zamowienie", "Wczytaj koszyk", "Wczytaj koszyk z pamięci")
	})
	both := sendPlan(t, ctx, id, planTask(t, ctx, id, "r-both", nil), false, func(m jsonval.Dict) {
		relabel(t, m, "zamowienie", "Wczytaj koszyk", "Wczytaj koszyk z pamięci")
		relabel(t, m, "edycja", "200 OK", "200 OK z ETag")
	})
	drafts, err := UnitsDrafts(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	elsewhere := func(draft jsonval.Dict) string {
		for _, d := range Dicts(List(drafts, "drafts")) {
			if jsonval.Equal(d.Value("id"), draft.Value("id")) {
				return JSON(d.Value("elsewhere"))
			}
		}
		t.Fatalf("draft %v is not listed: %s", draft.Value("id"), JSON(drafts))
		return ""
	}
	if got := elsewhere(only); !strings.Contains(got, `"id":"edycja"`) || !strings.Contains(got, "Wczytaj koszyk") {
		t.Fatalf("a plan does not name the scenario that shares its step: %s", got)
	}
	if got := elsewhere(both); strings.Contains(got, `"edycja"`) {
		t.Fatalf("a plan names a scenario it changes itself as elsewhere: %s", got)
	}
}

// A merge keeps the lanes the plan added; a scenario one side gives its first logic while the other gives it too
// is a conflict, whose result is nil.
func TestAMergeKeepsNewLanesAndTwoFirstLogicsConflict(t *testing.T) {
	base := logicOf(t, mergeBase)
	ours := logicOf(t, mergeBase)
	ours.Set("lanes", append(List(ours, "lanes"), jsonval.NewDict("id", "B", "el", "b")))
	nodes := List(ours, "nodes")
	ours.Set("nodes", append([]any{nodes[0], jsonval.NewDict("t", "call", "in", "B", "l", "Ask the stock", "s", []any{int64(1)})},
		nodes[1:]...))
	theirs := logicOf(t, mergeBase)
	Dicts(List(theirs, "nodes"))[3].Set("l", "Zapisz w bazie")
	merged, conflicts := MergeLogic(base, ours, theirs)
	if len(conflicts) != 0 {
		t.Fatalf("changes in different places conflict: %v", conflicts)
	}
	text := JSON(merged)
	if !strings.Contains(text, `{"id":"B","el":"b"}`) || !strings.Contains(text, "Ask the stock") ||
		!strings.Contains(text, "Zapisz w bazie") {
		t.Fatalf("the merge lost the lane the plan added or a change: %s", text)
	}

	first := logicOf(t, `{"lanes":[{"id":"A","el":"a"}],"nodes":[{"t":"act","in":"A","l":"Plan's first step"}]}`)
	other := logicOf(t, `{"lanes":[{"id":"A","el":"a"}],"nodes":[{"t":"act","in":"A","l":"Main's first step"}]}`)
	got, conflicts := MergeLogic(nil, first, other)
	if len(conflicts) == 0 || got != nil {
		t.Fatalf("two first logics of a scenario merge: %s, conflicts %v", JSON(got), conflicts)
	}
	if conflicts[0].What != "added" || conflicts[0].Key != "/^" {
		t.Fatalf("two first logics conflict at the head of the logic, got %v", conflicts)
	}
	// a logic with no nodes the other side lays nothing over: the whole scenario is the conflict ("/")
	empty := logicOf(t, `{"lanes":[{"id":"A","el":"a"}],"nodes":[]}`)
	if got, conflicts := MergeLogic(nil, empty, other); got != nil || len(conflicts) != 1 || conflicts[0].Key != "/" {
		t.Fatalf("a first logic against a first logic without nodes: %s, conflicts %v", JSON(got), conflicts)
	}
	// the same first logic on both sides agrees
	if _, conflicts := MergeLogic(nil, first, first); len(conflicts) != 0 {
		t.Fatalf("the same first logic on both sides conflicts: %v", conflicts)
	}
}

// The refresh of a whole-model draft whose logic change stands in another step than main's change since merges both;
// a change of the same step stays a conflict and keeps main's.
func TestTheRefreshOfAModelDraftMergesLogicInOtherSteps(t *testing.T) {
	run := func(t *testing.T, mine, owners [2]string) (jsonval.Dict, any, context.Context, string) {
		ctx, id := shopProject(t, nil)
		m, revision := currentModel(t, ctx, id)
		relabel(t, m, "zamowienie", mine[0], mine[1])
		byID(List(m, "scenarios"), "koszyk").Set("d", "A text the draft also changes")
		answer, err := ProposeUnits(ctx, id, m, "agent-a", "My step", revision, false)
		if err != nil {
			t.Fatal(err)
		}
		draft := answer.Value("proposal").(jsonval.Dict)
		other, revision := currentModel(t, ctx, id)
		relabel(t, other, "zamowienie", owners[0], owners[1])
		if _, err := ProposeUnits(ctx, id, other, "Owner", "Owner's step", revision, true); err != nil {
			t.Fatal(err)
		}
		refreshed, err := Decide(ctx, draft.Value("id"), draft.Value("version"), "rebase", "Owner", "", false)
		if err != nil {
			t.Fatal(err)
		}
		return refreshed, draft.Value("version"), ctx, id
	}
	t.Run("other steps merge", func(t *testing.T) {
		refreshed, _, ctx, id := run(t, [2]string{"Adres i dostawa", "Adres, dostawa i NIP"},
			[2]string{"Zapisz płatność", "Zapisz płatność w bazie"})
		if c := modelConflicts(refreshed); len(c) != 0 {
			t.Fatalf("changes of other steps conflict: %s", JSON(c))
		}
		if _, err := Decide(ctx, refreshed.Value("id"), refreshed.Value("version"), "approve", "Owner", "", true); err != nil {
			t.Fatal(err)
		}
		now, _ := currentModel(t, ctx, id)
		text := JSON(scenarioLogic(t, now, "zamowienie"))
		if !strings.Contains(text, "Adres, dostawa i NIP") || !strings.Contains(text, "Zapisz płatność w bazie") {
			t.Fatalf("the refresh lost one of the two changes: %s", text)
		}
	})
	t.Run("the same step conflicts", func(t *testing.T) {
		refreshed, version, ctx, id := run(t, [2]string{"Wczytaj koszyk", "Wczytaj koszyk z pamięci"},
			[2]string{"Wczytaj koszyk", "Wczytaj koszyk z bazy"})
		// a change of the same step is a conflict of the scenario: the draft goes back to its author (TEN-139)
		wantSentBack(t, refreshed, nil, version, elementLabel(Item(Index(List(mustMap(t, ctx, id), "nodes")), "w-zamowienie")))
		now, _ := currentModel(t, ctx, id)
		if text := JSON(scenarioLogic(t, now, "zamowienie")); !strings.Contains(text, "Wczytaj koszyk z bazy") ||
			strings.Contains(text, "z pamięci") {
			t.Fatalf("the conflicting change overwrote main's: %s", text)
		}
		if d := Str(byID(List(now, "scenarios"), "koszyk"), "d"); d == "A text the draft also changes" {
			t.Fatalf("a part of a draft sent back reached the System: %q", d)
		}
	})
}

// A unit operation that changes the logic of a scenario in steps changed since the revision it was written on is
// refused and names those steps; one in other steps is laid over them.
func TestALogicOperationOnStepsChangedSinceIsRefused(t *testing.T) {
	ctx, id := shopProject(t, nil)
	m, revision := currentModel(t, ctx, id)
	relabel(t, m, "zamowienie", "Wczytaj koszyk", "Wczytaj koszyk z bazy")
	if _, err := ProposeUnits(ctx, id, m, "Owner", "Owner's step", revision, true); err != nil {
		t.Fatal(err)
	}
	written := func(from, to string) any { // the logic as the writer read it at the older revision, with one change
		old := shopModel(t)
		relabel(t, old, "zamowienie", from, to)
		return scenarioLogic(t, old, "zamowienie")
	}
	_, err := proposeChange(ctx, id, "agent-b", revision,
		op("update", "w-zamowienie", "values", values("logic", written("Wczytaj koszyk", "Wczytaj koszyk z pamięci"))))
	if !apperr.Is(err, apperr.Conflict) || !strings.Contains(err.Error(), "Wczytaj koszyk") ||
		!strings.Contains(err.Error(), "6. ") {
		t.Fatalf("a change of a step changed since: %v", err)
	}
	answer, err := proposeChange(ctx, id, "agent-b", revision,
		op("update", "w-zamowienie", "values", values("logic", written("Adres i dostawa", "Adres, dostawa i NIP"))))
	if err != nil {
		t.Fatalf("a change of another step: %v", err)
	}
	mustApprove(t, ctx, answer)
	now, _ := currentModel(t, ctx, id)
	if text := JSON(scenarioLogic(t, now, "zamowienie")); !strings.Contains(text, "Wczytaj koszyk z bazy") ||
		!strings.Contains(text, "Adres, dostawa i NIP") {
		t.Fatalf("the change in another step was not laid over the one since: %s", text)
	}
}

// The first plan of a scenario was made on no logic: PlanBefore is nil, so all of it counts as added; a later plan
// was made on the logic before it.
func TestPlanBeforeIsNilForTheFirstPlanOfAScenario(t *testing.T) {
	after := logicOf(t, mergeBase)
	if got := PlanBefore(changePlan("p", "t", "x", nil, after), "x"); got != nil {
		t.Fatalf("the first plan of a new scenario was made on %s", JSON(got))
	}
	noLogic := changePlan("p", "t", "x", nil, after)
	Dicts(List(noLogic, "changes"))[0].Set("before", jsonval.NewDict("id", "w-x", "unit", jsonval.NewDict("id", "x")))
	if got := PlanBefore(noLogic, "x"); got != nil {
		t.Fatalf("the first plan of a scenario without logic was made on %s", JSON(got))
	}
	touches := LogicTouches(PlanBefore(noLogic, "x"), after)
	if len(touches) != 1 || touches["/^"].What != "added" {
		t.Fatalf("the first plan does not count as all added: %v", touches)
	}
	before := logicOf(t, mergeBase)
	later := logicOf(t, mergeBase)
	Dicts(List(later, "nodes"))[0].Set("l", "Wczytaj koszyk klienta")
	if got := PlanBefore(changePlan("p", "t", "x", before, later), "x"); !SameLogic(got, before) {
		t.Fatalf("a later plan was made on %s, want the logic before it", JSON(got))
	}
}

// Taking back the plans of a canceled task keeps each element someone changed since the plan was approved and
// reverts the rest; a plan whose every element changed since is kept whole.
func TestTakingBackAPlanKeepsWhatChangedSince(t *testing.T) {
	ctx, id := shopProject(t, nil)
	original, _ := currentModel(t, ctx, id)
	desc := func(m jsonval.Dict, scenario string) string { return Str(byID(List(m, "scenarios"), scenario), "d") }
	setDesc := func(m jsonval.Dict, scenario, text string) { byID(List(m, "scenarios"), scenario).Set("d", text) }

	task := planTask(t, ctx, id, "r-cancel", nil)
	plan := sendPlan(t, ctx, id, task, true, func(m jsonval.Dict) {
		setDesc(m, "koszyk", "Planned cart")
		setDesc(m, "wysylka", "Planned shipping")
	})
	whole := planTask(t, ctx, id, "r-whole", nil)
	wholePlan := sendPlan(t, ctx, id, whole, true, func(m jsonval.Dict) { setDesc(m, "anulowanie", "Planned cancel") })
	// the owner changes one element of the first plan and the only element of the second since
	m, revision := currentModel(t, ctx, id)
	setDesc(m, "koszyk", "Owner's cart")
	setDesc(m, "anulowanie", "Owner's cancel")
	if _, err := ProposeUnits(ctx, id, m, "Owner", "Owner's texts", revision, true); err != nil {
		t.Fatal(err)
	}

	done, kept, err := RevertTaskPlans(ctx, id, task, "Tenetmap")
	if err != nil {
		t.Fatal(err)
	}
	if len(done) != 1 || done[0] != Str(plan, "id") || len(kept) != 0 {
		t.Fatalf("taken back %v, kept %v", done, kept)
	}
	now, _ := currentModel(t, ctx, id)
	if desc(now, "koszyk") != "Owner's cart" || desc(now, "wysylka") != desc(original, "wysylka") {
		t.Fatalf("taking back the plan: cart %q, shipping %q (was %q)", desc(now, "koszyk"), desc(now, "wysylka"),
			desc(original, "wysylka"))
	}

	done, kept, err = RevertTaskPlans(ctx, id, whole, "Tenetmap")
	if err != nil {
		t.Fatal(err)
	}
	if len(done) != 0 || len(kept) != 1 || kept[0] != Str(wholePlan, "id") {
		t.Fatalf("a plan changed again everywhere: taken back %v, kept %v", done, kept)
	}
	if now, _ := currentModel(t, ctx, id); desc(now, "anulowanie") != "Owner's cancel" {
		t.Fatalf("the owner's change was taken back: %q", desc(now, "anulowanie"))
	}
}

// mustMap is the stored document of a project.
func mustMap(t *testing.T, ctx context.Context, id string) jsonval.Dict {
	t.Helper()
	data, err := MapData(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

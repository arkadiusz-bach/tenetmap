package logicrepo

import (
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// insertBefore puts a new node before the first node labelled at, in whatever list of the logic it stands.
func insertBefore(nodes []any, at string, n jsonval.Dict) ([]any, bool) {
	for i, raw := range nodes {
		node, _ := raw.(jsonval.Dict)
		if node == nil {
			continue
		}
		if store.Str(node, "l") == at {
			n.Set("in", node.Value("in"))
			out := append(append(append([]any{}, nodes[:i]...), n), nodes[i:]...)
			return out, true
		}
		if do, ok := node.Value("do").([]any); ok {
			if out, ok := insertBefore(do, at, n); ok {
				node.Set("do", out)
				return nodes, true
			}
		}
		for _, b := range store.Dicts(store.List(node, "br")) {
			if do, ok := b.Value("do").([]any); ok {
				if out, ok := insertBefore(do, at, n); ok {
					b.Set("do", out)
					return nodes, true
				}
			}
		}
	}
	return nodes, false
}

// After the merge of another task, a plan whose steps main did not change moves onto main's new code by itself and
// its task is told; a plan that puts a step where main put one too is held: the scenario takes main's code, the task
// is asked to build its plan again, the conflict shows, and the drafts of the task wait (TEN-103).
func TestPlansMoveOrWaitAfterAMerge(t *testing.T) {
	ctx, id, f := setup(t)
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	planFor := func(request, label, before string, branch string) jsonval.Dict {
		task, err := store.CreateTask(ctx, id, nil, label, "Claude", store.NewTask{RequestID: request,
			Anchors: []any{store.SystemRoot}, Code: store.CodeGiven{Branch: branch}})
		if err != nil {
			t.Fatal(err)
		}
		units, _ := store.Units(ctx, id)
		plan := store.CopyDict(units.Value("units").(jsonval.Dict))
		done := false
		for _, sc := range store.Dicts(store.List(plan, "scenarios")) {
			if store.Str(sc, "id") == "zamowienie" {
				logic := sc.Value("logic").(jsonval.Dict)
				var nodes []any
				nodes, done = insertBefore(store.List(logic, "nodes"), before, jsonval.NewDict("t", "act", "l", label))
				logic.Set("nodes", nodes)
			}
		}
		if !done {
			t.Fatalf("no node %q in the logic", before)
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
		return task
	}
	has := func(text string) bool {
		u, _ := store.Units(ctx, id)
		return strings.Contains(store.JSON(u.Value("units")), text)
	}
	comments := func(task jsonval.Dict, text string) bool {
		data, _ := store.MapData(ctx, id)
		for _, e := range store.Dicts(store.List(data, "history")) {
			if e.Value("event") == "task_comment" && jsonval.Equal(e.Value("task_id"), task.Value("id")) &&
				strings.Contains(jsonval.Str(e.Value("comment")), text) {
				return true
			}
		}
		return false
	}
	far := planFor("r-far", "Zaplanowana płatność", "Rozpocznij płatność", "claude/far")
	near := planFor("r-near", "Zaplanowany limit", "Wczytaj koszyk", "claude/near")
	// both open tasks change zamowienie in different steps: no conflict between them
	work, err := store.ProjectConflicts(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(store.JSON(work), `"other":"`+jsonval.Str(far.Value("id"))) {
		t.Fatalf("plans in different steps conflict: %s", store.JSON(work))
	}
	if !strings.Contains(store.JSON(work), `"zamowienie"`) {
		t.Fatalf("the scenarios a task changes are not listed: %s", store.JSON(work))
	}
	// another task's merge puts a node before "Wczytaj koszyk" too
	edit := func(path, text string) string {
		if path != "api/orders/service.go" {
			return text
		}
		at := strings.Index(text, "\t// @logic call \"Wczytaj koszyk\"")
		return text[:at] + "\t// @logic act \"Policz rabat\"\n\t_ = 0\n" + text[at:]
	}
	f.add("anna/sklep", "main", sha('e'), tarball(t, dirEntries(t, shopCode, "anna-sklep-eee", edit)))
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	if !has("Policz rabat") || !has("Zaplanowana płatność") {
		t.Fatal("the plan in other steps did not move onto main's new code")
	}
	if has("Zaplanowany limit") {
		t.Fatal("a plan that meets main's change still stands in the plan")
	}
	if !comments(far, "moved onto the new code of main") {
		t.Error("the task whose plan moved is not told")
	}
	if !comments(near, "Conflict with main") {
		t.Error("the task whose plan meets main is not asked to build it again")
	}
	// the server's comments keep their template for the reader's language (TEN-103)
	data, _ := store.MapData(ctx, id)
	for _, e := range store.Dicts(store.List(data, "history")) {
		if e.Value("event") == "task_comment" && e.Value("actor") == WatchActor {
			if local, _ := e.Value("i18n").(jsonval.Dict); local == nil || !strings.Contains(jsonval.Str(local.Value("text")), "{") {
				t.Fatalf("a comment of the server without its template: %s", store.JSON(e))
			}
		}
	}
	// the moved plan stands on main now: the view counts it against main's code
	all, _ := store.Proposals(ctx, id)
	for _, p := range store.Dicts(all) {
		if jsonval.Equal(p.Value("task_id"), far.Value("id")) && store.TaskPlan(p) {
			if before := store.JSON(store.PlanBefore(p, "zamowienie")); !strings.Contains(before, "Policz rabat") {
				t.Fatalf("the moved plan does not stand on main: %s", before)
			}
		}
	}
	work, _ = store.ProjectConflicts(ctx, id)
	tasks := work.Value("tasks").(jsonval.Dict)
	entry, _ := tasks.Value(jsonval.Str(near.Value("id"))).(jsonval.Dict)
	if entry == nil || !strings.Contains(store.JSON(entry.Value("conflicts")), `"main":true`) {
		t.Fatalf("the held plan shows no conflict with main: %s", store.JSON(work))
	}
	if far, _ := tasks.Value(jsonval.Str(far.Value("id"))).(jsonval.Dict); far != nil && len(store.List(far, "conflicts")) > 0 {
		t.Fatalf("the moved plan shows a conflict: %s", store.JSON(far))
	}
	// the code of the held task waits: its draft cannot be approved until the plan is built again
	own := func(path, text string) string {
		text = edit(path, text)
		if path != "api/orders/service.go" {
			return text
		}
		at := strings.Index(text, "\t// @logic call \"Wczytaj koszyk\"")
		return text[:at] + "\t// @logic act \"Zaplanowany limit\"\n\t_ = 1\n" + text[at:]
	}
	f.add("anna/sklep", "claude/near", sha('f'), tarball(t, dirEntries(t, shopCode, "anna-sklep-fff", own)))
	out, err := Generate(ctx, Request{ProjectID: id, TaskID: near.Value("id"), Actor: "Claude"}, false)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := out.Value("proposal").(jsonval.Dict)
	if p == nil {
		t.Fatalf("the held task's branch gave no draft: %s", store.JSON(out))
	}
	if _, err := store.Decide(ctx, p.Value("id"), p.Value("version"), "approve", "Owner", "", true); !apperr.Is(err, apperr.Conflict) ||
		!strings.Contains(err.Error(), "Conflict with main") {
		t.Fatalf("the code of a held task was approved: %v", err)
	}
	// the next generation of the same main tells the task nothing new
	before := 0
	data, _ = store.MapData(ctx, id)
	for _, e := range store.Dicts(store.List(data, "history")) {
		if e.Value("event") == "task_comment" && strings.Contains(jsonval.Str(e.Value("comment")), "Conflict with main") {
			before++
		}
	}
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	data, _ = store.MapData(ctx, id)
	after := 0
	for _, e := range store.Dicts(store.List(data, "history")) {
		if e.Value("event") == "task_comment" && strings.Contains(jsonval.Str(e.Value("comment")), "Conflict with main") {
			after++
		}
	}
	if after != before {
		t.Fatalf("the same conflict was told again: %d → %d", before, after)
	}
}

// Two open tasks whose plans put a step in the same place conflict with each other before anything is merged.
func TestTwoTasksChangingTheSameStepConflict(t *testing.T) {
	ctx, id, _ := setup(t)
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	pending := func(request, label string) jsonval.Dict {
		task, err := store.CreateTask(ctx, id, nil, label, "Claude", store.NewTask{RequestID: request,
			Anchors: []any{store.SystemRoot}})
		if err != nil {
			t.Fatal(err)
		}
		units, _ := store.Units(ctx, id)
		plan := store.CopyDict(units.Value("units").(jsonval.Dict))
		for _, sc := range store.Dicts(store.List(plan, "scenarios")) {
			if store.Str(sc, "id") == "zamowienie" {
				logic := sc.Value("logic").(jsonval.Dict)
				nodes, _ := insertBefore(store.List(logic, "nodes"), "Wczytaj koszyk", jsonval.NewDict("t", "act", "l", label))
				logic.Set("nodes", nodes)
			}
		}
		if _, err := store.ProposeUnits(ctx, id, plan, "Claude", "Plan", units.Value("revision"), false,
			store.ProposeArgs{TaskID: task.Value("id"), NeedTask: true}); err != nil {
			t.Fatal(err)
		}
		return task
	}
	a := pending("r-a", "Sprawdź kupon")
	b := pending("r-b", "Sprawdź limit")
	work, err := store.ProjectConflicts(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	tasks := work.Value("tasks").(jsonval.Dict)
	// both put their step at the start of the steps of "Utwórz zamówienie" (before "Wczytaj koszyk"): the conflict
	// names that step, and the step each adds there
	labels := map[string]string{jsonval.Str(a.Value("id")): "Sprawdź kupon", jsonval.Str(b.Value("id")): "Sprawdź limit"}
	for _, pair := range [][2]jsonval.Dict{{a, b}, {b, a}} {
		entry, _ := tasks.Value(jsonval.Str(pair[0].Value("id"))).(jsonval.Dict)
		text := store.JSON(entry)
		var conflicts []jsonval.Dict
		if entry != nil {
			conflicts = store.Dicts(store.List(entry, "conflicts"))
		}
		if len(conflicts) != 1 || store.Str(conflicts[0], "other") != jsonval.Str(pair[1].Value("id")) ||
			store.Str(conflicts[0], "scenario") != "zamowienie" || conflicts[0].Value("main") != false {
			t.Fatalf("task %v does not show its conflict with %v: %s", pair[0].Value("id"), pair[1].Value("id"), text)
		}
		steps := store.Dicts(store.List(conflicts[0], "steps"))
		if len(steps) != 1 || store.Str(steps[0], "label") != "Utwórz zamówienie" || store.Str(steps[0], "what") != "added" ||
			store.Str(steps[0], "new") != labels[jsonval.Str(pair[0].Value("id"))] {
			t.Fatalf("the conflict of task %v does not name the step both change: %s", pair[0].Value("id"), text)
		}
	}
	// the drafts list carries the same, for the cards
	listed, _ := store.UnitsDrafts(ctx, id)
	if !strings.Contains(store.JSON(listed.Value("tasks")), jsonval.Str(b.Value("id"))) {
		t.Fatalf("the drafts list does not carry the conflicts: %s", store.JSON(listed.Value("tasks")))
	}
}

// A task's plan waiting for a decision is written again on the System after main wrote itself, merged with main's
// change in other steps, and its task is told (TEN-103).
func TestAWaitingPlanMovesOntoMainByItself(t *testing.T) {
	ctx, id, f := setup(t)
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	task, err := store.CreateTask(ctx, id, nil, "Płatność", "Claude", store.NewTask{RequestID: "r-w",
		Anchors: []any{store.SystemRoot}})
	if err != nil {
		t.Fatal(err)
	}
	units, _ := store.Units(ctx, id)
	var logic jsonval.Dict
	for _, sc := range store.Dicts(store.List(units.Value("units").(jsonval.Dict), "scenarios")) {
		if store.Str(sc, "id") == "zamowienie" {
			logic = store.CopyDict(sc.Value("logic").(jsonval.Dict))
		}
	}
	nodes, ok := insertBefore(store.List(logic, "nodes"), "Rozpocznij płatność", jsonval.NewDict("t", "act", "l", "Sprawdź bramkę"))
	if !ok {
		t.Fatal("no step Rozpocznij płatność")
	}
	logic.Set("nodes", nodes)
	answer, err := store.ProposeUnitChange(ctx, id, "Claude", store.UnitChange{Reason: "Plan", Expected: units.Value("revision"),
		TaskID: task.Value("id"), NeedTask: true, Operations: []any{jsonval.NewDict("op", "update", "address", "w-zamowienie",
			"values", jsonval.NewDict("logic", logic))}})
	if err != nil {
		t.Fatal(err)
	}
	draft := answer.Value("proposal").(jsonval.Dict)
	edit := func(path, text string) string {
		if path != "api/orders/service.go" {
			return text
		}
		at := strings.Index(text, "\t// @logic call \"Wczytaj koszyk\"")
		return text[:at] + "\t// @logic act \"Policz rabat\"\n\t_ = 0\n" + text[at:]
	}
	f.add("anna/sklep", "main", sha('e'), tarball(t, dirEntries(t, shopCode, "anna-sklep-eee", edit)))
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	moved, err := store.Proposal(ctx, draft.Value("id"), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := store.MapData(ctx, id)
	if jsonval.IntOr(moved.Value("version"), 0) < 2 || !jsonval.Equal(moved.Value("base_revision"), data.Value("revision")) {
		t.Fatalf("the waiting plan was not written again: version %v base %v now %v", moved.Value("version"),
			moved.Value("base_revision"), data.Value("revision"))
	}
	after, _ := store.PlanLogic(moved, "zamowienie")
	if text := store.JSON(after); !strings.Contains(text, "Sprawdź bramkę") || !strings.Contains(text, "Policz rabat") {
		t.Fatalf("the moved plan lost one of the changes: %s", text)
	}
	if _, err := store.Decide(ctx, moved.Value("id"), moved.Value("version"), "approve", "Owner", "", true); err != nil {
		t.Fatalf("the moved plan cannot be approved: %v", err)
	}
}

// renameNode gives the first node labelled from the label to, in whatever list of the logic it stands.
func renameNode(nodes []any, from, to string) bool {
	for _, raw := range nodes {
		node, _ := raw.(jsonval.Dict)
		if node == nil {
			continue
		}
		if store.Str(node, "l") == from {
			node.Set("l", to)
			return true
		}
		if do, ok := node.Value("do").([]any); ok && renameNode(do, from, to) {
			return true
		}
		for _, b := range store.Dicts(store.List(node, "br")) {
			if do, ok := b.Value("do").([]any); ok && renameNode(do, from, to) {
				return true
			}
		}
	}
	return false
}

// The plan of a task approved second is made on the System with the first plan in it. It is no conflict with main,
// it meets the first plan on the step both rename, and after a merge elsewhere both plans move onto main (TEN-103).
func TestStackedPlansMeetEachOtherNotMain(t *testing.T) {
	ctx, id, f := setup(t)
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	approved := func(request, label, from, to string) jsonval.Dict {
		task, err := store.CreateTask(ctx, id, nil, label, "Claude", store.NewTask{RequestID: request,
			Anchors: []any{store.SystemRoot}})
		if err != nil {
			t.Fatal(err)
		}
		units, _ := store.Units(ctx, id)
		plan := store.CopyDict(units.Value("units").(jsonval.Dict))
		for _, sc := range store.Dicts(store.List(plan, "scenarios")) {
			if store.Str(sc, "id") == "zamowienie" {
				logic := sc.Value("logic").(jsonval.Dict)
				nodes, ok := insertBefore(store.List(logic, "nodes"), from, jsonval.NewDict("t", "act", "l", label))
				if !ok || !renameNode(nodes, from, to) {
					t.Fatalf("no node %q", from)
				}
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
		return task
	}
	a := approved("r-a", "Policz rabat", "Rozpocznij płatność", "Rozpocznij płatność z rabatem")
	b := approved("r-b", "Zapisz w logu", "Rozpocznij płatność z rabatem", "Rozpocznij płatność odroczoną")
	work, err := store.ProjectConflicts(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	text := store.JSON(work)
	if strings.Contains(text, `"main":true`) {
		t.Fatalf("a plan made on another plan conflicts with main: %s", text)
	}
	entry, _ := work.Value("tasks").(jsonval.Dict).Value(jsonval.Str(b.Value("id"))).(jsonval.Dict)
	if entry == nil || !strings.Contains(store.JSON(entry), `"other":"`+jsonval.Str(a.Value("id"))+`"`) ||
		!strings.Contains(store.JSON(entry), "Rozpocznij płatność") {
		t.Fatalf("the second plan does not meet the first on the renamed step: %s", text)
	}
	// a merge elsewhere: both plans stay in the System, on main's new code
	edit := func(path, text string) string {
		if path != "api/orders/service.go" {
			return text
		}
		at := strings.Index(text, "\t// @logic call \"Wczytaj koszyk\"")
		return text[:at] + "\t// @logic act \"Sprawdź adres\"\n\t_ = 0\n" + text[at:]
	}
	f.add("anna/sklep", "main", sha('e'), tarball(t, dirEntries(t, shopCode, "anna-sklep-eee", edit)))
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	units, _ := store.Units(ctx, id)
	got := store.JSON(units.Value("units"))
	for _, want := range []string{"Sprawdź adres", "Policz rabat", "Zapisz w logu", "Rozpocznij płatność odroczoną"} {
		if !strings.Contains(got, want) {
			t.Fatalf("after the merge the System lacks %q", want)
		}
	}
	if work, _ := store.ProjectConflicts(ctx, id); strings.Contains(store.JSON(work), `"main":true`) {
		t.Fatalf("plans that moved conflict with main: %s", store.JSON(work))
	}
}

// A branch is counted from the main it started from: a merge of a third task to main is no change of two branches
// that do not have it yet, so it makes no conflict between them; a branch that took main's change counts from it.
func TestBranchesCountFromTheirBase(t *testing.T) {
	ctx, id, f := setup(t)
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	before := func(at, line string) func(string, string) string {
		return func(path, text string) string {
			if path != "api/orders/service.go" {
				return text
			}
			i := strings.Index(text, at)
			return text[:i] + line + text[i:]
		}
	}
	both := func(a, b func(string, string) string) func(string, string) string {
		return func(path, text string) string { return b(path, a(path, text)) }
	}
	cart := before("\t// @logic call \"Wczytaj koszyk\"", "\t// @logic act \"Policz rabat\"\n\t_ = 0\n")
	pay := before("\t// @logic call \"Rozpocznij płatność\"", "\t// @logic act \"Zapisz w logu\"\n\t_ = 0\n")
	addr := before("\t// @logic loop \"dla każdej pozycji koszyka\"", "\t// @logic act \"Sprawdź adres\"\n\t_ = 0\n")
	branch := func(request, ref string, c byte, edit func(string, string) string) jsonval.Dict {
		task, err := store.CreateTask(ctx, id, nil, ref, "Claude", store.NewTask{RequestID: request,
			Anchors: []any{store.SystemRoot}, Code: store.CodeGiven{Branch: ref}})
		if err != nil {
			t.Fatal(err)
		}
		f.add("anna/sklep", ref, sha(c), tarball(t, dirEntries(t, shopCode, "anna-sklep-"+string(c), edit)))
		if _, err := Generate(ctx, Request{ProjectID: id, TaskID: task.Value("id"), Actor: "Claude"}, false); err != nil {
			t.Fatal(err)
		}
		return task
	}
	a := branch("r-a", "claude/a", 'b', cart)
	branch("r-b", "claude/b", 'c', pay)
	f.add("anna/sklep", "main", sha('d'), tarball(t, dirEntries(t, shopCode, "anna-sklep-ddd", addr)))
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	work, _ := store.ProjectConflicts(ctx, id)
	if strings.Contains(store.JSON(work), `"other":"`) {
		t.Fatalf("main's change is taken for a change of both branches: %s", store.JSON(work))
	}
	// the counts of the branch's draft are the task's own: nothing removed, though main got a step the branch has not
	listed, _ := store.UnitsDrafts(ctx, id)
	for _, d := range store.Dicts(store.List(listed, "drafts")) {
		if jsonval.Equal(d.Value("task_id"), a.Value("id")) && d.Value("logic_source") != nil {
			for _, sc := range store.Dicts(store.List(d, "scenarios")) {
				if jsonval.IntOr(sc.Value("removed"), 0) != 0 || jsonval.IntOr(sc.Value("added"), 0) != 1 {
					t.Fatalf("the branch's draft counts what main got since: %s", store.JSON(sc))
				}
			}
		}
	}
	// the branch merged with main: its next draft counts from main now, and still meets no one
	f.add("anna/sklep", "claude/a", sha('e'), tarball(t, dirEntries(t, shopCode, "anna-sklep-eee", both(addr, cart))))
	if _, err := Generate(ctx, Request{ProjectID: id, TaskID: a.Value("id"), Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	work, _ = store.ProjectConflicts(ctx, id)
	if strings.Contains(store.JSON(work), `"other":"`) {
		t.Fatalf("a branch merged with main conflicts: %s", store.JSON(work))
	}
	entry, _ := work.Value("tasks").(jsonval.Dict).Value(jsonval.Str(a.Value("id"))).(jsonval.Dict)
	if entry == nil || store.JSON(entry.Value("scenarios")) == "[]" {
		t.Fatalf("the merged branch lost its change: %s", store.JSON(work))
	}
}

// The merge of a task's own branch is no conflict with its plan, even where the code says a step otherwise than the
// plan drew it: main's change is the task's own, so the plan is not held and the task's drafts do not wait (TEN-103).
func TestAMergedTaskIsNotHeldByItsOwnCode(t *testing.T) {
	ctx, id, f := setup(t)
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	task, err := store.CreateTask(ctx, id, nil, "Rabat", "Claude", store.NewTask{RequestID: "r-own",
		Anchors: []any{store.SystemRoot}, Code: store.CodeGiven{Branch: "claude/own"}})
	if err != nil {
		t.Fatal(err)
	}
	units, _ := store.Units(ctx, id)
	plan := store.CopyDict(units.Value("units").(jsonval.Dict))
	for _, sc := range store.Dicts(store.List(plan, "scenarios")) {
		if store.Str(sc, "id") == "zamowienie" {
			logic := sc.Value("logic").(jsonval.Dict)
			nodes, _ := insertBefore(store.List(logic, "nodes"), "Wczytaj koszyk", jsonval.NewDict("t", "act", "l", "Policz rabat"))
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
	// the code names the step otherwise than the plan
	edit := func(path, text string) string {
		if path != "api/orders/service.go" {
			return text
		}
		at := strings.Index(text, "\t// @logic call \"Wczytaj koszyk\"")
		return text[:at] + "\t// @logic act \"Policz rabat z kuponu\"\n\t_ = 0\n" + text[at:]
	}
	f.add("anna/sklep", "claude/own", sha('e'), tarball(t, dirEntries(t, shopCode, "anna-sklep-eee", edit)))
	out, err := Generate(ctx, Request{ProjectID: id, TaskID: task.Value("id"), Actor: "Claude"}, false)
	if err != nil {
		t.Fatal(err)
	}
	code, _ := out.Value("proposal").(jsonval.Dict)
	if code == nil {
		t.Fatalf("the task's branch gave no draft: %s", store.JSON(out))
	}
	// the branch is merged: main is the branch's code
	f.add("anna/sklep", "main", sha('e'), tarball(t, dirEntries(t, shopCode, "anna-sklep-eee", edit)))
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	work, _ := store.ProjectConflicts(ctx, id)
	if strings.Contains(store.JSON(work), `"main":true`) {
		t.Fatalf("a merged task conflicts with its own code: %s", store.JSON(work))
	}
	if _, err := store.Decide(ctx, code.Value("id"), code.Value("version"), "approve", "Owner", "", true); err != nil {
		t.Fatalf("the merged task's code cannot be approved: %v", err)
	}
}

// A plan waiting for a decision that meets another task's approved plan names that task, not main, and waits for a
// new version of the plan (TEN-103).
func TestAWaitingPlanNamesTheTaskItMeets(t *testing.T) {
	ctx, id, _ := setup(t)
	if _, err := Generate(ctx, Request{ProjectID: id, Actor: "Claude"}, false); err != nil {
		t.Fatal(err)
	}
	propose := func(request, to string) (jsonval.Dict, jsonval.Dict) {
		task, err := store.CreateTask(ctx, id, nil, to, "Claude", store.NewTask{RequestID: request,
			Anchors: []any{store.SystemRoot}})
		if err != nil {
			t.Fatal(err)
		}
		units, _ := store.Units(ctx, id)
		plan := store.CopyDict(units.Value("units").(jsonval.Dict))
		for _, sc := range store.Dicts(store.List(plan, "scenarios")) {
			if store.Str(sc, "id") == "zamowienie" && !renameNode(store.List(sc.Value("logic").(jsonval.Dict), "nodes"), "Rozpocznij płatność", to) {
				t.Fatal("no step Rozpocznij płatność")
			}
		}
		answer, err := store.ProposeUnits(ctx, id, plan, "Claude", "Plan", units.Value("revision"), false,
			store.ProposeArgs{TaskID: task.Value("id"), NeedTask: true})
		if err != nil {
			t.Fatal(err)
		}
		return task, answer.Value("proposal").(jsonval.Dict)
	}
	a, pa := propose("r-a", "Rozpocznij płatność z rabatem")
	_, pb := propose("r-b", "Rozpocznij płatność odroczoną")
	if _, err := store.Decide(ctx, pa.Value("id"), pa.Value("version"), "approve", "Owner", "", true); err != nil {
		t.Fatal(err)
	}
	work, _ := store.ProjectConflicts(ctx, id)
	text := store.JSON(work)
	if strings.Contains(text, `"main":true`) || !strings.Contains(text, `"other":"`+jsonval.Str(a.Value("id"))+`"`) {
		t.Fatalf("the waiting plan does not name the task it meets: %s", text)
	}
	_, err := store.Decide(ctx, pb.Value("id"), pb.Value("version"), "approve", "Owner", "", true)
	if err == nil || !strings.Contains(err.Error(), jsonval.Str(a.Value("id"))) || strings.Contains(err.Error(), "Conflict with main") {
		t.Fatalf("the waiting plan's approval does not name the task it meets: %v", err)
	}
}

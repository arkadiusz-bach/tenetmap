package team

// Tests of the planning data of a project: cycles, milestones, the about card, status updates, saved views, the
// task fields cycle and milestone, and the list of work across projects.

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// withoutID is an object as JSON with its random id replaced by its prefix, so a test can compare it whole.
func withoutID(t *testing.T, item jsonval.Dict, prefix string) string {
	t.Helper()
	id := jsonval.Str(item.Value("id"))
	if !regexp.MustCompile(`^` + prefix + `-[0-9a-f]{8}$`).MatchString(id) {
		t.Fatalf("id %q is not %s-<8 hex digits>", id, prefix)
	}
	return strings.Replace(ojson.DumpsCompact(item), id, prefix, 1)
}

func TestCyclesAreNumberedAndNeverOverlap(t *testing.T) {
	ctx := openDemo(t)
	first := must(SaveCycle(ctx, "orders", me, values("name", " Sprint 1 ", "start", "2026-01-05", "end", "2026-01-18")))(t)
	if got := withoutID(t, first, "cy"); got != `{"id":"cy","number":1,"name":"Sprint 1","start":"2026-01-05","end":"2026-01-18"}` {
		t.Fatalf("first cycle: %s", got)
	}
	second := must(SaveCycle(ctx, "orders", me, values("start", "2026-01-19", "end", "2026-02-01")))(t)
	if got := withoutID(t, second, "cy"); got != `{"id":"cy","number":2,"start":"2026-01-19","end":"2026-02-01"}` {
		t.Fatalf("second cycle: %s", got)
	}
	_, err := SaveCycle(ctx, "orders", me, values("start", "2026-01-18", "end", "2026-01-25"))
	wantError(t, err, apperr.Conflict, "This iteration overlaps iteration 1.")
	_, err = SaveCycle(ctx, "orders", me, values("id", first.Value("id"), "end", "2026-01-19"))
	wantError(t, err, apperr.Conflict, "This iteration overlaps iteration 2.")
	_, err = SaveCycle(ctx, "orders", me, values("start", "2026-03-10", "end", "2026-03-01"))
	wantError(t, err, apperr.Invalid, "An iteration ends on or after its start.")
	_, err = SaveCycle(ctx, "orders", me, values("start", "2026-03-01"))
	wantError(t, err, apperr.Invalid, "The date “end” has the format YYYY-MM-DD.")
	_, err = SaveCycle(ctx, "orders", me, values("start", "2026-03-01", "end", "2026-03-14", "name", strings.Repeat("x", 81)))
	wantError(t, err, apperr.Invalid, "The name of an iteration has at most 80 characters.")
	_, err = SaveCycle(ctx, "orders", me, values("start", "2026-03-01", "end", "2026-03-14", "goal", "Ship"))
	wantError(t, err, apperr.Invalid, "An iteration has the fields id, name, start and end.")
	_, err = SaveCycle(ctx, "orders", me, values("id", "cy-00000000", "name", "Gone"))
	wantError(t, err, apperr.NotFound, "Iteration cy-00000000 not found.")

	renamed := must(SaveCycle(ctx, "orders", me, values("id", first.Value("id"), "name", "", "end", "2026-01-17")))(t)
	if got := withoutID(t, renamed, "cy"); got != `{"id":"cy","number":1,"start":"2026-01-05","end":"2026-01-17"}` {
		t.Fatalf("an update keeps the number and drops an empty name: %s", got)
	}
	must(DeleteCycle(ctx, "orders", me, first.Value("id")))(t)
	third := must(SaveCycle(ctx, "orders", me, values("start", "2026-02-02", "end", "2026-02-15")))(t)
	if third.Value("number") != int64(3) {
		t.Fatalf("the next cycle after cycle 2 is %v", third.Value("number"))
	}
}

func TestADeletedCycleNeverGivesItsNumberBack(t *testing.T) {
	ctx := openDemo(t)
	must(SaveCycle(ctx, "orders", me, values("start", "2026-01-05", "end", "2026-01-18")))(t)
	second := must(SaveCycle(ctx, "orders", me, values("start", "2026-01-19", "end", "2026-02-01")))(t)
	must(DeleteCycle(ctx, "orders", me, second.Value("id")))(t)
	third := must(SaveCycle(ctx, "orders", me, values("start", "2026-01-19", "end", "2026-02-01")))(t)
	if third.Value("number") != int64(3) {
		t.Fatalf("after deleting cycle 2 the next cycle is %v", third.Value("number"))
	}
	must(SetBoard(ctx, "orders", me, jsonval.NewDict("todo", int64(4)), nil))(t)
	if got := ojson.DumpsCompact(document(t, ctx).Value("board")); got != `{"wip":{"todo":4},"wip_per_owner":null,"last_cycle":3}` {
		t.Fatalf("stored board: %s", got)
	}
	// A document from before the counter starts it from its highest cycle.
	changeDocument(t, ctx, func(data jsonval.Dict) {
		data.Delete("board")
		data.Value("cycles").([]any)[1].(jsonval.Dict).Set("number", int64(7))
	})
	next := must(SaveCycle(ctx, "orders", me, values("start", "2026-02-02", "end", "2026-02-15")))(t)
	if next.Value("number") != int64(8) {
		t.Fatalf("after cycle 7 without a counter the next cycle is %v", next.Value("number"))
	}
}

// A hand-edited import can carry a counter below one of its cycles; a new cycle still never repeats a number.
func TestANewCycleIsNumberedAboveEveryCycleEvenWithALowCounter(t *testing.T) {
	ctx := openDemo(t)
	must(SaveCycle(ctx, "orders", me, values("start", "2026-01-05", "end", "2026-01-18")))(t)
	must(SaveCycle(ctx, "orders", me, values("start", "2026-01-19", "end", "2026-02-01")))(t)
	changeDocument(t, ctx, func(data jsonval.Dict) {
		data.Value("cycles").([]any)[1].(jsonval.Dict).Set("number", int64(5))
		store.SetCounter(data, "last_cycle", 1)
	})
	next := must(SaveCycle(ctx, "orders", me, values("start", "2026-02-02", "end", "2026-02-15")))(t)
	if next.Value("number") != int64(6) {
		t.Fatalf("after cycle 5 with a counter of 1 the next cycle is %v", next.Value("number"))
	}
	if n, _ := store.Counter(document(t, ctx), "last_cycle"); n != 6 {
		t.Fatalf("the counter after cycle 6 is %d", n)
	}
	// A counter above every cycle (a deleted cycle's number) still wins.
	changeDocument(t, ctx, func(data jsonval.Dict) { store.SetCounter(data, "last_cycle", 9) })
	if again := must(SaveCycle(ctx, "orders", me, values("start", "2026-02-16", "end", "2026-03-01")))(t); again.Value("number") != int64(10) {
		t.Fatalf("after a counter of 9 the next cycle is %v", again.Value("number"))
	}
}

func TestDeletingACycleOrMilestoneLeavesNoTaskPointingAtIt(t *testing.T) {
	ctx := openDemo(t)
	cycle := must(SaveCycle(ctx, "orders", me, values("start", "2026-01-05", "end", "2026-01-18")))(t)
	milestone := must(SaveMilestone(ctx, "orders", me, values("name", "Beta")))(t)
	added := must(AddTask(ctx, "orders", me, "Planned work", []any{"cart"}, nil,
		values("cycle", cycle.Value("id"), "milestone", milestone.Value("id"))))(t)
	must(EditTask(ctx, "orders", "t-retry", me, values("cycle", cycle.Value("id"), "milestone", milestone.Value("id")), nil))(t)
	if got := ojson.DumpsCompact(lastEvent(t, ctx).Value("before_after")); !strings.Contains(got, `"cycle":[null,"`) {
		t.Fatalf("the edit event keeps the old and new cycle: %s", got)
	}
	_, err := EditTask(ctx, "orders", "t-auth", me, values("cycle", "cy-00000000"), nil)
	wantError(t, err, apperr.Invalid, "Iteration cy-00000000 not found.")
	_, err = AddTask(ctx, "orders", me, "Lost", []any{"cart"}, nil, values("milestone", "ms-00000000"))
	wantError(t, err, apperr.Invalid, "Milestone ms-00000000 not found.")
	trashed := must(AddTask(ctx, "orders", me, "Deleted for now", []any{"cart"}, nil,
		values("cycle", cycle.Value("id"), "milestone", milestone.Value("id"))))(t)
	must(DeleteTask(ctx, "orders", trashed.Value("id"), me, nil))(t)

	result := must(DeleteCycle(ctx, "orders", me, cycle.Value("id")))(t)
	if got := ojson.DumpsCompact(result); got != `{"deleted":"`+jsonval.Str(cycle.Value("id"))+`","tasks":["t-retry","`+
		jsonval.Str(added.Value("id"))+`"]}` {
		t.Fatalf("delete cycle: %s", got)
	}
	must(DeleteMilestone(ctx, "orders", me, milestone.Value("id")))(t)
	must(RestoreTask(ctx, "orders", trashed.Value("id"), me))(t)
	data := document(t, ctx)
	for _, item := range store.Dicts(store.List(data, "tasks")) {
		if store.Has(item, "cycle") || store.Has(item, "milestone") {
			t.Fatalf("task %s still points at a deleted cycle or milestone", item.Value("id"))
		}
	}
	for _, key := range []string{"cycles", "milestones"} {
		if store.Has(data, key) {
			t.Fatalf("an empty %s list stays in the document", key)
		}
	}
}

// A task restored from the trash after its iteration was completed comes back without the iteration when it is not
// finished, since the close moved the iteration's unfinished work on; a finished task keeps the iteration it was
// finished in. Leaving the iteration is an edit in the history, after the restore, so the iteration's report still
// finds the task in it before then.
func TestARestoredTaskLeavesACompletedIterationUnlessItIsFinished(t *testing.T) {
	ctx := openDemo(t)
	ids := iterations(t, ctx, "2026-11-30", "2026-12-13", "2026-12-14", "2026-12-27")
	unfinished := jsonval.Str(must(AddTask(ctx, "orders", me, "Deleted for now", []any{"cart"}, nil,
		values("cycle", ids[0])))(t).Value("id"))
	inIteration(t, ctx, ids[0], "t-cart") // a done task
	for _, id := range []string{unfinished, "t-cart"} {
		must(DeleteTask(ctx, "orders", id, me, nil))(t)
	}
	fixToday(t, "2026-12-13")
	must(CompleteCycle(ctx, "orders", me, values("cycle_id", ids[0])))(t)
	// The events of a restore, with the fields the report reads.
	restoreEvents := func(count int) string {
		t.Helper()
		history := store.Dicts(store.List(document(t, ctx), "history"))
		var out []string
		for _, event := range history[len(history)-count:] {
			out = append(out, ojson.DumpsCompact(pick(event, "event", "actor", "task_id", "label", "fields",
				"before_after")))
		}
		return strings.Join(out, "\n")
	}

	if restored := must(RestoreTask(ctx, "orders", unfinished, me))(t); store.Has(restored, "cycle") ||
		store.Has(task(t, ctx, unfinished), "cycle") {
		t.Fatalf("the unfinished task came back into the completed iteration: %s", ojson.DumpsCompact(restored))
	}
	if got, want := restoreEvents(2), `{"event":"task_restored","actor":"`+me+`","task_id":"`+unfinished+
		`","label":"Deleted for now"}`+"\n"+`{"event":"task_edited","actor":"`+me+`","task_id":"`+unfinished+
		`","label":"Deleted for now","fields":["cycle"],"before_after":{"cycle":["`+ids[0]+`",null]}}`; got != want {
		t.Fatalf("the history of the restore:\n%s\nwant:\n%s", got, want)
	}
	if restored := must(RestoreTask(ctx, "orders", "t-cart", me))(t); restored.Value("status") != "done" ||
		restored.Value("cycle") != ids[0] {
		t.Fatalf("the done task came back as %s", ojson.DumpsCompact(restored))
	}
	if got := restoreEvents(1); got != `{"event":"task_restored","actor":"`+me+`","task_id":"t-cart","label":"`+
		jsonval.Str(task(t, ctx, "t-cart").Value("label"))+`"}` {
		t.Fatalf("the restore of the done task wrote %s", got)
	}
}

// The trash keeps a deleted task for TrashDays days, but the report of a completed iteration replays the history for
// ever: the task_deleted event keeps what the report needs once the trash lets the task go, its iteration and its
// estimate beside its status, each only when the task has one.
func TestTheHistoryKeepsTheIterationAndEstimateOfADeletedTaskPastTheTrash(t *testing.T) {
	ctx := openDemo(t)
	ids := iterations(t, ctx, "2026-11-30", "2026-12-13")
	planned := jsonval.Str(must(AddTask(ctx, "orders", me, "Planned work", []any{"cart"}, nil,
		values("cycle", ids[0], "estimate", int64(5))))(t).Value("id"))
	unplanned := jsonval.Str(must(AddTask(ctx, "orders", me, "Loose end", []any{"cart"}, nil, nil))(t).Value("id"))
	for _, id := range []string{planned, unplanned} {
		must(DeleteTask(ctx, "orders", id, me, nil))(t)
	}
	// The task_deleted event of a task, without the time and the revision of the write.
	deleted := func(id string) string {
		t.Helper()
		var found jsonval.Dict
		for _, event := range store.Dicts(store.List(document(t, ctx), "history")) {
			if event.Value("event") == "task_deleted" && event.Value("task_id") == id {
				found = store.CopyDict(event)
			}
		}
		if found == nil {
			t.Fatalf("no task_deleted event of %s", id)
		}
		found.Delete("time")
		found.Delete("revision")
		return ojson.DumpsCompact(found)
	}
	want := `{"event":"task_deleted","actor":"` + me + `","task_id":"` + planned + `","label":"Planned work",` +
		`"status":"todo","cycle":"` + ids[0] + `","estimate":5}`
	if got := deleted(planned); got != want {
		t.Fatalf("the delete of a planned task:\n%s\nwant:\n%s", got, want)
	}
	if got := deleted(unplanned); got != `{"event":"task_deleted","actor":"`+me+`","task_id":"`+unplanned+
		`","label":"Loose end","status":"todo"}` {
		t.Fatalf("a task without an iteration or an estimate leaves both out: %s", got)
	}

	// Past TrashDays the next delete lets the planned task go from the trash; its event stays as it was.
	changeDocument(t, ctx, func(data jsonval.Dict) {
		long := time.Now().UTC().AddDate(0, 0, -TrashDays-1).Format("2006-01-02T15:04:05.000") + "+00:00"
		for _, item := range store.Dicts(store.List(data, "trash")) {
			if item.Value("id") == planned {
				item.Set("deleted_at", long)
			}
		}
	})
	must(DeleteTask(ctx, "orders", "t-copy", me, nil))(t)
	for _, item := range store.Dicts(store.List(document(t, ctx), "trash")) {
		if item.Value("id") == planned {
			t.Fatalf("the trash still keeps %s", planned)
		}
	}
	if got := deleted(planned); got != want {
		t.Fatalf("the event after the trash let the task go:\n%s\nwant:\n%s", got, want)
	}
}

func TestMilestoneNamesAreUniqueIgnoringCase(t *testing.T) {
	ctx := openDemo(t)
	beta := must(SaveMilestone(ctx, "orders", me, values("name", "Beta", "target", "2026-03-01", "description", "First users")))(t)
	if got := withoutID(t, beta, "ms"); got != `{"id":"ms","name":"Beta","target":"2026-03-01","description":"First users"}` {
		t.Fatalf("milestone: %s", got)
	}
	_, err := SaveMilestone(ctx, "orders", me, values("name", "BETA "))
	wantError(t, err, apperr.Conflict, "Another milestone has this name.")
	_, err = SaveMilestone(ctx, "orders", me, values("name", " "))
	wantError(t, err, apperr.Invalid, "A milestone needs a name of at most 120 characters.")
	_, err = SaveMilestone(ctx, "orders", me, values("name", "Launch", "target", "March"))
	wantError(t, err, apperr.Invalid, "The date “target” has the format YYYY-MM-DD.")
	_, err = SaveMilestone(ctx, "orders", me, values("name", "Launch", "owner", "Anna"))
	wantError(t, err, apperr.Invalid, "A milestone has the fields id, name, target and description.")
	renamed := must(SaveMilestone(ctx, "orders", me, values("id", beta.Value("id"), "name", "beta", "target", nil)))(t)
	if got := withoutID(t, renamed, "ms"); got != `{"id":"ms","name":"beta","description":"First users"}` {
		t.Fatalf("a milestone may change the case of its own name: %s", got)
	}
}

func TestAboutTakesOnlyItsKeysAndAMemberAsLead(t *testing.T) {
	ctx := openDemo(t)
	must2(AddMember(ctx, "human", "Anna", nil, nil, nil))(t)
	about := must(SaveAbout(ctx, "orders", me, values("summary", "Orders and payments", "lead", "anna",
		"status", "started", "start", "2026-01-05", "target", "2026-06-30", "icon", "🛒", "color", "#1a2B3c")))(t)
	if got := ojson.DumpsCompact(about); got != `{"summary":"Orders and payments","lead":"Anna","status":"started",`+
		`"start":"2026-01-05","target":"2026-06-30","icon":"🛒","color":"#1a2B3c"}` {
		t.Fatalf("about: %s", got)
	}
	for _, c := range []struct {
		values jsonval.Dict
		text   string
	}{
		{values("mission", "x"), "The about card has the fields summary, description, lead, status, start, target, icon and color."},
		{values("lead", "Nobody"), "There is no active member named “Nobody”."},
		{values("status", "done"), "A project status is backlog, planned, started, paused, completed or canceled."},
		{values("target", "2026-01-01"), "The start cannot come after the target date."},
		{values("summary", strings.Repeat("x", 281)), "The summary has at most 280 characters."},
		{values("icon", "123456789"), "An icon has at most 8 characters."},
		{values("color", "red"), "A color has the form #rrggbb."},
	} {
		_, err := SaveAbout(ctx, "orders", me, c.values)
		wantError(t, err, apperr.Invalid, c.text)
	}
	about = must(SaveAbout(ctx, "orders", me, values("summary", nil, "icon", "", "description", "All of it")))(t)
	if got := ojson.DumpsCompact(about); got != `{"description":"All of it","lead":"Anna","status":"started",`+
		`"start":"2026-01-05","target":"2026-06-30","color":"#1a2B3c"}` {
		t.Fatalf("null or empty removes a key: %s", got)
	}
	if got := ojson.DumpsCompact(must(SaveAbout(ctx, "orders", me, values()))(t)); got != `{}` {
		t.Fatalf("an empty object: %s", got)
	}
	if store.Has(document(t, ctx), "about") {
		t.Fatal("an empty object leaves about in the document")
	}
	_, err := SaveAbout(ctx, "orders", me, nil)
	wantError(t, err, apperr.Invalid, "Expected a JSON object.")
}

func TestUpdatesKeepHealthTextAuthorAndTime(t *testing.T) {
	ctx := openDemo(t)
	update := must(PostUpdate(ctx, "orders", me, "at_risk", "  Payments wait for the bank.  "))(t)
	keys := strings.Join(update.Keys(), ",")
	if keys != "id,health,text,author,time" || update.Value("text") != "Payments wait for the bank." ||
		update.Value("author") != me || update.Value("health") != "at_risk" {
		t.Fatalf("update: %s", ojson.DumpsCompact(update))
	}
	later := must(PostUpdate(ctx, "orders", me, "on_track", "Back on track."))(t)
	if got := store.Dicts(store.List(document(t, ctx), "updates")); len(got) != 2 || got[1].Value("id") != later.Value("id") {
		t.Fatal("the newest update comes last")
	}
	_, err := PostUpdate(ctx, "orders", me, "fine", "x")
	wantError(t, err, apperr.Invalid, "Health is on_track, at_risk or off_track.")
	_, err = PostUpdate(ctx, "orders", me, "on_track", " ")
	wantError(t, err, apperr.Invalid, "Invalid field “text”.")
	must(DeleteUpdate(ctx, "orders", me, update.Value("id")))(t)
	_, err = DeleteUpdate(ctx, "orders", me, update.Value("id"))
	wantError(t, err, apperr.NotFound, "Update "+jsonval.Str(update.Value("id"))+" not found.")
}

func TestViewsAreSmallObjectsOfSimpleValues(t *testing.T) {
	ctx := openDemo(t)
	view := must(SaveView(ctx, "orders", me, values("name", "My board", "layout", "board", "group", "owner",
		"filters", values("status", []any{"todo", "in_progress"}, "mine", true, "limit", int64(5)))))(t)
	if got := withoutID(t, view, "v"); got != `{"id":"v","name":"My board","layout":"board","group":"owner",`+
		`"filters":{"status":["todo","in_progress"],"mine":true,"limit":5}}` {
		t.Fatalf("view: %s", got)
	}
	for _, c := range []struct {
		values jsonval.Dict
		text   string
	}{
		{values("name", "Big", "layout", "list", "filters", values("q", strings.Repeat("x", 5*1024))),
			"Filters and display settings are objects of texts, numbers, true or false and lists of texts, at most 4 KiB each."},
		{values("name", "Nested", "layout", "list", "display", values("columns", values("a", true))),
			"Filters and display settings are objects of texts, numbers, true or false and lists of texts, at most 4 KiB each."},
		{values("name", "Table", "layout", "table"), "A view is laid out as a board or a list."},
		{values("name", "", "layout", "list"), "A view needs a name of at most 60 characters."},
		{values("name", "Sorted", "layout", "list", "order", strings.Repeat("x", 41)), "Group and order are texts of at most 40 characters."},
		{values("name", "Shared", "layout", "list", "public", true), "A view has the fields id, name, layout, group, order, filters and display."},
	} {
		_, err := SaveView(ctx, "orders", me, c.values)
		wantError(t, err, apperr.Invalid, c.text)
	}
	for i := 1; i < MaxViews; i++ {
		must(SaveView(ctx, "orders", me, values("name", "View", "layout", "list")))(t)
	}
	_, err := SaveView(ctx, "orders", me, values("name", "One too many", "layout", "list"))
	wantError(t, err, apperr.Conflict, "A project keeps at most 50 views.")
	changed := must(SaveView(ctx, "orders", me, values("id", view.Value("id"), "name", "Our board", "group", nil)))(t)
	if got := withoutID(t, changed, "v"); got != `{"id":"v","name":"Our board","layout":"board",`+
		`"filters":{"status":["todo","in_progress"],"mine":true,"limit":5}}` {
		t.Fatalf("an update of a view: %s", got)
	}
	must(DeleteView(ctx, "orders", me, view.Value("id")))(t)
	_, err = DeleteView(ctx, "orders", me, view.Value("id"))
	wantError(t, err, apperr.NotFound, "View "+jsonval.Str(view.Value("id"))+" not found.")
}

func TestWorkAcrossProjectsComesByPriorityThenNewestFirst(t *testing.T) {
	ctx := openDemo(t)
	err := store.Transaction(ctx, true, func(tx *store.Tx) error {
		return store.Save(tx, jsonval.NewDict("id", "shop", "name", "Shop", "revision", int64(1), "nodes", []any{},
			"edges", []any{}, "board", values("key", "SHP"), "tasks", []any{
				values("id", "SHP-1", "label", "Urgent fix", "status", "todo", "owner", "Codex", "priority", "urgent",
					"created_by", "Anna", "updated_at", "2026-01-01T10:00:00.000+00:00"),
				values("id", "SHP-2", "label", "Old done", "status", "done", "owner", "Codex", "priority", "urgent",
					"created_by", "Codex", "updated_at", "2026-01-02T10:00:00.000+00:00"),
			}))
	})
	if err != nil {
		t.Fatal(err)
	}
	changeDocument(t, ctx, func(data jsonval.Dict) {
		for _, item := range store.Dicts(store.List(data, "tasks")) {
			item.Set("updated_at", "2026-01-0"+map[string]string{"t-retry": "1", "t-auth": "5", "t-copy": "3",
				"t-cart": "4", "t-ship": "2"}[jsonval.Str(item.Value("id"))]+"T10:00:00.000+00:00")
		}
		store.Item(store.Index(store.List(data, "tasks")), "t-ship").Set("priority", "high")
	})
	ids := func(result jsonval.Dict) string {
		var out []string
		for _, item := range store.Dicts(store.List(result, "items")) {
			out = append(out, jsonval.Str(item.Value("project").(jsonval.Dict).Value("id"))+"/"+
				jsonval.Str(item.Value("task").(jsonval.Dict).Value("id")))
		}
		return strings.Join(out, " ")
	}
	all := must(Work(ctx, "", "", false))(t)
	if got := ids(all); got != "shop/SHP-2 shop/SHP-1 orders/t-ship orders/t-auth orders/t-cart orders/t-copy orders/t-retry" {
		t.Fatalf("all work: %s", got)
	}
	first := store.Dicts(store.List(all, "items"))[0]
	if got := ojson.DumpsCompact(first.Value("project")); got != `{"id":"shop","name":"Shop","key":"SHP"}` {
		t.Fatalf("project of an item: %s", got)
	}
	if got := ids(must(Work(ctx, "codex", "", true))(t)); got != "shop/SHP-1 orders/t-auth" {
		t.Fatalf("open work of Codex: %s", got)
	}
	if got := ids(must(Work(ctx, "", "Anna", false))(t)); got != "shop/SHP-1" {
		t.Fatalf("work Anna created: %s", got)
	}
	// My tasks asks for the open tasks a person created unless the closed ones are switched on.
	if got := ids(must(Work(ctx, "", "codex", false))(t)); got != "shop/SHP-2" {
		t.Fatalf("work Codex created: %s", got)
	}
	if got := ids(must(Work(ctx, "", "codex", true))(t)); got != "" {
		t.Fatalf("open work Codex created: %s", got)
	}
}

func TestASummaryShowsAProjectsWorkAndPlan(t *testing.T) {
	data := values("id", "shop", "name", "Shop", "revision", int64(4), "board", values("key", "SHP"),
		"nodes", []any{}, "edges", []any{}, "tasks", []any{
			values("id", "SHP-1", "status", "todo"), values("id", "SHP-2", "status", "done"),
			values("id", "SHP-3", "status", "canceled"), values("id", "SHP-4", "status", "triage"),
			values("id", "SHP-5", "status", "todo"), values("id", "SHP-6"), // a task from before statuses: to do
		},
		"about", values("summary", "Shop front", "status", "started"),
		"updates", []any{
			values("id", "up-1", "health", "at_risk", "text", "Late.", "author", "Anna", "time", "2026-03-01T10:00:00"),
			values("id", "up-2", "health", "on_track", "text", "Back on track.", "author", "Anna", "time", "2026-03-08T10:00:00"),
		},
		"milestones", []any{
			values("id", "ms-1", "name", "Alpha", "target", "2026-03-01"),
			values("id", "ms-2", "name", "Launch", "target", "2026-04-30", "description", "Go live."),
			values("id", "ms-3", "name", "Beta", "target", "2026-03-10"),
			values("id", "ms-4", "name", "Someday"),
		},
		"cycles", []any{
			values("id", "cy-1", "number", int64(1), "start", "2026-02-23", "end", "2026-03-08"),
			values("id", "cy-2", "number", int64(2), "name", "Polish", "start", "2026-03-09", "end", "2026-03-22"),
		})
	row := values("id", "shop", "name", "Shop", "revision", int64(4))
	before := ojson.DumpsCompact(data)
	if got := ojson.DumpsCompact(Summary(row, data, 3, "2026-03-10")); got != `{"id":"shop","name":"Shop","key":"SHP",`+
		`"revision":4,"about":{"summary":"Shop front","status":"started"},`+
		`"counts":{"triage":1,"todo":3,"done":1,"canceled":1},"open":4,"waiting":3,`+
		`"latest_update":{"id":"up-2","health":"on_track","text":"Back on track.","author":"Anna","time":"2026-03-08T10:00:00"},`+
		`"next_milestone":{"id":"ms-3","name":"Beta","target":"2026-03-10"},`+
		`"current_cycle":{"id":"cy-2","number":2,"name":"Polish","start":"2026-03-09","end":"2026-03-22"}}` {
		t.Fatalf("summary: %s", got)
	}
	if got := ojson.DumpsCompact(Summary(row, data, 0, "2026-05-01")); got != `{"id":"shop","name":"Shop","key":"SHP",`+
		`"revision":4,"about":{"summary":"Shop front","status":"started"},`+
		`"counts":{"triage":1,"todo":3,"done":1,"canceled":1},"open":4,"waiting":0,`+
		`"latest_update":{"id":"up-2","health":"on_track","text":"Back on track.","author":"Anna","time":"2026-03-08T10:00:00"}}` {
		t.Fatalf("after every target and cycle: %s", got)
	}
	if ojson.DumpsCompact(data) != before {
		t.Fatal("a summary changed the document")
	}
	empty := values("id", "notes", "name", "Notes", "revision", int64(0), "nodes", []any{}, "edges", []any{},
		"tasks", []any{}, "history", []any{})
	if got := ojson.DumpsCompact(Summary(values("id", "notes", "name", "Notes", "revision", int64(0)), empty, 0,
		"2026-03-10")); got != `{"id":"notes","name":"Notes","key":"NOT","revision":0,"counts":{},"open":0,"waiting":0}` {
		t.Fatalf("a project with nothing planned: %s", got)
	}
}

func TestPlanningDataIsAbsentUntilUsed(t *testing.T) {
	ctx := openDemo(t)
	for _, key := range []string{"cycles", "milestones", "about", "updates", "views"} {
		if store.Has(document(t, ctx), key) {
			t.Fatalf("a new project has %s", key)
		}
	}
	events := len(store.List(document(t, ctx), "history"))
	update := must(PostUpdate(ctx, "orders", me, "on_track", "Fine."))(t)
	must(DeleteUpdate(ctx, "orders", me, update.Value("id")))(t)
	cycle := must(SaveCycle(ctx, "orders", me, values("start", "2026-01-05", "end", "2026-01-18")))(t)
	must(DeleteCycle(ctx, "orders", me, cycle.Value("id")))(t)
	data := document(t, ctx)
	if store.Has(data, "updates") || store.Has(data, "cycles") {
		t.Fatal("deleting the last item leaves an empty list")
	}
	// The History page and the export print an event they do not know by its raw name, so planning data writes none.
	if n := len(store.List(data, "history")); n != events {
		t.Fatalf("planning data wrote %d history events", n-events)
	}
}

func must2[A, B any](a A, b B, err error) func(t *testing.T) A {
	return func(t *testing.T) A {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
}

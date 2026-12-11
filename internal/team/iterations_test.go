package team

// Tests of completing an iteration (a cycle of the project document): by hand from its last day (CompleteCycle), and
// by the server once the next iteration has begun (CloseEndedIterations). Completing carries the unfinished tasks
// over, keeps the facts of the close on the iteration and sums it up in a status update; a completed iteration is
// frozen.

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// storedTime is the form of store.Now().
var storedTime = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}\+00:00$`)

// fixToday makes the server's day the given date for one test.
func fixToday(t *testing.T, day string) {
	t.Helper()
	prev := Today
	t.Cleanup(func() { Today = prev })
	Today = func() string { return day }
}

// iterations plans iterations of the demo project, one pair of first and last days each, and returns their IDs.
func iterations(t *testing.T, ctx context.Context, days ...string) []string {
	t.Helper()
	var ids []string
	for i := 0; i+1 < len(days); i += 2 {
		cycle := must(SaveCycle(ctx, "orders", me, values("start", days[i], "end", days[i+1])))(t)
		ids = append(ids, jsonval.Str(cycle.Value("id")))
	}
	return ids
}

// inIteration gives tasks an iteration (its ID, or nil for none) as the owner does on the board.
func inIteration(t *testing.T, ctx context.Context, cycleID any, taskIDs ...string) {
	t.Helper()
	for _, id := range taskIDs {
		must(EditTask(ctx, "orders", id, me, values("cycle", cycleID), nil))(t)
	}
}

// storedCycle is the iteration with this ID as the project document holds it.
func storedCycle(t *testing.T, ctx context.Context, id string) jsonval.Dict {
	t.Helper()
	cycles := store.Dicts(store.List(document(t, ctx), "cycles"))
	at := indexOf(cycles, id)
	if at < 0 {
		t.Fatalf("iteration %s not found", id)
	}
	return cycles[at]
}

// closedAt is when a completed iteration was completed, checked to be a stored time.
func closedAt(t *testing.T, cycle jsonval.Dict) string {
	t.Helper()
	closed, _ := cycle.Value("closed").(jsonval.Dict)
	at := store.Str(closed, "at")
	if !storedTime.MatchString(at) {
		t.Fatalf("the closed record of iteration %v: %s", cycle.Value("number"), ojson.DumpsCompact(closed))
	}
	return at
}

// carriedOver are the edits that carried a task over from completed iterations, oldest first, with the fields a
// carry-over sets.
func carriedOver(t *testing.T, ctx context.Context, taskID string) []string {
	t.Helper()
	var out []string
	for _, event := range store.Dicts(store.List(document(t, ctx), "history")) {
		if event.Value("task_id") == taskID && store.Has(event, "carried_from") {
			out = append(out, ojson.DumpsCompact(pick(event, "event", "actor", "time", "fields", "before_after",
				"carried_from")))
		}
	}
	return out
}

// carryEvent is carriedOver's form of one carry-over.
func carryEvent(actor, at, from string, to any) string {
	target := "null"
	if s, ok := to.(string); ok {
		target = `"` + s + `"`
	}
	return `{"event":"task_edited","actor":"` + actor + `","time":"` + at + `","fields":["cycle"],` +
		`"before_after":{"cycle":["` + from + `",` + target + `]},"carried_from":"` + from + `"}`
}

// saveProject stores a project document as it is, past the checks of the operations.
func saveProject(t *testing.T, ctx context.Context, project jsonval.Dict) {
	t.Helper()
	if err := store.Transaction(ctx, true, func(tx *store.Tx) error { return store.Save(tx, project) }); err != nil {
		t.Fatal(err)
	}
}

// latestUpdates are the newest status updates of the demo project, the newest last.
func latestUpdates(t *testing.T, ctx context.Context, count int) []jsonval.Dict {
	t.Helper()
	updates := store.Dicts(store.List(document(t, ctx), "updates"))
	if len(updates) < count {
		t.Fatalf("expected at least %d updates, got %d", count, len(updates))
	}
	return updates[len(updates)-count:]
}

func TestCompletingAnIterationCarriesItsUnfinishedTasksIntoTheNextOne(t *testing.T) {
	ctx := openDemo(t)
	ids := iterations(t, ctx, "2026-11-16", "2026-11-29", "2026-11-30", "2026-12-13", "2026-12-14", "2026-12-27")
	id2, id3 := ids[1], ids[2]
	must(SaveCycle(ctx, "orders", me, values("id", id2, "name", "Payments hardening")))(t)
	for id, estimate := range map[string]int64{"t-cart": 8, "t-copy": 5, "t-retry": 3} {
		must(EditTask(ctx, "orders", id, me, values("estimate", estimate), nil))(t)
	}
	// Iteration 2 holds two done tasks (8 and 5 points), a canceled one and two unfinished ones; t-ship is in 3.
	inIteration(t, ctx, id2, "t-retry", "t-auth", "t-copy", "t-cart")
	inIteration(t, ctx, id3, "t-ship")
	dropped := jsonval.Str(must(AddTask(ctx, "orders", me, "Old idea", []any{"cart"}, nil, values("cycle", id2)))(t).Value("id"))
	must(move(ctx, dropped, "canceled", nil, ""))(t)
	must(move(ctx, "t-copy", "done", nil, ""))(t) // the owner accepts its result
	before := document(t, ctx)

	fixToday(t, "2026-12-13") // the last day of iteration 2
	result := must(CompleteCycle(ctx, "orders", me, values("cycle_id", id2)))(t)

	cycle := storedCycle(t, ctx, id2)
	at := closedAt(t, cycle)
	if got := ojson.DumpsCompact(cycle.Value("closed")); got != `{"at":"`+at+`","by":"Local reviewer","auto":false,`+
		`"done":2,"done_points":13,"canceled":1,"carried":[{"task":"t-retry","to":"`+id3+`"},`+
		`{"task":"t-auth","to":"`+id3+`"}]}` {
		t.Fatalf("the closed record: %s", got)
	}
	update := latestUpdates(t, ctx, 1)[0]
	if got := withoutID(t, update, "up"); got != `{"id":"up","health":"at_risk",`+
		`"text":"Iteration 2 completed: 2 done (13 points), 1 canceled, 2 carried over to Iteration 3.",`+
		`"author":"Local reviewer","time":"`+at+`","iteration":{"cycle":"`+id2+`","number":2,`+
		`"name":"Payments hardening","done":2,"done_points":13,"canceled":1,"carried":2,`+
		`"to":[{"cycle":"`+id3+`","count":2}],"auto":false}}` {
		t.Fatalf("the summary: %s", got)
	}
	if got := strings.Join(result.Keys(), ","); got != "cycle,moved,update" {
		t.Fatalf("the answer has %s", got)
	}
	if got := ojson.DumpsCompact(result.Value("moved")); got != `["t-retry","t-auth"]` {
		t.Fatalf("moved: %s", got)
	}
	if ojson.DumpsCompact(result.Value("cycle")) != ojson.DumpsCompact(cycle) ||
		ojson.DumpsCompact(result.Value("update")) != ojson.DumpsCompact(update) {
		t.Fatalf("the answer is not what was stored: %s", ojson.DumpsCompact(result))
	}
	// Each carried task moved once, at the time of the close, with an edit that names where it came from.
	for _, id := range []string{"t-retry", "t-auth"} {
		if moved := task(t, ctx, id); moved.Value("cycle") != id3 || moved.Value("updated_at") != at {
			t.Errorf("%s after the close: %s", id, ojson.DumpsCompact(moved))
		}
		if got := carriedOver(t, ctx, id); len(got) != 1 || got[0] != carryEvent(me, at, id2, id3) {
			t.Errorf("the carry-over of %s: %v", id, got)
		}
	}
	// The finished tasks stay in iteration 2 as they were, and t-ship in iteration 3.
	was := store.Index(store.List(before, "tasks"))
	for _, id := range []string{"t-copy", "t-cart", dropped, "t-ship"} {
		if got, want := ojson.DumpsCompact(task(t, ctx, id)), ojson.DumpsCompact(store.Item(was, id)); got != want {
			t.Errorf("%s changed:\n%s\n%s", id, want, got)
		}
	}
	if n := len(store.List(document(t, ctx), "history")) - len(store.List(before, "history")); n != 2 {
		t.Fatalf("the close wrote %d history events", n)
	}
}

func TestTheOwnerChoosesWhereTheUnfinishedTasksGo(t *testing.T) {
	ctx := openDemo(t)
	ids := iterations(t, ctx, "2026-11-16", "2026-11-29", "2026-11-30", "2026-12-13", "2026-12-14", "2026-12-27",
		"2027-01-04", "2027-01-17")
	id1, id2, id3, id4 := ids[0], ids[1], ids[2], ids[3]
	inIteration(t, ctx, id1, "t-cart", "t-copy")
	inIteration(t, ctx, id2, "t-retry", "t-auth", "t-ship")
	fixToday(t, "2026-12-20") // iterations 1 and 2 have ended; one can still be completed by hand

	// to: null leaves every unfinished task without an iteration and moves sends one elsewhere; t-cart is not in
	// iteration 2, so its move is left alone.
	second := must(CompleteCycle(ctx, "orders", me, values("cycle_id", id2, "to", nil,
		"moves", values("t-auth", id3, "t-cart", id3))))(t)
	if got := ojson.DumpsCompact(second.Value("moved")); got != `["t-retry","t-auth","t-ship"]` {
		t.Fatalf("moved: %s", got)
	}
	for id, want := range map[string]any{"t-retry": nil, "t-auth": id3, "t-ship": nil, "t-cart": id1} {
		if got, _ := task(t, ctx, id).Get("cycle"); got != want {
			t.Errorf("%s is in %v, want %v", id, got, want)
		}
	}
	if got := carriedOver(t, ctx, "t-retry"); len(got) != 1 || got[0] != carryEvent(me, closedAt(t, storedCycle(t, ctx, id2)), id2, nil) {
		t.Fatalf("the carry-over out of any iteration: %v", got)
	}
	if got := ojson.DumpsCompact(storedCycle(t, ctx, id2).Value("closed").(jsonval.Dict).Value("carried")); got !=
		`[{"task":"t-retry","to":null},{"task":"t-auth","to":"`+id3+`"},{"task":"t-ship","to":null}]` {
		t.Fatalf("carried: %s", got)
	}
	update := second.Value("update").(jsonval.Dict)
	if update.Value("health") != "off_track" || update.Value("text") !=
		"Iteration 2 completed: 0 done, 3 carried over — 1 to Iteration 3, 2 left without an iteration." ||
		ojson.DumpsCompact(update.Value("iteration").(jsonval.Dict).Value("to")) !=
			`[{"cycle":"`+id3+`","count":1},{"cycle":null,"count":2}]` {
		t.Fatalf("the summary of moves to several places: %s", ojson.DumpsCompact(update))
	}

	// Without a destination the tasks go to the next iteration that is not completed: 3, since 2 is.
	first := must(CompleteCycle(ctx, "orders", me, values("cycle_id", id1)))(t)
	if got := ojson.DumpsCompact(first.Value("moved")); got != `["t-copy"]` || task(t, ctx, "t-copy").Value("cycle") != id3 {
		t.Fatalf("the default destination skips a completed iteration: %s", got)
	}
	if update := first.Value("update").(jsonval.Dict); update.Value("health") != "at_risk" ||
		update.Value("text") != "Iteration 1 completed: 1 done, 1 carried over to Iteration 3." {
		t.Fatalf("half of the work carried over: %s", ojson.DumpsCompact(update))
	}

	// Iteration 3 has no next one that is not completed yet but 4; once 4 is gone, its tasks are left without one.
	must(DeleteCycle(ctx, "orders", me, id4))(t)
	fixToday(t, "2026-12-27")
	third := must(CompleteCycle(ctx, "orders", me, values("cycle_id", id3)))(t)
	if update := third.Value("update").(jsonval.Dict); update.Value("health") != "off_track" ||
		update.Value("text") != "Iteration 3 completed: 0 done, 2 left without an iteration." {
		t.Fatalf("no next iteration: %s", ojson.DumpsCompact(update))
	}
	for _, id := range []string{"t-auth", "t-copy"} {
		if store.Has(task(t, ctx, id), "cycle") {
			t.Fatalf("%s kept an iteration", id)
		}
	}

	// An iteration whose work is all finished is on track, and carries nothing.
	fifth := iterations(t, ctx, "2027-01-18", "2027-01-31")[0]
	inIteration(t, ctx, fifth, "t-cart")
	fixToday(t, "2027-01-31")
	last := must(CompleteCycle(ctx, "orders", me, values("cycle_id", fifth)))(t)
	if update := last.Value("update").(jsonval.Dict); update.Value("health") != "on_track" ||
		update.Value("text") != "Iteration 5 completed: 1 done, nothing carried over." ||
		ojson.DumpsCompact(last.Value("moved")) != `[]` ||
		ojson.DumpsCompact(storedCycle(t, ctx, fifth).Value("closed").(jsonval.Dict).Value("carried")) != `[]` {
		t.Fatalf("nothing carried: %s", ojson.DumpsCompact(last))
	}
}

func TestCompletingRefusesWhatCannotBeDone(t *testing.T) {
	ctx := openDemo(t)
	ids := iterations(t, ctx, "2026-11-16", "2026-11-29", "2026-11-30", "2026-12-13", "2026-12-14", "2026-12-27")
	id1, id2 := ids[0], ids[1]
	inIteration(t, ctx, id2, "t-retry")
	fixToday(t, "2026-12-12")
	_, err := CompleteCycle(ctx, "orders", me, values("cycle_id", id2))
	wantError(t, err, apperr.Conflict, "Iteration 2 can be completed from its last day, 2026-12-13.")
	fixToday(t, "2026-12-13")
	must(CompleteCycle(ctx, "orders", me, values("cycle_id", id1)))(t)

	before := ojson.DumpsCompact(document(t, ctx))
	itself := "An iteration carries its unfinished tasks to another iteration or leaves them without an iteration."
	badID := "An ID needs 1–120 ASCII letters, digits or the characters . _ : -."
	for _, c := range []struct {
		values jsonval.Dict
		kind   apperr.Kind
		text   string
	}{
		{values("cycle_id", "cy-00000000"), apperr.NotFound, "Iteration cy-00000000 not found."},
		{values("cycle_id", id1), apperr.Conflict, "Iteration 1 is completed."},
		{values("cycle_id", id2, "to", id1), apperr.Conflict, "Iteration 1 is completed."},
		{values("cycle_id", id2, "to", "cy-00000000"), apperr.Invalid, "Iteration cy-00000000 not found."},
		{values("cycle_id", id2, "to", id2), apperr.Invalid, itself},
		{values("cycle_id", id2, "moves", values("t-retry", id2)), apperr.Invalid, itself},
		{values("cycle_id", id2, "moves", values("t-retry", id1)), apperr.Conflict, "Iteration 1 is completed."},
		{values("cycle_id", id2, "moves", []any{"t-retry"}), apperr.Invalid, "Expected a JSON object."},
		{values("cycle_id", id2, "to", int64(3)), apperr.Invalid, badID},
		{values("to", nil), apperr.Invalid, badID},
		{nil, apperr.Invalid, "Expected a JSON object."},
	} {
		_, err := CompleteCycle(ctx, "orders", me, c.values)
		wantError(t, err, c.kind, c.text)
	}
	if ojson.DumpsCompact(document(t, ctx)) != before {
		t.Fatal("a refused completion changed the project")
	}
}

// The summary names the iterations the tasks went to in the order of their numbers, and the tasks left without one
// last, whatever the order of the tasks on the board.
func TestTheSummaryNamesTheIterationsInOrderAndTheTasksLeftWithoutOneLast(t *testing.T) {
	ctx := openDemo(t)
	ids := iterations(t, ctx, "2026-11-30", "2026-12-13", "2026-12-14", "2026-12-27", "2027-01-04", "2027-01-17")
	inIteration(t, ctx, ids[0], "t-retry", "t-auth", "t-ship")
	fixToday(t, "2026-12-13")
	// t-retry comes first on the board and goes furthest; t-ship is left without an iteration.
	result := must(CompleteCycle(ctx, "orders", me, values("cycle_id", ids[0], "to", nil,
		"moves", values("t-retry", ids[2], "t-auth", ids[1]))))(t)
	if got := ojson.DumpsCompact(result.Value("moved")); got != `["t-retry","t-auth","t-ship"]` {
		t.Fatalf("moved: %s", got)
	}
	update := result.Value("update").(jsonval.Dict)
	if got := ojson.DumpsCompact(update.Value("iteration").(jsonval.Dict).Value("to")); got != `[{"cycle":"`+ids[1]+
		`","count":1},{"cycle":"`+ids[2]+`","count":1},{"cycle":null,"count":1}]` {
		t.Fatalf("to: %s", got)
	}
	if got := update.Value("text"); got !=
		"Iteration 1 completed: 0 done, 3 carried over — 1 to Iteration 2, 1 to Iteration 3, 1 left without an iteration." {
		t.Fatalf("text: %v", got)
	}
}

// A summary stays within what agents read of it (maxSummaryText): when naming every destination would not fit, it
// leaves them out.
func TestASummaryLeavesOutTheDestinationsWhenTheyWouldNotFit(t *testing.T) {
	numbers := map[string]int64{}
	to := []any{}
	for n := int64(3); n <= 14; n++ {
		id := "cy-" + strconv.FormatInt(n, 10)
		numbers[id] = n
		to = append(to, values("cycle", id, "count", int64(1)))
	}
	to = append(to, values("cycle", nil, "count", int64(1)))
	record := values("cycle", "cy-2", "number", int64(2), "done", int64(7), "done_points", int64(29),
		"canceled", int64(1), "carried", int64(len(to)), "to", to, "auto", false)
	got := closeText(context.Background(), record, func(id string) int64 { return numbers[id] })
	if want := "Iteration 2 completed: 7 done (29 points), 1 canceled, 13 carried over."; got != want {
		t.Fatalf("got %q (%d characters)", got, jsonval.Len(got))
	}
	// Two destinations fit.
	record.Set("carried", int64(2)).Set("to", to[len(to)-2:])
	got = closeText(context.Background(), record, func(id string) int64 { return numbers[id] })
	if want := "Iteration 2 completed: 7 done (29 points), 1 canceled, 2 carried over — 1 to Iteration 14, " +
		"1 left without an iteration."; got != want {
		t.Fatalf("got %q", got)
	}
}

func TestACompletedIterationIsFrozen(t *testing.T) {
	ctx := openDemo(t)
	ids := iterations(t, ctx, "2026-11-16", "2026-11-29", "2026-11-30", "2026-12-13", "2026-12-14", "2026-12-27")
	id1, id2, id3 := ids[0], ids[1], ids[2]
	inIteration(t, ctx, id1, "t-cart", "t-retry")
	// An agent proposes iteration 2 for t-ship before iteration 2 is completed.
	proposal := must(ProposeTaskChange(ctx, "orders", "t-ship", "Codex", values("cycle", id2), ""))(t)
	fixToday(t, "2026-12-13")
	must(CompleteCycle(ctx, "orders", me, values("cycle_id", id1)))(t)
	must(CompleteCycle(ctx, "orders", me, values("cycle_id", id2)))(t) // t-retry goes on to iteration 3

	_, err := SaveCycle(ctx, "orders", me, values("id", id1, "name", "Renamed"))
	wantError(t, err, apperr.Conflict, "A completed iteration cannot be changed.")
	_, err = SaveCycle(ctx, "orders", me, values("id", id1, "end", "2026-11-28"))
	wantError(t, err, apperr.Conflict, "A completed iteration cannot be changed.")
	_, err = EditTask(ctx, "orders", "t-retry", me, values("cycle", id1), nil)
	wantError(t, err, apperr.Conflict, "Iteration 1 is completed.")
	_, err = AddTask(ctx, "orders", me, "Late work", []any{"cart"}, nil, values("cycle", id2))
	wantError(t, err, apperr.Conflict, "Iteration 2 is completed.")
	_, err = ProposeTaskChange(ctx, "orders", "t-auth", "Codex", values("cycle", id1), "")
	wantError(t, err, apperr.Conflict, "Iteration 1 is completed.")
	_, err = DecideTaskChange(ctx, "orders", "t-ship", proposal.Value("id"), me, true, nil)
	wantError(t, err, apperr.Conflict, "Iteration 2 is completed.")
	if task(t, ctx, "t-retry").Value("cycle") != id3 {
		t.Fatal("a refused edit moved the task")
	}

	// A task that carries a completed iteration keeps it through any other edit, even one that names it again.
	must(EditTask(ctx, "orders", "t-cart", me, values("label", "Show the cart again", "cycle", id1), nil))(t)
	if got := task(t, ctx, "t-cart"); got.Value("cycle") != id1 || got.Value("label") != "Show the cart again" {
		t.Fatalf("the done task: %s", ojson.DumpsCompact(got))
	}
	// It is never current, not even on its last day.
	if got := ojson.DumpsCompact(Plan(document(t, ctx), "2026-12-13")); strings.Contains(got, "current_cycle") {
		t.Fatalf("a completed iteration is current: %s", got)
	}
	// Deleting it stays possible and takes it off its tasks, as for any iteration.
	if got := ojson.DumpsCompact(must(DeleteCycle(ctx, "orders", me, id1))(t)); got != `{"deleted":"`+id1+`","tasks":["t-cart"]}` {
		t.Fatalf("delete: %s", got)
	}
}

func TestTheServerCompletesEndedIterationsOldestFirstEachIntoItsNextOne(t *testing.T) {
	ctx := openDemo(t)
	must(SetOwner(ctx, "Maja"))(t)
	// Iterations 1 and 2 have ended, 3 has begun and 4 lies ahead.
	ids := iterations(t, ctx, "2026-11-16", "2026-11-22", "2026-11-23", "2026-11-29", "2026-11-30", "2026-12-13",
		"2026-12-14", "2026-12-27")
	id1, id2, id3, id4 := ids[0], ids[1], ids[2], ids[3]
	inIteration(t, ctx, id1, "t-retry", "t-cart")
	inIteration(t, ctx, id2, "t-auth")
	inIteration(t, ctx, id3, "t-copy")

	// The summaries are in English whatever the language around the call.
	if n := must(CloseEndedIterations(i18n.With(ctx, "pl"), "2026-12-07"))(t); n != 2 {
		t.Fatalf("closed %d iterations", n)
	}
	at1, at2 := closedAt(t, storedCycle(t, ctx, id1)), closedAt(t, storedCycle(t, ctx, id2))
	if got := ojson.DumpsCompact(storedCycle(t, ctx, id1).Value("closed")); got != `{"at":"`+at1+`","by":"Maja",`+
		`"auto":true,"done":1,"done_points":0,"canceled":0,"carried":[{"task":"t-retry","to":"`+id2+`"}]}` {
		t.Fatalf("iteration 1: %s", got)
	}
	if got := ojson.DumpsCompact(storedCycle(t, ctx, id2).Value("closed")); got != `{"at":"`+at2+`","by":"Maja",`+
		`"auto":true,"done":0,"done_points":0,"canceled":0,"carried":[{"task":"t-retry","to":"`+id3+`"},`+
		`{"task":"t-auth","to":"`+id3+`"}]}` {
		t.Fatalf("iteration 2: %s", got)
	}
	for _, id := range []string{id3, id4} {
		if store.Has(storedCycle(t, ctx, id), "closed") {
			t.Fatalf("iteration %s was completed", id)
		}
	}
	// t-retry went through iteration 2 into 3: two steps in its history.
	if got := carriedOver(t, ctx, "t-retry"); len(got) != 2 || got[0] != carryEvent("Maja", at1, id1, id2) ||
		got[1] != carryEvent("Maja", at2, id2, id3) {
		t.Fatalf("the steps of t-retry: %v", got)
	}
	for id, want := range map[string]string{"t-retry": id3, "t-auth": id3, "t-copy": id3, "t-cart": id1} {
		if got := task(t, ctx, id).Value("cycle"); got != want {
			t.Errorf("%s is in %v, want %s", id, got, want)
		}
	}
	updates := latestUpdates(t, ctx, 2)
	for i, want := range []string{
		`{"id":"up","health":"at_risk","text":"Iteration 1 completed automatically: 1 done, 1 carried over to Iteration 2.",` +
			`"author":"Maja","time":"` + at1 + `","iteration":{"cycle":"` + id1 + `","number":1,"done":1,"done_points":0,` +
			`"canceled":0,"carried":1,"to":[{"cycle":"` + id2 + `","count":1}],"auto":true}}`,
		`{"id":"up","health":"off_track","text":"Iteration 2 completed automatically: 0 done, 2 carried over to Iteration 3.",` +
			`"author":"Maja","time":"` + at2 + `","iteration":{"cycle":"` + id2 + `","number":2,"done":0,"done_points":0,` +
			`"canceled":0,"carried":2,"to":[{"cycle":"` + id3 + `","count":2}],"auto":true}}`,
	} {
		if got := withoutID(t, updates[i], "up"); got != want {
			t.Errorf("summary %d: %s", i+1, got)
		}
	}

	// A second run finds nothing more to complete.
	before := ojson.DumpsCompact(document(t, ctx))
	if n := must(CloseEndedIterations(ctx, "2026-12-07"))(t); n != 0 || ojson.DumpsCompact(document(t, ctx)) != before {
		t.Fatalf("the second run closed %d iterations", n)
	}
}

func TestTheServerLeavesAnIterationOpenUntilTheNextBeginsOrWhenTheProjectSaysSo(t *testing.T) {
	ctx := openDemo(t)
	ids := iterations(t, ctx, "2026-11-16", "2026-11-22", "2026-11-30", "2026-12-13")
	inIteration(t, ctx, ids[0], "t-retry")
	// A second project keeps its ended iterations open.
	saveProject(t, ctx, values("id", "shop", "name", "Shop", "revision", int64(1), "nodes", []any{},
		"edges", []any{}, "board", values("keep_iterations_open", true),
		"tasks", []any{values("id", "SHP-1", "label", "Banner", "status", "todo", "cycle", "cy-1")},
		"cycles", []any{values("id", "cy-1", "number", int64(1), "start", "2026-11-16", "end", "2026-11-22"),
			values("id", "cy-2", "number", int64(2), "start", "2026-11-23", "end", "2026-12-06")}))
	projects := func() string {
		t.Helper()
		return ojson.DumpsCompact(document(t, ctx)) + ojson.DumpsCompact(must(store.MapData(ctx, "shop"))(t))
	}
	before := projects()
	// Iteration 1 of orders ended on the 22nd, but iteration 2 begins only on the 30th.
	if n := must(CloseEndedIterations(ctx, "2026-11-29"))(t); n != 0 || projects() != before {
		t.Fatalf("closed %d iterations before the next one began", n)
	}
	shop := ojson.DumpsCompact(must(store.MapData(ctx, "shop"))(t))
	if n := must(CloseEndedIterations(ctx, "2026-11-30"))(t); n != 1 || !store.Has(storedCycle(t, ctx, ids[0]), "closed") {
		t.Fatalf("closed %d iterations once the next one began", n)
	}
	if ojson.DumpsCompact(must(store.MapData(ctx, "shop"))(t)) != shop {
		t.Fatal("a project that keeps its iterations open got one completed")
	}
}

// The oldest iteration goes first even when it was planned after a later one, so the chain still carries in steps.
func TestTheServerCompletesTheOldestIterationFirstWhateverOrderTheyWerePlannedIn(t *testing.T) {
	ctx := openDemo(t)
	// Iteration 1 starts a week after iteration 2, which was planned later; iteration 3 has begun.
	ids := iterations(t, ctx, "2026-11-23", "2026-11-29", "2026-11-16", "2026-11-22", "2026-11-30", "2026-12-13")
	later, earlier, begun := ids[0], ids[1], ids[2]
	inIteration(t, ctx, earlier, "t-retry")
	if n := must(CloseEndedIterations(ctx, "2026-12-07"))(t); n != 2 {
		t.Fatalf("closed %d iterations", n)
	}
	at1, at2 := closedAt(t, storedCycle(t, ctx, earlier)), closedAt(t, storedCycle(t, ctx, later))
	if got := carriedOver(t, ctx, "t-retry"); len(got) != 2 || got[0] != carryEvent(me, at1, earlier, later) ||
		got[1] != carryEvent(me, at2, later, begun) {
		t.Fatalf("the steps of t-retry: %v", got)
	}
	if got := ojson.DumpsCompact(storedCycle(t, ctx, later).Value("closed").(jsonval.Dict).Value("carried")); got !=
		`[{"task":"t-retry","to":"`+begun+`"}]` {
		t.Fatalf("iteration 1 carried %s", got)
	}
}

// A project whose ended iteration cannot be completed is left as it was and named in the error, every one of them;
// the other projects still get theirs completed.
func TestTheServerNamesEveryProjectWhoseIterationItCannotComplete(t *testing.T) {
	ctx := openDemo(t)
	ids := iterations(t, ctx, "2026-11-16", "2026-11-22", "2026-11-23", "2026-12-13")
	inIteration(t, ctx, ids[0], "t-retry")
	// Each of two more projects has an unfinished task whose start comes after its due date, which no edit gets past.
	broken := []string{"broken-a", "broken-b"}
	for _, id := range broken {
		saveProject(t, ctx, values("id", id, "name", id, "revision", int64(1), "nodes", []any{}, "edges", []any{},
			"tasks", []any{values("id", "B-1", "label", "Banner", "status", "todo", "cycle", "cy-1",
				"start", "2026-11-20", "due", "2026-11-18")},
			"cycles", []any{values("id", "cy-1", "number", int64(1), "start", "2026-11-16", "end", "2026-11-22"),
				values("id", "cy-2", "number", int64(2), "start", "2026-11-23", "end", "2026-12-13")}))
	}
	before := ojson.DumpsCompact(must(store.MapData(ctx, "broken-b"))(t))
	n, err := CloseEndedIterations(ctx, "2026-12-07")
	if n != 1 || !store.Has(storedCycle(t, ctx, ids[0]), "closed") {
		t.Fatalf("completed %d iterations", n)
	}
	if want := "project broken-a: The start cannot come after the due date.\n" +
		"project broken-b: The start cannot come after the due date."; err == nil || err.Error() != want {
		t.Fatalf("the failures: %v", err)
	}
	if ojson.DumpsCompact(must(store.MapData(ctx, "broken-b"))(t)) != before {
		t.Fatal("a project that failed kept part of the close")
	}
}

// An iteration without an ID (only a hand-edited database holds one) would match every task without an iteration:
// the closer neither completes it nor carries tasks into it.
func TestTheServerSkipsAnIterationWithoutAnID(t *testing.T) {
	ctx := openDemo(t)
	saveProject(t, ctx, values("id", "handmade", "name", "Handmade", "revision", int64(1), "nodes", []any{},
		"edges", []any{}, "tasks", []any{values("id", "H-1", "label", "Loose end", "status", "todo"),
			values("id", "H-2", "label", "Banner", "status", "todo", "cycle", "cy-2")},
		"cycles", []any{values("number", int64(1), "start", "2026-11-09", "end", "2026-11-15"),
			values("id", "cy-2", "number", int64(2), "start", "2026-11-16", "end", "2026-11-22"),
			values("number", int64(3), "start", "2026-11-23", "end", "2026-11-29"),
			values("id", "cy-4", "number", int64(4), "start", "2026-11-30", "end", "2026-12-13")}))
	if n := must(CloseEndedIterations(ctx, "2026-12-07"))(t); n != 1 {
		t.Fatalf("completed %d iterations", n)
	}
	data := must(store.MapData(ctx, "handmade"))(t)
	tasks := store.Index(store.List(data, "tasks"))
	if store.Has(store.Item(tasks, "H-1"), "cycle") || store.Item(tasks, "H-2").Value("cycle") != "cy-4" {
		t.Fatalf("the tasks after the close: %s", ojson.DumpsCompact(store.List(data, "tasks")))
	}
	for _, cycle := range store.Dicts(store.List(data, "cycles")) {
		if closed := store.Has(cycle, "closed"); closed != (cycle.Value("id") == "cy-2") {
			t.Fatalf("iteration %v completed: %v", cycle.Value("number"), closed)
		}
	}
}

// The closer's log gives each failure a line of its own.
func TestTheCloserLogsEachFailureOnALineOfItsOwn(t *testing.T) {
	var log strings.Builder
	logFailures(&log, errors.Join(errors.New("project a: one"), errors.New("project b: two")))
	logFailures(&log, errors.New("the projects cannot be listed"))
	want := "iterations: project a: one\niterations: project b: two\niterations: the projects cannot be listed\n"
	if log.String() != want {
		t.Fatalf("the log:\n%s", log.String())
	}
}

func TestATaskWindowOpenBeforeTheCloseCannotUndoTheCarryOver(t *testing.T) {
	ctx := openDemo(t)
	ids := iterations(t, ctx, "2026-11-30", "2026-12-13", "2026-12-14", "2026-12-27")
	inIteration(t, ctx, ids[0], "t-retry")
	const opened = "2026-12-12T09:00:00.000+00:00" // the version of the task the window shows
	changeDocument(t, ctx, func(data jsonval.Dict) {
		store.Item(store.Index(store.List(data, "tasks")), "t-retry").Set("updated_at", opened)
	})
	fixToday(t, "2026-12-13")
	must(CompleteCycle(ctx, "orders", me, values("cycle_id", ids[0])))(t)
	// The window saves the task whole, with the iteration it showed.
	_, err := EditTask(ctx, "orders", "t-retry", me, values("label", "Retry a declined card", "cycle", ids[0]), opened)
	wantError(t, err, apperr.Conflict, changedElsewhere)
	if task(t, ctx, "t-retry").Value("cycle") != ids[1] {
		t.Fatal("the window's save undid the carry-over")
	}
}

func TestTheProjectCanKeepItsEndedIterationsOpen(t *testing.T) {
	ctx := openDemo(t)
	settings := must(SetProjectOptions(ctx, "orders", me, values("keep_iterations_open", true)))(t)
	if got := ojson.DumpsCompact(settings); got != `{"wip":{},"wip_per_owner":null,"keep_iterations_open":true}` {
		t.Fatalf("settings: %s", got)
	}
	if !store.KeepIterationsOpen(document(t, ctx)) {
		t.Fatal("the option was not stored")
	}
	_, err := SetProjectOptions(ctx, "orders", me, values("keep_iterations_open", "yes"))
	wantError(t, err, apperr.Invalid, "The option keep_iterations_open is true or false.")
	must(SetProjectOptions(ctx, "orders", me, values("keep_iterations_open", false)))(t)
	if got := ojson.DumpsCompact(document(t, ctx).Value("board")); got != `{"wip":{},"wip_per_owner":null}` {
		t.Fatalf("false removes the option: %s", got)
	}
}

package mcp

// Tests of the plan agents read through the tools they already use: get_inbox tells what the project works towards
// now, get_task and claim_task where the task stands in it. A project or a task without a plan answers as before.

import (
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/inbox"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

// fixToday makes the server's day the given date for one test.
func fixToday(t *testing.T, day string) {
	t.Helper()
	prev := team.Today
	t.Cleanup(func() { team.Today = prev })
	team.Today = func() string { return day }
}

// planned is the answer of a planning call that must succeed: planned(team.SaveCycle(...))(t).
func planned(value py.Dict, err error) func(t *testing.T) py.Dict {
	return func(t *testing.T) py.Dict {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
}

func TestTheToolDescriptionsPointAgentsAtThePlan(t *testing.T) {
	for name, sentence := range map[string]string{
		"get_inbox": "plan tells what the project works towards now: its current iteration, next milestone and latest status update.",
		"list_work": `cycle: "current" lists the current iteration's tasks.`,
	} {
		if description := py.Str(byName[name].Value("description")); !strings.HasSuffix(description, " "+sentence) {
			t.Errorf("%s does not end with %q: %s", name, sentence, description)
		}
		if words := len(strings.Fields(sentence)); words >= 25 {
			t.Errorf("%s: the added sentence has %d words", name, words)
		}
	}
}

func TestGetInboxCarriesThePlanOnlyWhenThereIsOne(t *testing.T) {
	ctx := openDemo(t)
	fixToday(t, "2026-12-06")
	items, err := inbox.Agent(ctx, "orders", "Codex")
	if err != nil {
		t.Fatal(err)
	}
	page := planned((store.Page{}).Paged(ctx, py.NewDict(), "items", items, store.PageBudget))(t)
	before := ojson.Dumps(page.Set("instructions", inbox.WorkQueue), -1)
	if text, _ := tool(t, ctx, "Codex", "get_inbox"); text != before {
		t.Fatalf("without a plan get_inbox changed:\n%s", text)
	}
	// An about card without a summary is no plan either.
	planned(team.SaveAbout(ctx, "orders", owner, py.NewDict("status", "started")))(t)
	if text, _ := tool(t, ctx, "Codex", "get_inbox"); text != before {
		t.Fatalf("an about card without a summary changed get_inbox:\n%s", text)
	}

	planned(team.SaveAbout(ctx, "orders", owner, py.NewDict("summary", "Orders and payments")))(t)
	cycle := planned(team.SaveCycle(ctx, "orders", owner, py.NewDict("name", "Payments hardening",
		"start", "2026-11-30", "end", "2026-12-13")))(t)
	milestone := planned(team.SaveMilestone(ctx, "orders", owner, py.NewDict("name", "Payments MVP",
		"target", "2026-12-15")))(t)
	for _, id := range []string{"t-retry", "t-cart"} {
		planned(team.EditTask(ctx, "orders", id, owner, py.NewDict("cycle", cycle.Value("id"),
			"milestone", milestone.Value("id")), nil))(t)
	}
	update := planned(team.PostUpdate(ctx, "orders", owner, "at_risk", "The payment provider changed its retry rules."))(t)

	inboxAnswer := answer(t, ctx, "Codex", "get_inbox")
	if got := strings.Join(inboxAnswer.Keys(), ","); got != "total,count,items,instructions,plan" {
		t.Fatalf("keys of get_inbox: %s", got)
	}
	want := `{"summary":"Orders and payments",` +
		`"current_cycle":{"id":"` + py.Str(cycle.Value("id")) + `","number":1,"name":"Payments hardening",` +
		`"start":"2026-11-30","end":"2026-12-13","days_left":7,"open":1,"done":1},` +
		`"next_milestone":{"id":"` + py.Str(milestone.Value("id")) + `","name":"Payments MVP","target":"2026-12-15",` +
		`"open":1,"done":1},` +
		`"latest_update":{"health":"at_risk","text":"The payment provider changed its retry rules.",` +
		`"author":"Local reviewer","time":"` + py.Str(update.Value("time")) + `"}}`
	if got := ojson.DumpsCompact(inboxAnswer.Value("plan")); got != want {
		t.Fatalf("plan:\n%s\nwant\n%s", got, want)
	}

	filters := []any{"cycle", "current", "milestone", milestone.Value("id"), "limit", int64(1)}
	work := answer(t, ctx, "Codex", "list_work", filters...)
	if work.Value("total") != int64(2) || len(store.List(work, "tasks")) != 1 || work.Value("next_cursor") == nil {
		t.Fatalf("first page of the tasks in the current cycle and milestone: %v", work)
	}
	more := answer(t, ctx, "Codex", "list_work", append(filters, "cursor", work.Value("next_cursor"))...)
	if more.Value("total") != int64(2) || len(store.List(more, "tasks")) != 1 || more.Value("next_cursor") != nil {
		t.Fatalf("last page of the tasks in the current cycle and milestone: %v", more)
	}
}

func TestGetTaskAndClaimTaskShowWhereTheTaskStandsInThePlan(t *testing.T) {
	ctx := openDemo(t)
	cycle := planned(team.SaveCycle(ctx, "orders", owner, py.NewDict("name", "Polish", "start", "2026-11-30",
		"end", "2026-12-13")))(t)
	milestone := planned(team.SaveMilestone(ctx, "orders", owner, py.NewDict("name", "Beta")))(t)
	planned(team.EditTask(ctx, "orders", "t-retry", owner, py.NewDict("cycle", cycle.Value("id"),
		"milestone", milestone.Value("id")), nil))(t)
	// A milestone deleted by hand (an edited import) leaves its ID on t-auth; DeleteMilestone would take it off.
	err := store.Transaction(ctx, true, func(tx *store.Tx) error {
		data, err := store.Project(tx, "orders")
		if err != nil {
			return err
		}
		store.Item(store.Index(store.List(data, "tasks")), "t-auth").Set("milestone", "ms-deleted")
		return store.Save(tx, data)
	})
	if err != nil {
		t.Fatal(err)
	}
	wantCycle := `{"id":"` + py.Str(cycle.Value("id")) + `","number":1,"name":"Polish","start":"2026-11-30","end":"2026-12-13"}`
	wantPlan := `{"cycle":` + wantCycle + `,"milestone":{"id":"` + py.Str(milestone.Value("id")) + `","name":"Beta"}}`

	got := answer(t, ctx, "Codex", "get_task", "task_id", "t-retry")
	if plan := ojson.DumpsCompact(got.Value("plan")); plan != wantPlan {
		t.Fatalf("get_task of a planned task: %s", plan)
	}
	if keys := got.Keys(); keys[len(keys)-1] != "plan" {
		t.Fatalf("expected plan last, got %v", keys)
	}
	for _, id := range []string{"t-auth", "t-cart"} { // a deleted milestone, and neither
		if found, has := answer(t, ctx, "Codex", "get_task", "task_id", id).Get("plan"); has {
			t.Fatalf("get_task of %s has a plan: %s", id, ojson.DumpsCompact(found))
		}
	}

	claimed := answer(t, ctx, "Codex", "claim_task", "task_id", "t-retry")
	if claimed.Value("status") != "in_progress" || ojson.DumpsCompact(claimed.Value("plan")) != wantPlan {
		t.Fatalf("claim_task of a planned task: %s", ojson.DumpsCompact(claimed))
	}
	// The plan is part of the answer, not of the task kept on the map.
	data, err := store.MapData(ctx, "orders")
	if err != nil {
		t.Fatal(err)
	}
	if store.Has(store.Item(store.Index(store.List(data, "tasks")), "t-retry"), "plan") {
		t.Fatal("claim_task saved the plan into the task")
	}
	if _, has := answer(t, ctx, "Codex", "claim_task", "task_id", "t-auth").Get("plan"); has {
		t.Fatal("claim_task of a task whose milestone was deleted has a plan")
	}
}

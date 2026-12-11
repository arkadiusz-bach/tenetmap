package team

// Tests of the plan agents are handed: what the project works towards now (Plan) and where one task stands in it
// (TaskPlan). Both only read the document.

import (
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// planned is a project document with these tasks and planning data (key, value pairs).
func planned(tasks []any, pairs ...any) jsonval.Dict {
	return values(append([]any{"id", "shop", "name", "Shop", "revision", int64(3), "nodes", []any{}, "edges", []any{},
		"tasks", tasks}, pairs...)...)
}

// planOf is Plan as compact JSON, checking that it left the document as it was.
func planOf(t *testing.T, data jsonval.Dict, today string) string {
	t.Helper()
	before := ojson.DumpsCompact(data)
	got := ojson.DumpsCompact(Plan(data, today))
	if ojson.DumpsCompact(data) != before {
		t.Fatal("Plan changed the document")
	}
	return got
}

func TestAProjectWithoutAPlanHasAnEmptyPlan(t *testing.T) {
	for name, data := range map[string]jsonval.Dict{
		"nothing planned":                 planned([]any{values("id", "SHP-1", "status", "todo")}),
		"an about card without a summary": planned([]any{}, "about", values("status", "started", "lead", "Anna")),
		"tasks pointing at plans the project no longer has": planned([]any{
			values("id", "SHP-1", "status", "todo", "cycle", "cy-gone", "milestone", "ms-gone")}),
		"only past plans": planned([]any{},
			"cycles", []any{values("id", "cy-1", "number", int64(1), "start", "2026-11-01", "end", "2026-11-14")},
			"milestones", []any{values("id", "ms-1", "name", "Alpha", "target", "2026-11-20"),
				values("id", "ms-2", "name", "Someday")}),
	} {
		if got := planOf(t, data, "2026-12-06"); got != `{}` {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestAPlanWithOnlyASummary(t *testing.T) {
	data := planned([]any{}, "about", values("summary", "Orders and payments", "status", "started"))
	if got := planOf(t, data, "2026-12-06"); got != `{"summary":"Orders and payments"}` {
		t.Fatalf("plan: %s", got)
	}
}

func TestTheCurrentCycleCountsItsDaysAndTasks(t *testing.T) {
	data := planned([]any{
		values("id", "SHP-1", "status", "todo", "cycle", "cy-2"),
		values("id", "SHP-2", "status", "done", "cycle", "cy-2"),
		values("id", "SHP-3", "status", "canceled", "cycle", "cy-2"),
		values("id", "SHP-4", "status", "in_progress", "cycle", "cy-2"),
		values("id", "SHP-5", "cycle", "cy-2"), // a task from before statuses: to do
		values("id", "SHP-6", "status", "done", "cycle", "cy-1"),
		values("id", "SHP-7", "status", "todo"),
	}, "cycles", []any{
		values("id", "cy-1", "number", int64(1), "start", "2026-11-16", "end", "2026-11-29"),
		values("id", "cy-2", "number", int64(2), "name", "Payments hardening", "start", "2026-11-30", "end", "2026-12-13"),
	})
	for today, want := range map[string]string{
		"2026-11-30": `{"current_cycle":{"id":"cy-2","number":2,"name":"Payments hardening","start":"2026-11-30",` +
			`"end":"2026-12-13","days_left":13,"open":3,"done":1}}`,
		"2026-12-06": `{"current_cycle":{"id":"cy-2","number":2,"name":"Payments hardening","start":"2026-11-30",` +
			`"end":"2026-12-13","days_left":7,"open":3,"done":1}}`,
		"2026-12-13": `{"current_cycle":{"id":"cy-2","number":2,"name":"Payments hardening","start":"2026-11-30",` +
			`"end":"2026-12-13","days_left":0,"open":3,"done":1}}`,
		"2026-12-14": `{}`,
		"2026-11-29": `{"current_cycle":{"id":"cy-1","number":1,"start":"2026-11-16","end":"2026-11-29","days_left":0,` +
			`"open":0,"done":1}}`,
	} {
		if got := planOf(t, data, today); got != want {
			t.Errorf("on %s: %s\nwant %s", today, got, want)
		}
	}
	// A cycle crosses the end of a month and of a year in calendar days.
	year := planned([]any{}, "cycles", []any{values("id", "cy-9", "number", int64(9), "start", "2026-12-28",
		"end", "2027-01-10")})
	if got := planOf(t, year, "2026-12-31"); !strings.Contains(got, `"days_left":10,`) {
		t.Fatalf("across the new year: %s", got)
	}
}

// A completed iteration is never the current one, not even on its last day: its unfinished work went elsewhere.
func TestACompletedIterationIsNeverTheCurrentOne(t *testing.T) {
	data := planned([]any{values("id", "SHP-1", "status", "done", "cycle", "cy-2"),
		values("id", "SHP-2", "status", "todo", "cycle", "cy-3")}, "cycles", []any{
		values("id", "cy-2", "number", int64(2), "start", "2026-11-30", "end", "2026-12-13",
			"closed", values("at", "2026-12-13T15:00:00.000+00:00", "by", "Anna", "auto", false, "done", int64(1),
				"done_points", int64(0), "canceled", int64(0), "carried", []any{})),
		values("id", "cy-3", "number", int64(3), "start", "2026-12-14", "end", "2026-12-27"),
	})
	row := values("id", "shop", "name", "Shop", "revision", int64(3))
	for _, today := range []string{"2026-12-06", "2026-12-13"} {
		if got := planOf(t, data, today); got != `{}` {
			t.Errorf("on %s: %s", today, got)
		}
		if summary := Summary(row, data, 0, today); store.Has(summary, "current_cycle") {
			t.Errorf("the summary on %s: %s", today, ojson.DumpsCompact(summary))
		}
	}
	if got := planOf(t, data, "2026-12-14"); got != `{"current_cycle":{"id":"cy-3","number":3,"start":"2026-12-14",`+
		`"end":"2026-12-27","days_left":13,"open":1,"done":0}}` {
		t.Fatalf("the next iteration: %s", got)
	}
}

// The app and the import give every cycle and milestone an ID; one without (a raw edit) is carried by no task.
func TestACycleOrMilestoneWithoutAnIDCountsNoTasks(t *testing.T) {
	data := planned([]any{values("id", "SHP-1", "status", "todo"), values("id", "SHP-2", "status", "done")},
		"cycles", []any{values("number", int64(1), "start", "2026-12-01", "end", "2026-12-14")},
		"milestones", []any{values("name", "Beta", "target", "2026-12-20")})
	if got := planOf(t, data, "2026-12-06"); got != `{"current_cycle":{"number":1,"start":"2026-12-01","end":"2026-12-14",`+
		`"days_left":8,"open":0,"done":0},"next_milestone":{"name":"Beta","target":"2026-12-20","open":0,"done":0}}` {
		t.Fatalf("plan: %s", got)
	}
}

func TestTheNextMilestoneIsTheNearestNotInThePast(t *testing.T) {
	data := planned([]any{
		values("id", "SHP-1", "status", "todo", "milestone", "ms-2"),
		values("id", "SHP-2", "status", "done", "milestone", "ms-2"),
		values("id", "SHP-3", "status", "canceled", "milestone", "ms-2"),
		values("id", "SHP-4", "status", "review", "milestone", "ms-2"),
		values("id", "SHP-5", "status", "todo", "milestone", "ms-1"),
	}, "milestones", []any{
		values("id", "ms-1", "name", "Alpha", "target", "2026-12-01"),
		values("id", "ms-2", "name", "Payments MVP", "target", "2026-12-15", "description", "First payments."),
		values("id", "ms-3", "name", "Launch", "target", "2027-03-01"),
		values("id", "ms-4", "name", "Someday"),
	})
	want := `{"next_milestone":{"id":"ms-2","name":"Payments MVP","target":"2026-12-15","open":2,"done":1}}`
	for _, today := range []string{"2026-12-06", "2026-12-15"} {
		if got := planOf(t, data, today); got != want {
			t.Errorf("on %s: %s\nwant %s", today, got, want)
		}
	}
	if got := planOf(t, data, "2026-12-16"); got != `{"next_milestone":{"id":"ms-3","name":"Launch","target":"2027-03-01",`+
		`"open":0,"done":0}}` {
		t.Errorf("after the target of ms-2: %s", got)
	}
}

func TestTheLatestUpdateIsCutTo400Characters(t *testing.T) {
	long := strings.Repeat("ż", 600)
	data := planned([]any{}, "updates", []any{
		values("id", "up-1", "health", "on_track", "text", "Fine.", "author", "Anna", "time", "2026-12-01T10:00:00.000+00:00"),
		values("id", "up-2", "health", "at_risk", "text", long, "author", "Local reviewer",
			"time", "2026-12-06T09:30:00.000+00:00"),
	})
	update := Plan(data, "2026-12-06").Value("latest_update").(jsonval.Dict)
	text := jsonval.Str(update.Value("text"))
	if strings.Join(update.Keys(), ",") != "health,text,author,time" || update.Value("health") != "at_risk" ||
		update.Value("author") != "Local reviewer" || update.Value("time") != "2026-12-06T09:30:00.000+00:00" {
		t.Fatalf("latest update: %s", ojson.DumpsCompact(update))
	}
	if jsonval.Len(text) != 400 || text != strings.Repeat("ż", 399)+"…" {
		t.Fatalf("expected 399 characters and an ellipsis, got %d characters ending %q", jsonval.Len(text), jsonval.Slice(text, 390, 400))
	}
	short := planned([]any{}, "updates", []any{values("id", "up-1", "health", "off_track", "text", "Blocked by the bank.",
		"author", "Anna", "time", "2026-12-01T10:00:00.000+00:00")})
	if got := planOf(t, short, "2026-12-06"); got != `{"latest_update":{"health":"off_track","text":"Blocked by the bank.",`+
		`"author":"Anna","time":"2026-12-01T10:00:00.000+00:00"}}` {
		t.Fatalf("a short update: %s", got)
	}
	exact := strings.Repeat("x", 400)
	if got := Plan(planned([]any{}, "updates", []any{values("health", "on_track", "text", exact)}), "2026-12-06").
		Value("latest_update").(jsonval.Dict).Value("text"); got != exact {
		t.Fatalf("a text of exactly 400 characters was cut: %v", got)
	}
}

func TestAWholePlanComesInItsOrder(t *testing.T) {
	data := planned([]any{values("id", "SHP-1", "status", "todo", "cycle", "cy-1", "milestone", "ms-1")},
		"updates", []any{values("id", "up-1", "health", "on_track", "text", "Fine.", "author", "Anna",
			"time", "2026-12-01T10:00:00.000+00:00")},
		"milestones", []any{values("id", "ms-1", "name", "Beta", "target", "2026-12-20")},
		"cycles", []any{values("id", "cy-1", "number", int64(1), "start", "2026-12-01", "end", "2026-12-14")},
		"about", values("summary", "Shop front"))
	if got := planOf(t, data, "2026-12-06"); got != `{"summary":"Shop front",`+
		`"current_cycle":{"id":"cy-1","number":1,"start":"2026-12-01","end":"2026-12-14","days_left":8,"open":1,"done":0},`+
		`"next_milestone":{"id":"ms-1","name":"Beta","target":"2026-12-20","open":1,"done":0},`+
		`"latest_update":{"health":"on_track","text":"Fine.","author":"Anna","time":"2026-12-01T10:00:00.000+00:00"}}` {
		t.Fatalf("plan: %s", got)
	}
}

func TestATaskPlanNamesTheCycleAndMilestoneTheProjectStillHas(t *testing.T) {
	data := planned([]any{},
		"cycles", []any{values("id", "cy-2", "number", int64(2), "name", "Polish", "start", "2026-11-30", "end", "2026-12-13"),
			values("id", "cy-3", "number", int64(3), "start", "2026-12-14", "end", "2026-12-27")},
		"milestones", []any{values("id", "ms-1", "name", "Beta", "target", "2026-12-20", "description", "First users."),
			values("id", "ms-2", "name", "Someday")})
	before := ojson.DumpsCompact(data)
	for _, c := range []struct {
		task jsonval.Dict
		want string
	}{
		{values("id", "SHP-1", "cycle", "cy-2", "milestone", "ms-1"), `{"cycle":{"id":"cy-2","number":2,"name":"Polish",` +
			`"start":"2026-11-30","end":"2026-12-13"},"milestone":{"id":"ms-1","name":"Beta","target":"2026-12-20"}}`},
		{values("id", "SHP-2", "cycle", "cy-3"), `{"cycle":{"id":"cy-3","number":3,"start":"2026-12-14","end":"2026-12-27"}}`},
		{values("id", "SHP-3", "milestone", "ms-2"), `{"milestone":{"id":"ms-2","name":"Someday"}}`},
		{values("id", "SHP-4", "cycle", "cy-3", "milestone", "ms-gone"), `{"cycle":{"id":"cy-3","number":3,` +
			`"start":"2026-12-14","end":"2026-12-27"}}`},
		{values("id", "SHP-5", "cycle", "cy-gone", "milestone", "ms-gone"), `{}`},
		{values("id", "SHP-6", "status", "todo"), `{}`},
	} {
		if got := ojson.DumpsCompact(TaskPlan(data, c.task)); got != c.want {
			t.Errorf("%s: %s\nwant %s", c.task.Value("id"), got, c.want)
		}
	}
	if ojson.DumpsCompact(data) != before {
		t.Fatal("TaskPlan changed the document")
	}
}

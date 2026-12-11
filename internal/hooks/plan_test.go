package hooks

// Tests of the plan block of the session-start index: what the project works towards now, after the rules index and
// before the knowledge, whole even when the index has to shrink for it.

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

const reviewer = "Local reviewer"

// planDemo opens the demo database with the server's day fixed, and returns a function that starts a session.
func planDemo(t *testing.T) (context.Context, func(session string) string) {
	t.Helper()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	t.Cleanup(store.Close)
	prevToday, prevKnowledge := team.Today, Knowledge
	t.Cleanup(func() { team.Today, Knowledge = prevToday, prevKnowledge })
	team.Today = func() string { return "2026-12-06" }
	ctx := i18n.With(context.Background(), "en")
	return ctx, func(session string) string {
		t.Helper()
		out, err := SessionStart(ctx, "orders", jsonval.NewDict("session_id", session), "claude", "http://127.0.0.1:1", nil)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
}

func ok[T any](value T, err error) func(t *testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
}

// plan gives orders a cycle, a milestone, two tasks in both and a long status update, and returns the plan block
// the session start shows for it.
func plan(t *testing.T, ctx context.Context) string {
	t.Helper()
	cycle := ok(team.SaveCycle(ctx, "orders", reviewer, jsonval.NewDict("name", "Payments hardening", "start", "2026-11-30",
		"end", "2026-12-13")))(t)
	milestone := ok(team.SaveMilestone(ctx, "orders", reviewer, jsonval.NewDict("name", "Payments MVP",
		"target", "2026-12-15")))(t)
	for _, id := range []string{"t-retry", "t-cart"} {
		ok(team.EditTask(ctx, "orders", id, reviewer, jsonval.NewDict("cycle", cycle.Value("id"),
			"milestone", milestone.Value("id")), nil))(t)
	}
	text := "The payment provider changed its retry rules.\n\n" + strings.Repeat("We wait for their answer. ", 10)
	update := ok(team.PostUpdate(ctx, "orders", reviewer, "at_risk", text))(t)
	line := strings.Join(strings.Fields(text), " ")
	return "## Plan\n" +
		`Iteration 1 "Payments hardening" until 2026-12-13 (7 days left): 1 open, 1 done.` + "\n" +
		`Next milestone: "Payments MVP" on 2026-12-15 (1 open, 1 done).` + "\n" +
		"Latest update (at risk, " + jsonval.Str(update.Value("time"))[:10] + ", Local reviewer): " + jsonval.Slice(line, 0, 199) + "…"
}

func TestSessionStartShowsThePlanAfterTheIndex(t *testing.T) {
	ctx, start := planDemo(t)
	plain := start("s-1")
	if strings.Contains(plain, "## Plan") {
		t.Fatalf("a project without a plan got a plan block:\n%s", plain)
	}
	// A summary alone has no line of the block, so it adds no empty block.
	ok(team.SaveAbout(ctx, "orders", reviewer, jsonval.NewDict("summary", "Orders and payments")))(t)
	if got := start("s-2"); got != plain {
		t.Fatalf("a plan with only a summary changed the session start:\n%s", got)
	}

	block := plan(t, ctx)
	if got := start("s-3"); got != plain+"\n\n"+block {
		t.Fatalf("expected the plan after the index:\n%s\nwant the block\n%s", got, block)
	}
	Knowledge = func(ctx context.Context, projectID string) string { return "Pinned knowledge of " + projectID + "." }
	if got := start("s-4"); got != plain+"\n\n"+block+"\n\nPinned knowledge of orders." {
		t.Fatalf("expected the plan between the index and the knowledge:\n%s", got)
	}
}

func TestThePlanStaysWholeWhenTheIndexMustShrink(t *testing.T) {
	ctx, start := planDemo(t)
	plain := start("s-1")
	block := plan(t, ctx)
	// Knowledge that leaves the index and the plan half the room the index needs: the index shrinks, the plan does not.
	long := strings.Repeat("k", IndexChars-jsonval.Len(plain)/2-jsonval.Len(block)-4)
	Knowledge = func(ctx context.Context, projectID string) string { return long }
	got := start("s-2")
	if !strings.HasSuffix(got, "\n\n"+block+"\n\n"+long) {
		t.Fatalf("expected the plan and the knowledge whole at the end, got %d characters:\n%s", jsonval.Len(got),
			jsonval.Slice(got, 0, 2000))
	}
	rules := strings.TrimSuffix(got, "\n\n"+block+"\n\n"+long)
	if jsonval.Len(rules) >= jsonval.Len(plain) || jsonval.Len(got) > IndexChars {
		t.Fatalf("expected the index shortened from %d characters to fit %d in all, got %d (index %d)",
			jsonval.Len(plain), IndexChars, jsonval.Len(got), jsonval.Len(rules))
	}
}

func TestThePlanBlockShowsOnlyTheLinesItHasData(t *testing.T) {
	en := i18n.With(context.Background(), "en")
	pl := i18n.With(context.Background(), "pl")
	cycle := jsonval.NewDict("current_cycle", jsonval.NewDict("id", "cy-1", "number", int64(3), "start", "2026-12-01",
		"end", "2026-12-07", "days_left", int64(1), "open", int64(0), "done", int64(2)))
	if got := planMarkdown(en, cycle); got != "## Plan\nIteration 3 until 2026-12-07 (1 day left): 0 open, 2 done." {
		t.Fatalf("an unnamed iteration: %q", got)
	}
	if got := planMarkdown(pl, cycle); got != "## Plan\nIteracja 3 do 2026-12-07 (został 1 dzień): otwarte 0, "+
		"zrobione 2." {
		t.Fatalf("in Polish: %q", got)
	}
	update := jsonval.NewDict("latest_update", jsonval.NewDict("health", "off_track", "text", "Stuck."))
	if got := planMarkdown(en, update); got != "## Plan\nLatest update (off track): Stuck." {
		t.Fatalf("an update without author and time: %q", got)
	}
	for _, empty := range []jsonval.Dict{jsonval.NewDict(), jsonval.NewDict("summary", "Orders and payments")} {
		if got := planMarkdown(en, empty); got != "" {
			t.Fatalf("a plan without lines: %q", got)
		}
	}
	// Names kept in an imported document can be longer than the app allows; the block cuts them to its limits.
	named := jsonval.NewDict("next_milestone", jsonval.NewDict("id", "ms-1", "name", strings.Repeat("m", 500),
		"target", "2026-12-15", "open", int64(1), "done", int64(0)))
	if got := planMarkdown(en, named); jsonval.Len(got) > 200 || !strings.Contains(got, strings.Repeat("m", team.MaxMilestoneName-1)+"…") {
		t.Fatalf("a long milestone name: %d characters, %q", jsonval.Len(got), got)
	}
}

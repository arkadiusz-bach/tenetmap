package repoexport

// Tests of the export of the newer task model: the statuses Triage, Backlog and Canceled, the fields estimate,
// related and duplicate_of, and the events of canceling and reopening a task. A project without any of them exports
// as before, which the parity test checks file by file.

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

const owner = "Local reviewer"

func openDemo(t *testing.T) context.Context {
	t.Helper()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "x.sqlite3"))
	t.Cleanup(store.Close)
	return i18n.With(context.Background(), "en")
}

func files(t *testing.T, ctx context.Context) map[string]string {
	t.Helper()
	rendered, err := Files(ctx, "orders")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, k := range rendered.Keys() {
		out[k] = rendered.Value(k).(string)
	}
	return out
}

func contains(t *testing.T, name, text string, wanted ...string) {
	t.Helper()
	for _, want := range wanted {
		if !strings.Contains(text, want) {
			t.Fatalf("%s lacks %q:\n%s", name, want, text)
		}
	}
}

func TestTheReadmeCountsOnlyTheStatusesInUse(t *testing.T) {
	ctx := openDemo(t)
	contains(t, "README.md", files(t, ctx)["README.md"],
		"| [tasks.md](tasks.md) | 5 tasks: in progress 1, to review 1, blocked 1, to do 1, done 1 |")
	if _, err := team.MoveTask(ctx, "orders", "t-retry", owner, "backlog", nil, "", nil, nil); err != nil {
		t.Fatal(err)
	}
	contains(t, "README.md", files(t, ctx)["README.md"],
		"| [tasks.md](tasks.md) | 5 tasks: in progress 1, to review 1, blocked 1, to do 0, backlog 1, done 1 |")
}

func TestTheExportShowsCanceledTasksAndTheNewFields(t *testing.T) {
	ctx := openDemo(t)
	feedback, err := team.AddTask(ctx, "orders", owner, "Collect feedback", []any{"cart"}, nil,
		jsonval.NewDict("status", "backlog", "estimate", int64(3), "related", []any{"t-retry"}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := team.AddTask(ctx, "orders", owner, "Spike on wallets", []any{"cart"}, nil,
		jsonval.NewDict("status", "triage")); err != nil {
		t.Fatal(err)
	}
	if _, err := team.MoveTask(ctx, "orders", "t-retry", owner, "canceled", nil, "Covered by the feedback task",
		feedback.Value("id"), nil); err != nil {
		t.Fatal(err)
	}
	retry := store.Item(store.Index(store.List(must(store.MapData(ctx, "orders"))(t), "tasks")), "t-retry")
	out := files(t, ctx)
	contains(t, "README.md", out["README.md"],
		"7 tasks: in progress 1, to review 1, blocked 1, to do 0, triage 1, backlog 1, done 1, canceled 1 |")
	index := out["tasks.md"]
	contains(t, "tasks.md", index, "## Triage (1)", "## Backlog (1)", "## Canceled (1)")
	if !(strings.Index(index, "## Triage") < strings.Index(index, "## Backlog") &&
		strings.Index(index, "## Backlog") < strings.Index(index, "## Done") &&
		strings.Index(index, "## Done") < strings.Index(index, "## Canceled")) {
		t.Fatalf("tasks.md groups the statuses out of order:\n%s", index)
	}
	contains(t, "tasks/ORD-1.md", out["tasks/ORD-1.md"], "`ORD-1` · **Backlog**", "- Estimate: 3",
		"- Related: ["+jsonval.Str(retry.Value("label"))+"](t-retry.md)")
	contains(t, "tasks/t-retry.md", out["tasks/t-retry.md"], "`t-retry` · **Canceled**",
		"- Canceled: "+owner+", "+date(retry.Value("canceled_at")), "- Duplicate of: [Collect feedback](ORD-1.md)",
		"canceled the task as a duplicate of `ORD-1`", "> Covered by the feedback task")
	contains(t, "history.md", out["history.md"], "· "+owner+" · canceled the task · [")

	if _, err := team.MoveTask(ctx, "orders", "t-retry", owner, "todo", nil, "", nil, nil); err != nil {
		t.Fatal(err)
	}
	contains(t, "tasks/t-retry.md", files(t, ctx)["tasks/t-retry.md"], "reopened the task to To do")
}

func must[T any](value T, err error) func(t *testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
}

func TestThePlanGetsAFileOnlyWhenTheProjectHasOne(t *testing.T) {
	ctx := openDemo(t)
	if _, has := files(t, ctx)["plan.md"]; has {
		t.Fatal("a project without planning data exports plan.md")
	}
	cycle := must(team.SaveCycle(ctx, "orders", owner, jsonval.NewDict("name", "First", "start", "2026-01-05",
		"end", "2026-01-18")))(t)
	milestone := must(team.SaveMilestone(ctx, "orders", owner, jsonval.NewDict("name", "Beta", "target", "2026-03-01",
		"description", "First | users")))(t)
	must(team.SaveAbout(ctx, "orders", owner, jsonval.NewDict("summary", "Orders and payments", "status", "started",
		"lead", owner, "description", "Everything about orders.")))(t)
	must(team.PostUpdate(ctx, "orders", owner, "at_risk", "The bank is slow."))(t)
	must(team.EditTask(ctx, "orders", "t-auth", owner, jsonval.NewDict("cycle", cycle.Value("id"),
		"milestone", milestone.Value("id")), nil))(t)
	out := files(t, ctx)
	contains(t, "README.md", out["README.md"],
		"| [plan.md](plan.md) | the project's summary, 1 status update, 1 iteration and 1 milestone |")
	contains(t, "plan.md", out["plan.md"], "# Plan of Order system", "Orders and payments",
		"- Status: started", "- Lead: "+owner, "Everything about orders.", "## Status updates",
		"· "+owner+" · at risk**", "> The bank is slow.", "## Iterations",
		"| Iteration | Name | Start | End | Tasks |", "| 1 | First | 2026-01-05 | 2026-01-18 | 1 |",
		"## Milestones", "| Beta | 2026-03-01 | 1 | First \\| users |")
	contains(t, "tasks/t-auth.md", out["tasks/t-auth.md"], "- Iteration: 1 (First)", "- Milestone: Beta")
}

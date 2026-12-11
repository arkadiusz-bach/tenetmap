package review

// Tests of reviews around the newer task statuses: a canceled task gets no plan review, and a free task (one with no
// place on the map) still has a brief.

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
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

func TestACanceledTaskGetsNoPlanReview(t *testing.T) {
	ctx := openDemo(t)
	if _, err := team.MoveTask(ctx, "orders", "t-retry", owner, "canceled", nil, "", nil, nil); err != nil {
		t.Fatal(err)
	}
	queue, err := QueueFor(ctx, "orders", "Claude", "plan", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := ojson.DumpsCompact(queue.Value("items")); strings.Contains(got, "t-retry") {
		t.Fatalf("a canceled task waits for a plan review: %s", got)
	}
	_, err = Submit(ctx, "orders", "t-retry", "Claude", "plan", "ok", "Looks fine.", nil)
	if !apperr.Is(err, apperr.Conflict) || err.Error() != "The task was canceled." {
		t.Fatalf("a plan review of a canceled task: %v", err)
	}
}

func TestAFreeTaskHasABrief(t *testing.T) {
	ctx := openDemo(t)
	if _, err := team.SetProjectOptions(ctx, "orders", owner, jsonval.NewDict("free_tasks", true)); err != nil {
		t.Fatal(err)
	}
	task, err := team.AddTask(ctx, "orders", owner, "Write the release notes", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	brief, err := Brief(ctx, "orders", task.Value("id"), "Claude", nil)
	if err != nil {
		t.Fatal(err)
	}
	got := brief.Value("task").(jsonval.Dict)
	if brief.Value("stage") != "plan" || ojson.DumpsCompact(got.Value("anchors")) != "[]" {
		t.Fatalf("brief of a free task: %s", ojson.DumpsCompact(brief))
	}
	if _, err := Submit(ctx, "orders", task.Value("id"), "Claude", "plan", "ok", "Clear enough.", nil); err != nil {
		t.Fatal(err)
	}
}

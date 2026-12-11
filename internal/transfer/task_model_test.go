package transfer

// An export and an import keep every part of the newer task model: the project options on the board, the statuses
// Triage, Backlog and Canceled, and the fields estimate, related, duplicate_of, canceled_by, canceled_at and
// created_request_id.

import (
	"context"
	"go/build"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

const owner = "Local reviewer"

func TestExportAndImportKeepTheTaskModel(t *testing.T) {
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "x.sqlite3"))
	t.Cleanup(store.Close)
	ctx := i18n.With(context.Background(), "en")
	check := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(team.SetProjectOptions(ctx, "orders", owner, jsonval.NewDict("key", "SHOP", "free_tasks", true, "triage", true)))
	cycle := must(team.SaveCycle(ctx, "orders", owner, jsonval.NewDict("start", "2026-01-05", "end", "2026-01-18")))(t)
	milestone := must(team.SaveMilestone(ctx, "orders", owner, jsonval.NewDict("name", "Beta")))(t)
	check(team.AddTask(ctx, "orders", owner, "Collect feedback", nil, nil,
		jsonval.NewDict("status", "backlog", "estimate", int64(0), "related", []any{"t-retry"},
			"cycle", cycle.Value("id"), "milestone", milestone.Value("id"))))
	check(store.CreateTask(ctx, "orders", nil, "Spike on wallets", "Codex", store.NewTask{RequestID: "spike-1",
		Anchors: []any{"cart"}}))
	check(team.MoveTask(ctx, "orders", "t-retry", owner, "canceled", nil, "Covered elsewhere", "SHOP-1", nil))

	document, err := Export(ctx, "orders")
	if err != nil {
		t.Fatal(err)
	}
	check(Import(ctx, document, "orders-copy", nil, false))
	original := must(store.MapData(ctx, "orders"))(t)
	copied := must(store.MapData(ctx, "orders-copy"))(t)
	for _, f := range []string{"board", "tasks"} {
		if a, b := ojson.DumpsCompact(original.Value(f)), ojson.DumpsCompact(copied.Value(f)); a != b {
			t.Fatalf("the copy changed %s:\n%s\n%s", f, a, b)
		}
	}
	tasks := store.Index(store.List(copied, "tasks"))
	retry, spike := store.Item(tasks, "t-retry"), store.Item(tasks, "SHOP-2")
	if retry.Value("status") != "canceled" || retry.Value("duplicate_of") != "SHOP-1" ||
		!jsonval.Truthy(retry.Value("canceled_at")) || retry.Value("canceled_by") != owner {
		t.Fatalf("the canceled task: %s", ojson.DumpsCompact(retry))
	}
	if spike == nil || spike.Value("status") != "triage" || spike.Value("created_request_id") != "spike-1" {
		t.Fatalf("the task from an agent's request: %s", ojson.DumpsCompact(spike))
	}
	if free := store.Item(tasks, "SHOP-1"); free.Value("estimate") != int64(0) ||
		ojson.DumpsCompact(free.Value("anchors")) != "[]" || free.Value("cycle") != cycle.Value("id") ||
		free.Value("milestone") != milestone.Value("id") {
		t.Fatalf("the free task: %s", ojson.DumpsCompact(free))
	}
	// The copy keeps numbering after the highest number it holds.
	next := must(team.AddTask(ctx, "orders-copy", owner, "Next", []any{"cart"}, nil, nil))(t)
	if next.Value("id") != "SHOP-3" {
		t.Fatalf("the next task of the copy is %s", next.Value("id"))
	}
}

func TestExportAndImportKeepTheCounter(t *testing.T) {
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "x.sqlite3"))
	t.Cleanup(store.Close)
	ctx := i18n.With(context.Background(), "en")
	must(team.AddTask(ctx, "orders", owner, "First", []any{"cart"}, nil, nil))(t)
	// Forty numbers were given out; the tasks that had them are long gone.
	err := store.Transaction(ctx, true, func(tx *store.Tx) error {
		data, err := store.Project(tx, "orders")
		if err != nil {
			return err
		}
		data.Value("board").(jsonval.Dict).Set("last_number", int64(40))
		return store.Save(tx, data)
	})
	if err != nil {
		t.Fatal(err)
	}
	must(Import(ctx, must(Export(ctx, "orders"))(t), "orders-copy", nil, false))(t)
	next := must(team.AddTask(ctx, "orders-copy", owner, "Next", []any{"cart"}, nil, nil))(t)
	if next.Value("id") != "ORD-41" {
		t.Fatalf("the copy lost the counter: the next task is %s", next.Value("id"))
	}
}

func TestImportChecksThePlanningData(t *testing.T) {
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "x.sqlite3"))
	t.Cleanup(store.Close)
	ctx := i18n.With(context.Background(), "en")
	plain := must(Export(ctx, "orders"))(t)
	for _, key := range []string{"cycles", "milestones", "about", "updates", "views"} {
		if store.Has(plain.Value("project").(jsonval.Dict), key) {
			t.Fatalf("a project that never planned exports %s", key)
		}
	}
	steps := []func() (any, error){
		func() (any, error) {
			return team.SaveCycle(ctx, "orders", owner, jsonval.NewDict("name", "One", "start", "2026-01-05", "end", "2026-01-18"))
		},
		func() (any, error) { return team.SaveMilestone(ctx, "orders", owner, jsonval.NewDict("name", "Beta")) },
		func() (any, error) { return team.SaveAbout(ctx, "orders", owner, jsonval.NewDict("summary", "Orders")) },
		func() (any, error) { return team.PostUpdate(ctx, "orders", owner, "on_track", "Fine.") },
		func() (any, error) {
			return team.SaveView(ctx, "orders", owner, jsonval.NewDict("name", "Mine", "layout", "list",
				"filters", jsonval.NewDict("mine", true)))
		},
	}
	for _, step := range steps {
		if _, err := step(); err != nil {
			t.Fatal(err)
		}
	}
	document := must(Export(ctx, "orders"))(t)
	must(Import(ctx, document, "orders-copy", nil, false))(t)
	original, copied := must(store.MapData(ctx, "orders"))(t), must(store.MapData(ctx, "orders-copy"))(t)
	for _, key := range []string{"cycles", "milestones", "about", "updates", "views"} {
		if a, b := ojson.DumpsCompact(original.Value(key)), ojson.DumpsCompact(copied.Value(key)); a != b || a == "null" {
			t.Fatalf("the copy changed %s:\n%s\n%s", key, a, b)
		}
	}
	broken := map[string]any{
		"cycles":     []any{jsonval.NewDict("id", "cy-1", "number", "one", "start", "2026-01-05", "end", "2026-01-18")},
		"milestones": []any{jsonval.NewDict("id", "ms-1")},
		"about":      []any{"summary"},
		"updates":    []any{jsonval.NewDict("id", "up-1", "health", "great", "text", "x")},
		"views":      "board",
	}
	for key, value := range broken {
		bad := ojson.Clone(document).(jsonval.Dict)
		bad.Value("project").(jsonval.Dict).Set(key, value)
		if _, err := Import(ctx, bad, "orders-bad", nil, true); err == nil {
			t.Fatalf("an import took a broken %s", key)
		}
	}
}

func TestImportChecksTheProjectOptionsAndCounters(t *testing.T) {
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "x.sqlite3"))
	t.Cleanup(store.Close)
	ctx := i18n.With(context.Background(), "en")
	document := must(Export(ctx, "orders"))(t)
	withBoard := func(board any) jsonval.Dict {
		copied := ojson.Clone(document).(jsonval.Dict)
		copied.Value("project").(jsonval.Dict).Set("board", board)
		return copied
	}
	good := jsonval.NewDict("wip", jsonval.NewDict("todo", int64(3)), "wip_per_owner", nil, "key", "SHOP", "free_tasks", true,
		"triage", false, "keep_iterations_open", true, "stale_hours", int64(72), "last_number", int64(12), "last_cycle", int64(0))
	must(Import(ctx, withBoard(good), "orders-good", nil, false))(t)
	if !store.KeepIterationsOpen(must(store.MapData(ctx, "orders-good"))(t)) {
		t.Fatal("the import dropped keep_iterations_open")
	}
	if got := store.BoardSettings(must(store.MapData(ctx, "orders-good"))(t)).Value("stale_hours"); got != int64(72) {
		t.Fatalf("the import dropped stale_hours: %v", got)
	}
	for _, bad := range []struct {
		board   any
		message string
	}{
		{[]any{"key"}, "The export file has an invalid structure."},
		{jsonval.NewDict("key", "orders"), "A project key has 1 to 7 capital letters or digits and starts with a letter."},
		{jsonval.NewDict("key", int64(7)), "A project key has 1 to 7 capital letters or digits and starts with a letter."},
		{jsonval.NewDict("triage", "yes"), "The option triage is true or false."},
		{jsonval.NewDict("free_tasks", int64(1)), "The option free_tasks is true or false."},
		{jsonval.NewDict("keep_iterations_open", "yes"), "The option keep_iterations_open is true or false."},
		{jsonval.NewDict("stale_hours", int64(0)), "The option stale_hours is a whole number of hours from 1 to 8760."},
		{jsonval.NewDict("stale_hours", 1.5), "The option stale_hours is a whole number of hours from 1 to 8760."},
		{jsonval.NewDict("last_number", int64(-1)), "The board counter last_number is a whole number of at least 0."},
		{jsonval.NewDict("last_cycle", 2.5), "The board counter last_cycle is a whole number of at least 0."},
		{jsonval.NewDict("last_number", "12"), "The board counter last_number is a whole number of at least 0."},
	} {
		_, err := Import(ctx, withBoard(bad.board), "orders-bad", nil, true)
		if err == nil || err.Error() != bad.message {
			t.Errorf("board %s: %v", ojson.DumpsCompact(bad.board), err)
		}
	}
}

// A completed iteration keeps its closed record in a copy; an import refuses one whose record has no time.
func TestImportKeepsACompletedIteration(t *testing.T) {
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "x.sqlite3"))
	t.Cleanup(store.Close)
	ctx := i18n.With(context.Background(), "en")
	prev := team.Today
	t.Cleanup(func() { team.Today = prev })
	team.Today = func() string { return "2026-12-13" }
	cycle := must(team.SaveCycle(ctx, "orders", owner, jsonval.NewDict("start", "2026-11-30", "end", "2026-12-13")))(t)
	must(team.EditTask(ctx, "orders", "t-retry", owner, jsonval.NewDict("cycle", cycle.Value("id")), nil))(t)
	must(team.EditTask(ctx, "orders", "t-cart", owner, jsonval.NewDict("cycle", cycle.Value("id")), nil))(t)
	must(team.CompleteCycle(ctx, "orders", owner, jsonval.NewDict("cycle_id", cycle.Value("id"))))(t)

	document := must(Export(ctx, "orders"))(t)
	must(Import(ctx, document, "orders-copy", nil, false))(t)
	original, copied := must(store.MapData(ctx, "orders"))(t), must(store.MapData(ctx, "orders-copy"))(t)
	for _, key := range []string{"cycles", "updates"} {
		if a, b := ojson.DumpsCompact(original.Value(key)), ojson.DumpsCompact(copied.Value(key)); a != b {
			t.Fatalf("the copy changed %s:\n%s\n%s", key, a, b)
		}
	}
	if got := ojson.DumpsCompact(copied.Value("cycles")); !strings.Contains(got, `"closed":{"at":"`) {
		t.Fatalf("the copy lost the closed record: %s", got)
	}
	if got := ojson.DumpsCompact(copied.Value("history")); !strings.Contains(got, `"carried_from":"`+
		jsonval.Str(cycle.Value("id"))+`"`) {
		t.Fatalf("the copy lost the carry-over: %s", got)
	}
	for _, closed := range []any{"yes", nil, jsonval.NewDict(), jsonval.NewDict("by", owner), jsonval.NewDict("at", int64(5)),
		jsonval.NewDict("at", " ")} {
		bad := ojson.Clone(document).(jsonval.Dict)
		bad.Value("project").(jsonval.Dict).Value("cycles").([]any)[0].(jsonval.Dict).Set("closed", closed)
		if _, err := Import(ctx, bad, "orders-bad", nil, true); err == nil ||
			err.Error() != "The export file has an invalid structure." {
			t.Errorf("closed %s: %v", ojson.DumpsCompact(closed), err)
		}
	}
}

func TestTransferChecksDocumentsWithTheStoreAlone(t *testing.T) {
	// The lists of names an import checks live in the store, so this package does not depend on the business rules.
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, imported := range pkg.Imports {
		if strings.HasSuffix(imported, "/internal/team") {
			t.Fatalf("transfer imports %s", imported)
		}
	}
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

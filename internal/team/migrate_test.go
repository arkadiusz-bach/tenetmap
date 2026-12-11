package team

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

func TestMigrateToSystemKeepsEverythingAndPinsTasks(t *testing.T) {
	store.Close()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	t.Cleanup(store.Close)
	ctx := context.Background()
	projects, err := store.Projects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	id := jsonval.Str(projects[0].Value("id"))
	raw, err := os.ReadFile("../store/testdata/units-tenetmap.json")
	if err != nil {
		t.Fatal(err)
	}
	units, _ := ojson.Loads(raw)
	if _, err := store.PutUnits(ctx, id, units, "Ola", int64(0)); err != nil {
		t.Fatal(err)
	}
	data, _ := store.MapData(ctx, id)
	node := jsonval.Str(store.Dicts(store.List(data, "nodes"))[1].Value("id"))
	task, err := AddTask(ctx, id, "Ola", "Claim tasks once", []any{node}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	links := map[string][]string{node: {"f-srv-http-claim", "u-srv"}}
	if _, err := MigrateToSystem(ctx, id, nil, map[string][]string{node: {"f-no-such"}}, "Ola", "System", true); err == nil {
		t.Fatal("a link to an address outside the model is rejected")
	}
	result, err := MigrateToSystem(ctx, id, nil, links, "Ola", "System", true)
	if err != nil {
		t.Fatal(err)
	}
	before, after := result.Value("before").(jsonval.Dict), result.Value("after").(jsonval.Dict)
	for _, key := range []string{"tasks", "open_tasks", "project", "binding", "map_elements", "service", "step", "earlier"} {
		if !jsonval.Equal(before.Value(key), after.Value(key)) {
			t.Fatalf("%s changed: %v → %v", key, before.Value(key), after.Value(key))
		}
	}
	if jsonval.IntOr(after.Value("step"), 0) == 0 || jsonval.IntOr(after.Value("earlier"), 0) == 0 {
		t.Fatalf("the counts cover the model: %v", JSONOf(after))
	}
	if jsonval.IntOr(result.Value("tasks_pinned"), 0) < 1 {
		t.Fatalf("the task is pinned: %v", result.Value("tasks_pinned"))
	}
	data, _ = store.MapData(ctx, id)
	read, _ := store.Task(ctx, data, task.Value("id"))
	anchors := store.StrList(read.Value("anchors"))
	if len(anchors) != 3 || anchors[0] != node || anchors[1] != "unit:f-srv-http-claim" {
		t.Fatalf("the task keeps its anchor and gets the System addresses: %v", anchors)
	}
	linked := store.Item(store.Index(store.List(data, "nodes")), node)
	if got := store.StrList(store.Get(linked.Value("unit").(jsonval.Dict), "system")); len(got) != 2 {
		t.Fatalf("the element of the map keeps its link: %v", got)
	}
	if _, err := MigrateToSystem(ctx, id, nil, links, "Ola", "System", true); err == nil {
		t.Fatal("a project in the System is not moved twice")
	}
}

func JSONOf(v any) string { return store.JSON(v) }

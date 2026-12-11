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

func TestATaskPinnedToTheSystemNamesItsElements(t *testing.T) {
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
	if _, err := store.ProposeUnits(ctx, id, units, "Ola", "Model", nil, true); err != nil {
		t.Fatal(err)
	}
	if _, err := AddTask(ctx, id, "Ola", "Nowhere", []any{"unit:f-no-such-function"}, nil, nil); err == nil {
		t.Fatal("a task pinned to an address outside the System was added")
	}
	task, err := AddTask(ctx, id, "Ola", "Remember the revision", []any{"unit:k-srv-http-claim-3", "f-srv-http-claim"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	read, err := GetTask(ctx, id, task.Value("id"))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := store.MapData(ctx, id)
	nodes := store.Index(store.List(data, "nodes"))
	anchors := store.Dicts(store.List(read, "anchors"))
	if len(anchors) != 2 {
		t.Fatalf("anchors: %s", store.JSON(read.Value("anchors")))
	}
	step, function := anchors[0], anchors[1]
	if step.Value("id") != "unit:k-srv-http-claim-3" || step.Value("kind") != "unit" ||
		!jsonval.Equal(step.Value("label"), store.Get(store.Item(nodes, "k-srv-http-claim-3"), "label")) {
		t.Fatalf("the step is named by its label: %s", store.JSON(step))
	}
	if function.Value("id") != "f-srv-http-claim" || function.Value("kind") != nil ||
		!jsonval.Equal(function.Value("label"), store.Get(store.Item(nodes, "f-srv-http-claim"), "label")) {
		t.Fatalf("the function is named by its label: %s", store.JSON(function))
	}
}

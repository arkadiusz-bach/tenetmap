package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

func unitsDB(t *testing.T) context.Context {
	t.Helper()
	Close()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	t.Cleanup(Close)
	return context.Background()
}

func model(services ...string) jsonval.Dict {
	items := []any{}
	for _, id := range services {
		items = append(items, jsonval.NewDict("id", id, "n", "Service "+id, "v", "kod", "ref", "main.go:1"))
	}
	return jsonval.NewDict("services", items, "functions", []any{})
}

func TestUnitsStartEmptyAndKeepEachVersion(t *testing.T) {
	ctx := unitsDB(t)
	projects, err := Projects(ctx)
	if err != nil || len(projects) == 0 {
		t.Fatalf("projects: %v %v", projects, err)
	}
	id := jsonval.Str(projects[0].Value("id"))
	empty, err := Units(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if empty.Value("revision") != int64(0) || empty.Value("units").(jsonval.Dict).Len() != 0 {
		t.Fatalf("a project without a model: %v", empty)
	}
	first, err := PutUnits(ctx, id, model("srv"), "Ola", int64(0))
	if err != nil {
		t.Fatal(err)
	}
	if first.Value("revision") != int64(1) || first.Value("updated_by") != "Ola" {
		t.Fatalf("first version: %v", first)
	}
	second, err := PutUnits(ctx, id, model("srv", "web"), "agent-b", int64(1))
	if err != nil {
		t.Fatal(err)
	}
	read, err := Units(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if second.Value("revision") != int64(2) || len(read.Value("units").(jsonval.Dict).Value("services").([]any)) != 2 {
		t.Fatalf("second version: %v", read)
	}
	if read.Value("units").(jsonval.Dict).Value("services").([]any)[0].(jsonval.Dict).Value("ref") != "main.go:1" {
		t.Fatalf("the model lost a field: %v", read)
	}
}

func TestUnitsRejectAStaleRevisionAndABrokenModel(t *testing.T) {
	ctx := unitsDB(t)
	projects, _ := Projects(ctx)
	id := jsonval.Str(projects[0].Value("id"))
	if _, err := PutUnits(ctx, id, model("srv"), "Ola", int64(0)); err != nil {
		t.Fatal(err)
	}
	if _, err := PutUnits(ctx, id, model("web"), "agent-b", int64(0)); !apperr.Is(err, apperr.Conflict) {
		t.Fatalf("a stale revision: %v", err)
	}
	if _, err := PutUnits(ctx, id, model("srv", "srv"), "Ola", nil); err == nil || !strings.Contains(err.Error(), "srv") {
		t.Fatalf("a repeated id: %v", err)
	}
	if _, err := PutUnits(ctx, id, jsonval.NewDict("services", "srv"), "Ola", nil); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("services that are not a list: %v", err)
	}
	if _, err := PutUnits(ctx, id, []any{}, "Ola", nil); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("a model that is not an object: %v", err)
	}
	if _, err := PutUnits(ctx, "no-such-project", model("srv"), "Ola", nil); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("a missing project: %v", err)
	}
	big := jsonval.NewDict("services", []any{}, "notes", strings.Repeat("x", UnitsMaxBytes))
	if _, err := PutUnits(ctx, id, big, "Ola", nil); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("a model over the limit: %v", err)
	}
	read, _ := Units(ctx, id)
	if read.Value("revision") != int64(1) {
		t.Fatalf("a rejected write changed the model: %v", read)
	}
}

func TestTasksPinToAddressesOfTheModel(t *testing.T) {
	ctx := unitsDB(t)
	projects, _ := Projects(ctx)
	id := jsonval.Str(projects[0].Value("id"))
	task, err := CreateTask(ctx, id, "t-unit", "Check the claim step", "agent-b",
		NewTask{Anchors: []any{"unit:k-srv-http-claim-2"}, Description: "Goal, scope.", Criteria: "A test."})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(JSON(task), "unit:k-srv-http-claim-2") {
		t.Fatalf("the anchor is gone: %v", JSON(task))
	}
	if _, err := ClaimTask(ctx, id, "t-unit", "agent-b"); err != nil {
		t.Fatalf("claiming a task pinned to the model: %v", err)
	}
	for _, bad := range []string{"unit:", "unit:q-srv", "unit:u-"} {
		if _, err := CreateTask(ctx, id, "t-bad", "Bad", "agent-b", NewTask{Anchors: []any{bad}}); err == nil {
			t.Fatalf("anchor %q was accepted", bad)
		}
	}
	if !IsUnitAnchor("unit:f-srv-http-claim") || IsUnitAnchor("srv") || IsUnitAnchor("unit:u-a b") {
		t.Fatal("IsUnitAnchor")
	}
}

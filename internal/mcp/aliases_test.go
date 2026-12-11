package mcp

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// z-mcp: the former names propose_map_change, get_project_map and get_submap still run the tools propose_change,
// get_project and get_project_level with the same answer, and tools/list shows only the current names.
func TestFormerToolNamesRunTheCurrentTools(t *testing.T) {
	store.Close()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	t.Cleanup(store.Close)
	ctx := context.Background()
	projects, err := store.Projects(ctx)
	if err != nil || len(projects) == 0 {
		t.Fatalf("projects: %v %v", projects, err)
	}
	id := jsonval.Str(projects[0].Value("id"))
	call := func(name string, args jsonval.Dict) (string, bool) {
		t.Helper()
		_, body, err := Handle(ctx, jsonval.NewDict("jsonrpc", "2.0", "id", int64(1), "method", "tools/call",
			"params", jsonval.NewDict("name", name, "arguments", args)), "Claude", "http://127.0.0.1:8765/", "")
		if err != nil {
			t.Fatal(err)
		}
		if e, has := body.Get("error"); has {
			t.Fatalf("%s: %v", name, e)
		}
		result := body.Value("result").(jsonval.Dict)
		return jsonval.Str(result.Value("content").([]any)[0].(jsonval.Dict).Value("text")), jsonval.Truthy(result.Value("isError"))
	}

	want := map[string]string{"propose_map_change": "propose_change", "get_project_map": "get_project",
		"get_submap": "get_project_level"}
	if len(Aliases) != len(want) {
		t.Fatalf("aliases %v, want %v", Aliases, want)
	}
	for former, current := range want {
		if Aliases[former] != current || Canonical(former) != current || Canonical(current) != current {
			t.Fatalf("%s should run %s: %v", former, current, Aliases)
		}
	}

	for _, pair := range [][2]string{{"get_project_map", "get_project"}, {"get_submap", "get_project_level"}} {
		former, failedFormer := call(pair[0], jsonval.NewDict("project_id", id))
		current, failedCurrent := call(pair[1], jsonval.NewDict("project_id", id))
		if failedFormer || failedCurrent || former != current {
			t.Fatalf("%s and %s differ:\n%s\n%s", pair[0], pair[1], former, current)
		}
	}
	// A draft through the former name is refused or kept the same way as through the current one: both check
	// the same arguments, here a missing task of an existing project.
	args := func() jsonval.Dict {
		return jsonval.NewDict("project_id", id, "base_revision", int64(1), "operations", []any{})
	}
	former, failedFormer := call("propose_map_change", args())
	current, failedCurrent := call("propose_change", args())
	if failedFormer != failedCurrent || former != current {
		t.Fatalf("propose_map_change and propose_change differ:\n%s\n%s", former, current)
	}

	_, body, err := Handle(ctx, jsonval.NewDict("jsonrpc", "2.0", "id", int64(2), "method", "tools/list"),
		"Claude", "http://127.0.0.1:8765/", "")
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, tool := range body.Value("result").(jsonval.Dict).Value("tools").([]any) {
		listed[jsonval.Str(tool.(jsonval.Dict).Value("name"))] = true
	}
	for former, current := range want {
		if listed[former] {
			t.Errorf("tools/list shows the former name %s", former)
		}
		if !listed[current] {
			t.Errorf("tools/list lacks %s", current)
		}
	}
}

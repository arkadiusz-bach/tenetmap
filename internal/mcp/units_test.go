package mcp

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// An agent proposes the System with put_units: the model, an object of any fields, passes the check of the arguments
// and becomes a draft that waits for a person, with the map unchanged. While the owner allows it during the rebuild of
// the System, approve: true accepts the model at once in the agent's name (T-24 turns that off).
func TestAnAgentProposesTheSystem(t *testing.T) {
	store.Close()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	t.Cleanup(store.Close)
	ctx := context.Background()
	projects, err := store.Projects(ctx)
	if err != nil || len(projects) == 0 {
		t.Fatalf("projects: %v %v", projects, err)
	}
	id := py.Str(projects[0].Value("id"))
	raw, err := os.ReadFile("../store/testdata/units-tenetmap.json")
	if err != nil {
		t.Fatal(err)
	}
	units, err := ojson.Loads(raw)
	if err != nil {
		t.Fatal(err)
	}
	data, err := store.MapData(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	put := func(args py.Dict) (string, bool) {
		t.Helper()
		_, body, err := Handle(ctx, py.NewDict("jsonrpc", "2.0", "id", int64(1), "method", "tools/call",
			"params", py.NewDict("name", "put_units", "arguments", args)), "Claude", "http://127.0.0.1:8765/", "")
		if err != nil {
			t.Fatal(err)
		}
		result := body.Value("result").(py.Dict)
		return py.Str(result.Value("content").([]any)[0].(py.Dict).Value("text")), py.Truthy(result.Value("isError"))
	}
	args := func() py.Dict {
		return py.NewDict("project_id", id, "units", ojson.Clone(units), "expected_revision", data.Value("revision"),
			"reason", "The model of the code")
	}

	text, failed := put(args())
	if failed {
		t.Fatal(text)
	}
	answer, err := ojson.Loads([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	proposal, _ := answer.(py.Dict).Value("proposal").(py.Dict)
	if proposal == nil || proposal.Value("status") != "pending" {
		t.Fatalf("the model is no draft waiting for a person: %s", text)
	}
	after, err := store.MapData(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if store.Item(store.Index(store.List(after, "nodes")), store.SystemRoot) != nil {
		t.Fatal("the System went into the map before a person approved it")
	}

	// The exception of the rebuild: the same model with approve goes into the map, and the history names the agent.
	asked := args()
	asked.Set("approve", true)
	if text, failed = put(asked); failed {
		t.Fatal(text)
	}
	if answer, err = ojson.Loads([]byte(text)); err != nil {
		t.Fatal(err)
	}
	proposal, _ = answer.(py.Dict).Value("proposal").(py.Dict)
	if proposal == nil || proposal.Value("status") != "approved" {
		t.Fatalf("approve did not accept the model at once: %s", text)
	}
	if after, err = store.MapData(ctx, id); err != nil {
		t.Fatal(err)
	}
	if store.Item(store.Index(store.List(after, "nodes")), store.SystemRoot) == nil {
		t.Fatal("the approved model is not in the map")
	}
	history := store.Dicts(store.List(after, "history"))
	last := history[len(history)-1]
	if last.Value("event") != "approved" || last.Value("reviewer") != "Claude" || last.Value("author") != "Claude" {
		t.Fatalf("the history names who proposed and approved: %v", store.JSON(last))
	}
}

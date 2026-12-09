package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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

// An agent works on one element: it reads the outline in place of the whole model, then one step, and sends a change
// of that step that is a fraction of the model. The change is a draft that waits for a person; this tool has no way
// to approve. The task the change was sent for shows the draft.
func TestAnAgentChangesOneStepWithoutTheModel(t *testing.T) {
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
	if _, err := store.ProposeUnits(ctx, id, units, "Ola", "Model", nil, true); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateTask(ctx, id, "t-step", "Describe the step", "Claude",
		store.NewTask{Anchors: []any{"unit:k-srv-http-claim-2"}, Description: "Goal.", Criteria: "A test."}); err != nil {
		t.Fatal(err)
	}
	// call sends the arguments as a client would, as JSON text, and returns the answer and whether it is an error.
	call := func(name, arguments string) (py.Dict, string, bool) {
		t.Helper()
		args, err := ojson.LoadsPy([]byte(arguments))
		if err != nil {
			t.Fatal(err)
		}
		_, body, err := Handle(ctx, py.NewDict("jsonrpc", "2.0", "id", int64(1), "method", "tools/call",
			"params", py.NewDict("name", name, "arguments", args)), "Claude", "http://127.0.0.1:8765/", "")
		if err != nil {
			t.Fatal(err)
		}
		if failure, ok := body.Value("error").(py.Dict); ok {
			return nil, py.Str(failure.Value("message")), true
		}
		result := body.Value("result").(py.Dict)
		text := py.Str(result.Value("content").([]any)[0].(py.Dict).Value("text"))
		answer, _ := ojson.LoadsPy([]byte(text))
		parsed, _ := answer.(py.Dict)
		return parsed, text, py.Truthy(result.Value("isError"))
	}
	project := `"project_id": "` + id + `"`

	// The outline is what get_units answers; the whole model comes only when the caller asks for it.
	whole, wholeText, _ := call("get_units", `{`+project+`, "full": true}`)
	outline, outlineText, failed := call("get_units", `{`+project+`}`)
	if failed || outline.Value("outline") == nil || outline.Value("units") != nil || whole.Value("units") == nil ||
		len(outlineText) > store.ReadBudget || len(outlineText)*3 > len(wholeText) {
		t.Fatalf("the outline: %d characters, the model %d: %.300s", len(outlineText), len(wholeText), outlineText)
	}
	// A caller from before the outline became the default names its choice with outline.
	if _, text, _ := call("get_units", `{`+project+`, "outline": true}`); text != outlineText {
		t.Fatalf("outline: true differs from the default answer: %.300s", text)
	}
	if _, text, _ := call("get_units", `{`+project+`, "outline": false}`); text != wholeText {
		t.Fatalf("outline: false does not give the whole model: %.300s", text)
	}
	list, text, failed := call("list_units", `{`+project+`, "kind": "step", "under": "f-srv-http-claim"}`)
	if failed || !py.Equal(list.Value("total"), int64(4)) {
		t.Fatalf("the steps of a function: %s", text)
	}
	step, text, failed := call("get_unit", `{`+project+`, "address": "k-srv-http-claim-2"}`)
	if failed || step.Value("unit").(py.Dict).Value("fields").(py.Dict).Value("n") != "Zajmij zadanie atomowo" {
		t.Fatalf("one step: %s", text)
	}
	revision := py.Str(step.Value("revision"))

	change := `{` + project + `, "expected_revision": ` + revision + `, "reason": "A clearer description of the step", ` +
		`"task_id": "t-step", "operations": [{"op": "update", "address": "k-srv-http-claim-2", "values": ` +
		`{"d": "One UPDATE with the condition that nobody has claimed the task; of two agents exactly one wins."}}]}`
	if len(change) > 2000 {
		t.Fatalf("the change of one step takes %d characters", len(change))
	}
	// There is no approve here: the argument is unknown, and nothing is written.
	if _, message, failed := call("propose_unit_change", strings.Replace(change, `{`+project, `{"approve": true, `+project, 1)); !failed ||
		!strings.Contains(message, "approve") {
		t.Fatalf("approve passed: %s", message)
	}
	answer, text, failed := call("propose_unit_change", change)
	if failed {
		t.Fatal(text)
	}
	proposal := answer.Value("proposal").(py.Dict)
	if proposal.Value("status") != "pending" || !strings.HasPrefix(py.Str(proposal.Value("review_url")), "http://127.0.0.1:8765/?proposal=") {
		t.Fatalf("the change is no draft waiting for a person: %s", text)
	}
	after, _, _ := call("get_unit", `{`+project+`, "address": "k-srv-http-claim-2"}`)
	if py.Str(after.Value("revision")) != revision || len(store.List(after, "drafts")) != 1 ||
		store.JSON(after.Value("unit")) != store.JSON(step.Value("unit")) {
		t.Fatalf("the step before the approval: %s", store.JSON(after))
	}
	task, text, failed := call("get_task", `{`+project+`, "task_id": "t-step"}`)
	drafts := store.Dicts(store.List(task, "drafts"))
	if failed || len(drafts) != 1 || !py.Equal(drafts[0].Value("id"), proposal.Value("id")) || drafts[0].Value("status") != "pending" {
		t.Fatalf("the drafts of the task: %s", text)
	}
	// A person approves it; the step holds the new text, and the element says which revision changed it.
	if _, err := store.Decide(ctx, proposal.Value("id"), proposal.Value("version"), "approve", "Ola", "", true); err != nil {
		t.Fatal(err)
	}
	after, text, _ = call("get_unit", `{`+project+`, "address": "unit:k-srv-http-claim-2", "depth": 0}`)
	unit := after.Value("unit").(py.Dict)
	if !strings.HasPrefix(py.Str(unit.Value("fields").(py.Dict).Value("d")), "One UPDATE") ||
		py.Str(unit.Value("changed_revision")) != py.Str(after.Value("revision")) || len(store.List(after, "drafts")) != 0 {
		t.Fatalf("the step after the approval: %s", text)
	}
	// A change written for the revision before, of the same step, names the step and the revision that changed it.
	_, text, failed = call("propose_unit_change", strings.Replace(change, "One UPDATE", "Another UPDATE", 1))
	if !failed || !strings.Contains(text, "k-srv-http-claim-2") || !strings.Contains(text, "revision "+py.Str(after.Value("revision"))) {
		t.Fatalf("a change of a step changed since: %s", text)
	}
}

// get_units_example answers from the pattern built into the server: a new database without the project Sklep
// testowy gives the same example, so deleting that project never takes the pattern away from agents.
func TestTheExampleOfTheSystemNeedsNoProject(t *testing.T) {
	store.Close()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	t.Cleanup(store.Close)
	ctx := context.Background()
	_, body, err := Handle(ctx, py.NewDict("jsonrpc", "2.0", "id", int64(1), "method", "tools/call",
		"params", py.NewDict("name", "get_units_example", "arguments", py.NewDict())), "Claude", "http://127.0.0.1:8765/", "")
	if err != nil {
		t.Fatal(err)
	}
	text := store.JSON(body)
	if strings.Contains(text, `"isError": true`) || strings.Contains(text, `"isError":true`) ||
		!strings.Contains(text, "checklist") || !strings.Contains(text, "Sklep testowy") {
		t.Fatalf("get_units_example: %.400s", text)
	}
}

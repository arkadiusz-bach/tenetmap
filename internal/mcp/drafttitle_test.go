package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// A draft sent with propose_unit_change may have a short title for the inbox and the head of its page (TEN-125): the
// title is stored on the draft, comes back with the proposal and when the draft is read again (get_change_proposal); a title
// of more than one line or over 100 characters is refused, and nothing is written.
func TestAProposedChangeKeepsItsShortTitle(t *testing.T) {
	store.Close()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	t.Cleanup(store.Close)
	ctx := context.Background()
	projects, err := store.Projects(ctx)
	if err != nil || len(projects) == 0 {
		t.Fatalf("projects: %v %v", projects, err)
	}
	id := jsonval.Str(projects[0].Value("id"))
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
	if _, err := store.CreateTask(ctx, id, "t-title", "Describe the step", "Claude",
		store.NewTask{Anchors: []any{"unit:k-srv-http-claim-2"}, Description: "Goal.", Criteria: "A test."}); err != nil {
		t.Fatal(err)
	}
	// call sends the arguments as a client would, as JSON text, and returns the answer and whether it is an error.
	call := func(name, arguments string) (jsonval.Dict, string, bool) {
		t.Helper()
		args, err := ojson.LoadsPy([]byte(arguments))
		if err != nil {
			t.Fatal(err)
		}
		_, body, err := Handle(ctx, jsonval.NewDict("jsonrpc", "2.0", "id", int64(1), "method", "tools/call",
			"params", jsonval.NewDict("name", name, "arguments", args)), "Claude", "http://127.0.0.1:8765/", "")
		if err != nil {
			t.Fatal(err)
		}
		if failure, ok := body.Value("error").(jsonval.Dict); ok {
			return nil, jsonval.Str(failure.Value("message")), true
		}
		result := body.Value("result").(jsonval.Dict)
		text := jsonval.Str(result.Value("content").([]any)[0].(jsonval.Dict).Value("text"))
		answer, _ := ojson.LoadsPy([]byte(text))
		parsed, _ := answer.(jsonval.Dict)
		return parsed, text, jsonval.Truthy(result.Value("isError"))
	}
	project := `"project_id": "` + id + `"`
	step, text, failed := call("get_unit", `{`+project+`, "address": "k-srv-http-claim-2"}`)
	if failed {
		t.Fatal(text)
	}
	change := func(title string) string {
		return `{` + project + `, "expected_revision": ` + jsonval.Str(step.Value("revision")) + `, ` + title +
			`"reason": "A clearer description of the step. The longer why stays in the reason.", "task_id": "t-title", ` +
			`"operations": [{"op": "update", "address": "k-srv-http-claim-2", "values": {"d": "One UPDATE wins."}}]}`
	}
	drafts := func() ([]jsonval.Dict, string) {
		t.Helper()
		task, text, failed := call("get_task", `{`+project+`, "task_id": "t-title"}`)
		if failed {
			t.Fatal(text)
		}
		return store.Dicts(store.List(task, "drafts")), text
	}

	// A title of two lines, or one of 101 characters, is refused and leaves no draft.
	for _, title := range []string{`"title": "First line\nsecond line", `, `"title": "` + strings.Repeat("x", 101) + `", `} {
		if _, text, failed := call("propose_unit_change", change(title)); !failed {
			t.Fatalf("the title %s passed: %s", title, text)
		}
	}
	if list, text := drafts(); len(list) != 0 {
		t.Fatalf("a refused title left a draft: %s", text)
	}

	title := "k-srv-http-claim-2: " + strings.Repeat("y", 80) // 100 characters, the most a title may have
	answer, text, failed := call("propose_unit_change", change(`"title": "`+title+`", `))
	if failed {
		t.Fatal(text)
	}
	proposal := answer.Value("proposal").(jsonval.Dict)
	if proposal.Value("title") != title {
		t.Fatalf("the proposal without its title: %s", text)
	}
	again, text, failed := call("get_change_proposal", `{"proposal_id": "`+jsonval.Str(proposal.Value("id"))+`"}`)
	if failed || again.Value("title") != title {
		t.Fatalf("the draft read again: %s", text)
	}
}

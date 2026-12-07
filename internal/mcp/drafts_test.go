package mcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// An agent that corrects its draft reads it with get_change_proposal and sends a new version, which replaces the
// whole list of operations. A draft of 300 operations comes in pages, and the first page sent back used to become
// the draft: 300 operations turned into 77 without a word (the fourth review of the context budget showed it with
// the probe TestPrzeglad4_NowaWersjaSzkicuZPierwszejStrony; this test takes its place with the behaviour chosen
// since). The page now says that it is not the whole list, the server refuses a version that no longer names
// elements the version before it changes, and confirm_dropped: true sends a shorter version on purpose. The same
// holds for propose_unit_change, whose sixty small operations come in one answer.
func TestAnAgentSendsANewVersionOfALongDraft(t *testing.T) {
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
	// call calls one tool as the agent and returns the answer, its text and whether it is an error.
	call := func(name string, pairs ...any) (py.Dict, string, bool) {
		t.Helper()
		_, body, err := Handle(ctx, py.NewDict("jsonrpc", "2.0", "id", int64(1), "method", "tools/call",
			"params", py.NewDict("name", name, "arguments", py.NewDict(pairs...))), "Claude", "http://127.0.0.1:8765/", "")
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
	outline, text, failed := call("get_units", "project_id", id)
	if failed {
		t.Fatal(text)
	}
	revision := outline.Value("revision")

	// A draft of 300 operations of the map.
	operations := []any{}
	for i := 0; i < 300; i++ {
		operations = append(operations, py.NewDict("op", "add", "kind", "node", "id", fmt.Sprintf("nowy-%03d", i),
			"values", py.NewDict("label", fmt.Sprintf("Nowy krok %03d", i), "type", "action", "x", int64(i*10), "y", int64(0),
				"description", strings.Repeat(fmt.Sprintf("Opis nowego kroku %03d. ", i), 12))))
	}
	draft, text, failed := call("propose_map_change", "project_id", id, "base_revision", revision,
		"reason", "Szkic z 300 operacjami", "operations", operations)
	if failed {
		t.Fatal(text)
	}
	head, text, failed := call("get_change_proposal", "proposal_id", draft.Value("id"))
	first := store.List(head, "operations")
	if failed || len(first) == 0 || len(first) >= 300 || !py.Equal(head.Value("total"), int64(300)) || !store.Has(head, "next_cursor") ||
		!strings.Contains(py.Str(head.Value("note")), fmt.Sprintf("holds %d of the 300 operations", len(first))) ||
		utf8.RuneCountInString(text) > store.ReadBudget {
		t.Fatalf("the first page of the draft: %d operations, %d characters, note %v: %.300s", len(first), utf8.RuneCountInString(text),
			store.Get(head, "note"), text)
	}
	again := func(more ...any) (py.Dict, string, bool) {
		t.Helper()
		return call("propose_map_change", append([]any{"project_id", id, "base_revision", revision, "reason", "Poprawka jednego opisu",
			"proposal_id", draft.Value("id"), "expected_version", head.Value("version"), "operations", first}, more...)...)
	}
	_, text, failed = again()
	if !failed || !strings.Contains(text, fmt.Sprintf("leaves out %d of the elements that version 1", 300-len(first))) ||
		!strings.Contains(text, fmt.Sprintf("nowy-%03d", len(first))) || !strings.Contains(text, "confirm_dropped: true") {
		t.Fatalf("the first page sent back as a new version: error %v: %s", failed, text)
	}
	if kept, text, _ := call("get_change_proposal", "proposal_id", draft.Value("id")); !py.Equal(kept.Value("total"), int64(300)) ||
		!py.Equal(kept.Value("version"), int64(1)) {
		t.Fatalf("after the refusal the draft changed: %.300s", text)
	}
	second, text, failed := again("confirm_dropped", true)
	if failed || !py.Equal(second.Value("version"), int64(2)) {
		t.Fatalf("a shorter version on purpose: %s", text)
	}
	if kept, text, _ := call("get_change_proposal", "proposal_id", draft.Value("id")); !py.Equal(kept.Value("total"), int64(len(first))) ||
		store.Has(kept, "next_cursor") || store.Has(kept, "note") {
		t.Fatalf("the shorter version, which fits one answer: %.300s", text)
	}

	// Sixty small operations on elements of the System come in one answer; a version of fifty is refused.
	steps, text, failed := call("list_units", "project_id", id, "kind", "step", "limit", int64(60))
	if failed || len(store.List(steps, "units")) != 60 {
		t.Fatalf("sixty steps: %.300s", text)
	}
	changes := []any{}
	for i, step := range store.Dicts(store.List(steps, "units")) {
		changes = append(changes, py.NewDict("op", "update", "address", step.Value("address"),
			"values", py.NewDict("d", fmt.Sprintf("Krótki opis %d.", i))))
	}
	answer, text, failed := call("propose_unit_change", "project_id", id, "expected_revision", revision, "reason", "Sześćdziesiąt opisów",
		"operations", changes)
	if failed {
		t.Fatal(text)
	}
	proposal := answer.Value("proposal").(py.Dict)
	whole, text, failed := call("get_change_proposal", "proposal_id", proposal.Value("id"))
	if failed || whole.Value("part") != "unit_operations" || len(store.List(whole, "unit_operations")) != 60 || store.Has(whole, "next_cursor") ||
		store.Has(whole, "note") || utf8.RuneCountInString(text) > store.ReadBudget {
		t.Fatalf("sixty operations on elements: %d of them, %d characters: %.300s", len(store.List(whole, "unit_operations")),
			utf8.RuneCountInString(text), text)
	}
	fewer := func(more ...any) (py.Dict, string, bool) {
		t.Helper()
		return call("propose_unit_change", append([]any{"project_id", id, "expected_revision", revision, "reason", "Pięćdziesiąt opisów",
			"proposal_id", proposal.Value("id"), "expected_version", proposal.Value("version"),
			"operations", store.List(whole, "unit_operations")[:50]}, more...)...)
	}
	last := store.Dicts(store.List(steps, "units"))[50]
	if _, text, failed = fewer(); !failed || !strings.Contains(text, "leaves out 10 of the elements that version 1") ||
		!strings.Contains(text, py.Str(last.Value("address"))) {
		t.Fatalf("fifty of the sixty operations as a new version: error %v: %s", failed, text)
	}
	if answer, text, failed = fewer("confirm_dropped", true); failed ||
		!py.Equal(answer.Value("proposal").(py.Dict).Value("version"), int64(2)) {
		t.Fatalf("fifty of the sixty on purpose: %s", text)
	}
}

package mcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/atlas"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

func knowledgeOf(t *testing.T, answer jsonval.Dict) jsonval.Dict {
	t.Helper()
	k, ok := answer.Value("knowledge").(jsonval.Dict)
	if !ok {
		t.Fatalf("expected a knowledge key, got %v", answer.Keys())
	}
	return k
}

func titlesIn(list any, key string) []string {
	var out []string
	items, _ := list.([]any)
	for _, item := range items {
		out = append(out, jsonval.Str(item.(jsonval.Dict).Value(key)))
	}
	return out
}

func TestTaskAnswersCarryWhatIsKnownAboutTheTask(t *testing.T) {
	ctx, st := atlasTestEnv(t)
	plain, err := callAs(ctx, t, "agent-a", "get_task", "project_id", "orders", "task_id", "t-retry")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := plain.Get("knowledge"); ok {
		t.Fatalf("expected no knowledge key while nothing is known, got %v", plain.Value("knowledge"))
	}

	for _, in := range []atlas.SaveMemoryInput{
		{Title: "Retry budget", Content: "Three retries at most.", TaskID: "t-retry"},
		{Title: "Declined copy", Content: "Say why.", ElementID: "e-declined"},
		{Title: "Use UTC", Content: "Every time is UTC.", Pinned: true},
		{Title: "Other task", Content: "Unrelated.", TaskID: "t-cart"},
	} {
		in.ProjectID, in.Scope, in.CreatedBy = "orders", "long_term", "agent-z"
		if _, err := st.SaveMemory(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.SavePage(ctx, atlas.SavePageInput{ProjectID: "orders", Slug: "payments", Title: "Payments",
		Summary: ptrTo("How we take money."), Body: "Body.", ElementID: ptrTo("payment"), Author: "agent-z"}); err != nil {
		t.Fatal(err)
	}

	got, err := callAs(ctx, t, "agent-a", "get_task", "project_id", "orders", "task_id", "t-retry")
	if err != nil {
		t.Fatal(err)
	}
	k := knowledgeOf(t, got)
	if notes := strings.Join(titlesIn(k.Value("notes"), "title"), ","); notes != "Retry budget,Declined copy,Use UTC" {
		t.Fatalf("expected the task's, its element's and the pinned note, got %s", notes)
	}
	if pages := titlesIn(k.Value("pages"), "slug"); len(pages) != 1 || pages[0] != "payments" {
		t.Fatalf("expected the page of the task's element, got %v", pages)
	}
	if _, ok := k.Get("artifacts"); ok {
		t.Fatalf("expected no empty artifacts list, got %v", k)
	}
	if got.Value("task").(jsonval.Dict).Value("id") != "t-retry" {
		t.Fatalf("expected the task answer to stay whole, got %v", got)
	}

	claimed, err := callAs(ctx, t, "agent-a", "claim_task", "project_id", "orders", "task_id", "t-retry")
	if err != nil {
		t.Fatal(err)
	}
	if notes := titlesIn(knowledgeOf(t, claimed).Value("notes"), "title"); len(notes) != 3 || claimed.Value("status") != "in_progress" {
		t.Fatalf("expected the claim to carry the knowledge, got %v", claimed)
	}

	element, err := callAs(ctx, t, "agent-a", "get_element_context", "project_id", "orders", "element_id", "payment")
	if err != nil {
		t.Fatal(err)
	}
	ek := knowledgeOf(t, element)
	if notes := strings.Join(titlesIn(ek.Value("notes"), "title"), ","); notes != "Use UTC" {
		t.Fatalf("expected only the pinned note for the element, got %s", notes)
	}
	if pages := titlesIn(ek.Value("pages"), "slug"); len(pages) != 1 {
		t.Fatalf("expected the element's page, got %v", pages)
	}

	// With Atlas off nothing is added.
	atlasEnabled = false
	off, err := callAs(ctx, t, "agent-a", "get_task", "project_id", "orders", "task_id", "t-retry")
	atlasEnabled = true
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := off.Get("knowledge"); ok {
		t.Fatalf("expected no knowledge with Atlas off")
	}
}

// A subtask created through MCP points at its parent in the document; get_task finds the parent's notes through it.
func TestASubtaskIsHandedTheNotesOfItsParent(t *testing.T) {
	ctx, st := atlasTestEnv(t)
	if _, err := st.SaveMemory(ctx, atlas.SaveMemoryInput{ProjectID: "orders", Scope: "long_term", CreatedBy: "agent-z",
		Title: "Retry budget", Content: "Three retries at most.", TaskID: "t-retry"}); err != nil {
		t.Fatal(err)
	}
	created, err := callAs(ctx, t, "agent-a", "create_task", "project_id", "orders", "task_id", "kb-sub",
		"label", "Log each retry", "parent", "t-retry", "anchors", []any{"cart"})
	if err != nil {
		t.Fatal(err)
	}
	child, _ := created.Value("id").(string)
	got, err := callAs(ctx, t, "agent-a", "get_task", "project_id", "orders", "task_id", child)
	if err != nil {
		t.Fatal(err)
	}
	k := knowledgeOf(t, got)
	notes, _ := k.Value("notes").([]any)
	if len(notes) != 1 || notes[0].(jsonval.Dict).Value("title") != "Retry budget" ||
		notes[0].(jsonval.Dict).Value("taskId") != "t-retry" {
		t.Fatalf("expected the note of the parent task, got %v", k)
	}
}

func ptrTo(s string) *string { return &s }

func TestAHandoffIsSavedOnceAsANoteOfTheTask(t *testing.T) {
	ctx, st := atlasTestEnv(t)
	if _, err := callAs(ctx, t, "agent-a", "claim_task", "project_id", "orders", "task_id", "t-retry"); err != nil {
		t.Fatal(err)
	}
	_, err := callAs(ctx, t, "agent-a", "record_result", "project_id", "orders", "task_id", "t-retry",
		"result", "Done.", "request_id", "r-long", "handoff", strings.Repeat("x", 8001))
	if !apperr.Is(err, apperr.Invalid) || !strings.Contains(err.Error(), "8000") {
		t.Fatalf("expected a handoff over 8000 characters to be refused, got %v", err)
	}
	task, _ := callAs(ctx, t, "agent-a", "get_task", "project_id", "orders", "task_id", "t-retry")
	if status := task.Value("task").(jsonval.Dict).Value("status"); status != "in_progress" {
		t.Fatalf("expected a refused handoff to record nothing, got status %v", status)
	}

	handoff := "Retries are in place. Next: a dead letter queue."
	first, err := callAs(ctx, t, "agent-a", "record_result", "project_id", "orders", "task_id", "t-retry",
		"result", "Done.", "request_id", "r-1", "handoff", handoff)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := first.Value("handoff_memory_id").(string)
	if id == "" || first.Value("status") != "review" {
		t.Fatalf("expected the result with the id of the handoff note, got %v", first)
	}
	again, err := callAs(ctx, t, "agent-a", "record_result", "project_id", "orders", "task_id", "t-retry",
		"result", "Done.", "request_id", "r-1", "handoff", handoff)
	if err != nil || again.Value("handoff_memory_id") != id {
		t.Fatalf("expected a retry to keep the same handoff note, got %v err=%v", again, err)
	}

	notes, err := st.ListMemories(ctx, "orders", atlas.MemoryQuery{Category: "handoff"})
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 {
		t.Fatalf("expected one handoff note, got %d", len(notes))
	}
	m := notes[0]
	if m.ID != id || m.Title != "Handoff: Handle a payment retry" || m.Content != handoff || m.TaskID != "t-retry" ||
		m.ElementID != "payment" || m.Scope != "long_term" || m.CreatedBy != "agent-a" {
		t.Fatalf("unexpected handoff note: %+v", m)
	}

	// The next agent on the task finds it.
	next, _ := callAs(ctx, t, "agent-b", "get_task", "project_id", "orders", "task_id", "t-retry")
	if titles := titlesIn(knowledgeOf(t, next).Value("notes"), "title"); len(titles) != 1 || titles[0] != m.Title {
		t.Fatalf("expected the handoff in the next agent's task, got %v", titles)
	}
}

// A task pinned to an element of the System as unit:<address> concerns the element whose id is the address, which is
// where the System's panel keeps the element's notes: both forms name one element (internal/store/anchors.go). So
// get_task hands the task the element's notes, also a handoff kept under the unit: form before, and the task's own
// handoff is saved under the element's id, where the element's knowledge finds it.
func TestAUnitPinConcernsTheElementOfItsAddress(t *testing.T) {
	ctx, st := atlasTestEnv(t)
	if _, err := store.CreateTask(ctx, "orders", "t-unit", "Describe the server", "agent-a",
		store.NewTask{Anchors: []any{"unit:u-x"}, Status: "todo"}); err != nil {
		t.Fatal(err)
	}
	for _, in := range []atlas.SaveMemoryInput{
		{Title: "Server note", Content: "Kept in the System's panel.", ElementID: "u-x"},
		{Title: "Old handoff", Content: "Kept under the pin.", ElementID: "unit:u-x", Category: "handoff"},
	} {
		in.ProjectID, in.Scope, in.CreatedBy = "orders", "long_term", "agent-z"
		if _, err := st.SaveMemory(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	got, err := callAs(ctx, t, "agent-a", "get_task", "project_id", "orders", "task_id", "t-unit")
	if err != nil {
		t.Fatal(err)
	}
	if notes := strings.Join(titlesIn(knowledgeOf(t, got).Value("notes"), "title"), ","); notes != "Server note,Old handoff" {
		t.Fatalf("expected the element's note, then the handoff kept under the pin, got %s", notes)
	}

	if _, err := callAs(ctx, t, "agent-a", "claim_task", "project_id", "orders", "task_id", "t-unit"); err != nil {
		t.Fatal(err)
	}
	done, err := callAs(ctx, t, "agent-a", "record_result", "project_id", "orders", "task_id", "t-unit",
		"result", "Done.", "request_id", "r-unit", "handoff", "The server is described.")
	if err != nil {
		t.Fatal(err)
	}
	m, err := st.GetMemory(ctx, "orders", jsonval.Str(done.Value("handoff_memory_id")))
	if err != nil || m.ElementID != "u-x" {
		t.Fatalf("expected the handoff under the element's id u-x, got %+v (err %v)", m, err)
	}
	element, err := ElementKnowledge(ctx, "orders", "u-x")
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, n := range element.Notes {
		titles = append(titles, n.Title)
	}
	if got := strings.Join(titles, ","); got != "Server note,Handoff: Describe the server,Old handoff" {
		t.Fatalf("expected the element's note and both handoffs, the newest first, got %s", got)
	}
}

// Agents often build a request_id from the task. When a second agent takes the task over and records its result with
// the same request_id, both handoffs stay, each with its own author.
func TestTwoAgentsWithOneRequestIDKeepTwoHandoffs(t *testing.T) {
	ctx, st := atlasTestEnv(t)
	result := func(agent, handoff string) string {
		t.Helper()
		if _, err := callAs(ctx, t, agent, "claim_task", "project_id", "orders", "task_id", "t-retry"); err != nil {
			t.Fatal(err)
		}
		out, err := callAs(ctx, t, agent, "record_result", "project_id", "orders", "task_id", "t-retry",
			"result", "Done.", "request_id", "t-retry-result", "handoff", handoff)
		if err != nil {
			t.Fatal(err)
		}
		return jsonval.Str(out.Value("handoff_memory_id"))
	}
	first := result("agent-a", "A: retries are in place.")
	// The owner sends the task back to be picked up again, and another agent takes it.
	err := store.Transaction(ctx, true, func(tx *store.Tx) error {
		data, err := store.Project(tx, "orders")
		if err != nil {
			return err
		}
		store.Item(store.Index(store.List(data, "tasks")), "t-retry").Set("status", "todo").Delete("owner")
		return store.Save(tx, data)
	})
	if err != nil {
		t.Fatal(err)
	}
	second := result("agent-b", "B: nothing to add.")
	if first == "" || second == "" || first == second {
		t.Fatalf("expected two handoff notes, got %q and %q", first, second)
	}
	for id, want := range map[string][2]string{first: {"agent-a", "A: retries are in place."},
		second: {"agent-b", "B: nothing to add."}} {
		m, err := st.GetMemory(ctx, "orders", id)
		if err != nil || m.CreatedBy != want[0] || m.UpdatedBy != want[0] || m.Content != want[1] {
			t.Fatalf("expected the handoff %s by %s to read %q, got %+v (err %v)", id, want[0], want[1], m, err)
		}
	}
}

func TestABrokenAtlasStoreDoesNotFailTheTaskTools(t *testing.T) {
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "atlas.sqlite3"), []byte(strings.Repeat("not a database ", 512)), 0o600); err != nil {
		t.Fatal(err)
	}
	atlas.SetStateDir(dir)
	prev := atlasEnabled
	atlasEnabled = true
	t.Cleanup(func() {
		atlasEnabled = prev
		atlas.CloseDefault()
		store.Close()
	})
	if _, err := atlas.Default(); err == nil {
		t.Fatal("expected the garbage file to break the Atlas store")
	}
	ctx := i18n.With(context.Background(), "en")
	task, err := callAs(ctx, t, "agent-a", "get_task", "project_id", "orders", "task_id", "t-retry")
	if err != nil {
		t.Fatalf("expected get_task to work without Atlas, got %v", err)
	}
	if _, ok := task.Get("knowledge"); ok {
		t.Fatal("expected no knowledge from a broken store")
	}
	if _, err := callAs(ctx, t, "agent-a", "claim_task", "project_id", "orders", "task_id", "t-retry"); err != nil {
		t.Fatalf("expected claim_task to work without Atlas, got %v", err)
	}
	res, err := callAs(ctx, t, "agent-a", "record_result", "project_id", "orders", "task_id", "t-retry",
		"result", "Done.", "request_id", "r-1", "handoff", "Notes.")
	if err != nil {
		t.Fatalf("expected the result to be recorded without Atlas, got %v", err)
	}
	if msg, _ := res.Value("handoff_error").(string); res.Value("status") != "review" || msg == "" {
		t.Fatalf("expected the result recorded and the handoff error reported, got %v", res)
	}
	if SessionKnowledge(ctx, "orders") != "" {
		t.Fatal("expected no session knowledge from a broken store")
	}
}

func TestRecordResultTakesAHandoffOnlyWithAtlas(t *testing.T) {
	fresh := func() map[string]jsonval.Dict {
		v, err := ojson.LoadsPy(specJSON)
		if err != nil {
			t.Fatal(err)
		}
		tools := map[string]jsonval.Dict{}
		for _, item := range v.(jsonval.Dict).Value("tools").([]any) {
			tools[item.(jsonval.Dict).Value("name").(string)] = item.(jsonval.Dict)
		}
		return tools
	}
	args := jsonval.NewDict("project_id", "orders", "task_id", "t-retry", "result", "Done.", "request_id", "r-1",
		"handoff", "Notes.")
	plain := fresh()
	if err := CheckArguments(args, plain["record_result"].Value("inputSchema").(jsonval.Dict), "arguments"); err == nil {
		t.Fatal("expected record_result without Atlas to refuse a handoff")
	}
	extended := fresh()
	extendToolsForAtlas(extended)
	schema := extended["record_result"].Value("inputSchema").(jsonval.Dict)
	if err := CheckArguments(args, schema, "arguments"); err != nil {
		t.Fatalf("expected record_result with Atlas to take a handoff, got %v", err)
	}
	handoff := schema.Value("properties").(jsonval.Dict).Value("handoff").(jsonval.Dict)
	if handoff.Value("maxLength") != int64(MaxHandoffChars) {
		t.Fatalf("expected the handoff to declare its maximum, got %v", handoff)
	}
	if _, ok := byName["record_result"].Value("inputSchema").(jsonval.Dict).Value("properties").(jsonval.Dict).Get("handoff"); ok && !atlasEnabled {
		t.Fatal("the test changed the shared tool list")
	}
}

func TestSessionKnowledgeListsWhatIsPinnedWithinBounds(t *testing.T) {
	ctx, st := atlasTestEnv(t)
	if got := SessionKnowledge(ctx, "orders"); got != "" {
		t.Fatalf("expected nothing while nothing is pinned, got %q", got)
	}
	if _, err := st.SaveMemory(ctx, atlas.SaveMemoryInput{ProjectID: "orders", Scope: "long_term", Title: "Use UTC",
		Content: "Every time is UTC.", Pinned: true, CreatedBy: "agent-z"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveMemory(ctx, atlas.SaveMemoryInput{ProjectID: "orders", Scope: "long_term", Title: "Not pinned",
		Content: "x", CreatedBy: "agent-z"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SavePage(ctx, atlas.SavePageInput{ProjectID: "orders", Slug: "handbook", Title: "Handbook",
		Body: "Rules.", Author: "Owner"}); err != nil {
		t.Fatal(err)
	}
	pinned := true
	if _, err := st.SetPageFlags(ctx, "orders", "handbook", nil, &pinned); err != nil {
		t.Fatal(err)
	}
	got := SessionKnowledge(ctx, "orders")
	if !strings.Contains(got, "Use UTC") || !strings.Contains(got, "handbook") || strings.Contains(got, "Not pinned") ||
		!strings.Contains(got, "wiki") || !strings.Contains(got, "memory") {
		t.Fatalf("expected the pinned note and page and how to read more, got %q", got)
	}

	for i := range 40 {
		if _, err := st.SaveMemory(ctx, atlas.SaveMemoryInput{ProjectID: "orders", Scope: "long_term",
			Title: fmt.Sprintf("Pinned %d %s", i, strings.Repeat("w", 190)), Content: "x", Pinned: true,
			CreatedBy: "agent-z"}); err != nil {
			t.Fatal(err)
		}
	}
	if got := SessionKnowledge(ctx, "orders"); len([]rune(got)) > SessionKnowledgeChars {
		t.Fatalf("expected at most %d characters, got %d", SessionKnowledgeChars, len([]rune(got)))
	}

	atlasEnabled = false
	defer func() { atlasEnabled = true }()
	if got := SessionKnowledge(ctx, "orders"); got != "" {
		t.Fatalf("expected nothing with Atlas off, got %q", got)
	}
}

// The suffix is the one standing instruction every agent gets: it must tell it to read the knowledge of its task
// before it starts, leave a handoff (record_result or memory save), keep the wiki current and publish its outputs.
func TestAtlasInstructionsStayShort(t *testing.T) {
	if words := len(strings.Fields(atlasInstructionsSuffix)); words >= 120 {
		t.Fatalf("the Atlas instructions have %d words, fewer than 120 expected", words)
	}
	for _, phrase := range []string{"before you start", "knowledge", "get_task", "handoff", "record_result",
		"memory save", "wiki", "get_artifact", "publish"} {
		if !strings.Contains(atlasInstructionsSuffix, phrase) {
			t.Fatalf("the Atlas instructions do not mention %q", phrase)
		}
	}
}

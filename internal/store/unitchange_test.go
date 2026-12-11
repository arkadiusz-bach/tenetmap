package store

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// op is one operation on an element; values come as pairs.
func op(kind, address string, more ...any) jsonval.Dict {
	out := jsonval.NewDict("op", kind)
	if address != "" {
		out.Set("address", address)
	}
	for i := 0; i+1 < len(more); i += 2 {
		out.Set(more[i].(string), more[i+1])
	}
	return out
}

func values(pairs ...any) jsonval.Dict { return jsonval.NewDict(pairs...) }

// proposeChange sends operations on elements as a writer who read the model at a revision.
func proposeChange(ctx context.Context, id, author string, revision any, ops ...jsonval.Dict) (jsonval.Dict, error) {
	return ProposeUnitChange(ctx, id, author, UnitChange{Operations: dictsToAny(ops), Reason: "A change of elements",
		Expected: revision})
}

func mustChange(t *testing.T, ctx context.Context, id, author string, revision any, ops ...jsonval.Dict) jsonval.Dict {
	t.Helper()
	out, err := proposeChange(ctx, id, author, revision, ops...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// decide records a person's decision on the draft an answer names and returns the draft after it.
func decide(ctx context.Context, answer jsonval.Dict, action string) (jsonval.Dict, error) {
	draft := answer.Value("proposal").(jsonval.Dict)
	return Decide(ctx, draft.Value("id"), draft.Value("version"), action, "Ola", "", true)
}

func mustApprove(t *testing.T, ctx context.Context, answer jsonval.Dict) {
	t.Helper()
	if _, err := decide(ctx, answer, "approve"); err != nil {
		t.Fatal(err)
	}
}

func stepOf(t *testing.T, model jsonval.Dict, fn, address string) jsonval.Dict {
	t.Helper()
	step := byID(List(byID(List(model, "functions"), fn), "steps"), address)
	if step == nil {
		t.Fatalf("no step %s in %s", address, fn)
	}
	return step
}

func stepIDs(model jsonval.Dict, fn string) string {
	var out []string
	for _, step := range Dicts(List(byID(List(model, "functions"), fn), "steps")) {
		out = append(out, Str(step, "id"))
	}
	return strings.Join(out, ",")
}

func TestAStepChangesThroughASmallDraft(t *testing.T) {
	ctx, id := systemProject(t)
	if _, err := CreateTask(ctx, id, "t-step2", "Describe step 2", "agent-a",
		NewTask{Anchors: []any{"unit:k-srv-http-claim-2"}, Description: "Goal.", Criteria: "A test."}); err != nil {
		t.Fatal(err)
	}
	before, revision := currentModel(t, ctx, id)
	text := "One UPDATE with the condition that nobody has claimed the task; of two agents exactly one wins."
	operations := []any{op("update", "k-srv-http-claim-2", "values", values("d", text))}
	// What the agent sends for one step is a fraction of the model.
	sent := jsonval.NewDict("project_id", id, "expected_revision", revision, "reason", "A clearer description of the step",
		"task_id", "t-step2", "operations", operations)
	if n := len(JSON(sent)); n > 2000 {
		t.Fatalf("the change of one step takes %d characters", n)
	}
	out, err := ProposeUnitChange(ctx, id, "agent-a", UnitChange{Operations: operations,
		Reason: "A clearer description of the step", Expected: revision, TaskID: "t-step2"})
	if err != nil {
		t.Fatal(err)
	}
	proposal := out.Value("proposal").(jsonval.Dict)
	changed := Dicts(List(out, "changed"))
	if proposal.Value("status") != "pending" || jsonval.IntOr(proposal.Value("operations"), 0) != 1 || len(changed) != 1 ||
		Str(changed[0], "address") != "k-srv-http-claim-2" || JSON(changed[0].Value("fields")) != `["description"]` {
		t.Fatalf("the answer: %v", JSON(out))
	}
	// The draft holds one operation of the map, the element operations it came from and its task.
	draft, err := Proposal(ctx, proposal.Value("id"), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	mapOps := Dicts(List(draft, "operations"))
	if len(mapOps) != 1 || Str(mapOps[0], "id") != "k-srv-http-claim-2" || JSON(mapOps[0].Value("values")) != JSON(values("description", text)) {
		t.Fatalf("the operations of the map: %v", JSON(draft.Value("operations")))
	}
	if draft.Value("task_id") != "t-step2" || len(List(draft, "unit_operations")) != 1 {
		t.Fatalf("the draft: task %v, element operations %v", draft.Value("task_id"), JSON(draft.Value("unit_operations")))
	}
	// Nothing changes until a person approves; then only this step does.
	if now, at := currentModel(t, ctx, id); !jsonval.Equal(at, revision) || JSON(now) != JSON(before) {
		t.Fatal("the model changed before the approval")
	}
	mustApprove(t, ctx, out)
	after, next := currentModel(t, ctx, id)
	if jsonval.IntOr(next, 0) != jsonval.IntOr(revision, 0)+1 || stepOf(t, after, "srv-http-claim", "k-srv-http-claim-2").Value("d") != text {
		t.Fatalf("the step after the approval: %v", JSON(stepOf(t, after, "srv-http-claim", "k-srv-http-claim-2")))
	}
	stepOf(t, after, "srv-http-claim", "k-srv-http-claim-2").Set("d", stepOf(t, before, "srv-http-claim", "k-srv-http-claim-2").Value("d"))
	if !reflect.DeepEqual(plain(t, after), plain(t, before)) {
		t.Fatalf("more than the step changed: %v", firstDifference("", plain(t, before), plain(t, after)))
	}

	// A change needs the revision it was written for, a reason, an existing task, and something to change.
	if _, err := ProposeUnitChange(ctx, id, "agent-a", UnitChange{Operations: operations, Reason: "x"}); !apperr.Is(err, apperr.Invalid) ||
		!strings.Contains(err.Error(), "expected_revision") {
		t.Fatalf("a change without a revision: %v", err)
	}
	if _, err := ProposeUnitChange(ctx, id, "agent-a", UnitChange{Operations: operations, Expected: next}); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("a change without a reason: %v", err)
	}
	if _, err := ProposeUnitChange(ctx, id, "agent-a", UnitChange{Operations: operations, Reason: "x", Expected: next,
		TaskID: "t-none"}); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("a change for an unknown task: %v", err)
	}
	if _, err := proposeChange(ctx, id, "agent-a", next, op("update", "k-srv-http-claim-2", "values", values("d", text))); err == nil ||
		!strings.Contains(err.Error(), "nothing to propose") {
		t.Fatalf("a change that changes nothing: %v", err)
	}
	if _, err := proposeChange(ctx, id, "agent-a", jsonval.IntOr(next, 0)+1, operations[0].(jsonval.Dict)); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("a revision the map has not reached: %v", err)
	}
}

// A change of one element is one operation of the map on that element, also in a project whose model came without
// a project entry or with an empty one: the reader lends the assumptions of the map through that entry, and the
// writer must not store it back as a change of the root.
func TestAChangeOfOneElementLeavesTheRootAlone(t *testing.T) {
	small := func() jsonval.Dict {
		step := func(name string) jsonval.Dict { return jsonval.NewDict("n", name, "d", "What it does.", "v", "kod") }
		return jsonval.NewDict(
			"services", []any{jsonval.NewDict("id", "srv", "n", "Server", "k", "usluga", "v", "kod", "procs", []any{
				jsonval.NewDict("id", "run", "n", "process", "threads", []any{
					jsonval.NewDict("id", "main", "n", "Main", "f", []any{"srv-start"})})})},
			"functions", []any{jsonval.NewDict("id", "srv-start", "svc", "srv", "th", "main", "n", "Start", "entry", "main()",
				"v", "kod", "goal", "Ready.", "steps", []any{step("Read"), step("Listen")})})
	}
	root := func(ctx context.Context, id string) jsonval.Dict {
		data, err := MapData(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return byID(List(data, "nodes"), SystemRoot)
	}
	check := func(ctx context.Context, id, name string) {
		t.Helper()
		_, revision := currentModel(t, ctx, id)
		out := mustChange(t, ctx, id, "agent-a", revision, op("update", "k-srv-start-1", "values", values("d", "Reads the flags: "+name+".")))
		changed := Dicts(List(out, "changed"))
		if jsonval.IntOr(out.Value("proposal").(jsonval.Dict).Value("operations"), 0) != 1 || len(changed) != 1 || Str(changed[0], "address") != "k-srv-start-1" {
			t.Fatalf("%s: a change of one step changes %v", name, JSON(out.Value("changed")))
		}
		mustApprove(t, ctx, out)
	}

	// A model without a project entry: the root keeps none.
	ctx := unitsDB(t)
	projects, err := Projects(ctx)
	if err != nil || len(projects) == 0 {
		t.Fatalf("projects: %v %v", projects, err)
	}
	id := jsonval.Str(projects[0].Value("id"))
	if _, err := ProposeUnits(ctx, id, small(), "Ola", "Model", nil, true); err != nil {
		t.Fatal(err)
	}
	if unit, _ := root(ctx, id).Value("unit").(jsonval.Dict); Has(unit, "project") {
		t.Fatalf("the root of a model without a project entry: %v", JSON(unit))
	}
	check(ctx, id, "no project entry")

	// A model sent back the way get_units gives it, with the assumptions the map lent: the root still keeps none.
	read, revision := currentModel(t, ctx, id)
	if _, lent := read.Value("project").(jsonval.Dict); !lent {
		t.Fatalf("the model read back has no project entry: %v", JSON(read.Keys()))
	}
	stepOf(t, read, "srv-start", "k-srv-start-2").Set("d", "Opens the port.")
	whole, err := ProposeUnits(ctx, id, read, "agent-a", "The whole model", revision, false)
	if err != nil {
		t.Fatal(err)
	}
	draft, err := Proposal(ctx, whole.Value("proposal").(jsonval.Dict).Value("id"), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if ops := Dicts(List(draft, "operations")); len(ops) != 1 || Str(ops[0], "id") != "k-srv-start-2" {
		t.Fatalf("the whole model with one step changed: %v", JSON(draft.Value("operations")))
	}

	// A root written earlier with an empty project entry: it is no difference, so the root stays as it is.
	unit := ojson.Clone(root(ctx, id).Value("unit")).(jsonval.Dict)
	unit.Set("project", jsonval.NewDict())
	_, revision = currentModel(t, ctx, id)
	earlier, err := Propose(ctx, id, revision, []any{jsonval.NewDict("op", "update", "kind", "node", "id", SystemRoot,
		"values", jsonval.NewDict("unit", unit))}, "Ola", "A root as it was written earlier", ProposeArgs{UI: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decide(ctx, earlier.Value("id"), earlier.Value("version"), "approve", "Ola", "", true); err != nil {
		t.Fatal(err)
	}
	if unit, _ := root(ctx, id).Value("unit").(jsonval.Dict); !Has(unit, "project") {
		t.Fatalf("the root with an empty project entry: %v", JSON(unit))
	}
	check(ctx, id, "an empty project entry")
}

func TestTwoWritersChangeTwoFunctionsFromTheSameRevision(t *testing.T) {
	ctx, id := systemProject(t)
	_, revision := currentModel(t, ctx, id)
	// Both read the model at the same revision; each changes its own function.
	first := mustChange(t, ctx, id, "agent-a", revision,
		op("update", "f-srv-http-claim", "values", values("goal", "Exactly one agent takes the task.")),
		op("add", "", "parent", "f-srv-http-claim", "after", "k-srv-http-claim-2", "values", values("n", "Check the limit", "lane", "store", "v", "plan")))
	second := mustChange(t, ctx, id, "agent-b", revision,
		op("update", "k-web-open-1", "values", values("d", "The owner opens the project.")),
		op("move", "k-web-open-3", "position", int64(1)),
		op("remove", "k-web-open-4"))
	if got := JSON(second.Value("changed")); got != `[{"address":"k-web-open-1","change":"changed","fields":["description"]},{"address":"k-web-open-3","change":"moved"},{"address":"k-web-open-4","change":"removed"}]` {
		t.Fatalf("what the second draft changes: %v", got)
	}
	if assigned := Dicts(List(first, "assigned")); len(assigned) != 1 || Str(assigned[0], "address") != "k-srv-http-claim-5" ||
		jsonval.IntOr(assigned[0].Value("operation"), 0) != 2 {
		t.Fatalf("the address of the new step: %v", JSON(first.Value("assigned")))
	}
	if Has(first, "overlaps") || Has(second, "overlaps") {
		t.Fatalf("drafts of two functions overlap: %v %v", JSON(first.Value("overlaps")), JSON(second.Value("overlaps")))
	}
	mustApprove(t, ctx, first)
	// The second draft stands on the revision before: it is compared with the current map first, without its author.
	if _, err := decide(ctx, second, "approve"); !apperr.Is(err, apperr.Conflict) {
		t.Fatalf("an approval on an older revision: %v", err)
	}
	rebased, err := decide(ctx, second, "rebase")
	if err != nil {
		t.Fatal(err)
	}
	if jsonval.IntOr(rebased.Value("version"), 0) != 2 || jsonval.IntOr(rebased.Value("base_revision"), 0) != jsonval.IntOr(revision, 0)+1 {
		t.Fatalf("the draft after the comparison: version %v on revision %v", rebased.Value("version"), rebased.Value("base_revision"))
	}
	if _, err := Decide(ctx, rebased.Value("id"), rebased.Value("version"), "approve", "Ola", "", true); err != nil {
		t.Fatal(err)
	}
	model, now := currentModel(t, ctx, id)
	if got := stepIDs(model, "srv-http-claim"); got != "k-srv-http-claim-1,k-srv-http-claim-2,k-srv-http-claim-5,k-srv-http-claim-3,k-srv-http-claim-4" {
		t.Fatalf("the steps of the first function: %v", got)
	}
	if got := stepIDs(model, "web-open"); got != "k-web-open-3,k-web-open-1,k-web-open-2" {
		t.Fatalf("the steps of the second function: %v", got)
	}
	if byID(List(model, "functions"), "srv-http-claim").Value("goal") != "Exactly one agent takes the task." ||
		stepOf(t, model, "web-open", "k-web-open-1").Value("d") != "The owner opens the project." {
		t.Fatal("a change of one of the writers is missing")
	}

	// A third writer who still holds the first revision changes another function: nothing it touches changed since.
	third := mustChange(t, ctx, id, "agent-c", revision, op("update", "k-web-tasks-2", "values", values("d", "The third writer's text.")))
	if !jsonval.Equal(third.Value("revision"), now) {
		t.Fatalf("the draft stands on revision %v, the map is at %v", third.Value("revision"), now)
	}
	mustApprove(t, ctx, third)
}

func TestAChangeOfAnElementChangedSinceIsRefused(t *testing.T) {
	ctx, id := systemProject(t)
	_, revision := currentModel(t, ctx, id)
	mustApprove(t, ctx, mustChange(t, ctx, id, "agent-a", revision,
		op("update", "k-srv-http-claim-2", "values", values("d", "The first writer's text.")),
		op("add", "", "parent", "f-srv-http-rules", "position", int64(1), "values", values("n", "A new first step"))))
	_, next := currentModel(t, ctx, id)

	// The second writer read the step before that change: its change of the same step is refused, with the element
	// and the revision that changed it.
	_, err := proposeChange(ctx, id, "agent-b", revision, op("update", "k-srv-http-claim-2", "values", values("d", "The second writer's text.")))
	if !apperr.Is(err, apperr.Conflict) || !strings.Contains(err.Error(), "k-srv-http-claim-2") ||
		!strings.Contains(err.Error(), "revision "+jsonval.Str(next)) || !strings.HasPrefix(err.Error(), "Operation 1: ") {
		t.Fatalf("a change of a step changed since: %v", err)
	}
	// The steps beside it did not change, though their place did: they take a change written for the older revision.
	if _, err := proposeChange(ctx, id, "agent-b", revision, op("update", "k-srv-http-rules-1", "values", values("d", "A text for the step that moved down."))); err != nil {
		t.Fatalf("a step that only moved down: %v", err)
	}
	// A place by number under a function whose steps changed may be another place now; a place by name holds.
	_, err = proposeChange(ctx, id, "agent-b", revision, op("add", "", "parent", "f-srv-http-rules", "position", int64(2), "values", values("n", "By number")))
	if !apperr.Is(err, apperr.Conflict) || !strings.Contains(err.Error(), "f-srv-http-rules") {
		t.Fatalf("a place by number under changed steps: %v", err)
	}
	if _, err := proposeChange(ctx, id, "agent-b", revision, op("add", "", "parent", "f-srv-http-rules", "after", "k-srv-http-rules-1", "values", values("n", "By name"))); err != nil {
		t.Fatalf("a place by name: %v", err)
	}
	// Removing a function someone added a step to since would take that step with it.
	_, err = proposeChange(ctx, id, "agent-b", revision, op("remove", "f-srv-http-rules"),
		op("update", "w-sesja", "values", values("m", []any{})), op("update", "w-skan", "values", values("m", []any{})),
		op("update", "w-asystent", "values", values("m", []any{})))
	if !apperr.Is(err, apperr.Conflict) || !strings.Contains(err.Error(), "f-srv-http-rules") {
		t.Fatalf("removing a function with a step added since: %v", err)
	}
	// With the current revision the same change of the step goes through.
	if _, err := proposeChange(ctx, id, "agent-b", next, op("update", "k-srv-http-claim-2", "values", values("d", "The second writer's text."))); err != nil {
		t.Fatal(err)
	}
}

func TestADraftTheMapMovedUnderIsWrittenAgainFromItsOperations(t *testing.T) {
	ctx, id := systemProject(t)
	_, revision := currentModel(t, ctx, id)
	// Two writers add a step to the same function; the second also changes a step the first leaves alone.
	first := mustChange(t, ctx, id, "agent-a", revision,
		op("add", "k-srv-http-wiki-log", "parent", "f-srv-http-wiki", "position", int64(1), "values", values("n", "Log the question")))
	second := mustChange(t, ctx, id, "agent-b", revision,
		op("add", "k-srv-http-wiki-cache", "parent", "f-srv-http-wiki", "after", "k-srv-http-wiki-3", "values", values("n", "Keep the answer")),
		op("update", "k-srv-http-wiki-2", "values", values("d", "Reads the pages.")))
	// Each draft adds its own step; a step that only moves down in one of them is not a change of that step.
	if Has(second, "overlaps") || addresses(List(second, "changed")) != "k-srv-http-wiki-2,k-srv-http-wiki-cache" {
		t.Fatalf("the second draft: overlaps %v, changed %v", JSON(second.Value("overlaps")), JSON(second.Value("changed")))
	}
	mustApprove(t, ctx, first)
	rebased, err := decide(ctx, second, "rebase")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decide(ctx, rebased.Value("id"), rebased.Value("version"), "approve", "Ola", "", true); err != nil {
		t.Fatal(err)
	}
	model, _ := currentModel(t, ctx, id)
	if got := stepIDs(model, "srv-http-wiki"); got != "k-srv-http-wiki-log,k-srv-http-wiki-1,k-srv-http-wiki-2,k-srv-http-wiki-3,k-srv-http-wiki-cache" {
		t.Fatalf("the steps after both drafts: %v", got)
	}
	if stepOf(t, model, "srv-http-wiki", "k-srv-http-wiki-2").Value("d") != "Reads the pages." {
		t.Fatal("the change of the second writer is missing")
	}

	// A draft whose element another draft changed in the meantime is not written again: its author revises it.
	_, revision = currentModel(t, ctx, id)
	slow := mustChange(t, ctx, id, "agent-a", revision, op("update", "k-srv-http-wiki-1", "values", values("d", "The slow writer's text.")))
	fast := mustChange(t, ctx, id, "agent-b", revision, op("update", "k-srv-http-wiki-1", "values", values("d", "The fast writer's text.")))
	if overlaps := Dicts(List(fast, "overlaps")); len(overlaps) != 1 || JSON(overlaps[0].Value("addresses")) != `["k-srv-http-wiki-1"]` {
		t.Fatalf("two drafts of one step: %v", JSON(fast.Value("overlaps")))
	}
	mustApprove(t, ctx, fast)
	if _, err := decide(ctx, slow, "rebase"); !apperr.Is(err, apperr.Conflict) || !strings.Contains(err.Error(), "k-srv-http-wiki-1") {
		t.Fatalf("a draft of a step changed under it: %v", err)
	}
	// The author sends a new version for the step as it is now.
	_, now := currentModel(t, ctx, id)
	draft := slow.Value("proposal").(jsonval.Dict)
	revised, err := ProposeUnitChange(ctx, id, "agent-a", UnitChange{Reason: "After the other change", Expected: now,
		ProposalID: draft.Value("id"), ExpectedVersion: draft.Value("version"),
		Operations: []any{op("update", "k-srv-http-wiki-1", "values", values("d", "Both texts."))}})
	if err != nil {
		t.Fatal(err)
	}
	if jsonval.IntOr(revised.Value("proposal").(jsonval.Dict).Value("version"), 0) != 2 {
		t.Fatalf("the revised draft: %v", JSON(revised.Value("proposal")))
	}
	mustApprove(t, ctx, revised)
	model, _ = currentModel(t, ctx, id)
	if stepOf(t, model, "srv-http-wiki", "k-srv-http-wiki-1").Value("d") != "Both texts." {
		t.Fatal("the revised draft did not change the step")
	}
}

func TestElementsAreAddedMovedAndRemoved(t *testing.T) {
	ctx, id := systemProject(t)
	_, revision := currentModel(t, ctx, id)
	// A new service down to its steps, an exchange, a meeting point and a scenario, in one draft.
	out := mustChange(t, ctx, id, "agent-a", revision,
		op("add", "u-mail", "values", values("n", "Mail", "k", "usluga", "life", "planned")),
		op("add", "p-mail-send", "parent", "u-mail", "values", values("n", "Sender")),
		op("add", "t-mail-queue", "parent", "p-mail-send", "values", values("n", "Queue")),
		op("add", "f-mail-notify", "parent", "t-mail-queue", "values", values("n", "Notify the owner", "life", "planned",
			"steps", []any{values("n", "Take a message"), values("id", "k-mail-notify-send", "n", "Send it")})),
		op("add", "", "parent", "f-mail-notify", "position", int64(2), "values", values("n", "Render it")),
		op("add", "x-srv-mail", "values", values("a", "srv", "b", "u-mail", "pr", "SMTP")),
		op("add", "s-mail1", "values", values("a", "f-srv-http-result", "b", "mail-notify", "k", "queue")),
		op("add", "w-mail", "values", values("n", "A message", "m", []any{
			[]any{"srv", "mail", "queue", "mail-notify", "k-mail-notify-send"},
			[]any{"srv", "mail", "first", "mail-notify", int64(1)}})),
		op("add", "u-mail/U-mail-1", "values", values("t", "Mail leaves through one queue.", "v", "plan")),
		op("update", "k-srv-http-result-6", "values", values("sync", "mail1")))
	assigned := Dicts(List(out, "assigned"))
	if len(assigned) != 2 || Str(assigned[0], "address") != "k-mail-notify-1" || Str(assigned[1], "address") != "k-mail-notify-2" ||
		jsonval.IntOr(assigned[1].Value("operation"), 0) != 5 {
		t.Fatalf("the addresses of the new steps: %v", JSON(out.Value("assigned")))
	}
	mustApprove(t, ctx, out)
	model, revision := currentModel(t, ctx, id)
	fn := byID(List(model, "functions"), "mail-notify")
	if fn == nil || fn.Value("svc") != "mail" || fn.Value("th") != "queue" ||
		stepIDs(model, "mail-notify") != "k-mail-notify-1,k-mail-notify-2,k-mail-notify-send" {
		t.Fatalf("the new function: %v", JSON(fn))
	}
	exchange := byID(List(model, "exchanges"), "x-srv-mail")
	meeting := byID(List(model, "sync"), "mail1")
	scenario := byID(List(model, "scenarios"), "mail")
	if exchange == nil || exchange.Value("b") != "mail" || meeting == nil || JSON(meeting.Value("a")) != `["http","srv-http-result"]` ||
		JSON(meeting.Value("b")) != `["queue","mail-notify"]` {
		t.Fatalf("the exchange and the meeting point: %v %v", JSON(exchange), JSON(meeting))
	}
	// A message names its step by address or by its number after the change; the model keeps the number.
	if scenario == nil || JSON(scenario.Value("m")) != `[["srv","mail","queue","mail-notify",3],["srv","mail","first","mail-notify",1]]` {
		t.Fatalf("the scenario: %v", JSON(scenario))
	}
	if service := byID(List(model, "services"), "mail"); service.Value("life") != "planned" || len(List(service, "as")) != 1 {
		t.Fatalf("the new service: %v", JSON(service))
	}

	// A step moves inside its function and to another function; the messages that name it follow.
	mustApprove(t, ctx, mustChange(t, ctx, id, "agent-a", revision,
		op("move", "k-mail-notify-send", "position", int64(1)),
		op("move", "k-srv-http-claim-1", "parent", "f-srv-http-result", "after", "k-srv-http-result-1")))
	model, revision = currentModel(t, ctx, id)
	if JSON(byID(List(model, "scenarios"), "mail").Value("m")) != `[["srv","mail","queue","mail-notify",1],["srv","mail","first","mail-notify",2]]` {
		t.Fatalf("the messages after the move: %v", JSON(byID(List(model, "scenarios"), "mail").Value("m")))
	}
	if stepIDs(model, "srv-http-claim") != "k-srv-http-claim-2,k-srv-http-claim-3,k-srv-http-claim-4" ||
		!strings.HasPrefix(stepIDs(model, "srv-http-result"), "k-srv-http-result-1,k-srv-http-claim-1,k-srv-http-result-2") {
		t.Fatalf("the steps after the move: %v | %v", stepIDs(model, "srv-http-claim"), stepIDs(model, "srv-http-result"))
	}
	for _, m := range List(byID(List(model, "scenarios"), "zadanie"), "m") {
		if q := m.([]any); q[2] == "claim_task" && (q[3] != "srv-http-result" || !jsonval.Equal(q[4], int64(2))) {
			t.Fatalf("the message of the moved step: %v", JSON(q))
		}
	}

	// A function moves to another thread: its service and thread follow, and so does its meeting point.
	mustApprove(t, ctx, mustChange(t, ctx, id, "agent-a", revision, op("move", "f-mail-notify", "parent", "t-srv-gh", "position", int64(1))))
	model, revision = currentModel(t, ctx, id)
	fn = byID(List(model, "functions"), "mail-notify")
	if fn.Value("svc") != "srv" || fn.Value("th") != "gh" || JSON(byID(List(model, "sync"), "mail1").Value("b")) != `["gh","mail-notify"]` {
		t.Fatalf("the function after the move: %v %v", JSON(fn.Value("th")), JSON(byID(List(model, "sync"), "mail1")))
	}

	// A step a scenario names is not removed behind its back; with the scenario changed in the same draft it goes.
	_, err := proposeChange(ctx, id, "agent-a", revision, op("remove", "f-mail-notify"))
	if !apperr.Is(err, apperr.Invalid) || !strings.Contains(err.Error(), "w-mail") {
		t.Fatalf("removing steps a scenario names: %v", err)
	}
	// The meeting point of a removed function goes with it, and so does its mark on the other step; a service takes
	// its exchanges with it.
	mustApprove(t, ctx, mustChange(t, ctx, id, "agent-a", revision,
		op("remove", "w-mail"), op("remove", "f-mail-notify"), op("remove", "u-mail")))
	model, _ = currentModel(t, ctx, id)
	if byID(List(model, "functions"), "mail-notify") != nil || byID(List(model, "sync"), "mail1") != nil ||
		byID(List(model, "exchanges"), "x-srv-mail") != nil || byID(List(model, "services"), "mail") != nil ||
		Has(stepOf(t, model, "srv-http-result", "k-srv-http-result-6"), "sync") {
		t.Fatalf("what is left of the removed service: %v", JSON(stepOf(t, model, "srv-http-result", "k-srv-http-result-6")))
	}
	// An address a step had is not given again.
	again := mustChange(t, ctx, id, "agent-a", jsonval.IntOr(revision, 0)+1,
		op("add", "f-mail-notify", "parent", "t-srv-gh", "values", values("n", "Notify again", "steps", []any{values("n", "A step")})))
	if got := Str(Dicts(List(again, "assigned"))[0], "address"); got != "k-mail-notify-3" {
		t.Fatalf("the address of a step of a function that was there before: %v", got)
	}
}

func TestTheAssumptionsOfAServiceChangeOneByOne(t *testing.T) {
	ctx, id := systemProject(t)
	_, revision := currentModel(t, ctx, id)
	mustApprove(t, ctx, mustChange(t, ctx, id, "agent-a", revision,
		op("add", "u-web/U-web-9", "after", "u-web/U-web-1", "values", values("t", "A new assumption.", "v", "zal")),
		op("update", "u-web/U-web-2", "values", values("t", "The second, reworded.", "src", nil)),
		op("move", "u-web/U-web-3", "position", int64(1))))
	model, revision := currentModel(t, ctx, id)
	list := Dicts(List(byID(List(model, "services"), "web"), "as"))
	var got []string
	for _, a := range list {
		got = append(got, Str(a, "id"))
	}
	if strings.Join(got, ",") != "U-web-3,U-web-1,U-web-9,U-web-2" || list[3].Value("t") != "The second, reworded." || Has(list[3], "src") {
		t.Fatalf("the assumptions of the service: %v", JSON(byID(List(model, "services"), "web").Value("as")))
	}
	mustApprove(t, ctx, mustChange(t, ctx, id, "agent-a", revision, op("remove", "u-web/U-web-9")))
	// They are kept on the service, so a change of them since is a change of the service.
	_, err := proposeChange(ctx, id, "agent-b", revision, op("update", "u-web/U-web-1", "values", values("v", "kod")))
	if !apperr.Is(err, apperr.Conflict) || !strings.Contains(err.Error(), "u-web") {
		t.Fatalf("an assumption of a service changed since: %v", err)
	}
}

func TestABrokenOperationIsRefusedWithItsNumber(t *testing.T) {
	ctx, id := systemProject(t)
	_, revision := currentModel(t, ctx, id)
	good := op("update", "k-web-open-1", "values", values("d", "A text."))
	for name, bad := range map[string]jsonval.Dict{
		"no op":                          jsonval.NewDict("address", "k-web-open-2"),
		"an unknown op":                  op("rename", "k-web-open-2"),
		"an unknown element":             op("update", "k-web-open-9", "values", values("d", "x")),
		"no values":                      op("update", "k-web-open-2"),
		"a structural field":             op("update", "f-web-open", "values", values("steps", []any{})),
		"the id":                         op("update", "k-web-open-2", "values", values("id", "k-other")),
		"a step without a name":          op("update", "k-web-open-2", "values", values("n", " ")),
		"a description that is no text":  op("update", "k-web-open-2", "values", values("d", int64(3))),
		"an unknown life state":          op("update", "k-web-open-2", "values", values("life", "dead")),
		"an unknown state":               op("update", "k-web-open-2", "values", values("v", "ok")),
		"a lane the function lacks":      op("update", "k-web-open-2", "values", values("lane", "nowhere")),
		"a place in an update":           op("update", "k-web-open-2", "position", int64(1), "values", values("d", "x")),
		"an address that exists":         op("add", "k-web-open-2", "parent", "f-web-open", "values", values("n", "x")),
		"a step under a thread":          op("add", "k-new", "parent", "t-web-ui", "values", values("n", "x")),
		"a thread of another service":    op("add", "t-srv-x", "parent", "p-web-tab", "values", values("n", "x")),
		"no address":                     op("add", "", "parent", "t-web-ui", "values", values("n", "x")),
		"an odd address":                 op("add", "z-new", "values", values("n", "x")),
		"a place for a service":          op("add", "u-new", "position", int64(1), "values", values("n", "x")),
		"after and position":             op("add", "", "parent", "f-web-open", "after", "k-web-open-1", "position", int64(1), "values", values("n", "x")),
		"after a step elsewhere":         op("add", "", "parent", "f-web-open", "after", "k-web-tasks-1", "values", values("n", "x")),
		"a position beyond the end":      op("add", "", "parent", "f-web-open", "position", int64(9), "values", values("n", "x")),
		"an exchange without ends":       op("add", "x-new", "values", values("a", "srv", "b", "nowhere")),
		"a meeting without ends":         op("add", "s-new", "values", values("a", "f-web-open")),
		"the assumptions of the project": op("update", "system", "values", values("project", values("assumptions", []any{}))),
		"the lists of the model":         op("update", "system", "values", values("functions", []any{})),
		"removing the System":            op("remove", "system"),
		"moving a thread":                op("move", "t-web-ui", "parent", "p-srv-serve"),
		"moving a step under a thread":   op("move", "k-web-open-2", "parent", "t-web-ui"),
		"moving nowhere":                 op("move", "k-web-open-2"),
		"values in a move":               op("move", "k-web-open-2", "position", int64(1), "values", values("d", "x")),
		"a message of no step":           op("update", "w-sesja", "values", values("m", []any{[]any{"agent", "hdr", "x", "hdr-start", int64(9)}})),
		"messages that are no list":      op("update", "w-sesja", "values", values("m", "none")),
	} {
		_, err := proposeChange(ctx, id, "agent-a", revision, good, bad)
		if err == nil || apperr.Is(err, apperr.Conflict) && name != "an address that exists" {
			t.Errorf("%s: %v", name, err)
			continue
		}
		// The checks of the whole model speak without a number; every check of one operation names it.
		whole := map[string]bool{"an unknown life state": true, "an unknown state": true, "a lane the function lacks": true,
			"a message of no step": true}
		if !whole[name] && !strings.HasPrefix(err.Error(), "Operation 2: ") {
			t.Errorf("%s: the message does not name the operation: %v", name, err)
		}
	}
	for name, ops := range map[string]any{"no list": "update", "an empty list": []any{}, "no object": []any{"update"}} {
		if _, err := ProposeUnitChange(ctx, id, "agent-a", UnitChange{Operations: ops, Reason: "x", Expected: revision}); !apperr.Is(err, apperr.Invalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Nothing of the refused changes became a draft.
	all, err := Proposals(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range Dicts(all) {
		if p.Value("status") == "pending" {
			t.Fatalf("a refused change left a draft: %v", JSON(p.Value("unit_operations")))
		}
	}
}

// Every draft an agent or a person files belongs to an open task (assumption z-plan-z-zadania): without one, or with
// a closed one, it is refused; the task is kept on the draft, and a new version keeps it.
func TestADraftBelongsToAnOpenTask(t *testing.T) {
	ctx, id := systemProject(t)
	_, revision := currentModel(t, ctx, id)
	ops := []any{op("update", "k-srv-http-claim-2", "values", values("d", "Opis z zadania."))}
	if _, err := ProposeUnitChange(ctx, id, "agent-a", UnitChange{Operations: ops, Reason: "r", Expected: revision,
		NeedTask: true}); err == nil || !strings.Contains(err.Error(), "task_id") {
		t.Fatalf("a draft without a task: %v", err)
	}
	if _, err := CreateTask(ctx, id, "t-open", "Open", "agent-a", NewTask{Anchors: []any{SystemRoot}}); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateTask(ctx, id, "t-done", "Done", "agent-a", NewTask{Anchors: []any{SystemRoot}}); err != nil {
		t.Fatal(err)
	}
	err := Transaction(ctx, true, func(tx *Tx) error { // closed by the owner
		data, err := base(tx, id, nil)
		if err != nil {
			return err
		}
		Item(Index(List(data, "tasks")), "t-done").Set("status", "canceled")
		return Save(tx, data)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ProposeUnitChange(ctx, id, "agent-a", UnitChange{Operations: ops, Reason: "r", Expected: revision,
		TaskID: "t-done", NeedTask: true}); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("a draft of a closed task: %v", err)
	}
	out, err := ProposeUnitChange(ctx, id, "agent-a", UnitChange{Operations: ops, Reason: "r", Expected: revision,
		TaskID: "t-open", NeedTask: true})
	if err != nil {
		t.Fatal(err)
	}
	first := out.Value("proposal").(jsonval.Dict)
	again, err := ProposeUnitChange(ctx, id, "agent-a", UnitChange{Operations: ops, Reason: "r2", Expected: revision,
		ProposalID: first.Value("id"), ExpectedVersion: first.Value("version"), NeedTask: true})
	if err != nil {
		t.Fatal(err)
	}
	p, err := Proposal(ctx, again.Value("proposal").(jsonval.Dict).Value("id"), nil, false)
	if err != nil || p.Value("task_id") != "t-open" || !jsonval.Equal(p.Value("version"), int64(2)) {
		t.Fatalf("the new version lost its task: %v %v", p, err)
	}
}

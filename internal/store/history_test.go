package store

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

func historyOf(t *testing.T, ctx context.Context, id, address string) []jsonval.Dict {
	t.Helper()
	history, err := UnitHistory(ctx, id, address)
	if err != nil {
		t.Fatal(err)
	}
	return Dicts(List(history, "entries"))
}

// removals are the addresses an accepted history names as removed, sorted.
func removals(entries []jsonval.Dict) string {
	var out []string
	for _, entry := range entries {
		if Str(entry, "change") == "removed" {
			out = append(out, Str(entry, "address"))
		}
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

// approveAs proposes a model as an agent and approves the draft as a person.
func approveAs(t *testing.T, ctx context.Context, id string, model jsonval.Dict, revision any, author, reviewer, reason string) {
	t.Helper()
	out, err := ProposeUnits(ctx, id, model, author, reason, revision, false)
	if err != nil {
		t.Fatal(err)
	}
	draft := out.Value("proposal").(jsonval.Dict)
	if _, err := Decide(ctx, draft.Value("id"), draft.Value("version"), "approve", reviewer, "", true); err != nil {
		t.Fatal(err)
	}
}

func TestTheHistoryAboveAnElementKeepsItsRemoval(t *testing.T) {
	ctx, id := systemProject(t)

	// A step leaves its function: the function, its thread and its service still show that.
	model, revision := currentModel(t, ctx, id)
	fn := byID(List(model, "functions"), "srv-http-wiki")
	steps := List(fn, "steps")
	step := Str(Dicts(steps)[2], "id")
	fn.Set("steps", append(append([]any{}, steps[:2]...), steps[3:]...))
	approveAs(t, ctx, id, model, revision, "agent-a", "Ola", "The step is gone from the code")
	for _, above := range []string{"f-srv-http-wiki", "t-srv-http", "u-srv"} {
		entries := historyOf(t, ctx, id, above)
		if removals(entries) != step {
			t.Fatalf("the history of %s names the removal of %s: %q", above, step, removals(entries))
		}
		for _, entry := range entries {
			if Str(entry, "change") == "removed" && (Str(entry, "author") != "agent-a" ||
				Str(entry, "reviewer") != "Ola" || entry.Value("revision") == nil) {
				t.Fatalf("who removed it, who approved it and at which revision: %v", JSON(entry))
			}
		}
	}
	if own := historyOf(t, ctx, id, step); len(own) != 2 || removals(own) != step {
		t.Fatalf("the history of the step itself: %v", JSON(own))
	}
	if other := historyOf(t, ctx, id, "f-srv-http-rules"); removals(other) != "" {
		t.Fatalf("another function took the removal: %q", removals(other))
	}

	// A whole function leaves its thread with its steps: the service names each of them.
	model, revision = currentModel(t, ctx, id)
	left := []any{}
	for _, f := range Dicts(List(model, "functions")) {
		if Str(f, "id") != "srv-http-wiki" {
			left = append(left, f)
		}
	}
	model.Set("functions", left)
	for _, s := range Dicts(List(model, "services")) {
		for _, p := range Dicts(List(s, "procs")) {
			for _, th := range Dicts(List(p, "threads")) {
				kept := []any{}
				for _, f := range StrList(th.Value("f")) {
					if f != "srv-http-wiki" {
						kept = append(kept, f)
					}
				}
				th.Set("f", kept)
			}
		}
	}
	approveAs(t, ctx, id, model, revision, "agent-b", "Ola", "The wiki page moved to the app")
	want := "f-srv-http-wiki,k-srv-http-wiki-1,k-srv-http-wiki-2," + step
	if got := removals(historyOf(t, ctx, id, "u-srv")); got != want {
		t.Fatalf("the service names the function and each of its steps: %q, want %q", got, want)
	}
	if got := removals(historyOf(t, ctx, id, "f-srv-http-wiki")); got != want {
		t.Fatalf("the function that is gone keeps its own history: %q, want %q", got, want)
	}
}

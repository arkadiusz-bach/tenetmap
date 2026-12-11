package store

import (
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// The refresh of a draft of the whole model keeps what someone changed since its base and names it as a conflict,
// instead of writing the draft's older copy over it; what nobody else touched is refreshed as before (TEN-103).
func TestTheRefreshOfAWholeModelDraftNamesWhatChangedSince(t *testing.T) {
	ctx, id := systemProject(t)
	model, revision := currentModel(t, ctx, id)
	services := Dicts(List(model, "services"))
	services[1].Set("tech", "Draft tech")
	services[2].Set("tech", "Only in the draft")
	answer, err := ProposeUnits(ctx, id, model, "agent-a", "Two techs", revision, false)
	if err != nil {
		t.Fatal(err)
	}
	draft := answer.Value("proposal").(jsonval.Dict)
	// the owner changes the first service's tech meanwhile
	other, revision := currentModel(t, ctx, id)
	Dicts(List(other, "services"))[1].Set("tech", "Owner's tech")
	if _, err := ProposeUnits(ctx, id, other, "Owner", "Owner's tech", revision, true); err != nil {
		t.Fatal(err)
	}
	if _, err := Decide(ctx, draft.Value("id"), draft.Value("version"), "approve", "Owner", "", true); err == nil {
		t.Fatal("a draft on an older revision was approved")
	}
	refreshed, err := Decide(ctx, draft.Value("id"), draft.Value("version"), "rebase", "Owner", "", false)
	if err != nil {
		t.Fatal(err)
	}
	conflicts := modelConflicts(refreshed)
	if len(conflicts) != 1 {
		t.Fatalf("the refresh names no conflict: %s", JSON(conflicts))
	}
	if _, err := Decide(ctx, refreshed.Value("id"), refreshed.Value("version"), "approve", "Owner", "", true); err != nil {
		t.Fatal(err)
	}
	now, _ := currentModel(t, ctx, id)
	text := JSON(now)
	if !strings.Contains(text, "Owner's tech") || strings.Contains(text, "Draft tech") || !strings.Contains(text, "Only in the draft") {
		t.Fatalf("the refresh overwrote the newer change or lost its own: %s", text)
	}
}

// A refresh of a draft of the whole model whose every change meets a newer change of the System has nothing left to
// propose: it is refused as a conflict that names the elements, never with the error about the count of operations, and
// the draft keeps its version (TEN-139).
func TestTheRefreshOfADraftWhoseOnlyChangeConflictsNamesTheElement(t *testing.T) {
	ctx, id := systemProject(t)
	model, revision := currentModel(t, ctx, id)
	Dicts(List(model, "services"))[1].Set("tech", "Draft tech")
	answer, err := ProposeUnits(ctx, id, model, "agent-a", "One tech", revision, false)
	if err != nil {
		t.Fatal(err)
	}
	draft := answer.Value("proposal").(jsonval.Dict)
	other, revision := currentModel(t, ctx, id)
	service := Dicts(List(other, "services"))[1]
	service.Set("tech", "Owner's tech")
	if _, err := ProposeUnits(ctx, id, other, "Owner", "Owner's tech", revision, true); err != nil {
		t.Fatal(err)
	}
	_, err = Decide(ctx, draft.Value("id"), draft.Value("version"), "rebase", "Owner", "", false)
	if err == nil {
		t.Fatal("a refresh that leaves the draft without changes was stored")
	}
	if !apperr.Is(err, apperr.Conflict) {
		t.Fatalf("the refresh is not refused as a conflict: %v", err)
	}
	if strings.Contains(err.Error(), "operations") || !strings.Contains(err.Error(), Str(service, "sh")) {
		t.Fatalf("the refusal does not name the element %q: %v", Str(service, "sh"), err)
	}
	stored, err := Proposal(ctx, draft.Value("id"), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if !jsonval.Equal(stored.Value("version"), draft.Value("version")) {
		t.Fatalf("the refused refresh stored a version: %s", JSON(stored.Value("version")))
	}
}

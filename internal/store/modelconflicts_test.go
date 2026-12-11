package store

import (
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// wantSentBack checks that a refresh met a newer change and sent the draft back to its author: no error, no new version,
// the status changes_requested and a feedback that names the element (z-jeden-szkic, TEN-139).
func wantSentBack(t *testing.T, got jsonval.Dict, err error, version any, name string) {
	t.Helper()
	if err != nil {
		t.Fatalf("the refresh of a draft with a conflict failed instead of sending it back: %v", err)
	}
	if !jsonval.Equal(got.Value("version"), version) {
		t.Fatalf("the refresh with a conflict stored version %s, expected it to stay %s", JSON(got.Value("version")), JSON(version))
	}
	if Str(got, "status") != "changes_requested" {
		t.Fatalf("the draft with a conflict did not go back to its author: status %q", Str(got, "status"))
	}
	if feedback := Str(got, "feedback"); !strings.Contains(feedback, name) {
		t.Fatalf("the feedback does not name %q: %q", name, feedback)
	}
}

// The refresh of a draft of the whole model with one change that meets a newer change of the System sends the whole
// draft back to its author and leaves out nothing in silence: the change without a conflict is not approved without
// the author either, and the newer change stays (TEN-103, TEN-139).
func TestTheRefreshOfAWholeModelDraftWithAnyConflictGoesBackToItsAuthor(t *testing.T) {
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
	wantSentBack(t, refreshed, err, draft.Value("version"), Str(services[1], "sh"))
	if feedback := Str(refreshed, "feedback"); strings.Contains(feedback, Str(services[2], "n")) {
		t.Fatalf("the feedback names an element without a conflict: %q", feedback)
	}
	if _, err := Decide(ctx, refreshed.Value("id"), refreshed.Value("version"), "approve", "Owner", "", true); err == nil {
		t.Fatal("a draft sent back to its author was approved")
	}
	now, _ := currentModel(t, ctx, id)
	text := JSON(now)
	if !strings.Contains(text, "Owner's tech") || strings.Contains(text, "Draft tech") || strings.Contains(text, "Only in the draft") {
		t.Fatalf("the refresh changed the System: %s", text)
	}
}

// A refresh of a draft of the whole model whose only change meets a newer change sends it back to its author too,
// never with the error about the count of operations (TEN-139).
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
	refreshed, err := Decide(ctx, draft.Value("id"), draft.Value("version"), "rebase", "Owner", "Thanks", false)
	wantSentBack(t, refreshed, err, draft.Value("version"), Str(service, "sh"))
	if feedback := Str(refreshed, "feedback"); !strings.HasPrefix(feedback, "Thanks") {
		t.Fatalf("the reviewer's own feedback is lost: %q", feedback)
	}
}

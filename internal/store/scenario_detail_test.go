package store

import (
	"reflect"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

func TestScenarioMessageDetailsPreviewChangesOnlyOneScenario(t *testing.T) {
	ctx, project := systemProject(t)
	before, revision := currentModel(t, ctx, project)
	details := values("k-hdr-start-1", []any{values(
		"id", "session-request", "from", "agent", "to", "hdr", "label", "SessionStart", "receiver", "f-hdr-start",
		"outcomes", []any{
			values("id", "response", "label", "Headers ready", "description", "Continue the session.", "next", "k-hdr-start-2",
				"cause", "k-hdr-start-1", "sources", []any{values("field", "rules", "step", "k-srv-http-rules-1")},
				"evidence", values("test", "TestHeaders", "result", "passed", "revision", "build-17")),
			values("id", "timeout", "label", "Timeout", "description", "Wait for another attempt."),
		},
	)})
	change := mustChange(t, ctx, project, "agent", revision, op("update", "w-sesja", "values", values("details", details)))
	proposal := change.Value("proposal").(py.Dict)
	if Str(proposal, "status") != "pending" || py.IntOr(proposal.Value("operations"), 0) != 1 {
		t.Fatalf("expected a pending single-element draft, got %s", JSON(proposal))
	}
	preview, err := UnitsDraft(ctx, project, proposal.Value("id"), proposal.Value("version"))
	if err != nil {
		t.Fatal(err)
	}
	expected := ojson.Clone(before).(py.Dict)
	byID(List(expected, "scenarios"), "sesja").Set("details", details)
	if !reflect.DeepEqual(plain(t, expected), plain(t, preview.Value("units"))) {
		t.Fatal("reading the draft did not preserve the model with the proposed message details")
	}
	if current, next := currentModel(t, ctx, project); !py.Equal(next, revision) || !py.Equal(before, current) {
		t.Fatal("reading the preview changed the approved model or its revision")
	}
}

func TestScenarioOutcomeMustResolveItsCauseAndEachSource(t *testing.T) {
	ctx, project := systemProject(t)
	model, revision := currentModel(t, ctx, project)
	details := func(key string, value any) py.Dict {
		return values("k-hdr-start-1", []any{values("id", "session", "from", "agent", "to", "hdr", "label", "SessionStart",
			"outcomes", []any{values("id", "ready", "label", "Ready", "description", "Start.", key, value)})})
	}
	for _, tc := range []struct {
		key   string
		value any
		path  string
	}{
		{"cause", "f-hdr-start", ".cause"},
		{"sources", []any{values("field", "rules", "step", "k-absent")}, ".sources[0].step"},
		{"sources", []any{values("field", " ", "step", "k-hdr-start-1")}, ".sources[0]"},
		{"evidence", values("test", "TestHeaders", "result", true), ".evidence.result"},
	} {
		w := byID(List(model, "scenarios"), "sesja")
		w.Set("details", details(tc.key, tc.value))
		if _, _, err := UnitsToElements(ctx, model); err == nil || !strings.Contains(err.Error(), tc.path) {
			t.Errorf("whole-model write with %s produced %v", tc.path, err)
		}
	}
	// This step belongs to another service and is not named by a scenario message.
	d := details("sources", []any{values("field", "format", "step", "k-web-open-4")})
	change := mustChange(t, ctx, project, "agent", revision, op("update", "w-sesja", "values", values("details", d)))
	mustApprove(t, ctx, change)
	_, revision = currentModel(t, ctx, project)
	if _, err := proposeChange(ctx, project, "agent", revision, op("remove", "k-web-open-4")); err == nil || !strings.Contains(err.Error(), "k-web-open-4") {
		t.Fatalf("removing a producer without updating the scenario: %v", err)
	}
	mustChange(t, ctx, project, "agent", revision, op("remove", "k-web-open-4"),
		op("update", "w-sesja", "values", values("details", details("cause", "k-hdr-start-1"))))
}

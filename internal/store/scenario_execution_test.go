package store

import (
	"context"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

func TestScenarioExecutionRequiresFunctionsOfOneThread(t *testing.T) {
	original := tenetmapUnits(t)
	for _, tt := range []struct {
		name      string
		execution any
		want      string
	}{
		{name: "optional field", execution: nil},
		{name: "single function", execution: []any{"srv-http-api"}},
		{name: "planned function in the same thread", execution: []any{"srv-http-wiki", "srv-http-claim"}},
		{name: "wrong shape", execution: "srv-http-api", want: "must be a non-empty list of function IDs"},
		{name: "empty execution", execution: []any{}, want: "must be a non-empty list of function IDs"},
		{name: "non-text function ID", execution: []any{"srv-http-api", 1}, want: "must be a non-empty list of function IDs"},
		{name: "unknown function", execution: []any{"absent"}, want: "names an unknown function: absent"},
		{name: "uses function IDs, not addresses", execution: []any{"f-srv-http-api"}, want: "names an unknown function: f-srv-http-api"},
		{name: "duplicate function", execution: []any{"srv-http-api", "srv-http-api"}, want: "occurs more than once"},
		{name: "different thread of the same service", execution: []any{"srv-http-api", "srv-main-start"}, want: "must belong to the same thread"},
		{name: "different service", execution: []any{"srv-http-api", "web-open"}, want: "must belong to the same thread"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			model := ojson.Clone(original).(py.Dict)
			byID(List(model, "scenarios"), "zadanie").Set("execution", tt.execution)
			_, _, err := UnitsToElements(context.Background(), model)
			if tt.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("want %q, got %v", tt.want, err)
			}
		})
	}
}

func TestScenarioExecutionUsesTheStoredThreadPlacement(t *testing.T) {
	model := tenetmapUnits(t)
	server := byID(List(model, "services"), "srv")
	process := byID(List(server, "procs"), "serve")
	thread := byID(List(process, "threads"), "asst")
	thread.Set("f", append(List(thread, "f"), "srv-http-api"))
	byID(List(model, "scenarios"), "zadanie").Set("execution", []any{"srv-http-api", "srv-http-claim"})
	if _, _, err := UnitsToElements(context.Background(), model); err == nil ||
		!strings.Contains(err.Error(), "must belong to the same thread") {
		t.Fatalf("the stored placements span two threads: %v", err)
	}
}

func TestScenarioExecutionSurvivesDraftReviewAndRemainsEditable(t *testing.T) {
	ctx, project := systemProject(t)
	before, revision := currentModel(t, ctx, project)
	const address = "w-zadanie"
	execution := []any{"srv-http-wiki", "srv-http-claim"}
	draft := mustChange(t, ctx, project, "agent-a", revision,
		op("update", address, "values", values("execution", execution)))
	proposal := draft.Value("proposal").(py.Dict)
	preview, err := UnitsDraft(ctx, project, proposal.Value("id"), proposal.Value("version"))
	if err != nil {
		t.Fatal(err)
	}
	want := ojson.Clone(before).(py.Dict)
	byID(List(want, "scenarios"), "zadanie").Set("execution", execution)
	if !py.Equal(want, preview.Value("units")) {
		t.Fatal("the draft did not preserve the model with the proposed execution")
	}
	now, nowRevision := currentModel(t, ctx, project)
	if !py.Equal(before, now) || !py.Equal(revision, nowRevision) {
		t.Fatal("the execution draft changed the approved model")
	}
	mustApprove(t, ctx, draft)
	unit, err := GetUnit(ctx, project, address, int64(0))
	if err != nil {
		t.Fatal(err)
	}
	fields := unit.Value("unit").(py.Dict).Value("fields").(py.Dict)
	if !py.Equal(fields.Value("execution"), execution) {
		t.Fatalf("get_unit changed the ordered execution: %s", JSON(fields.Value("execution")))
	}
	_, revision = currentModel(t, ctx, project)
	const removed = "f-srv-http-wiki"
	if _, err := proposeChange(ctx, project, "agent-a", revision, op("remove", removed)); err == nil ||
		!strings.Contains(err.Error(), "names an unknown function: srv-http-wiki") {
		t.Fatalf("removing a referenced function without updating the execution: %v", err)
	}
	clear := mustChange(t, ctx, project, "agent-a", revision,
		op("remove", removed),
		op("update", address, "values", values("execution", nil)))
	mustApprove(t, ctx, clear)
	after, _ := currentModel(t, ctx, project)
	if Has(byID(List(after, "scenarios"), "zadanie"), "execution") {
		t.Fatal("null did not remove the scenario execution")
	}
}

package store

import (
	"context"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

func exampleStepFlow() py.Dict {
	return values("entry", "read", "nodes", []any{
		values("id", "read", "kind", "action", "n", "Read the request", "next", []any{values("to", "allowed")}),
		values("id", "allowed", "kind", "decision", "n", "Is this account allowed?", "d", "Consult the access rules.",
			"next", []any{values("to", "continue", "label", "Yes"), values("to", "block", "label", "No")}),
		values("id", "continue", "kind", "end", "n", "Continue"),
		values("id", "block", "kind", "blocked", "n", "Request blocked"),
	})
}

func TestStepFlowValidation(t *testing.T) {
	ctx := context.Background()
	const step = "k-srv-http-claim-1"
	flow := exampleStepFlow()
	for _, tt := range []struct {
		name string
		edit func(py.Dict, []py.Dict)
		want string
	}{
		{name: "valid flow"},
		{name: "empty nodes", edit: func(f py.Dict, _ []py.Dict) { f.Set("nodes", []any{}) }, want: "non-empty list of nodes"},
		{name: "invalid entry", edit: func(f py.Dict, _ []py.Dict) { f.Set("entry", "absent") }, want: "starts at the unknown node absent"},
		{name: "duplicate id", edit: func(_ py.Dict, nodes []py.Dict) { nodes[1].Set("id", "read") }, want: "needs a unique ID"},
		{name: "invalid id", edit: func(_ py.Dict, nodes []py.Dict) { nodes[1].Set("id", "not an id") }, want: "needs a unique ID"},
		{name: "wrong description type", edit: func(_ py.Dict, nodes []py.Dict) { nodes[1].Set("d", true) }, want: "must be text"},
		{name: "wrong connection type", edit: func(_ py.Dict, nodes []py.Dict) { nodes[0].Set("next", []any{"allowed"}) }, want: "needs a unique target"},
		{name: "terminal has a connection", edit: func(_ py.Dict, nodes []py.Dict) { nodes[3].Set("next", []any{values("to", "continue")}) }, want: "matching its kind"},
		{name: "missing decision label", edit: func(_ py.Dict, nodes []py.Dict) {
			List(nodes[1], "next")[0].(py.Dict).Set("label", " ")
		}, want: "a label for a decision"},
		{name: "unknown target", edit: func(_ py.Dict, nodes []py.Dict) {
			List(nodes[0], "next")[0].(py.Dict).Set("to", "absent")
		}, want: "needs a unique target"},
		{name: "cycle", edit: func(_ py.Dict, nodes []py.Dict) {
			List(nodes[1], "next")[0].(py.Dict).Set("to", "read")
		}, want: "contains a loop"},
		{name: "unreachable entry", edit: func(f py.Dict, _ []py.Dict) { f.Set("entry", "allowed") }, want: "is unreachable from its entry"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			diagram := ojson.Clone(flow).(py.Dict)
			if tt.edit != nil {
				tt.edit(diagram, Dicts(List(diagram, "nodes")))
			}
			err := checkStepFlow(ctx, step, diagram)
			if tt.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), step) {
				t.Fatalf("want %q identifying %s, got %v", tt.want, step, err)
			}
		})
	}
}

func TestStepFlowSurvivesDraftReviewAndRemainsEditable(t *testing.T) {
	ctx, project := systemProject(t)
	before, revision := currentModel(t, ctx, project)
	const fn = "srv-http-claim"
	const step = "k-srv-http-claim-1"
	flow := exampleStepFlow()
	if _, err := proposeChange(ctx, project, "agent-a", revision,
		op("update", step, "values", values("flow", "not a diagram"))); err == nil || !strings.Contains(err.Error(), "needs an entry node") {
		t.Fatalf("proposing an invalid step flow: %v", err)
	}
	draft := mustChange(t, ctx, project, "agent-a", revision,
		op("update", step, "values", values("flow", flow)))
	proposal := draft.Value("proposal").(py.Dict)
	preview, err := UnitsDraft(ctx, project, proposal.Value("id"), proposal.Value("version"))
	if err != nil {
		t.Fatal(err)
	}
	want := ojson.Clone(before).(py.Dict)
	stepOf(t, want, fn, step).Set("flow", flow)
	if !py.Equal(want, preview.Value("units")) {
		t.Fatal("draft did not preserve the model with the proposed step flow")
	}
	now, nowRevision := currentModel(t, ctx, project)
	if !py.Equal(before, now) || !py.Equal(revision, nowRevision) {
		t.Fatal("the step flow draft changed the approved model")
	}
	mustApprove(t, ctx, draft)
	unit, err := GetUnit(ctx, project, step, int64(0))
	if err != nil {
		t.Fatal(err)
	}
	fields := unit.Value("unit").(py.Dict).Value("fields").(py.Dict)
	if !py.Equal(fields.Value("flow"), flow) {
		t.Fatalf("get_unit changed the step flow: %s", JSON(fields.Value("flow")))
	}
	_, revision = currentModel(t, ctx, project)
	clear := mustChange(t, ctx, project, "agent-a", revision,
		op("update", step, "values", values("flow", nil)))
	mustApprove(t, ctx, clear)
	after, _ := currentModel(t, ctx, project)
	if Has(stepOf(t, after, fn, step), "flow") {
		t.Fatal("null did not remove the step flow")
	}
}

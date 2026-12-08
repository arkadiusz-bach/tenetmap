package store

import (
	"context"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

func TestExecutionFlowValidatesConnectionsAndMeetingMode(t *testing.T) {
	const from = "k-srv-http-claim-1"
	const to = "k-srv-http-claim-2"
	original := tenetmapUnits(t)
	for _, tt := range []struct {
		name string
		next any
		mode any
		want string
	}{
		{name: "implicit progression", next: nil},
		{name: "terminal step", next: []any{}},
		{name: "connections to legacy addresses", next: []any{values("to", to, "label", "Continue"), values("to", from)}, mode: "spawn"},
		{name: "wrong list shape", next: "next", want: "must be a list of connections"},
		{name: "wrong connection shape", next: []any{to}, want: "needs to with a step address"},
		{name: "canonical address required", next: []any{values("to", "unit:"+to)}, want: "needs to with a step address"},
		{name: "dangling address", next: []any{values("to", "k-absent")}, want: "k-absent must point to a step of the same function"},
		{name: "different function", next: []any{values("to", "k-web-open-1")}, want: "k-web-open-1 must point to a step of the same function"},
		{name: "duplicate target", next: []any{values("to", to), values("to", to, "label", "Retry")}, want: "connects more than once"},
		{name: "non-text label", next: []any{values("to", to, "label", true)}, want: "must be text"},
		{name: "unknown meeting mode", mode: "channel", want: "must be spawn when set"},
		{name: "wrong meeting mode shape", mode: []any{"spawn"}, want: "must be spawn when set"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			model := ojson.Clone(original).(py.Dict)
			fn := byID(List(model, "functions"), "srv-http-claim")
			Dicts(List(fn, "steps"))[0].Set("next", tt.next)
			byID(List(model, "sync"), "s1").Set("mode", tt.mode)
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

func TestExecutionFlowDraftPreservesAndRemovesConnections(t *testing.T) {
	ctx, project := systemProject(t)
	_, revision := currentModel(t, ctx, project)
	const fn = "srv-http-claim"
	const from = "k-srv-http-claim-1"
	const terminal = "k-srv-http-claim-rejected"
	next := []any{values("to", "k-srv-http-claim-2", "label", "Allowed"), values("to", terminal, "label", "Rejected")}
	draft := mustChange(t, ctx, project, "agent-a", revision,
		op("update", from, "values", values("next", next)),
		op("add", terminal, "parent", "f-"+fn, "values", values("n", "Return the rejection", "next", []any{})),
		op("update", "s-s1", "values", values("mode", "spawn")))
	proposal := draft.Value("proposal").(py.Dict)
	preview, err := UnitsDraft(ctx, project, proposal.Value("id"), proposal.Value("version"))
	if err != nil {
		t.Fatal(err)
	}
	check := func(model py.Dict) {
		t.Helper()
		if got := stepOf(t, model, fn, from).Value("next"); !py.Equal(got, next) {
			t.Fatalf("connections changed: %s", JSON(got))
		}
		if connections, ok := stepOf(t, model, fn, terminal).Value("next").([]any); !ok || len(connections) != 0 {
			t.Fatal("terminal step lost its empty list")
		}
		meeting := byID(List(model, "sync"), "s1")
		if Str(meeting, "mode") != "spawn" || strings.Join(StrList(meeting.Value("a")), "/") != "main/srv-main-start" ||
			strings.Join(StrList(meeting.Value("b")), "/") != "gh/srv-gh-sync" {
			t.Fatalf("directional meeting changed: %s", JSON(meeting))
		}
	}
	check(preview.Value("units").(py.Dict))
	before, _ := currentModel(t, ctx, project)
	if Has(stepOf(t, before, fn, from), "next") || Has(byID(List(before, "sync"), "s1"), "mode") {
		t.Fatal("creating the draft changed the approved model")
	}
	mustApprove(t, ctx, draft)
	approved, revision := currentModel(t, ctx, project)
	check(approved)
	for _, read := range []struct {
		address string
		field   string
		want    any
	}{{from, "next", next}, {"s-s1", "mode", "spawn"}} {
		unit, err := GetUnit(ctx, project, read.address, int64(0))
		if err != nil {
			t.Fatal(err)
		}
		fields := unit.Value("unit").(py.Dict).Value("fields").(py.Dict)
		if got := fields.Value(read.field); !py.Equal(got, read.want) {
			t.Fatalf("get_unit %s lost %s: %s", read.address, read.field, JSON(got))
		}
	}
	if _, err := proposeChange(ctx, project, "agent-a", revision, op("remove", terminal)); err == nil || !strings.Contains(err.Error(), terminal) {
		t.Fatalf("removing a referenced step without its connection: %v", err)
	}
	clear := mustChange(t, ctx, project, "agent-a", revision,
		op("remove", terminal),
		op("update", from, "values", values("next", nil)),
		op("update", "s-s1", "values", values("mode", nil)))
	mustApprove(t, ctx, clear)
	after, _ := currentModel(t, ctx, project)
	if Has(stepOf(t, after, fn, from), "next") || Has(byID(List(after, "sync"), "s1"), "mode") {
		t.Fatal("null did not remove the branch and the typed meeting")
	}
}

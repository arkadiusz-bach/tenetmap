package store

import (
	"os"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// A renamed call in the same lane is one changed node, a new action is added, a node only moved to another line is
// unchanged, and a node of another kind that went is removed (TEN-72).
func TestLogicCounts(t *testing.T) {
	node := func(kind, lane, label string, line int) jsonval.Dict {
		return jsonval.NewDict("t", kind, "in", lane, "l", label, "line", line)
	}
	before := jsonval.NewDict("nodes", []any{node("call", "svc", "Rozpocznij płatność", 10), node("act", "svc", "Zapisz", 12),
		node("if", "svc", "Czy jest?", 14)})
	after := jsonval.NewDict("nodes", []any{node("call", "svc", "Rozpocznij płatność odroczoną", 10), node("act", "svc", "Zapisz", 20),
		node("act", "svc", "Zapisz w logu", 21)})
	a, c, r := LogicCounts(before, after)
	if a != 1 || c != 1 || r != 1 {
		t.Fatalf("added %d changed %d removed %d", a, c, r)
	}
	if a, c, r := LogicCounts(nil, after); a != 3 || c != 0 || r != 0 {
		t.Fatalf("from nothing: %d %d %d", a, c, r)
	}
}

// The counts of the server are those the view Logic shows (src/logicDiff.mjs): the same cases, the demo shop's tasks
// against main and random trees with branches, are counted by both (tests/logicDiff.test.mjs reads them too).
func TestLogicDiffAsTheView(t *testing.T) {
	raw, err := os.ReadFile("testdata/logic-diff.json")
	if err != nil {
		t.Fatal(err)
	}
	all, err := ojson.LoadsPy(raw)
	if err != nil {
		t.Fatal(err)
	}
	cases := Dicts(asList(all))
	if len(cases) < 10 {
		t.Fatalf("cases: %d", len(cases))
	}
	for _, c := range cases {
		want, _ := c.Value("counts").(jsonval.Dict)
		got := LogicDiff(c.Value("before"), c.Value("after"))
		if got.Added != jsonval.IntOr(want.Value("added"), -1) || got.Removed != jsonval.IntOr(want.Value("removed"), -1) ||
			got.Changed != jsonval.IntOr(want.Value("changed"), -1) || got.Moved != jsonval.IntOr(want.Value("moved"), -1) {
			t.Errorf("%s: got %+v, the view counts %s", c.Value("name"), got, JSON(want))
		}
	}
}

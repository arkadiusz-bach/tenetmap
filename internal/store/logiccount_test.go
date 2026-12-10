package store

import (
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// A renamed call in the same lane is one changed node, a new action is added, a node only moved to another line is
// unchanged, and a node of another kind that went is removed (TEN-72).
func TestLogicCounts(t *testing.T) {
	node := func(kind, lane, label string, line int) py.Dict {
		return py.NewDict("t", kind, "in", lane, "l", label, "line", line)
	}
	before := py.NewDict("nodes", []any{node("call", "svc", "Rozpocznij płatność", 10), node("act", "svc", "Zapisz", 12),
		node("if", "svc", "Czy jest?", 14)})
	after := py.NewDict("nodes", []any{node("call", "svc", "Rozpocznij płatność odroczoną", 10), node("act", "svc", "Zapisz", 20),
		node("act", "svc", "Zapisz w logu", 21)})
	a, c, r := LogicCounts(before, after)
	if a != 1 || c != 1 || r != 1 {
		t.Fatalf("added %d changed %d removed %d", a, c, r)
	}
	if a, c, r := LogicCounts(nil, after); a != 3 || c != 0 || r != 0 {
		t.Fatalf("from nothing: %d %d %d", a, c, r)
	}
}

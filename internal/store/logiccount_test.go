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

// The merge of the logic of tasks (logicAlign in logicmerge.go) pairs the nodes of two lists as LogicDiff does: the
// cases of testdata/logic-diff.json counted with the pairs of logicAlign in every list give the counts of LogicDiff,
// the pairs keep the order of both lists, and every new node stands after exactly one place.
func TestLogicAlignPairsAsLogicDiff(t *testing.T) {
	raw, err := os.ReadFile("testdata/logic-diff.json")
	if err != nil {
		t.Fatal(err)
	}
	all, err := ojson.LoadsPy(raw)
	if err != nil {
		t.Fatal(err)
	}
	var list func(c *LogicDiffCounts, before, after any)
	node := func(c *LogicDiffCounts, a, b jsonval.Dict) {
		changed := ownChanged(a, b)
		_, aDo := a.Value("do").([]any)
		_, bDo := b.Value("do").([]any)
		if aDo || bDo {
			list(c, a.Value("do"), b.Value("do"))
		}
		_, aBr := a.Value("br").([]any)
		_, bBr := b.Value("br").([]any)
		if aBr || bBr {
			// branches by their guard, else by their place, as LogicDiff matches them
			ba, bb := Dicts(asList(a.Value("br"))), Dicts(asList(b.Value("br")))
			ka, kb := make([]string, len(ba)), make([]string, len(bb))
			for k, x := range ba {
				ka[k] = Str(x, "g")
			}
			for k, x := range bb {
				kb[k] = Str(x, "g")
			}
			i, j := 0, 0
			flush := func(ui, uj int) {
				for ; i < ui && j < uj; i, j = i+1, j+1 {
					changed = true
					list(c, ba[i].Value("do"), bb[j].Value("do"))
				}
				for ; i < ui; i++ {
					changed = true
					list(c, ba[i].Value("do"), nil)
				}
				for ; j < uj; j++ {
					changed = true
					list(c, nil, bb[j].Value("do"))
				}
			}
			for _, p := range lcsPairs(ka, kb) {
				flush(p[0], p[1])
				if !sameJSON(ba[p[0]].Value("v"), bb[p[1]].Value("v")) {
					changed = true
				}
				list(c, ba[p[0]].Value("do"), bb[p[1]].Value("do"))
				i, j = p[0]+1, p[1]+1
			}
			flush(len(ba), len(bb))
		}
		switch {
		case changed:
			c.Changed++
		case !sameJSON(a.Value("line"), b.Value("line")) || !sameJSON(a.Value("file"), b.Value("file")):
			c.Moved++
		}
	}
	list = func(c *LogicDiffCounts, before, after any) {
		a, b := validNodes(before), validNodes(after)
		pair, places := logicAlign(a, b)
		paired := make([]bool, len(b))
		last := -1
		for o, k := range pair {
			if k < 0 {
				c.mark(a[o], false)
				continue
			}
			if k <= last {
				t.Errorf("pairs out of order: %v", pair)
			}
			last = k
			paired[k] = true
			node(c, a[o], b[k])
		}
		placed := 0
		for _, ks := range places {
			placed += len(ks)
		}
		for k, n := range b {
			if !paired[k] {
				c.mark(n, true)
				placed--
			}
		}
		if placed != 0 {
			t.Errorf("the new nodes and their places differ by %d", placed)
		}
	}
	nodes := func(v any) any {
		if d, _ := v.(jsonval.Dict); d != nil {
			return d.Value("nodes")
		}
		return nil
	}
	for _, c := range Dicts(asList(all)) {
		var got LogicDiffCounts
		list(&got, nodes(c.Value("before")), nodes(c.Value("after")))
		if want := LogicDiff(c.Value("before"), c.Value("after")); got != want {
			t.Errorf("%s: with logicAlign %+v, LogicDiff %+v", c.Value("name"), got, want)
		}
	}
}

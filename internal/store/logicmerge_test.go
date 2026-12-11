package store

import (
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

func logicOf(t *testing.T, text string) jsonval.Dict {
	t.Helper()
	d, err := LoadDict(text)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

const mergeBase = `{"lanes":[{"id":"A","el":"a"}],"nodes":[
 {"t":"act","in":"A","l":"Wczytaj koszyk","line":10,"s":[1]},
 {"t":"act","in":"A","l":"Policz sumę","line":12,"s":[2]},
 {"t":"if","in":"A","c":"pusty?","line":14,"s":[3],"br":[{"g":"tak","do":[{"t":"end","in":"A","l":"400","k":"err","line":15}]},{"g":"nie","do":[]}]},
 {"t":"act","in":"A","l":"Zapisz","line":20,"s":[4]}]}`

func TestTouchesIgnoreLines(t *testing.T) {
	base := logicOf(t, mergeBase)
	moved := logicOf(t, `{"lanes":[{"id":"A","el":"a"}],"nodes":[
 {"t":"act","in":"A","l":"Wczytaj koszyk","line":30,"s":[1]},
 {"t":"act","in":"A","l":"Policz sumę","line":32,"s":[2]},
 {"t":"if","in":"A","c":"pusty?","line":34,"s":[3],"br":[{"g":"tak","do":[{"t":"end","in":"A","l":"400","k":"err","line":35}]},{"g":"nie","do":[]}]},
 {"t":"act","in":"A","l":"Zapisz","line":40,"s":[4]}]}`)
	if got := LogicTouches(base, moved); len(got) != 0 {
		t.Fatalf("a logic only on other lines touches nothing, got %v", got)
	}
}

func TestDifferentPlacesMergeAndTheSamePlaceConflicts(t *testing.T) {
	base := logicOf(t, mergeBase)
	// ours adds a discount after "Policz sumę"; theirs (main) changes "Zapisz" and moves every line
	ours := logicOf(t, `{"lanes":[{"id":"A","el":"a"}],"nodes":[
 {"t":"act","in":"A","l":"Wczytaj koszyk","line":10,"s":[1]},
 {"t":"act","in":"A","l":"Policz sumę","line":12,"s":[2]},
 {"t":"act","in":"A","l":"Policz rabat","line":13,"s":[2]},
 {"t":"if","in":"A","c":"pusty?","line":14,"s":[3],"br":[{"g":"tak","do":[{"t":"end","in":"A","l":"400","k":"err","line":15}]},{"g":"nie","do":[]}]},
 {"t":"act","in":"A","l":"Zapisz","line":20,"s":[4]}]}`)
	theirs := logicOf(t, `{"lanes":[{"id":"A","el":"a"}],"nodes":[
 {"t":"act","in":"A","l":"Wczytaj koszyk","line":11,"s":[1]},
 {"t":"act","in":"A","l":"Policz sumę","line":13,"s":[2]},
 {"t":"if","in":"A","c":"pusty?","line":15,"s":[3],"br":[{"g":"tak","do":[{"t":"end","in":"A","l":"400","k":"err","line":16}]},{"g":"nie","do":[]}]},
 {"t":"act","in":"A","l":"Zapisz w bazie","line":21,"s":[4]}]}`)
	merged, conflicts := MergeLogic(base, ours, theirs)
	if len(conflicts) != 0 {
		t.Fatalf("different places should merge, got conflicts %v", conflicts)
	}
	nodes := Dicts(List(merged.(jsonval.Dict), "nodes"))
	var labels []string
	for _, n := range nodes {
		labels = append(labels, Str(n, "l"))
	}
	want := []string{"Wczytaj koszyk", "Policz sumę", "Policz rabat", "", "Zapisz w bazie"}
	if JSON(labels) != JSON(want) {
		t.Fatalf("merged %v, want %v", labels, want)
	}
	if jsonval.IntOr(nodes[0].Value("line"), 0) != 11 {
		t.Fatalf("an unchanged node takes the line of main, got %v", nodes[0].Value("line"))
	}

	// theirs also adds a node after "Policz sumę": both put a node after the same one
	theirs2 := logicOf(t, `{"lanes":[{"id":"A","el":"a"}],"nodes":[
 {"t":"act","in":"A","l":"Wczytaj koszyk","line":10,"s":[1]},
 {"t":"act","in":"A","l":"Policz sumę","line":12,"s":[2]},
 {"t":"act","in":"A","l":"Sprawdź limit","line":13,"s":[2]},
 {"t":"if","in":"A","c":"pusty?","line":14,"s":[3],"br":[{"g":"tak","do":[{"t":"end","in":"A","l":"400","k":"err","line":15}]},{"g":"nie","do":[]}]},
 {"t":"act","in":"A","l":"Zapisz","line":20,"s":[4]}]}`)
	if _, conflicts := MergeLogic(base, ours, theirs2); len(conflicts) != 1 || conflicts[0].What != "added" {
		t.Fatalf("two nodes after the same node conflict, got %v", conflicts)
	}

	// theirs removes the branch's end that ours changes
	ours3 := logicOf(t, `{"lanes":[{"id":"A","el":"a"}],"nodes":[
 {"t":"act","in":"A","l":"Wczytaj koszyk","line":10,"s":[1]},
 {"t":"act","in":"A","l":"Policz sumę","line":12,"s":[2]},
 {"t":"if","in":"A","c":"pusty?","line":14,"s":[3],"br":[{"g":"tak","do":[{"t":"end","in":"A","l":"422","k":"err","line":15}]},{"g":"nie","do":[]}]},
 {"t":"act","in":"A","l":"Zapisz","line":20,"s":[4]}]}`)
	theirs3 := logicOf(t, `{"lanes":[{"id":"A","el":"a"}],"nodes":[
 {"t":"act","in":"A","l":"Wczytaj koszyk","line":10,"s":[1]},
 {"t":"act","in":"A","l":"Policz sumę","line":12,"s":[2]},
 {"t":"act","in":"A","l":"Zapisz","line":20,"s":[4]}]}`)
	_, conflicts = MergeLogic(base, ours3, theirs3)
	if len(conflicts) == 0 {
		t.Fatal("a node one side changes and the other removes conflicts")
	}
	found := false
	for _, c := range conflicts {
		if c.Label == "400" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the conflict names the node, got %v", conflicts)
	}

	// the same change on both sides is no conflict
	if _, conflicts := MergeLogic(base, ours, ours); len(conflicts) != 0 {
		t.Fatalf("the same change twice is no conflict, got %v", conflicts)
	}
}

// Both sides making the same change at a place agree there, with the lines of theirs: a branch merged into a main
// that got another change too holds nothing the branch does not.
func TestTheSameChangeOnBothSidesAgrees(t *testing.T) {
	base := logicOf(t, `{"nodes":[{"t":"act","in":"A","l":"A","line":1},{"t":"tx","in":"A","l":"T","line":2,"do":[{"t":"act","in":"A","l":"X","line":3}]},{"t":"call","in":"A","l":"Pay","line":5}]}`)
	ours := logicOf(t, `{"nodes":[{"t":"act","in":"A","l":"A","line":1},{"t":"tx","in":"A","l":"T","line":2,"do":[{"t":"act","in":"A","l":"X","line":3}]},{"t":"act","in":"A","l":"Log","line":5},{"t":"call","in":"A","l":"Pay later","line":7}]}`)
	theirs := logicOf(t, `{"nodes":[{"t":"act","in":"A","l":"A","line":1},{"t":"act","in":"A","l":"Addr","line":2},{"t":"tx","in":"A","l":"T","line":4,"do":[{"t":"act","in":"A","l":"X","line":5}]},{"t":"act","in":"A","l":"Log","line":7},{"t":"call","in":"A","l":"Pay later","line":9}]}`)
	got, conflicts := MergeLogic(base, ours, theirs)
	if len(conflicts) != 0 || !SameLogic(got, theirs) {
		t.Fatalf("the same change on both sides: conflicts %v, merged %s", conflicts, JSON(got))
	}
	// a different change at the same place still conflicts
	other := logicOf(t, `{"nodes":[{"t":"act","in":"A","l":"A","line":1},{"t":"tx","in":"A","l":"T","line":2,"do":[{"t":"act","in":"A","l":"X","line":3}]},{"t":"act","in":"A","l":"Audit","line":5},{"t":"call","in":"A","l":"Pay later","line":7}]}`)
	if _, conflicts := MergeLogic(base, other, theirs); len(conflicts) != 1 || conflicts[0].What != "added" {
		t.Fatalf("a different addition at the same place does not conflict alone: %v", conflicts)
	}
}

// A node one side removes or gives other branches, while the other side adds inside it, conflicts: neither change is
// lost without a word (TEN-103 review).
func TestAChangeInsideARemovedNodeConflicts(t *testing.T) {
	base := logicOf(t, `{"nodes":[{"t":"act","in":"A","l":"A"},{"t":"if","in":"A","c":"pusty?","br":[{"g":"tak","do":[{"t":"end","in":"A","l":"400"}]},{"g":"nie","do":[]}]},{"t":"act","in":"A","l":"Z"}]}`)
	removed := logicOf(t, `{"nodes":[{"t":"act","in":"A","l":"A"},{"t":"act","in":"A","l":"Z"}]}`)
	inside := logicOf(t, `{"nodes":[{"t":"act","in":"A","l":"A"},{"t":"if","in":"A","c":"pusty?","br":[{"g":"tak","do":[{"t":"end","in":"A","l":"400"}]},{"g":"nie","do":[{"t":"act","in":"A","l":"Loguj"}]}]},{"t":"act","in":"A","l":"Z"}]}`)
	third := logicOf(t, `{"nodes":[{"t":"act","in":"A","l":"A"},{"t":"if","in":"A","c":"pusty?","br":[{"g":"tak","do":[{"t":"end","in":"A","l":"400"}]},{"g":"nie","do":[]},{"g":"może","do":[]}]},{"t":"act","in":"A","l":"Z"}]}`)
	if _, c := MergeLogic(base, removed, inside); len(c) == 0 {
		t.Fatal("main's addition inside a node the plan removes is lost without a conflict")
	}
	if _, c := MergeLogic(base, inside, removed); len(c) == 0 {
		t.Fatal("the plan's addition inside a node main removes is lost without a conflict")
	}
	if _, c := MergeLogic(base, third, inside); len(c) == 0 {
		t.Fatal("main's addition inside a node the plan gives a new branch is lost without a conflict")
	}
	if len(LogicOverlap(LogicTouches(base, removed), LogicTouches(base, inside))) == 0 {
		t.Fatal("two tasks, one removing a step and one adding into it, do not meet")
	}
}

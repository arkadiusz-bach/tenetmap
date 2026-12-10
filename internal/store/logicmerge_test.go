package store

import (
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

func logicOf(t *testing.T, text string) py.Dict {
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
	nodes := Dicts(List(merged.(py.Dict), "nodes"))
	var labels []string
	for _, n := range nodes {
		labels = append(labels, Str(n, "l"))
	}
	want := []string{"Wczytaj koszyk", "Policz sumę", "Policz rabat", "", "Zapisz w bazie"}
	if JSON(labels) != JSON(want) {
		t.Fatalf("merged %v, want %v", labels, want)
	}
	if py.IntOr(nodes[0].Value("line"), 0) != 11 {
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

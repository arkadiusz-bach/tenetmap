package store

import (
	"os"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// The table of the two states is one file for the server and for the views: tests/systemStates.test.mjs reads the
// same rows for src/system.mjs.
func TestTheTwoStatesFollowTheTable(t *testing.T) {
	raw, err := os.ReadFile("testdata/unit-states.json")
	if err != nil {
		t.Fatal(err)
	}
	table, err := ojson.LoadsPy(raw)
	if err != nil {
		t.Fatal(err)
	}
	rows := Dicts(table.([]any))
	if len(rows) < 30 {
		t.Fatalf("the table has %d rows", len(rows))
	}
	text := func(v any) string {
		s, _ := v.(string)
		return s
	}
	for _, row := range rows {
		item, _ := row.Value("item").(jsonval.Dict)
		life, verification := LifeAndVerification(Str(row, "kind"), item, text(row.Value("above")))
		if life != text(row.Value("life")) || verification != text(row.Value("verification")) {
			t.Errorf("%s: %s %s under %q is %q, %q; the table says %v, %v", Str(row, "why"), Str(row, "kind"), JSON(item),
				text(row.Value("above")), life, verification, JSON(row.Value("life")), JSON(row.Value("verification")))
		}
	}
}

// The states of an element depend on the elements above it. The server and the views walk their own trees, so both
// index one small model (tests/systemStates.test.mjs reads the same file) and have to give the same two states for
// every element: a retired service takes what stands below it, a life state of its own wins, and an exchange, a
// meeting point and a scenario stand under no service.
func TestTheStatesOfElementsInATreeFollowTheSharedModel(t *testing.T) {
	raw, err := os.ReadFile("testdata/unit-states-tree.json")
	if err != nil {
		t.Fatal(err)
	}
	file, err := ojson.LoadsPy(raw)
	if err != nil {
		t.Fatal(err)
	}
	tree := indexUnits(file.(jsonval.Dict).Value("model").(jsonval.Dict))
	want := file.(jsonval.Dict).Value("states").(jsonval.Dict)
	text := func(v any) string {
		s, _ := v.(string)
		return s
	}
	seen := 0
	for _, address := range tree.order {
		ref := tree.refs[address]
		life, verification := tree.states(ref)
		pair, listed := want.Value(address).([]any)
		if !listed {
			if life != "" || verification != "" { // the root and the processes have no states
				t.Errorf("%s is %q, %q, and the shared model does not list it", address, life, verification)
			}
			continue
		}
		seen++
		if life != text(pair[0]) || verification != text(pair[1]) {
			t.Errorf("%s is %q, %q; the shared model says %s", address, life, verification, JSON(pair))
		}
	}
	if seen != want.Len() || seen < 25 {
		t.Fatalf("%d of the %d listed elements are in the tree", seen, want.Len())
	}
}

// In the model of Tenetmap the two functions that are not in the code are planned with all their steps, so the list
// of what waits for a check with the code leaves them out; a life state outside the list is refused with the element.
func TestPlannedElementsAreNotLeftToVerify(t *testing.T) {
	ctx, id := systemProject(t)
	planned, err := ListUnits(ctx, id, UnitQuery{Life: "planned", Limit: int64(UnitsListMax)})
	if err != nil {
		t.Fatal(err)
	}
	got := addresses(List(planned, "units"))
	for _, address := range []string{"f-cli-scan", "k-cli-scan-1", "k-cli-scan-4", "f-srv-http-wiki", "k-srv-http-wiki-3"} {
		if !strings.Contains(","+got+",", ","+address+",") {
			t.Fatalf("%s is not planned: %v", address, got)
		}
	}
	for _, row := range Dicts(List(planned, "units")) {
		if row.Value("verification") != nil {
			t.Fatalf("a planned element with a verification state: %v", JSON(row))
		}
	}
	for _, state := range UnitVerifications {
		rows, err := ListUnits(ctx, id, UnitQuery{Verification: state, Under: "f-cli-scan"})
		if err != nil || len(List(rows, "units")) != 0 {
			t.Fatalf("under a planned function %v elements are %s: %v", len(List(rows, "units")), state, err)
		}
	}
	// One element reads the same way: the step shares the state of its function and names nothing to check.
	step, err := GetUnit(ctx, id, "k-cli-scan-2", nil)
	if err != nil {
		t.Fatal(err)
	}
	if unit := step.Value("unit").(jsonval.Dict); unit.Value("life") != "planned" || unit.Value("verification") != nil {
		t.Fatalf("a step of a planned function: %v", JSON(unit))
	}
	// A function that starts to be built: its own life state, and now there is something to check.
	_, revision := currentModel(t, ctx, id)
	mustApprove(t, ctx, mustChange(t, ctx, id, "agent-a", revision, op("update", "f-cli-scan", "values", values("life", "building"))))
	function, err := GetUnit(ctx, id, "f-cli-scan", nil)
	if err != nil {
		t.Fatal(err)
	}
	unit := function.Value("unit").(jsonval.Dict)
	if unit.Value("life") != "building" || unit.Value("verification") != "not_in_code" {
		t.Fatalf("a function being built that is not in the code: %v %v", unit.Value("life"), unit.Value("verification"))
	}
	if first := Dicts(List(unit, "children"))[0]; first.Value("life") != "live" || first.Value("verification") != "unanchored" {
		t.Fatalf("a step of a function being built: %v", JSON(first))
	}
	_, revision = currentModel(t, ctx, id)
	_, err = proposeChange(ctx, id, "agent-a", revision, op("update", "f-cli-scan", "values", values("life", "abandoned")))
	if !apperr.Is(err, apperr.Invalid) || !strings.Contains(err.Error(), "f-cli-scan") || !strings.Contains(err.Error(), "retired") {
		t.Fatalf("a life state outside the list: %v", err)
	}
}

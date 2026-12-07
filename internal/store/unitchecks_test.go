package store

import (
	"sort"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

func stepNames(t *testing.T, model py.Dict, fn string) []string {
	t.Helper()
	var names []string
	for _, step := range Dicts(List(byID(List(model, "functions"), fn), "steps")) {
		names = append(names, Str(step, "id")+"="+Str(step, "n"))
	}
	return names
}

func TestANewStepNeverTakesTheAddressOfAnotherStep(t *testing.T) {
	ctx, id := systemProject(t)
	if _, err := CreateTask(ctx, id, "t-step2", "Pinned to step 2", "agent-a",
		NewTask{Anchors: []any{"unit:k-srv-http-claim-2"}, Description: "Goal.", Criteria: "A test."}); err != nil {
		t.Fatal(err)
	}
	// The model as it first came, without the ids of its steps, names the same steps: nothing to propose.
	_, revision := currentModel(t, ctx, id)
	again, err := ProposeUnits(ctx, id, tenetmapUnits(t), "Ola", "The same model", revision, true)
	if err != nil || again.Value("proposal") != nil {
		t.Fatalf("the first model sent again: %v %v", err, again)
	}
	model, revision := currentModel(t, ctx, id)
	before := stepNames(t, model, "srv-http-claim")
	insert := func(m py.Dict, at int, step py.Dict) {
		fn := byID(List(m, "functions"), "srv-http-claim")
		steps := List(fn, "steps")
		list := append(append(append([]any{}, steps[:at]...), step), steps[at:]...)
		fn.Set("steps", list)
	}
	lane := Dicts(List(byID(List(model, "functions"), "srv-http-claim"), "steps"))[0].Value("lane")

	// A new step without an id between steps that have theirs would take the address of step 2.
	inserted := ojson.Clone(model).(py.Dict)
	insert(inserted, 1, py.NewDict("n", "A new step", "lane", lane, "v", "plan"))
	_, err = ProposeUnits(ctx, id, inserted, "Ola", "A new step", revision, true)
	if err == nil || !strings.Contains(err.Error(), "k-srv-http-claim-2") || !strings.Contains(err.Error(), "k-srv-http-claim-5") {
		t.Fatalf("a new step took the address of another: %v", err)
	}
	// With its own id it goes in, and step 2 keeps its address, its name and its task.
	insert(model, 1, py.NewDict("id", "k-srv-http-claim-check", "n", "A new step", "lane", lane, "v", "plan"))
	if _, err := ProposeUnits(ctx, id, model, "Ola", "A new step", revision, true); err != nil {
		t.Fatal(err)
	}
	after, revision := currentModel(t, ctx, id)
	got := stepNames(t, after, "srv-http-claim")
	if len(got) != 5 || got[1] != "k-srv-http-claim-check=A new step" || got[2] != before[1] {
		t.Fatalf("steps after the insert: %v (before %v)", got, before)
	}
	if anchors := StrList(readTask(t, ctx, id, "t-step2").Value("anchors")); anchors[0] != "unit:k-srv-http-claim-2" {
		t.Fatalf("the task moved: %v", anchors)
	}

	// A step without an id in the place of a step of the map with another name would take over its address.
	renamed := ojson.Clone(after).(py.Dict)
	step := Dicts(List(byID(List(renamed, "functions"), "srv-http-claim"), "steps"))[0]
	step.Delete("id")
	step.Set("n", "Another step")
	if _, err := ProposeUnits(ctx, id, renamed, "Ola", "x", revision, true); err == nil ||
		!strings.Contains(err.Error(), "k-srv-http-claim-1") || !strings.Contains(err.Error(), "k-srv-http-claim-5") {
		t.Fatalf("a step without an id took over the address of a step of the map: %v", err)
	}
	// An id of another form is no address of a step.
	odd := ojson.Clone(after).(py.Dict)
	Dicts(List(byID(List(odd, "functions"), "srv-http-claim"), "steps"))[0].Set("id", "claim-first")
	if _, err := ProposeUnits(ctx, id, odd, "Ola", "x", revision, true); err == nil || !strings.Contains(err.Error(), "claim-first") {
		t.Fatalf("a step id without k- was accepted: %v", err)
	}
}

func TestPartsLeftOutOfTheModelStayAsTheMapHasThem(t *testing.T) {
	ctx, id := systemProject(t)
	model, revision := currentModel(t, ctx, id)
	full := JSON(model)
	for _, key := range []string{"scenarios", "sync", "exchanges", "areas", "participants"} {
		model.Delete(key)
	}
	model.Set("code_exchanges", nil)
	out, err := ProposeUnits(ctx, id, model, "agent-a", "One part", revision, false)
	if err != nil {
		t.Fatal(err)
	}
	kept := StrList(out.Value("kept"))
	sort.Strings(kept)
	if out.Value("proposal") != nil || strings.Join(kept, ",") != "areas,code_exchanges,exchanges,participants,scenarios,sync" {
		t.Fatalf("the parts left out were kept and nothing changed: %v kept %v", JSON(out.Value("proposal")), out.Value("kept"))
	}
	now, _ := currentModel(t, ctx, id)
	if JSON(now) != full {
		t.Fatal("the model changed")
	}
	// An empty list removes every element of it, as a draft.
	model.Set("scenarios", []any{})
	out, err = ProposeUnits(ctx, id, model, "agent-a", "No scenarios", revision, false)
	if err != nil {
		t.Fatal(err)
	}
	if n := py.IntOr(out.Value("proposal").(py.Dict).Value("operations"), 0); n != int64(len(List(now, "scenarios"))) {
		t.Fatalf("removing the scenarios: %d operations", n)
	}
}

func TestListsLeftOutOfAnElementStayAsTheMapHasThem(t *testing.T) {
	ctx, id := systemProject(t)
	model, revision := currentModel(t, ctx, id)
	full := JSON(model)
	sent := ojson.Clone(model).(py.Dict)
	service := byID(List(sent, "services"), "srv")
	assumptions := len(List(service, "as"))
	service.Delete("as")
	service.Delete("procs")
	start := byID(List(sent, "functions"), "srv-main-start")
	start.Delete("steps")
	start.Set("lanes", nil)
	Dicts(List(byID(List(sent, "functions"), "srv-http-claim"), "steps"))[0].Delete("as")
	sent.Value("project").(py.Dict).Delete("earlier_assumptions")
	// The writer approves at once: without the lists this write would take the assumptions of the service off the map
	// with no person in between.
	out, err := ProposeUnits(ctx, id, sent, "agent-a", "A copy without some lists", revision, true)
	if err != nil {
		t.Fatal(err)
	}
	kept := StrList(out.Value("kept"))
	sort.Strings(kept)
	want := "f-srv-main-start.lanes,f-srv-main-start.steps,k-srv-http-claim-1.as,project.earlier_assumptions,u-srv.as,u-srv.procs"
	if out.Value("proposal") != nil || strings.Join(kept, ",") != want {
		t.Fatalf("the lists left out were kept and nothing changed: %v kept %v", JSON(out.Value("proposal")), kept)
	}
	now, after := currentModel(t, ctx, id)
	if assumptions == 0 || JSON(now) != full || !py.Equal(after, revision) {
		t.Fatalf("the model changed: revision %v -> %v, %d assumptions of the service before", revision, after, assumptions)
	}
	// A list sent empty still removes what it held, as a draft a person reads.
	service.Set("as", []any{})
	out, err = ProposeUnits(ctx, id, sent, "agent-a", "No assumptions of the server", revision, false)
	if err != nil {
		t.Fatal(err)
	}
	proposal, _ := out.Value("proposal").(py.Dict)
	if proposal == nil || py.IntOr(proposal.Value("operations"), 0) != 1 || proposal.Value("status") != "pending" {
		t.Fatalf("an empty list of assumptions is one change that waits for a person: %v", JSON(out.Value("proposal")))
	}
	kept = StrList(out.Value("kept"))
	sort.Strings(kept)
	if strings.Join(kept, ",") != strings.Replace(want, "u-srv.as,", "", 1) {
		t.Fatalf("the list sent empty is not among the kept ones: %v", kept)
	}
}

func TestAWriteNeedsTheRevisionItWasReadAt(t *testing.T) {
	ctx, id := systemProject(t)
	model, revision := currentModel(t, ctx, id)
	Dicts(List(model, "services"))[1].Set("tech", "Changed")
	if _, err := ProposeUnits(ctx, id, model, "agent-a", "x", nil, false); err == nil ||
		!strings.Contains(err.Error(), "expected_revision") {
		t.Fatalf("a write without the revision was accepted: %v", err)
	}
	if _, err := ProposeUnits(ctx, id, model, "agent-a", "x", py.IntOr(revision, 0)-1, false); err == nil {
		t.Fatal("a write from an older revision was accepted")
	}
	if _, err := ProposeUnits(ctx, id, model, "agent-a", "x", revision, false); err != nil {
		t.Fatal(err)
	}
}

func TestTheModelHoldsKnownStatesLanesAndCommits(t *testing.T) {
	ctx, id := systemProject(t)
	model, revision := currentModel(t, ctx, id)
	cases := []struct {
		name, want string
		change     func(m py.Dict)
	}{
		{"state of a function", "banana", func(m py.Dict) { byID(List(m, "functions"), "srv-main-start").Set("v", "banana") }},
		{"state of a service assumption", "maybe", func(m py.Dict) {
			Dicts(List(byID(List(m, "services"), "srv"), "as"))[0].Set("v", "maybe")
		}},
		{"lane of a step", "no-such-lane", func(m py.Dict) {
			Dicts(List(byID(List(m, "functions"), "srv-main-start"), "steps"))[0].Set("lane", "no-such-lane")
		}},
		{"commit", "definitely-not-a-commit", func(m py.Dict) { m.Set("commit", "definitely-not-a-commit") }},
	}
	for _, c := range cases {
		changed := ojson.Clone(model).(py.Dict)
		c.change(changed)
		if _, err := ProposeUnits(ctx, id, changed, "agent-a", c.name, revision, false); err == nil ||
			!strings.Contains(err.Error(), c.want) {
			t.Fatalf("%s: %v", c.name, err)
		}
	}
	good := ojson.Clone(model).(py.Dict)
	good.Set("commit", "2a8e183")
	byID(List(good, "functions"), "srv-main-start").Set("v", "kod")
	if _, err := ProposeUnits(ctx, id, good, "agent-a", "Checked", revision, false); err != nil {
		t.Fatal(err)
	}
}

func TestAStepOnALaneNeedsTheLanesOfItsFunction(t *testing.T) {
	ctx := unitsDB(t)
	model := func(lanes, lane any) py.Dict {
		step := py.NewDict("n", "A step")
		if lane != nil {
			step.Set("lane", lane)
		}
		f := py.NewDict("id", "one", "steps", []any{step})
		if lanes != nil {
			f.Set("lanes", lanes)
		}
		return py.NewDict("functions", []any{f})
	}
	for _, c := range []struct {
		name        string
		lanes, lane any
		want        string
	}{
		{"a lane of the function", []any{"main"}, "main", ""},
		{"no lane and no lanes", nil, nil, ""},
		{"a lane the function lacks", []any{"main"}, "api", "does not have"},
		{"a lane without the lanes of the function", nil, "main", "has no lanes"},
		{"lanes that are no list", "main", "main", "list of its participants"},
	} {
		err := checkUnitValues(ctx, model(c.lanes, c.lane))
		if c.want == "" && err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Fatalf("%s: %v", c.name, err)
		}
	}
}

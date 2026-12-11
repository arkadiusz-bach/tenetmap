package store

import (
	"sort"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

func stepNames(t *testing.T, model jsonval.Dict, fn string) []string {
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
	insert := func(m jsonval.Dict, at int, step jsonval.Dict) {
		fn := byID(List(m, "functions"), "srv-http-claim")
		steps := List(fn, "steps")
		list := append(append(append([]any{}, steps[:at]...), step), steps[at:]...)
		fn.Set("steps", list)
	}
	lane := Dicts(List(byID(List(model, "functions"), "srv-http-claim"), "steps"))[0].Value("lane")

	// A new step without an id between steps that have theirs would take the address of step 2.
	inserted := ojson.Clone(model).(jsonval.Dict)
	insert(inserted, 1, jsonval.NewDict("n", "A new step", "lane", lane, "v", "plan"))
	_, err = ProposeUnits(ctx, id, inserted, "Ola", "A new step", revision, true)
	if err == nil || !strings.Contains(err.Error(), "k-srv-http-claim-2") || !strings.Contains(err.Error(), "k-srv-http-claim-5") {
		t.Fatalf("a new step took the address of another: %v", err)
	}
	// With its own id it goes in, and step 2 keeps its address, its name and its task.
	insert(model, 1, jsonval.NewDict("id", "k-srv-http-claim-check", "n", "A new step", "lane", lane, "v", "plan"))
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
	renamed := ojson.Clone(after).(jsonval.Dict)
	step := Dicts(List(byID(List(renamed, "functions"), "srv-http-claim"), "steps"))[0]
	step.Delete("id")
	step.Set("n", "Another step")
	if _, err := ProposeUnits(ctx, id, renamed, "Ola", "x", revision, true); err == nil ||
		!strings.Contains(err.Error(), "k-srv-http-claim-1") || !strings.Contains(err.Error(), "k-srv-http-claim-5") {
		t.Fatalf("a step without an id took over the address of a step of the map: %v", err)
	}
	// An id of another form is no address of a step.
	odd := ojson.Clone(after).(jsonval.Dict)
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
	if n := jsonval.IntOr(out.Value("proposal").(jsonval.Dict).Value("operations"), 0); n != int64(len(List(now, "scenarios"))) {
		t.Fatalf("removing the scenarios: %d operations", n)
	}
}

func TestListsLeftOutOfAnElementStayAsTheMapHasThem(t *testing.T) {
	ctx, id := systemProject(t)
	model, revision := currentModel(t, ctx, id)
	full := JSON(model)
	sent := ojson.Clone(model).(jsonval.Dict)
	service := byID(List(sent, "services"), "srv")
	assumptions := len(List(service, "as"))
	service.Delete("as")
	service.Delete("procs")
	start := byID(List(sent, "functions"), "srv-main-start")
	start.Delete("steps")
	start.Set("lanes", nil)
	Dicts(List(byID(List(sent, "functions"), "srv-http-claim"), "steps"))[0].Delete("as")
	sent.Value("project").(jsonval.Dict).Delete("earlier_assumptions")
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
	if assumptions == 0 || JSON(now) != full || !jsonval.Equal(after, revision) {
		t.Fatalf("the model changed: revision %v -> %v, %d assumptions of the service before", revision, after, assumptions)
	}
	// A list sent empty still removes what it held, as a draft a person reads.
	service.Set("as", []any{})
	out, err = ProposeUnits(ctx, id, sent, "agent-a", "No assumptions of the server", revision, false)
	if err != nil {
		t.Fatal(err)
	}
	proposal, _ := out.Value("proposal").(jsonval.Dict)
	if proposal == nil || jsonval.IntOr(proposal.Value("operations"), 0) != 1 || proposal.Value("status") != "pending" {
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
	if _, err := ProposeUnits(ctx, id, model, "agent-a", "x", jsonval.IntOr(revision, 0)-1, false); err == nil {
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
		change     func(m jsonval.Dict)
	}{
		{"state of a function", "banana", func(m jsonval.Dict) { byID(List(m, "functions"), "srv-main-start").Set("v", "banana") }},
		{"state of a service assumption", "maybe", func(m jsonval.Dict) {
			Dicts(List(byID(List(m, "services"), "srv"), "as"))[0].Set("v", "maybe")
		}},
		{"lane of a step", "no-such-lane", func(m jsonval.Dict) {
			Dicts(List(byID(List(m, "functions"), "srv-main-start"), "steps"))[0].Set("lane", "no-such-lane")
		}},
		{"commit", "definitely-not-a-commit", func(m jsonval.Dict) { m.Set("commit", "definitely-not-a-commit") }},
	}
	for _, c := range cases {
		changed := ojson.Clone(model).(jsonval.Dict)
		c.change(changed)
		if _, err := ProposeUnits(ctx, id, changed, "agent-a", c.name, revision, false); err == nil ||
			!strings.Contains(err.Error(), c.want) {
			t.Fatalf("%s: %v", c.name, err)
		}
	}
	good := ojson.Clone(model).(jsonval.Dict)
	good.Set("commit", "2a8e183")
	byID(List(good, "functions"), "srv-main-start").Set("v", "kod")
	if _, err := ProposeUnits(ctx, id, good, "agent-a", "Checked", revision, false); err != nil {
		t.Fatal(err)
	}
}

func TestAStepOnALaneNeedsTheLanesOfItsFunction(t *testing.T) {
	ctx := unitsDB(t)
	model := func(lanes, lane any) jsonval.Dict {
		step := jsonval.NewDict("n", "A step")
		if lane != nil {
			step.Set("lane", lane)
		}
		f := jsonval.NewDict("id", "one", "steps", []any{step})
		if lanes != nil {
			f.Set("lanes", lanes)
		}
		return jsonval.NewDict("functions", []any{f})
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

// modelElement is an element of a model, with its kind and the address the answers name it by.
type modelElement struct {
	kind, name string
	item       jsonval.Dict
}

// modelElements are the elements of a model that a whole-model write pairs with the map, in the order of the model.
func modelElements(m jsonval.Dict) []modelElement {
	var out []modelElement
	for _, s := range Dicts(List(m, "services")) {
		sid := Str(s, "id")
		out = append(out, modelElement{"service", "u-" + sid, s})
		for _, p := range Dicts(List(s, "procs")) {
			out = append(out, modelElement{"process", "p-" + sid + "-" + Str(p, "id"), p})
			for _, th := range Dicts(List(p, "threads")) {
				out = append(out, modelElement{"thread", "t-" + sid + "-" + Str(th, "id"), th})
			}
		}
	}
	for _, f := range Dicts(List(m, "functions")) {
		fn := Str(f, "id")
		out = append(out, modelElement{"function", "f-" + fn, f})
		for i, step := range Dicts(List(f, "steps")) {
			out = append(out, modelElement{"step", stepAddress(fn, step, i), step})
		}
	}
	for _, part := range []struct{ key, kind, prefix string }{{"scenarios", "scenario", "w-"}, {"exchanges", "exchange", ""},
		{"sync", "meeting point", "s-"}, {"areas", "area", "areas/"}, {"code_exchanges", "exchange in the code", "code_exchanges/"}} {
		for _, item := range Dicts(List(m, part.key)) {
			out = append(out, modelElement{part.kind, part.prefix + Str(item, "id"), item})
		}
	}
	return out
}

// A whole-model write never empties a list by accident, whatever kind of element holds it: a list the writer left
// out stays as the map has it, and a value that is no list in its place is refused. A reader of the model takes such
// a value for an empty list, so a text in the place of the assumptions of a service took them all off the map, at
// once when the writer approved. The test puts a text in the place of every list of every element that holds
// something; for the first element of each kind with a given list it also tries other values and leaves the list out.
func TestAListOfAnElementIsKeptOrRefusedNeverEmptied(t *testing.T) {
	ctx, id := systemProject(t)
	model, revision := currentModel(t, ctx, id)
	full := JSON(model)
	tried, kinds, refused := map[string]bool{}, map[string]int{}, 0
	for n, element := range modelElements(model) {
		for _, key := range element.item.Keys() {
			list, isList := element.item.Value(key).([]any)
			if !isList || len(list) == 0 {
				continue
			}
			want := element.name + "." + key
			first := !tried[element.kind+" "+key]
			values := []any{"x"}
			if first {
				values = append(values, jsonval.NewDict("id", "x"), false, int64(0))
			}
			for _, value := range values {
				sent := ojson.Clone(model).(jsonval.Dict)
				modelElements(sent)[n].item.Set(key, value)
				_, err := ProposeUnits(ctx, id, sent, "agent-a", "No list", revision, true)
				if err == nil || !strings.Contains(err.Error(), "The list "+key+" of "+element.name+" is "+JSON(value)) {
					t.Fatalf("%s as %s: %v", want, JSON(value), err)
				}
				refused++
			}
			if !first {
				continue
			}
			tried[element.kind+" "+key] = true
			kinds[element.kind]++
			for _, left := range []string{"a missing key", "null"} {
				sent := ojson.Clone(model).(jsonval.Dict)
				if item := modelElements(sent)[n].item; left == "null" {
					item.Set(key, nil)
				} else {
					item.Delete(key)
				}
				out, err := ProposeUnits(ctx, id, sent, "agent-a", "One list left out", revision, true)
				if err != nil {
					t.Fatalf("%s as %s: %v", want, left, err)
				}
				if kept := StrList(out.Value("kept")); out.Value("proposal") != nil || len(kept) != 1 || kept[0] != want {
					t.Fatalf("%s as %s: kept %v, the draft %s", want, left, kept, JSON(out.Value("proposal")))
				}
			}
		}
	}
	if refused < 200 {
		t.Fatalf("the model of the test has %d lists with something in them: too few to say every list", refused)
	}
	// The model of the test has every kind of element with a list, so none is left without its guard.
	for kind, lists := range map[string]int{"service": 5, "process": 1, "thread": 3, "function": 2, "step": 2, "scenario": 2,
		"exchange": 3, "meeting point": 2, "exchange in the code": 1} {
		if kinds[kind] != lists {
			t.Fatalf("the lists of a %s the test tried: %d, not %d (%v)", kind, kinds[kind], lists, tried)
		}
	}
	// A part of the model itself keeps its kind too: its areas stay a list, and the project, which holds the earlier
	// assumptions, and the participants stay objects.
	parts := map[string]int{}
	for _, key := range model.Keys() {
		kind, others := "", []any{"x", false}
		switch model.Value(key).(type) {
		case []any:
			kind, others = "a list", append(others, jsonval.NewDict())
		case jsonval.Dict:
			kind, others = "an object", append(others, []any{})
		}
		if kind == "" || key == "features" {
			continue
		}
		parts[kind]++
		for _, value := range others {
			sent := ojson.Clone(model).(jsonval.Dict)
			sent.Set(key, value)
			if _, err := ProposeUnits(ctx, id, sent, "agent-a", "Another value", revision, true); err == nil ||
				!strings.Contains(err.Error(), "The field "+key+" of the model must be "+kind) {
				t.Fatalf("the part %s as %s: %v", key, JSON(value), err)
			}
		}
	}
	if parts["a list"] != 7 || parts["an object"] != 2 {
		t.Fatalf("the parts of the model the test tried: %v", parts)
	}
	if now, after := currentModel(t, ctx, id); JSON(now) != full || !jsonval.Equal(after, revision) {
		t.Fatalf("the model changed: revision %v -> %v", revision, after)
	}
}

// An element is the one of the map with its address, wherever the writer put it. A step sent in another function
// without its assumptions, and a thread sent in another process without its lists, used to lose them: the lists of
// an element were kept only while it stayed under the same parent.
func TestAnElementTheWriterMovedKeepsItsLists(t *testing.T) {
	ctx, id := systemProject(t)
	model, revision := currentModel(t, ctx, id)
	thread := func(m jsonval.Dict) (jsonval.Dict, string) {
		for _, p := range Dicts(List(byID(List(m, "services"), "srv"), "procs")) {
			if th := byID(List(p, "threads"), "main"); th != nil {
				return th, Str(p, "id")
			}
		}
		return nil, ""
	}
	// moveThread takes the thread main out of its process and puts it in the process to, a new one when it is not there.
	moveThread := func(m jsonval.Dict, to string) jsonval.Dict {
		srv := byID(List(m, "services"), "srv")
		moved, from := thread(m)
		source := byID(List(srv, "procs"), from)
		source.Set("threads", drop(List(source, "threads"), isItem(moved)))
		if target := byID(List(srv, "procs"), to); target != nil {
			target.Set("threads", append(List(target, "threads"), moved))
		} else {
			srv.Set("procs", append(List(srv, "procs"), jsonval.NewDict("id", to, "n", "Start", "threads", []any{moved})))
		}
		return moved
	}
	from, to := byID(List(model, "functions"), "srv-main-start"), byID(List(model, "functions"), "srv-stop")
	steps := List(from, "steps")
	step := steps[len(steps)-1].(jsonval.Dict)
	address, assumptions := Str(step, "id"), JSON(step.Value("as"))
	step.Delete("as")
	from.Set("steps", steps[:len(steps)-1])
	to.Set("steps", append(List(to, "steps"), step))
	moved := moveThread(model, "boot")
	sources, features := JSON(moved.Value("src")), JSON(moved.Value("features"))
	if assumptions == "[]" || sources == "[]" || features == "[]" || address != "k-srv-main-start-5" {
		t.Fatalf("the model of the test changed: step %s with %s, thread with %s and %s", address, assumptions, sources, features)
	}
	moved.Delete("src")
	moved.Set("features", nil)
	// The writer approves at once, so nothing stands between the write and the map.
	out, err := ProposeUnits(ctx, id, model, "agent-a", "A step and a thread move", revision, true)
	if err != nil {
		t.Fatal(err)
	}
	kept := StrList(out.Value("kept"))
	sort.Strings(kept)
	if strings.Join(kept, ",") != "k-srv-main-start-5.as,t-srv-main.features,t-srv-main.src" {
		t.Fatalf("the lists kept: %v", kept)
	}
	now, revision := currentModel(t, ctx, id)
	there := byID(List(byID(List(now, "functions"), "srv-stop"), "steps"), address)
	if there == nil || JSON(there.Value("as")) != assumptions || byID(List(byID(List(now, "functions"), "srv-main-start"), "steps"), address) != nil {
		t.Fatalf("the step after the move: %s", JSON(there))
	}
	if th, process := thread(now); process != "boot" || JSON(th.Value("src")) != sources || JSON(th.Value("features")) != features {
		t.Fatalf("the thread after the move: in %s, %s", process, JSON(th))
	}
	// A list sent empty with a move still removes what it held.
	back := moveThread(now, "serve")
	back.Set("src", []any{})
	back.Delete("features")
	out, err = ProposeUnits(ctx, id, now, "agent-a", "The thread moves back without its sources", revision, true)
	if err != nil {
		t.Fatal(err)
	}
	if kept := StrList(out.Value("kept")); len(kept) != 1 || kept[0] != "t-srv-main.features" {
		t.Fatalf("the lists kept on the way back: %v", kept)
	}
	now, _ = currentModel(t, ctx, id)
	if th, process := thread(now); process != "serve" || JSON(th.Value("src")) != "[]" || JSON(th.Value("features")) != features {
		t.Fatalf("the thread after the way back: in %s, %s", process, JSON(th))
	}
}

// The lists the server reads itself are lists in every model, also in one that brings new elements or comes first,
// when the map has nothing to compare with; and the elements below an element are objects, not their ids.
func TestTheListsTheServerReadsAreListsOfObjects(t *testing.T) {
	ctx := unitsDB(t)
	model := func(change func(service, process, thread, function, step, scenario jsonval.Dict)) jsonval.Dict {
		step := jsonval.NewDict("id", "k-one-1", "n", "A step", "as", []any{"An assumption."})
		function := jsonval.NewDict("id", "one", "n", "A function", "steps", []any{step})
		thread := jsonval.NewDict("id", "main", "n", "Main", "f", []any{"one"})
		process := jsonval.NewDict("id", "run", "n", "Run", "threads", []any{thread})
		service := jsonval.NewDict("id", "srv", "n", "Server", "as", []any{jsonval.NewDict("id", "U1", "t", "An assumption.")},
			"procs", []any{process})
		scenario := jsonval.NewDict("id", "start", "n", "Start", "m", []any{})
		change(service, process, thread, function, step, scenario)
		return jsonval.NewDict("services", []any{service}, "functions", []any{function}, "scenarios", []any{scenario})
	}
	if err := checkUnitLists(ctx, model(func(_, _, _, _, _, _ jsonval.Dict) {})); err != nil {
		t.Fatalf("a model with its lists: %v", err)
	}
	for _, c := range []struct {
		name, want string
		change     func(service, process, thread, function, step, scenario jsonval.Dict)
	}{
		{"assumptions of a service as a text", "The list as of u-srv is \"One text.\"", func(s, _, _, _, _, _ jsonval.Dict) { s.Set("as", "One text.") }},
		{"processes as an object", "The list procs of u-srv is {}", func(s, _, _, _, _, _ jsonval.Dict) { s.Set("procs", jsonval.NewDict()) }},
		{"processes by their ids", "The list procs of u-srv holds \"run\"", func(s, _, _, _, _, _ jsonval.Dict) { s.Set("procs", []any{"run"}) }},
		{"threads as a text", "The list threads of p-srv-run is \"main\"", func(_, p, _, _, _, _ jsonval.Dict) { p.Set("threads", "main") }},
		{"threads by their ids", "The list threads of p-srv-run holds \"main\"", func(_, p, _, _, _, _ jsonval.Dict) { p.Set("threads", []any{"main"}) }},
		{"functions of a thread as a text", "The list f of t-srv-main is \"one\"", func(_, _, th, _, _, _ jsonval.Dict) { th.Set("f", "one") }},
		{"steps as a number", "The list steps of f-one is 3", func(_, _, _, f, _, _ jsonval.Dict) { f.Set("steps", int64(3)) }},
		{"steps by their ids", "The list steps of f-one holds \"k-one-1\"", func(_, _, _, f, _, _ jsonval.Dict) { f.Set("steps", []any{"k-one-1"}) }},
		{"assumptions of a step as a text", "The list as of k-one-1 is \"One text.\"", func(_, _, _, _, k, _ jsonval.Dict) { k.Set("as", "One text.") }},
		{"messages of a scenario as false", "The list m of w-start is false", func(_, _, _, _, _, w jsonval.Dict) { w.Set("m", false) }},
	} {
		if err := checkUnitLists(ctx, model(c.change)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%s: %v", c.name, err)
		}
	}
	// A long value is named by its start.
	long := checkUnitLists(ctx, model(func(s, _, _, _, _, _ jsonval.Dict) { s.Set("as", strings.Repeat("Long. ", 100)) }))
	if long == nil || len(long.Error()) > 400 || !strings.Contains(long.Error(), "…") {
		t.Fatalf("a long value in the message: %v", long)
	}
	// The first model of a project, with nothing on the map to keep: the same check stands in the way.
	projects, err := Projects(ctx)
	if err != nil || len(projects) == 0 {
		t.Fatalf("projects: %v %v", projects, err)
	}
	first := tenetmapUnits(t)
	byID(List(first, "functions"), "srv-main-start").Set("steps", "k-srv-main-start-1")
	if _, err := ProposeUnits(ctx, jsonval.Str(projects[0].Value("id")), first, "Ola", "Model", nil, true); err == nil ||
		!strings.Contains(err.Error(), "The list steps of f-srv-main-start is") {
		t.Fatalf("the first model with steps as a text: %v", err)
	}
}

package store

import (
	"context"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// systemProject is a project with the model of Tenetmap in its map, approved by the owner.
func systemProject(t *testing.T) (context.Context, string) {
	t.Helper()
	ctx := unitsDB(t)
	projects, err := Projects(ctx)
	if err != nil || len(projects) == 0 {
		t.Fatalf("projects: %v %v", projects, err)
	}
	id := jsonval.Str(projects[0].Value("id"))
	if _, err := ProposeUnits(ctx, id, tenetmapUnits(t), "Ola", "Model", nil, true); err != nil {
		t.Fatal(err)
	}
	return ctx, id
}

// currentModel is the model of a project as get_units reads it, to change and send back, with its revision.
func currentModel(t *testing.T, ctx context.Context, id string) (jsonval.Dict, any) {
	t.Helper()
	read, err := Units(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return ojson.Clone(read.Value("units")).(jsonval.Dict), read.Value("revision")
}

func readTask(t *testing.T, ctx context.Context, id, taskID string) jsonval.Dict {
	t.Helper()
	data, err := MapData(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	task, err := Task(ctx, data, taskID)
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func byID(items []any, id string) jsonval.Dict {
	for _, item := range Dicts(items) {
		if Str(item, "id") == id {
			return item
		}
	}
	return nil
}

func TestAUnitAnchorMustNameAnElementOfTheSystem(t *testing.T) {
	ctx, id := systemProject(t)
	for i, anchor := range []string{"unit:f-srv-main-start", "f-srv-main-start", "unit:k-srv-main-start-1", "unit:u-srv",
		"unit:t-srv-http", "unit:w-zadanie"} {
		taskID := "t-good-" + string(rune('a'+i))
		if _, err := CreateTask(ctx, id, taskID, "Pinned to "+anchor, "agent-a",
			NewTask{Anchors: []any{anchor}, Description: "Goal.", Criteria: "A test."}); err != nil {
			t.Fatalf("anchor %s: %v", anchor, err)
		}
	}
	for i, anchor := range []string{"unit:f-no-such-function", "unit:p-srv-main", "unit:k-srv-main-start-99", "unit:u-",
		"unit:zg-produkt"} {
		taskID := "t-bad-" + string(rune('a'+i))
		_, err := CreateTask(ctx, id, taskID, "Pinned to "+anchor, "agent-a",
			NewTask{Anchors: []any{anchor}, Description: "Goal.", Criteria: "A test."})
		if err == nil || !strings.Contains(err.Error(), anchor) {
			t.Fatalf("anchor %s outside the System was accepted or not named: %v", anchor, err)
		}
	}
	// The System root and the map's own elements are no addresses of the model.
	data, _ := MapData(ctx, id)
	elements := Index(append(append([]any{}, List(data, "nodes")...), List(data, "edges")...))
	if AnchorExists(elements, "unit:system") || AnchorElement(elements, "unit:f-srv-main-start") != "f-srv-main-start" ||
		AnchorElement(elements, "zalozenia") != "zalozenia" {
		t.Fatal("AnchorExists or AnchorElement")
	}
}

func TestBothFormsOfAnAnchorReadTheSameAssumptionsAndTasks(t *testing.T) {
	ctx, id := systemProject(t)
	if _, err := CreateTask(ctx, id, "t-unit", "Pinned by address", "agent-a",
		NewTask{Anchors: []any{"unit:f-srv-main-start"}, Description: "Goal.", Criteria: "A test."}); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateTask(ctx, id, "t-node", "Pinned by id", "agent-b",
		NewTask{Anchors: []any{"f-srv-main-start"}, Description: "Goal.", Criteria: "A test."}); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"u-srv", "f-srv-main-start", "k-srv-main-start-1"} {
		args := CheckArgs{ElementIDs: []any{UnitAnchorPrefix + key}}
		withPrefix, err := CheckChange(ctx, id, "change how the server starts", args)
		if err != nil {
			t.Fatalf("check_change with unit:%s: %v", key, err)
		}
		bare, err := CheckChange(ctx, id, "change how the server starts", CheckArgs{ElementIDs: []any{key}})
		if err != nil {
			t.Fatal(err)
		}
		if JSON(withPrefix) != JSON(bare) {
			t.Fatalf("check_change differs for %s:\n%s\n%s", key, JSON(withPrefix), JSON(bare))
		}
		rulesWithPrefix, err := ProjectRules(ctx, id, RulesQuery{IDs: []any{UnitAnchorPrefix + key}})
		if err != nil {
			t.Fatalf("get_rules with unit:%s: %v", key, err)
		}
		rulesBare, _ := ProjectRules(ctx, id, RulesQuery{IDs: []any{key}})
		if JSON(rulesWithPrefix) != JSON(rulesBare) || len(List(rulesBare, "system")) == 0 {
			t.Fatalf("get_rules differs or is empty for %s: %s", key, JSON(rulesWithPrefix))
		}
		contextWithPrefix, err := ElementContext(ctx, id, UnitAnchorPrefix+key)
		if err != nil {
			t.Fatalf("get_element_context with unit:%s: %v", key, err)
		}
		contextBare, _ := ElementContext(ctx, id, key)
		if JSON(contextWithPrefix) != JSON(contextBare) {
			t.Fatalf("get_element_context differs for %s", key)
		}
	}
	found, _ := ElementContext(ctx, id, "unit:f-srv-main-start")
	var tasks []string
	for _, task := range Dicts(List(found, "tasks")) {
		tasks = append(tasks, Str(task, "id"))
	}
	if strings.Join(tasks, ",") != "t-unit,t-node" {
		t.Fatalf("the element lists the tasks pinned in both forms: %v", tasks)
	}
	// What binds work on a step: its own assumptions and those of its service, as check_change notes them.
	step, _ := ProjectRules(ctx, id, RulesQuery{IDs: []any{"unit:k-srv-main-start-1"}})
	var places []string
	for _, item := range Dicts(List(step, "system")) {
		places = append(places, Str(item, "address"))
	}
	if strings.Join(places, ",") != "u-srv,k-srv-main-start-1" {
		t.Fatalf("get_rules for a step: %v", places)
	}
	check, _ := CheckChange(ctx, id, "change how the server starts", CheckArgs{ElementIDs: []any{"unit:f-srv-main-start"}})
	var noted []string
	for _, note := range Dicts(List(check, "element_assumptions")) {
		noted = append(noted, Str(note, "id"))
	}
	if !contains(noted, "u-srv") || !contains(noted, "k-srv-main-start-1") || !contains(noted, "k-srv-main-start-2") {
		t.Fatalf("check_change for a function notes its service and its steps: %v (%s)", noted, JSON(check))
	}
	for _, missing := range []string{"unit:f-no-such-function", "unit:p-srv-main"} {
		if _, err := CheckChange(ctx, id, "x", CheckArgs{ElementIDs: []any{missing}}); err == nil {
			t.Fatalf("check_change accepted %s", missing)
		}
		if _, err := ElementContext(ctx, id, missing); err == nil {
			t.Fatalf("get_element_context accepted %s", missing)
		}
		if _, err := ProjectRules(ctx, id, RulesQuery{IDs: []any{missing}}); err == nil ||
			!strings.Contains(err.Error(), missing) {
			t.Fatalf("get_rules accepted %s or did not name it: %v", missing, err)
		}
	}
}

func TestAResultWaitsWhenAssumptionsAroundItsElementChange(t *testing.T) {
	ctx, id := systemProject(t)
	cases := []struct{ task, anchor string }{
		{"t-svc-unit", "unit:u-srv"},
		{"t-svc-node", "u-srv"},
		{"t-fn-unit", "unit:f-srv-main-start"},
		{"t-fn-node", "f-srv-main-start"},
		{"t-step-unit", "unit:k-srv-main-start-2"},
		{"t-step-node", "k-srv-main-start-2"},
		{"t-other-unit", "unit:f-web-open"}, // another service: not bound by the changes below
	}
	for _, c := range cases {
		actor := "agent-" + c.task
		if _, err := CreateTask(ctx, id, c.task, "Task "+c.task, actor,
			NewTask{Anchors: []any{c.anchor}, Description: "Goal.", Criteria: "A test."}); err != nil {
			t.Fatalf("create %s: %v", c.task, err)
		}
		if _, err := ClaimTask(ctx, id, c.task, actor); err != nil {
			t.Fatalf("claim %s: %v", c.task, err)
		}
	}
	claimed := readTask(t, ctx, id, "t-fn-unit").Value("claimed_assumptions").(jsonval.Dict)
	for _, key := range []string{"f-srv-main-start", "u-srv", "k-srv-main-start-1", "k-srv-main-start-2"} {
		if !Has(claimed, key) {
			t.Fatalf("claimed_assumptions of a task pinned to a function lacks %s: %s", key, JSON(claimed))
		}
	}
	if Has(claimed, "k-srv-main-start-3") { // a step without assumptions is not listed
		t.Fatalf("claimed_assumptions lists a step without assumptions: %s", JSON(claimed))
	}
	// The owner changes an assumption of the service and one of the first step of srv-main-start.
	model, revision := currentModel(t, ctx, id)
	Dicts(List(byID(List(model, "services"), "srv"), "as"))[0].Set("t", "The owner changed this service assumption.")
	Dicts(List(byID(List(model, "functions"), "srv-main-start"), "steps"))[0].Set("as",
		[]any{"The owner changed this step assumption."})
	if _, err := ProposeUnits(ctx, id, model, "Ola", "The owner changes two assumptions", revision, true); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		task := readTask(t, ctx, id, c.task)
		data, _ := MapData(ctx, id)
		drift, err := TaskDrift(ctx, data, task)
		if err != nil {
			t.Fatal(err)
		}
		var changed []string
		for _, d := range Dicts(drift) {
			changed = append(changed, Str(d, "id"))
		}
		_, recorded := RecordResult(ctx, id, c.task, "agent-"+c.task, "Done.", "req-"+c.task, nil, nil)
		if c.task == "t-other-unit" {
			if recorded != nil || len(changed) > 0 {
				t.Fatalf("a task in another service waits: %v %v", recorded, changed)
			}
			continue
		}
		if recorded == nil || !strings.Contains(recorded.Error(), "u-srv") {
			t.Fatalf("%s (%s): the result went through after the assumptions changed: %v", c.task, c.anchor, recorded)
		}
		// Every task in the service sees the service; the function and the service also see the step below them.
		want := []string{"u-srv", "k-srv-main-start-1"}
		if strings.HasPrefix(c.task, "t-step") {
			want = []string{"u-srv"}
		}
		if strings.Join(changed, ",") != strings.Join(want, ",") {
			t.Fatalf("%s: rules_drift %v, want %v", c.task, changed, want)
		}
	}
}

func TestOnlyAChangeOfAssumptionsAroundAnElementHoldsAResult(t *testing.T) {
	steps := func(m jsonval.Dict) (jsonval.Dict, []any) {
		f := byID(List(m, "functions"), "srv-main-start")
		return f, List(f, "steps")
	}
	cases := []struct {
		name   string
		change func(m jsonval.Dict)
		// The step the drift names for the tasks pinned to the function and to the service; "" when no result waits.
		step string
	}{
		{"a new step without assumptions", func(m jsonval.Dict) {
			f, list := steps(m)
			f.Set("steps", append(list, jsonval.NewDict("n", "A step without assumptions", "lane", "main", "d", "x",
				"as", []any{}, "v", "plan")))
		}, ""},
		{"a new step with an assumption", func(m jsonval.Dict) {
			f, list := steps(m)
			f.Set("steps", append(list, jsonval.NewDict("n", "A step with an assumption", "lane", "main", "d", "x",
				"as", []any{"A new rule of the start."}, "v", "plan")))
		}, "k-srv-main-start-6"},
		{"a step with an assumption removed", func(m jsonval.Dict) {
			f, list := steps(m)
			if len(anyList(Dicts(list)[len(list)-1].Value("as"))) == 0 {
				t.Fatal("the last step of srv-main-start has no assumption")
			}
			f.Set("steps", list[:len(list)-1])
		}, "k-srv-main-start-5"},
		{"another function of the service renamed", func(m jsonval.Dict) {
			byID(List(m, "functions"), "srv-http-wiki").Set("n", "Renamed")
		}, ""},
	}
	for _, c := range cases {
		ctx, id := systemProject(t)
		tasks := []struct{ task, anchor string }{
			{"t-fn", "unit:f-srv-main-start"}, {"t-svc", "unit:u-srv"}, {"t-step", "unit:k-srv-main-start-2"}}
		for _, task := range tasks {
			if _, err := CreateTask(ctx, id, task.task, "Task "+task.task, "agent-"+task.task,
				NewTask{Anchors: []any{task.anchor}, Description: "Goal.", Criteria: "A test."}); err != nil {
				t.Fatal(err)
			}
			if _, err := ClaimTask(ctx, id, task.task, "agent-"+task.task); err != nil {
				t.Fatal(err)
			}
		}
		model, revision := currentModel(t, ctx, id)
		c.change(model)
		if _, err := ProposeUnits(ctx, id, model, "Ola", c.name, revision, true); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		for _, task := range tasks {
			data, _ := MapData(ctx, id)
			drift, err := TaskDrift(ctx, data, readTask(t, ctx, id, task.task))
			if err != nil {
				t.Fatal(err)
			}
			var changed []string
			for _, d := range Dicts(drift) {
				changed = append(changed, Str(d, "id"))
			}
			_, recorded := RecordResult(ctx, id, task.task, "agent-"+task.task, "Done.", "req-"+task.task, nil, nil)
			// The step is a sibling of the one t-step is pinned to, so that task never waits.
			if c.step == "" || task.task == "t-step" {
				if recorded != nil || len(changed) > 0 {
					t.Fatalf("%s: %s waits: %v %v", c.name, task.task, changed, recorded)
				}
				continue
			}
			if strings.Join(changed, ",") != c.step || recorded == nil || !strings.Contains(recorded.Error(), c.step) {
				t.Fatalf("%s: %s: rules_drift %v, record_result: %v", c.name, task.task, changed, recorded)
			}
			if gone := strings.Contains(recorded.Error(), "removed in r"); gone != strings.Contains(c.name, "removed") {
				t.Fatalf("%s: %s: the refusal names a removed step only when one was removed: %v", c.name, task.task, recorded)
			}
			// Checked against the new set of assumptions, the result goes through.
			if _, err := RecordResult(ctx, id, task.task, "agent-"+task.task, "Done.", "req-"+task.task, data.Value("revision"),
				nil); err != nil {
				t.Fatalf("%s: %s with rules_revision: %v", c.name, task.task, err)
			}
			data, _ = MapData(ctx, id)
			if drift, _ := TaskDrift(ctx, data, readTask(t, ctx, id, task.task)); len(drift) > 0 {
				t.Fatalf("%s: %s still waits after the check: %s", c.name, task.task, JSON(drift))
			}
		}
	}
}

func TestAnElementWithOpenWorkIsNotRemovedInEitherForm(t *testing.T) {
	withoutWiki := func(t *testing.T, ctx context.Context, id string) (jsonval.Dict, any) {
		model, revision := currentModel(t, ctx, id)
		kept := []any{}
		for _, f := range Dicts(List(model, "functions")) {
			if Str(f, "id") != "srv-http-wiki" {
				kept = append(kept, f)
			}
		}
		model.Set("functions", kept)
		for _, s := range Dicts(List(model, "services")) {
			for _, proc := range Dicts(List(s, "procs")) {
				for _, th := range Dicts(List(proc, "threads")) {
					list := []any{}
					for _, f := range StrList(th.Value("f")) {
						if f != "srv-http-wiki" {
							list = append(list, f)
						}
					}
					th.Set("f", list)
				}
			}
		}
		return model, revision
	}
	for _, anchor := range []string{"unit:f-srv-http-wiki", "f-srv-http-wiki", "unit:k-srv-http-wiki-1"} {
		ctx, id := systemProject(t)
		if _, err := CreateTask(ctx, id, "t-open", "Open work", "agent-a",
			NewTask{Anchors: []any{anchor}, Description: "Goal.", Criteria: "A test."}); err != nil {
			t.Fatal(err)
		}
		model, revision := withoutWiki(t, ctx, id)
		_, err := ProposeUnits(ctx, id, model, "Ola", "Remove the wiki function", revision, true)
		if err == nil || !strings.Contains(err.Error(), "t-open") {
			t.Fatalf("anchor %s: the element of an open task was removed: %v", anchor, err)
		}
	}
	// A task pinned elsewhere too keeps its other place and loses the removed one.
	ctx, id := systemProject(t)
	if _, err := CreateTask(ctx, id, "t-two", "Two places", "agent-a",
		NewTask{Anchors: []any{"unit:f-srv-http-wiki", "unit:u-srv"}, Description: "Goal.", Criteria: "A test."}); err != nil {
		t.Fatal(err)
	}
	model, revision := withoutWiki(t, ctx, id)
	if _, err := ProposeUnits(ctx, id, model, "Ola", "Remove the wiki function", revision, true); err != nil {
		t.Fatal(err)
	}
	if got := StrList(readTask(t, ctx, id, "t-two").Value("anchors")); strings.Join(got, ",") != "unit:u-srv" {
		t.Fatalf("anchors after the removal: %v", got)
	}
}

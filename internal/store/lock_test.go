package store

// The lock on a result when the set of assumptions around a task is another one than its assignee worked from,
// though no assumption in it was rewritten: an element with assumptions was moved, the task lost an anchor, a step
// was removed after its assumptions were cleared, or the task is pinned to the root of the System. The measure in
// every case is the set an agent reads with get_rules for the anchors of the task: a result waits exactly when that
// set is not the one its assignee last checked, and every element the refusal names can be read.

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// lockedProject is a project with the System and tasks, each claimed by an agent of its own.
type lockedProject struct {
	t     *testing.T
	ctx   context.Context
	id    string
	tasks []string
	set   map[string]string // what bound each task when its assignee last checked
	calls int
}

// lockedAt makes the project; every task is given as its id and its anchors.
func lockedAt(t *testing.T, tasks ...[]string) *lockedProject {
	t.Helper()
	ctx, id := systemProject(t)
	p := &lockedProject{t: t, ctx: ctx, id: id, set: map[string]string{}}
	for _, task := range tasks {
		p.claim(task[0], task[1:]...)
	}
	return p
}

// claim makes a task pinned with the anchors and has its agent claim it.
func (p *lockedProject) claim(task string, pinned ...string) {
	p.t.Helper()
	anchors := []any{}
	for _, anchor := range pinned {
		anchors = append(anchors, anchor)
	}
	if _, err := CreateTask(p.ctx, p.id, task, "Task "+task, "agent-"+task,
		NewTask{Anchors: anchors, Description: "Goal.", Criteria: "A test."}); err != nil {
		p.t.Fatalf("create %s at %v: %v", task, anchors, err)
	}
	if _, err := ClaimTask(p.ctx, p.id, task, "agent-"+task); err != nil {
		p.t.Fatalf("claim %s: %v", task, err)
	}
	p.tasks = append(p.tasks, task)
	p.set[task] = p.binding(task)
}

func (p *lockedProject) revision() int64 {
	p.t.Helper()
	data, err := MapData(p.ctx, p.id)
	if err != nil {
		p.t.Fatal(err)
	}
	return py.IntOr(data.Value("revision"), 0)
}

// binding is the set of assumptions that binds a task now, as an agent reads it: get_rules with each anchor of the
// task, every element with the texts written on it.
func (p *lockedProject) binding(task string) string {
	p.t.Helper()
	seen := map[string]bool{}
	var parts []string
	for _, anchor := range StrList(readTask(p.t, p.ctx, p.id, task).Value("anchors")) {
		read, err := ProjectRules(p.ctx, p.id, RulesQuery{IDs: []any{anchor}})
		if err != nil {
			p.t.Fatalf("get_rules for the anchor %s of %s: %v", anchor, task, err)
		}
		for _, list := range [][2]string{{"system", "address"}, {"elements", "id"}} {
			for _, item := range Dicts(anyList(read.Value(list[0]))) {
				part := Str(item, list[1]) + "=" + JSON(item.Value("assumptions"))
				if len(anyList(item.Value("assumptions"))) > 0 && !seen[part] {
					seen[part] = true
					parts = append(parts, part)
				}
			}
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, "\n")
}

// model sends the model by services with a change, approved at once by the owner.
func (p *lockedProject) model(name string, change func(m py.Dict)) {
	p.t.Helper()
	model, revision := currentModel(p.t, p.ctx, p.id)
	change(model)
	if _, err := ProposeUnits(p.ctx, p.id, model, "Ola", name, revision, true); err != nil {
		p.t.Fatalf("%s: %v", name, err)
	}
	if now := p.revision(); now != py.IntOr(revision, 0)+1 {
		p.t.Fatalf("%s: the map is at revision %d after revision %v", name, now, revision)
	}
}

// draft changes the map with operations, approved by the owner.
func (p *lockedProject) draft(name string, operations ...any) {
	p.t.Helper()
	draft, err := Propose(p.ctx, p.id, p.revision(), operations, "Ola", name, ProposeArgs{})
	if err != nil {
		p.t.Fatalf("%s: %v", name, err)
	}
	if _, err := Decide(p.ctx, draft.Value("id"), draft.Value("version"), "approve", "Ola", "", true); err != nil {
		p.t.Fatalf("%s: %v", name, err)
	}
}

func (p *lockedProject) entries(task string) []py.Dict {
	p.t.Helper()
	data, err := MapData(p.ctx, p.id)
	if err != nil {
		p.t.Fatal(err)
	}
	drift, err := TaskDrift(p.ctx, data, readTask(p.t, p.ctx, p.id, task))
	if err != nil {
		p.t.Fatal(err)
	}
	return Dicts(drift)
}

// drift is rules_drift of a task in short: the element and the revision, then what happened to it: removed, out
// (on the map, binds the task no more), in (binds the task now), or nothing when its assumptions changed.
func (p *lockedProject) drift(task string) string {
	p.t.Helper()
	var out []string
	for _, d := range p.entries(task) {
		s := Str(d, "id") + "@" + py.Str(d.Value("changed_revision"))
		switch {
		case d.Value("removed") == true:
			s += " removed"
		case d.Value("binds") == false:
			s += " out"
		case d.Value("binds") == true:
			s += " in"
		}
		if d.Value("scope") != "element" {
			s += " (" + py.Str(d.Value("scope")) + ")"
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}

// record submits a result of a task, with rules_revision when given.
func (p *lockedProject) record(task string, rulesRevision any) error {
	p.t.Helper()
	p.calls++
	_, err := RecordResult(p.ctx, p.id, task, "agent-"+task, "Done.", fmt.Sprintf("req-%s-%d", task, p.calls), rulesRevision, nil)
	return err
}

// check holds every task against the measure: rules_drift is what want says (nothing for a task it does not name),
// record_result refuses exactly the tasks whose set is another one than at their last check, the refusal names every
// entry, and get_rules reads every element it names.
func (p *lockedProject) check(when string, want map[string]string) {
	p.t.Helper()
	for task := range want {
		if !contains(p.tasks, task) {
			p.t.Fatalf("%s: no task %s", when, task)
		}
	}
	for _, task := range p.tasks {
		drift := p.drift(task)
		if drift != want[task] {
			p.t.Errorf("%s: %s: rules_drift [%s], want [%s]", when, task, drift, want[task])
		}
		changed := p.binding(task) != p.set[task]
		err := p.record(task, nil)
		if (err != nil) != changed || (drift != "") != changed {
			p.t.Errorf("%s: %s: the set that binds it changed: %v, rules_drift [%s], record_result: %v", when, task, changed,
				drift, err)
		}
		if err == nil {
			continue
		}
		ids := []any{}
		for _, d := range p.entries(task) {
			ids = append(ids, d.Value("id"))
			if !strings.Contains(err.Error(), "("+Str(d, "id")+", ") {
				p.t.Errorf("%s: %s: the refusal does not name %s: %v", when, task, Str(d, "id"), err)
			}
		}
		read, failed := ProjectRules(p.ctx, p.id, RulesQuery{IDs: ids})
		if failed != nil {
			p.t.Errorf("%s: %s: get_rules with the ids of the refusal %v: %v", when, task, ids, failed)
			continue
		}
		gone := map[string]any{}
		for _, item := range Dicts(anyList(read.Value("removed"))) {
			gone[Str(item, "id")] = item.Value("removed_revision")
		}
		for _, d := range p.entries(task) {
			if revision, listed := gone[Str(d, "id")]; listed != (d.Value("removed") == true) ||
				(listed && !py.Equal(revision, d.Value("changed_revision"))) {
				p.t.Errorf("%s: %s: %s is removed in rules_drift: %v, and get_rules lists it as removed: %v in r%v", when, task,
					Str(d, "id"), d.Value("removed") == true, listed, revision)
			}
		}
	}
}

// checked: the assignee of a task read the changes and submits the result checked against the map as it is now.
func (p *lockedProject) checked(task string) {
	p.t.Helper()
	if err := p.record(task, p.revision()); err != nil {
		p.t.Fatalf("%s with rules_revision: %v", task, err)
	}
	p.set[task] = p.binding(task)
	if drift := p.drift(task); drift != "" {
		p.t.Fatalf("%s still waits after its check: %s", task, drift)
	}
}

func function(m py.Dict, id string) py.Dict {
	return byID(List(m, "functions"), id)
}

// moveStep takes a step out of one function and puts it at the end of another; the step keeps its address and its
// assumptions, and runs on a lane the new function has.
func moveStep(t *testing.T, step, from, to string) func(m py.Dict) {
	return func(m py.Dict) {
		source, target := function(m, from), function(m, to)
		moved := byID(List(source, "steps"), step)
		if moved == nil || len(anyList(moved.Value("as"))) == 0 {
			t.Fatalf("the step %s of %s with an assumption: %s", step, from, JSON(moved))
		}
		if lanes := StrList(target.Value("lanes")); !contains(lanes, Str(moved, "lane")) {
			moved.Set("lane", lanes[0])
			moved.Set("seq", []any{})
		}
		source.Set("steps", drop(List(source, "steps"), isItem(moved)))
		target.Set("steps", append(List(target, "steps"), moved))
	}
}

// removeFunction takes a function out of the model with its steps and out of the thread that runs it.
func removeFunction(id string) func(m py.Dict) {
	return func(m py.Dict) {
		m.Set("functions", drop(List(m, "functions"), isItem(function(m, id))))
		for _, service := range Dicts(List(m, "services")) {
			for _, process := range Dicts(List(service, "procs")) {
				for _, thread := range Dicts(List(process, "threads")) {
					kept := []any{}
					for _, f := range StrList(thread.Value("f")) {
						if f != id {
							kept = append(kept, f)
						}
					}
					thread.Set("f", kept)
				}
			}
		}
	}
}

// lastStep is the last step of the start of the server, which has an assumption.
func lastStep(t *testing.T, m py.Dict) (py.Dict, []any) {
	f := function(m, "srv-main-start")
	steps := List(f, "steps")
	last := steps[len(steps)-1].(py.Dict)
	if Str(last, "id") != "k-srv-main-start-5" {
		t.Fatalf("the model of the test changed: the last step is %s", JSON(last))
	}
	return f, steps
}

func TestAResultWaitsWhenAnElementWithAssumptionsMoves(t *testing.T) {
	p := lockedAt(t, []string{"t-from", "unit:f-srv-main-start"}, []string{"t-to", "unit:f-srv-stop"},
		[]string{"t-from-thread", "unit:t-srv-main"}, []string{"t-to-thread", "unit:t-srv-stop"},
		[]string{"t-third", "unit:f-srv-http-wiki"}, []string{"t-service", "unit:u-srv"}, []string{"t-process", "p-srv-serve"},
		[]string{"t-root", "system"}, []string{"t-sibling", "unit:k-srv-main-start-2"},
		[]string{"t-step", "unit:k-srv-main-start-5"}, []string{"t-elsewhere", "unit:f-web-open"})
	// The service, its process and the root hold both functions, and the step itself keeps its service: for them
	// the set is the same. The functions and their threads lose the step or get it.
	p.model("a step with an assumption moves to another function", moveStep(t, "k-srv-main-start-5", "srv-main-start", "srv-stop"))
	out, in := "k-srv-main-start-5@3 out", "k-srv-main-start-5@3 in"
	moved := map[string]string{"t-from": out, "t-from-thread": out, "t-to": in, "t-to-thread": in}
	p.check("a step with an assumption moved to another function", moved)
	entry := JSON(p.entries("t-from")[0])
	if want := `{"id":"k-srv-main-start-5","label":"Nasłuchuj","scope":"element","changed_revision":3,"binds":false}`; entry != want {
		t.Fatalf("the entry of a step that moved away:\n%s\nwant\n%s", entry, want)
	}
	for task, part := range map[string]string{"t-from": "Nasłuchuj (k-srv-main-start-5, no longer binds the task since r3)",
		"t-to": "Nasłuchuj (k-srv-main-start-5, binds the task since r3)"} {
		if err := p.record(task, nil); err == nil || !strings.Contains(err.Error(), part) ||
			!strings.Contains(err.Error(), "Read them with get_rules and ids") {
			t.Fatalf("%s: the refusal says what happened to the step: %v", task, err)
		}
	}
	// Another change of the map leaves the entries at the revision of the move.
	p.model("an unrelated rename", func(m py.Dict) { function(m, "web-open").Set("n", "Renamed") })
	p.check("after an unrelated change", moved)
	// The step moves on. The function it only passed through is bound by what bound it at the claim; the first one
	// lost the step in revision 3 and the third one got it in revision 5.
	p.model("the step moves on to a third function", moveStep(t, "k-srv-main-start-5", "srv-stop", "srv-http-wiki"))
	p.check("the step moved on to a third function", map[string]string{"t-from": out, "t-from-thread": out,
		"t-third": "k-srv-main-start-5@5 in"})
	// Checked against the set as it is, a result goes through, and the next move counts from there.
	p.checked("t-from")
	p.checked("t-third")
	p.model("the step moves back", moveStep(t, "k-srv-main-start-5", "srv-http-wiki", "srv-main-start"))
	p.check("the step moved back to its first function", map[string]string{"t-from": "k-srv-main-start-5@6 in",
		"t-third": "k-srv-main-start-5@6 out"})
	// And away again: an entry carries the last revision that took the step out of the set or brought it in, for
	// the thread of the first function 3, 6 and now 7.
	p.model("the step moves to the second function again", moveStep(t, "k-srv-main-start-5", "srv-main-start", "srv-stop"))
	p.check("the step moved away for the second time", map[string]string{"t-from-thread": "k-srv-main-start-5@7 out",
		"t-to": "k-srv-main-start-5@7 in", "t-to-thread": "k-srv-main-start-5@7 in", "t-third": "k-srv-main-start-5@6 out"})

	// A function moves under another service: the task pinned to it, and the one pinned to its step, leave one
	// service and come under another; each service loses or gets the step with an assumption.
	p = lockedAt(t, []string{"t-function", "unit:f-hdr-start"}, []string{"t-step", "unit:k-hdr-start-2"},
		[]string{"t-old-service", "unit:u-hdr"}, []string{"t-new-service", "unit:u-cli"}, []string{"t-root", "system"},
		[]string{"t-elsewhere", "unit:u-srv"})
	p.model("a function moves to another service", func(m py.Dict) {
		f := function(m, "hdr-start")
		f.Set("svc", "cli")
		f.Set("th", "cli")
		for _, service := range Dicts(List(m, "services")) {
			for _, process := range Dicts(List(service, "procs")) {
				for _, thread := range Dicts(List(process, "threads")) {
					kept := []any{}
					for _, id := range StrList(thread.Value("f")) {
						if id != "hdr-start" {
							kept = append(kept, id)
						}
					}
					if Str(service, "id") == "cli" && Str(thread, "id") == "cli" {
						kept = append(kept, "hdr-start")
					}
					thread.Set("f", kept)
				}
			}
		}
	})
	services := "u-hdr@3 out, u-cli@3 in"
	p.check("the pinned function moved under another service", map[string]string{"t-function": services, "t-step": services,
		"t-old-service": "k-hdr-start-1@3 out", "t-new-service": "k-hdr-start-1@3 in"})
}

func TestAResultWaitsWhenItsTaskLosesAnAnchor(t *testing.T) {
	p := lockedAt(t, []string{"t-two-services", "unit:f-srv-http-wiki", "unit:f-web-open"},
		[]string{"t-step-and-service", "unit:k-srv-http-wiki-1", "unit:u-web"},
		[]string{"t-one-service", "unit:f-srv-http-wiki", "unit:f-srv-http-claim"},
		[]string{"t-plain", "cart", "method"}, []string{"t-kept", "unit:f-web-open"})
	// A task with one anchor keeps its element on the map; with two it loses the anchor, and with it what the
	// element and the service above it said.
	p.model("a function goes with its two steps", removeFunction("srv-http-wiki"))
	for task, want := range map[string]string{"t-two-services": "unit:f-web-open", "t-step-and-service": "unit:u-web",
		"t-one-service": "unit:f-srv-http-claim"} {
		if got := strings.Join(StrList(readTask(t, p.ctx, p.id, task).Value("anchors")), ","); got != want {
			t.Fatalf("%s: anchors after the removal: %s", task, got)
		}
	}
	steps := "k-srv-http-wiki-1@3 removed, k-srv-http-wiki-2@3 removed"
	lost := map[string]string{"t-two-services": "u-srv@3 out, " + steps,
		"t-step-and-service": "u-srv@3 out, k-srv-http-wiki-1@3 removed", "t-one-service": steps}
	p.check("a function with two assumptions removed", lost)
	if err := p.record("t-two-services", nil); err == nil ||
		!strings.Contains(err.Error(), "Serwer tenetmap (u-srv, no longer binds the task since r3)") ||
		!strings.Contains(err.Error(), "(k-srv-http-wiki-1, removed in r3)") {
		t.Fatalf("the refusal names the service that no longer binds the task and the removed step: %v", err)
	}
	// The same for an element of the map outside the System.
	p.draft("a plain element goes", py.NewDict("op", "remove", "kind", "node", "id", "cart"))
	lost["t-plain"] = "cart@4 removed"
	p.check("a plain element with assumptions removed", lost)

	// A draft of the map can also pin a task elsewhere: the steps of the old function bind it no more, those of the
	// new one do, and the service above both stays.
	p = lockedAt(t, []string{"t-moved", "unit:f-srv-main-start"}, []string{"t-kept", "unit:f-srv-main-start"})
	p.draft("a task is pinned to another function", py.NewDict("op", "update", "kind", "task", "id", "t-moved",
		"values", py.NewDict("anchors", []any{"unit:f-srv-http-wiki"})))
	p.check("a draft pinned the task to another function", map[string]string{"t-moved": "k-srv-main-start-1@3 out, " +
		"k-srv-main-start-2@3 out, k-srv-main-start-5@3 out, k-srv-http-wiki-1@3 in, k-srv-http-wiki-2@3 in"})

	// An arrow with an assumption goes like a node: the task that keeps another anchor waits, and get_rules tells
	// what the arrow said.
	p = lockedAt(t)
	p.draft("an arrow gets an assumption", py.NewDict("op", "update", "kind", "edge", "id", "e-method",
		"values", py.NewDict("assumptions", []any{"Three."})))
	p.claim("t-arrow", "e-method", "authorize")
	p.claim("t-kept", "authorize")
	p.draft("the arrow goes", py.NewDict("op", "remove", "kind", "edge", "id", "e-method"))
	p.draft("an unrelated change", py.NewDict("op", "update", "kind", "node", "id", "done", "values", py.NewDict("label", "Finished")))
	p.check("an arrow with an assumption removed", map[string]string{"t-arrow": "e-method@4 removed"})
	read, err := ProjectRules(p.ctx, p.id, RulesQuery{IDs: []any{"e-method"}})
	if want := `[{"id":"e-method","label":"","removed_revision":4,"assumptions":["Three."]}]`; err != nil ||
		JSON(read.Value("removed")) != want {
		t.Fatalf("get_rules with a removed arrow: %v %s", err, JSON(Get(read, "removed")))
	}
}

func TestAResultWaitsWhenAStepIsRemovedAfterItsAssumptionsWereCleared(t *testing.T) {
	p := lockedAt(t, []string{"t-function", "unit:f-srv-main-start"}, []string{"t-service", "unit:u-srv"},
		[]string{"t-checked", "unit:f-srv-main-start"}, []string{"t-sibling", "unit:k-srv-main-start-2"})
	p.model("the assumptions of a step are cleared", func(m py.Dict) {
		_, steps := lastStep(t, m)
		steps[len(steps)-1].(py.Dict).Set("as", []any{})
	})
	cleared := "k-srv-main-start-5@3"
	p.check("the assumptions of a step cleared", map[string]string{"t-function": cleared, "t-service": cleared,
		"t-checked": cleared})
	p.checked("t-checked") // its assignee checked the result against the map without that assumption
	p.model("the step is removed", func(m py.Dict) {
		f, steps := lastStep(t, m)
		f.Set("steps", steps[:len(steps)-1])
	})
	// The set is still another one than at the claim, so the result waits, now for a removed step. The task checked
	// in between worked from the set without the assumption, and the removal changed nothing for it.
	removed := "k-srv-main-start-5@4 removed"
	p.check("the step removed after its assumptions were cleared", map[string]string{"t-function": removed,
		"t-service": removed})
}

func TestAResultOfATaskAtTheRootOfTheSystemWaits(t *testing.T) {
	p := lockedAt(t, []string{"t-root", "system"}, []string{"t-service", "unit:u-srv"}, []string{"t-other", "unit:u-web"})
	p.model("a step with an assumption is removed", func(m py.Dict) {
		f, steps := lastStep(t, m)
		f.Set("steps", steps[:len(steps)-1])
	})
	removed := "k-srv-main-start-5@3 removed"
	p.check("a step with an assumption removed", map[string]string{"t-root": removed, "t-service": removed})
	if err := p.record("t-root", nil); err == nil || !strings.Contains(err.Error(), "Nasłuchuj (k-srv-main-start-5, removed in r3)") {
		t.Fatalf("the refusal for the task at the root: %v", err)
	}
	// The step comes back as it was and goes again: the entry and get_rules name the revision that removed it last.
	back := func(m py.Dict) {
		f := function(m, "srv-main-start")
		f.Set("steps", append(List(f, "steps"), py.NewDict("id", "k-srv-main-start-5", "n", "Nasłuchuj", "lane", "api",
			"d", "x", "as", []any{"The same rule."}, "v", "plan")))
	}
	p.model("the step comes back", back)
	p.model("the step is removed again", func(m py.Dict) {
		f, steps := lastStep(t, m)
		f.Set("steps", steps[:len(steps)-1])
	})
	removed = "k-srv-main-start-5@5 removed"
	p.check("a step with an assumption removed for the second time", map[string]string{"t-root": removed, "t-service": removed})
	p.checked("t-root")
	// A step that comes with an assumption binds the task at the root like every task above it.
	p.model("a step with an assumption comes", func(m py.Dict) {
		f := function(m, "web-open")
		f.Set("steps", append(List(f, "steps"), py.NewDict("id", "k-web-open-new", "n", "New", "lane", "web", "d", "x",
			"as", []any{"A rule of the browser."}, "v", "plan")))
	})
	p.check("a step with an assumption added", map[string]string{"t-root": "k-web-open-new@6", "t-service": removed,
		"t-other": "k-web-open-new@6"})
}

func TestEveryElementARefusalNamesCanBeRead(t *testing.T) {
	p := lockedAt(t, []string{"t-function", "unit:f-srv-main-start"}, []string{"t-plain", "payment"},
		[]string{"t-edge", "e-accepted"})
	data, _ := MapData(p.ctx, p.id)
	nodes := Index(List(data, "nodes"))
	// gone is a step as get_rules tells it once it is removed: what it was called and what it last said.
	gone := func(id string, revision int64) string {
		step := Item(nodes, id)
		if len(anyList(step.Value("assumptions"))) == 0 || !py.Truthy(step.Value("description")) {
			t.Fatalf("the model of the test changed: the step %s is %s", id, JSON(step))
		}
		return JSON([]any{py.NewDict("id", id, "label", step.Value("label"), "description", step.Value("description"),
			"removed_revision", revision, "assumptions", step.Value("assumptions"))})
	}
	p.model("a step with an assumption comes", func(m py.Dict) {
		f := function(m, "srv-main-start")
		f.Set("steps", append(List(f, "steps"), py.NewDict("id", "k-srv-main-start-new", "n", "New", "lane", "main", "d", "x",
			"as", []any{"A rule."}, "v", "plan")))
	})
	p.model("the first step is removed", func(m py.Dict) {
		f := function(m, "srv-main-start")
		f.Set("steps", List(f, "steps")[1:])
	})
	p.draft("the assumptions of a plain element and of an arrow change",
		py.NewDict("op", "update", "kind", "node", "id", "payment", "values", py.NewDict("assumptions", []any{"One."})),
		py.NewDict("op", "update", "kind", "edge", "id", "e-accepted", "values", py.NewDict("assumptions", []any{"Two."})))
	p.check("a step came, a step went, a plain element and an arrow changed", map[string]string{
		"t-function": "k-srv-main-start-new@3, k-srv-main-start-1@4 removed", "t-plain": "payment@5", "t-edge": "e-accepted@5"})

	// What the refusal lists, read as it says: the step that is on the map under system, the removed one under
	// removed with what it last said.
	err := p.record("t-function", nil)
	if err == nil || !strings.Contains(err.Error(), "New (k-srv-main-start-new, r3); Wczytaj ustawienia (k-srv-main-start-1, removed in r4). "+
		"Read them with get_rules and ids") {
		t.Fatalf("the refusal: %v", err)
	}
	removed := gone("k-srv-main-start-1", 4)
	for _, ids := range [][]any{{"k-srv-main-start-new", "k-srv-main-start-1"}, {"unit:k-srv-main-start-new", "unit:k-srv-main-start-1"}} {
		read, err := ProjectRules(p.ctx, p.id, RulesQuery{IDs: ids})
		if err != nil {
			t.Fatalf("get_rules with %v: %v", ids, err)
		}
		if got := JSON(read.Value("removed")); got != removed {
			t.Fatalf("get_rules with %v: removed is\n%s\nwant\n%s", ids, got, removed)
		}
		if step := byAddress(anyList(read.Value("system")), "k-srv-main-start-new"); step == nil ||
			JSON(step.Value("assumptions")) != `["A rule."]` {
			t.Fatalf("get_rules with %v: the step that is on the map: %s", ids, JSON(read.Value("system")))
		}
	}
	// The tool answers the same in a page, the removed element as a row of its own.
	page, err := RulesPage(p.ctx, p.id, RulesQuery{IDs: []any{"k-srv-main-start-1"}}, Page{})
	if err != nil || JSON(page.Value("removed")) != removed || JSON(page.Value("rules")) != "[]" ||
		!py.Equal(page.Value("total"), 1) || !py.Equal(page.Value("count"), 1) {
		t.Fatalf("get_rules as a page: %v %s", err, JSON(page))
	}
	read, _ := ProjectRules(p.ctx, p.id, RulesQuery{IDs: []any{"k-srv-main-start-1"}})
	text := RulesMarkdown(p.ctx, read, "", 0)
	if !strings.Contains(text, "- REMOVED in revision 4: `k-srv-main-start-1` Wczytaj ustawienia\n  - "+
		py.Str(anyList(Item(nodes, "k-srv-main-start-1").Value("assumptions"))[0])) {
		t.Fatalf("the removed element as text:\n%s", text)
	}
	// A plain element of the map and an arrow come under elements with what is written on them.
	for id, want := range map[string]string{
		"payment":    `[{"id":"payment","label":"Payment result","assumptions":["One."],"changed_revision":5}]`,
		"e-accepted": `[{"id":"e-accepted","label":"Accepted","assumptions":["Two."],"changed_revision":5}]`} {
		read, err := ProjectRules(p.ctx, p.id, RulesQuery{IDs: []any{id}})
		if err != nil || JSON(read.Value("elements")) != want {
			t.Fatalf("get_rules with %s: %v\n%s\nwant\n%s", id, err, JSON(Get(read, "elements")), want)
		}
		if page, err := RulesPage(p.ctx, p.id, RulesQuery{IDs: []any{id}}, Page{}); err != nil ||
			JSON(page.Value("elements")) != want || !py.Equal(page.Value("total"), 1) {
			t.Fatalf("get_rules with %s as a page: %v %s", id, err, JSON(page))
		}
		if text := RulesMarkdown(p.ctx, read, "", 0); !strings.Contains(text, "· `"+id+"`\n- "+map[string]string{
			"payment": "One.", "e-accepted": "Two."}[id]) {
			t.Fatalf("the element %s as text:\n%s", id, text)
		}
	}
	// A step whose assumptions were cleared before it went: removed says what it took out of the set.
	p.checked("t-function")
	p.model("the assumptions of the last step are cleared", func(m py.Dict) {
		byID(List(function(m, "srv-main-start"), "steps"), "k-srv-main-start-5").Set("as", []any{})
	})
	p.model("the last step is removed", func(m py.Dict) {
		f := function(m, "srv-main-start")
		f.Set("steps", drop(List(f, "steps"), isItem(byID(List(f, "steps"), "k-srv-main-start-5"))))
	})
	p.check("a step cleared and then removed", map[string]string{"t-function": "k-srv-main-start-5@7 removed",
		"t-plain": "payment@5", "t-edge": "e-accepted@5"})
	read, err = ProjectRules(p.ctx, p.id, RulesQuery{IDs: []any{"k-srv-main-start-5"}})
	if want := gone("k-srv-main-start-5", 7); err != nil || JSON(read.Value("removed")) != want {
		t.Fatalf("get_rules with a step cleared and then removed: %v\n%s\nwant\n%s", err, JSON(Get(read, "removed")), want)
	}
	// An id that no element has or had is refused by name, also beside ids that can be read.
	for _, ids := range [][]any{{"k-no-such-step"}, {"k-srv-main-start-1", "unit:k-no-such-step"}} {
		if _, err := ProjectRules(p.ctx, p.id, RulesQuery{IDs: ids}); err == nil ||
			!strings.Contains(err.Error(), py.Str(ids[len(ids)-1])) {
			t.Fatalf("get_rules with %v: %v", ids, err)
		}
	}
}

// The set at the claim is read from the changes the history of the map holds. A history that does not hold them all,
// as of a project written before they were kept or one whose history was cut, leaves the lock with what it sees on
// the map as it is: it never reads a part of the history as the whole.
func TestTheLockWithoutTheChangesOfTheMapInItsHistory(t *testing.T) {
	p := lockedAt(t, []string{"t-from", "unit:f-srv-main-start"}, []string{"t-service", "unit:u-srv"})
	p.model("a step with an assumption moves", moveStep(t, "k-srv-main-start-5", "srv-main-start", "srv-stop"))
	p.model("an assumption of the service changes", func(m py.Dict) {
		Dicts(List(byID(List(m, "services"), "srv"), "as"))[0].Set("t", "The owner changed this service assumption.")
	})
	// without is the project as the store reads it, less what cut takes from its history.
	without := func(cut func(event py.Dict) (drop, strip bool)) py.Dict {
		data, err := MapData(p.ctx, p.id)
		if err != nil {
			t.Fatal(err)
		}
		kept := []any{}
		for _, event := range Dicts(List(data, "history")) {
			drop, strip := cut(event)
			if strip {
				event.Delete("changes")
			}
			if !drop {
				kept = append(kept, event)
			}
		}
		data.Set("history", kept)
		return data
	}
	approved := func(event py.Dict, revision int64) bool {
		return event.Value("event") == "approved" && py.Equal(event.Value("revision"), revision)
	}
	drift := func(data py.Dict) string {
		list, err := TaskDrift(p.ctx, data, readTask(t, p.ctx, p.id, "t-from"))
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, d := range Dicts(list) {
			out = append(out, Str(d, "id")+"@"+py.Str(d.Value("changed_revision")))
		}
		return strings.Join(out, ", ")
	}
	whole := without(func(py.Dict) (bool, bool) { return false, false })
	if got := drift(whole); got != "u-srv@4, k-srv-main-start-5@3" {
		t.Fatalf("with the whole history: %s", got)
	}
	// The move is no longer told: the lock sees the assumption of the service, which the map still tells.
	if got := drift(without(func(event py.Dict) (bool, bool) { return false, approved(event, 3) })); got != "u-srv@4" {
		t.Fatalf("without the changes of revision 3: %s", got)
	}

	// The step moves away and back, so the set is the one from the claim. Read without the first move, the history
	// would tell a step that came; it is not read at all then.
	p = lockedAt(t, []string{"t-from", "unit:f-srv-main-start"})
	p.model("a step with an assumption moves", moveStep(t, "k-srv-main-start-5", "srv-main-start", "srv-stop"))
	p.model("the step moves back", moveStep(t, "k-srv-main-start-5", "srv-stop", "srv-main-start"))
	for name, cut := range map[string]func(event py.Dict) (bool, bool){
		"the whole history":                   func(py.Dict) (bool, bool) { return false, false },
		"without the changes of revision 3":   func(event py.Dict) (bool, bool) { return false, approved(event, 3) },
		"without the event of revision 3":     func(event py.Dict) (bool, bool) { return approved(event, 3), false },
		"a history that begins at revision 4": func(event py.Dict) (bool, bool) { return !approved(event, 4), false },
	} {
		if got := drift(without(cut)); got != "" {
			t.Fatalf("%s: a step that moved away and back: %s", name, got)
		}
	}
}

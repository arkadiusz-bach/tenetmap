package store

import (
	"context"
	"sort"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// What the open tasks change in the logic of the scenarios, and where they meet (TEN-103): like a pull request on
// GitHub says it conflicts before anyone merges, a task says which other open task changes the same step, and a plan
// whose step main changed since it was made says it has to be built again before it is approved.

// TaskScenario is a scenario whose logic an open task changes, by its plan or by the code of its branch.
type TaskScenario struct {
	Scenario string       `json:"scenario"`
	Label    string       `json:"label"`
	Plan     bool         `json:"plan"`
	Code     bool         `json:"code"`
	Touches  []LogicTouch `json:"-"`
	touches  map[string]LogicTouch
}

// TaskConflict is a place two changes touch: another open task (Other its id), or main (Other "") whose code changed
// the step since the task's plan was made.
type TaskConflict struct {
	Task          string       `json:"task"`
	Other         string       `json:"other"`
	OtherLabel    string       `json:"other_label"`
	Scenario      string       `json:"scenario"`
	ScenarioLabel string       `json:"scenario_label"`
	Steps         []LogicTouch `json:"steps"`
	Main          bool         `json:"main"`
	Proposal      string       `json:"proposal,omitempty"`
}

// draftChange is the logic a draft gives a scenario before and after it, from its changes.
func draftChange(p jsonval.Dict, scenario string) (before, after any, ok bool) {
	after, ok = PlanLogic(p, scenario)
	if !ok {
		return nil, nil, false
	}
	return PlanBefore(p, scenario), after, true
}

// scenarioNames are the names of the scenarios of the model, by id.
func scenarioNames(data jsonval.Dict) map[string]string {
	out := map[string]string{}
	units := ElementsToUnits(List(data, "nodes"), List(data, "edges"))
	for _, s := range Dicts(List(units, "scenarios")) {
		name := Str(s, "n")
		if name == "" {
			name = Str(s, "id")
		}
		out[Str(s, "id")] = name
	}
	return out
}

// scenarioLogics are the logic of each scenario in the plan, by id.
func scenarioLogics(data jsonval.Dict) map[string]any {
	out := map[string]any{}
	units := ElementsToUnits(List(data, "nodes"), List(data, "edges"))
	for _, s := range Dicts(List(units, "scenarios")) {
		out[Str(s, "id")] = s.Value("logic")
	}
	return out
}

// livePlan is whether a draft is a task's plan the conflicts look at: waiting for a decision, or approved while the
// task is open.
func livePlan(ctx context.Context, data jsonval.Dict, p jsonval.Dict) bool {
	if !TaskPlan(p) || !taskOpen(ctx, data, p.Value("task_id")) {
		return false
	}
	switch Str(p, "status") {
	case "pending", "changes_requested", "approved":
		return true
	}
	return false
}

// liveCode is whether a draft is the logic of a task's branch the conflicts look at: open, or approved while the task
// waits for the merge.
func liveCode(ctx context.Context, data jsonval.Dict, p jsonval.Dict) bool {
	if !TaskLogic(p) || p.Value("logic_ref") != nil || !taskOpen(ctx, data, p.Value("task_id")) {
		return false
	}
	switch Str(p, "status") {
	case "pending", "changes_requested", "approved":
		return true
	}
	return false
}

// TaskChanges are what the open tasks change, by task: the scenarios with the places their plan and their code touch.
// The code of a branch is compared with the logic of main's code, the plan with the logic it was made on.
func TaskChanges(ctx context.Context, data jsonval.Dict, all []any, main jsonval.Dict) map[string][]*TaskScenario {
	names := scenarioNames(data)
	out := map[string][]*TaskScenario{}
	at := func(task, scenario string) *TaskScenario {
		for _, s := range out[task] {
			if s.Scenario == scenario {
				return s
			}
		}
		s := &TaskScenario{Scenario: scenario, Label: names[scenario], touches: map[string]LogicTouch{}}
		if s.Label == "" {
			s.Label = scenario
		}
		out[task] = append(out[task], s)
		return s
	}
	mainLogic := func(scenario string) (any, bool) {
		if main == nil {
			return nil, false
		}
		code, _ := main.Value("logic").(jsonval.Dict)
		if code == nil {
			return nil, false
		}
		return code.Get(scenario)
	}
	seen := map[string]bool{} // the newest draft of each kind of a task stands for it
	for _, p := range Dicts(all) {
		plan, code := livePlan(ctx, data, p), liveCode(ctx, data, p)
		if !plan && !code {
			continue
		}
		task := jsonval.Str(p.Value("task_id"))
		kind := "plan"
		if code {
			kind = "code"
		}
		for _, c := range Dicts(List(p, "changes")) {
			id := Str(c, "id")
			if Str(c, "kind") != "node" || !strings.HasPrefix(id, "w-") {
				continue
			}
			scenario := strings.TrimPrefix(id, "w-")
			if seen[task+"\x00"+kind+"\x00"+scenario] {
				continue
			}
			before, after, ok := draftChange(p, scenario)
			if !ok {
				continue
			}
			seen[task+"\x00"+kind+"\x00"+scenario] = true
			if code {
				if m, has := mainLogic(scenario); has {
					before = m
				}
			}
			var touches map[string]LogicTouch
			if code {
				// the branch counted from the main it started from, named as on main now
				base := before
				if b, _ := p.Value("logic_base").(jsonval.Dict); b != nil {
					if v, ok := b.Get(scenario); ok && v != nil {
						base = v
					}
				}
				touches = TouchesOnto(before, base, after)
			} else {
				m, _ := mainLogic(scenario)
				touches = TouchesOnto(m, before, after) // a plan made on other plans, named as on main's code
			}
			if len(touches) == 0 {
				continue
			}
			s := at(task, scenario)
			if plan {
				s.Plan = true
			} else {
				s.Code = true
			}
			for k, v := range touches {
				s.touches[k] = v
			}
		}
	}
	for _, list := range out {
		for _, s := range list {
			for _, t := range s.touches {
				s.Touches = append(s.Touches, t)
			}
			sortTouches(s.Touches)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Label < list[j].Label })
	}
	return out
}

// related is whether two tasks are one change: a task and its subtask, or two subtasks of one task (one repository
// each, assumption z-zadanie-jedno-repo).
func related(ctx context.Context, data jsonval.Dict, a, b string) bool {
	ta, err := Task(ctx, data, a)
	if err != nil || ta == nil {
		return false
	}
	tb, err := Task(ctx, data, b)
	if err != nil || tb == nil {
		return false
	}
	pa, pb := Str(ta, "parent"), Str(tb, "parent")
	return pa == b || pb == a || (pa != "" && pa == pb)
}

// PlanConflicts are the places where a task's plan and the System moved apart since the plan was made: an approved
// plan against main's code (the merge of another task changed the same step), a plan waiting for a decision against
// the plan of the System now. A plan whose steps nobody else touched moves on by itself and has none.
func PlanConflicts(ctx context.Context, data jsonval.Dict, all []any, main jsonval.Dict) []TaskConflict {
	names := scenarioNames(data)
	plans := scenarioLogics(data)
	label := func(scenario string) string {
		if l := names[scenario]; l != "" {
			return l
		}
		return scenario
	}
	var out []TaskConflict
	// the approved plans, laid on main's code as the System is built after it: each on the plans made before it
	var code jsonval.Dict
	if main != nil {
		code, _ = main.Value("logic").(jsonval.Dict)
	}
	pinned := PinnedPlans(ctx, data, all)
	if code != nil && len(pinned) > 0 {
		done := map[string]bool{}
		for _, p := range pinned {
			for _, scenario := range PlanScenarios(p) {
				if done[scenario] {
					continue
				}
				done[scenario] = true
				now, has := code.Get(scenario)
				if !has || now == nil {
					continue
				}
				_, folds := FoldPlans(now, pinned, scenario, func(task string) bool {
					return CodeLanded(ctx, data, all, task, scenario, now)
				})
				for _, f := range folds {
					if len(f.Conflicts) > 0 {
						out = append(out, TaskConflict{Task: jsonval.Str(f.Proposal.Value("task_id")), Scenario: scenario,
							ScenarioLabel: label(scenario), Steps: f.Conflicts, Main: true, Proposal: Str(f.Proposal, "id")})
					}
				}
			}
		}
	}
	// a plan waiting for a decision, against the plan of the System now
	seen := map[string]bool{}
	for _, p := range Dicts(all) {
		if !livePlan(ctx, data, p) || Str(p, "status") == "approved" {
			continue
		}
		task := jsonval.Str(p.Value("task_id"))
		for _, scenario := range PlanScenarios(p) {
			if seen[task+"\x00"+scenario] {
				continue
			}
			seen[task+"\x00"+scenario] = true
			before, after, _ := draftChange(p, scenario)
			now, has := plans[scenario]
			if !has || now == nil || before == nil || SameLogic(before, now) || SameLogic(after, now) {
				continue
			}
			if _, conflicts := MergeLogic(before, after, now); len(conflicts) > 0 {
				// the System moved under the draft: by another task's approved plan, or by main's code
				var mainNow any
				if code != nil {
					mainNow, _ = code.Get(scenario)
				}
				mine := TouchesOnto(mainNow, before, after)
				found := false
				for _, q := range pinned {
					other := jsonval.Str(q.Value("task_id"))
					if other == task {
						continue
					}
					qa, ok := PlanLogic(q, scenario)
					if !ok {
						continue
					}
					if steps := LogicOverlap(mine, TouchesOnto(mainNow, PlanBefore(q, scenario), qa)); len(steps) > 0 {
						found = true
						out = append(out, TaskConflict{Task: task, Other: other, OtherLabel: taskLabel(ctx, data, other),
							Scenario: scenario, ScenarioLabel: label(scenario), Steps: steps, Proposal: Str(p, "id")})
					}
				}
				if !found {
					out = append(out, TaskConflict{Task: task, Scenario: scenario, ScenarioLabel: label(scenario), Steps: conflicts,
						Main: true, Proposal: Str(p, "id")})
				}
			}
		}
	}
	return out
}

// taskLabel is the title of a task, empty when it cannot be read.
func taskLabel(ctx context.Context, data jsonval.Dict, id string) string {
	if t, err := Task(ctx, data, id); err == nil && t != nil {
		return Str(t, "label")
	}
	return ""
}

// ProjectConflicts are what the open tasks of a project change and where they conflict: by task, the scenarios it
// changes and its conflicts with other open tasks (both ways) and with main.
func ProjectConflicts(ctx context.Context, projectID string) (jsonval.Dict, error) {
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	all, err := Proposals(ctx, projectID)
	if err != nil {
		return nil, err
	}
	main, err := MainLogic(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return projectConflicts(ctx, data, all, main), nil
}

func projectConflicts(ctx context.Context, data jsonval.Dict, all []any, main jsonval.Dict) jsonval.Dict {
	changes := TaskChanges(ctx, data, all, main)
	byTask := map[string][]TaskConflict{}
	ids := make([]string, 0, len(changes))
	for id := range changes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	label := func(id string) string {
		if t, err := Task(ctx, data, id); err == nil && t != nil {
			return Str(t, "label")
		}
		return ""
	}
	for i, a := range ids {
		for _, b := range ids[i+1:] {
			if related(ctx, data, a, b) {
				continue
			}
			for _, sa := range changes[a] {
				for _, sb := range changes[b] {
					if sa.Scenario != sb.Scenario {
						continue
					}
					steps := LogicOverlap(sa.touches, sb.touches)
					if len(steps) == 0 {
						continue
					}
					byTask[a] = append(byTask[a], TaskConflict{Task: a, Other: b, OtherLabel: label(b), Scenario: sa.Scenario,
						ScenarioLabel: sa.Label, Steps: steps})
					byTask[b] = append(byTask[b], TaskConflict{Task: b, Other: a, OtherLabel: label(a), Scenario: sa.Scenario,
						ScenarioLabel: sa.Label, Steps: LogicOverlap(sb.touches, sa.touches)})
				}
			}
		}
	}
	for _, c := range PlanConflicts(ctx, data, all, main) {
		merged := false
		for i, e := range byTask[c.Task] {
			if !c.Main && e.Other == c.Other && e.Scenario == c.Scenario {
				byTask[c.Task][i].Proposal = c.Proposal // the same meeting, which also holds the waiting plan
				merged = true
			}
		}
		if !merged {
			byTask[c.Task] = append(byTask[c.Task], c)
		}
	}
	tasks := jsonval.NewDict()
	keys := map[string]bool{}
	for id := range changes {
		keys[id] = true
	}
	for id := range byTask {
		keys[id] = true
	}
	sorted := make([]string, 0, len(keys))
	for id := range keys {
		sorted = append(sorted, id)
	}
	sort.Strings(sorted)
	for _, id := range sorted {
		scenarios := []any{}
		for _, s := range changes[id] {
			scenarios = append(scenarios, jsonval.NewDict("id", s.Scenario, "label", s.Label, "plan", s.Plan, "code", s.Code,
				"steps", int64(len(s.Touches))))
		}
		conflicts := []any{}
		for _, c := range byTask[id] {
			steps := []any{}
			for _, s := range c.Steps {
				stepList := []any{}
				for _, n := range s.Steps {
					stepList = append(stepList, n)
				}
				step := jsonval.NewDict("label", s.Label, "steps", stepList, "what", s.What)
				if s.New != "" {
					step.Set("new", s.New)
				}
				steps = append(steps, step)
			}
			entry := jsonval.NewDict("other", c.Other, "other_label", c.OtherLabel, "scenario", c.Scenario,
				"scenario_label", c.ScenarioLabel, "main", c.Main, "steps", steps)
			if c.Proposal != "" {
				entry.Set("proposal", c.Proposal)
			}
			conflicts = append(conflicts, entry)
		}
		tasks.Set(id, jsonval.NewDict("scenarios", scenarios, "conflicts", conflicts))
	}
	return jsonval.NewDict("tasks", tasks)
}

// MainConflicts are a task's conflicts with main (PlanConflicts of its plans), which hold its drafts back.
func MainConflicts(ctx context.Context, data jsonval.Dict, all []any, main jsonval.Dict, task any) []TaskConflict {
	var out []TaskConflict
	for _, c := range PlanConflicts(ctx, data, all, main) {
		if jsonval.Equal(c.Task, jsonval.Str(task)) {
			out = append(out, c)
		}
	}
	return out
}

// ConflictSteps names the steps of conflicts for a message: "krok 3: Policz rabat (Koszyk)".
func ConflictSteps(list []TaskConflict) string {
	var parts []string
	for _, c := range list {
		for _, s := range c.Steps {
			name := s.Label
			if s.What == "added" {
				name = "+" + s.New
				if s.Label != "" {
					name = s.Label + " → +" + s.New
				}
			}
			if len(s.Steps) > 0 {
				name = s.Steps[0] + ". " + name
			}
			parts = append(parts, name+" ("+c.ScenarioLabel+")")
		}
	}
	return strings.Join(parts, ", ")
}

// laneElements are the elements of the System the lanes of a logic stand for, by lane id.
func laneElements(logic any) map[string]string {
	out := map[string]string{}
	if d, _ := logic.(jsonval.Dict); d != nil {
		for _, l := range Dicts(List(d, "lanes")) {
			el := Str(l, "el")
			if el == "" {
				el = Str(l, "id")
			}
			out[Str(l, "id")] = el
		}
	}
	return out
}

// sharedKey is what a node of the logic does wherever it stands: the element of its lane and what it says, so the
// same step of shared code is found in every scenario that runs it.
func sharedKey(n jsonval.Dict, lanes map[string]string) string {
	return strings.Join([]string{lanes[Str(n, "in")], Str(n, "t"), Str(n, "l"), Str(n, "c"), Str(n, "to"), Str(n, "code")}, "\x1f")
}

func walkNodes(nodes []jsonval.Dict, fn func(jsonval.Dict)) {
	for _, n := range nodes {
		fn(n)
		walkNodes(validNodes(n.Value("do")), fn)
		for _, b := range Dicts(asList(n.Value("br"))) {
			walkNodes(validNodes(b.Value("do")), fn)
		}
	}
}

// Elsewhere are the other scenarios of the plan that run a step a change of one scenario's logic touches (shared
// code): [{id, label, steps: [names]}], so a plan draft says that its change reaches them too (TEN-103).
func Elsewhere(data jsonval.Dict, scenario string, before, after any) []any {
	touches := LogicTouches(before, after)
	if len(touches) == 0 {
		return nil
	}
	lanes := laneElements(before)
	wanted := map[string]string{}
	for _, t := range touches {
		if t.node == nil {
			continue
		}
		name := t.Label
		wanted[sharedKey(t.node, lanes)] = name
	}
	names := scenarioNames(data)
	logics := scenarioLogics(data)
	ids := make([]string, 0, len(logics))
	for id := range logics {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := []any{}
	for _, id := range ids {
		if id == scenario || logics[id] == nil {
			continue
		}
		d, _ := logics[id].(jsonval.Dict)
		if d == nil {
			continue
		}
		other := laneElements(d)
		found := map[string]bool{}
		var steps []any
		walkNodes(validNodes(d.Value("nodes")), func(n jsonval.Dict) {
			if name, ok := wanted[sharedKey(n, other)]; ok && !found[name] {
				found[name] = true
				steps = append(steps, name)
			}
		})
		if len(steps) > 0 {
			label := names[id]
			if label == "" {
				label = id
			}
			out = append(out, jsonval.NewDict("id", id, "label", label, "steps", steps))
		}
	}
	return out
}

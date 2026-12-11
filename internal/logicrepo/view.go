package logicrepo

import (
	"context"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// ViewRequest asks for the logic of one scenario from one source, as the view Logic shows it (TEN-72):
//
//	plan   the logic in the accepted map
//	main   the logic of the code on the main branches (logic_main), which the plan takes without a decision
//	task   the logic of a task's branch (Task): its draft, open or approved while the task waits for the merge
//	draft  the logic as one draft (Draft, Version: nil for its newest) would leave it, from a link of its review
//	tasks  the logic of main and, in tasks, that of each task's branch (Tasks; empty: every task with a live draft
//	       of logic), for the view to lay the changes of one or several tasks over main
type ViewRequest struct {
	ProjectID, Scenario, Source string
	Task, Draft, Version        any
	Tasks                       []string
}

// Sources of the view Logic.
var viewSources = map[string]bool{"plan": true, "main": true, "task": true, "draft": true, "tasks": true}

// View is the logic of a scenario from a source and the logic it is compared with (base): a task's branch with
// main (its code, nothing where it does not open the scenario), main and a draft with the plan. Each side names the repository,
// ref and commit it was read at (sources, with the paths of the annotated files of each repository) and its draft.
// choices are what the view can switch to: main when it was generated, and the tasks with a live draft of logic.
func View(ctx context.Context, r ViewRequest) (jsonval.Dict, error) {
	if !viewSources[r.Source] {
		return nil, apperr.Invalidf(i18n.T(ctx, "Unknown source of the logic: give plan, main, task, tasks or draft."))
	}
	if r.Scenario == "" {
		return nil, apperr.Invalidf(i18n.T(ctx, "Give the scenario whose logic to read."))
	}
	unitsAnswer, err := store.Units(ctx, r.ProjectID)
	if err != nil {
		return nil, err
	}
	units, _ := unitsAnswer.Value("units").(jsonval.Dict)
	planLogic := scenarioLogic(units, r.Scenario)
	all, err := store.Proposals(ctx, r.ProjectID)
	if err != nil {
		return nil, err
	}
	data, err := store.MapData(ctx, r.ProjectID)
	if err != nil {
		return nil, err
	}
	// The live drafts of the tasks' logic, newest first: open, or approved while the task waits for its merge.
	open := liveTaskDrafts(ctx, data, all)
	// The tasks' plans of this scenario's logic, newest first: open, or approved while the task is open ("Planned").
	plans := planTaskDrafts(ctx, data, all, r.Scenario)
	planOf := func(task any) jsonval.Dict {
		for _, p := range plans {
			if jsonval.Equal(p.Value("task_id"), task) {
				return p
			}
		}
		return nil
	}
	hasCode := func(task any) bool {
		for _, p := range open {
			if jsonval.Equal(p.Value("task_id"), task) {
				return true
			}
		}
		return false
	}
	main, err := MainLogic(ctx, r.ProjectID)
	if err != nil {
		return nil, err
	}
	plan := jsonval.NewDict("source", "plan", "logic", planLogic, "sources", []any{})
	side := func(source string, task any) (jsonval.Dict, error) {
		if task == nil {
			return mainSide(ctx, r, main, planLogic)
		}
		for _, p := range open {
			if jsonval.Equal(p.Value("task_id"), task) {
				return draftSide(ctx, r, source, p, nil)
			}
		}
		return runSide(ctx, r, source, task, planLogic)
	}
	var shown, base jsonval.Dict
	var each []any // the tasks' logic of the source tasks
	switch r.Source {
	case "plan":
		shown = plan
	case "main":
		if shown, err = side("main", nil); err != nil {
			return nil, err
		}
		base = plan
	case "task":
		if !jsonval.Truthy(r.Task) {
			return nil, apperr.Invalidf(i18n.T(ctx, "Give the task whose branch to read."))
		}
		task, err := store.Task(ctx, data, r.Task)
		if err != nil {
			return nil, err
		}
		if shown, err = side("task", task.Value("id")); err != nil {
			return nil, err
		}
		if base, err = side("main", nil); err != nil {
			return nil, err
		}
	case "tasks":
		// the changes of the tasks are laid over main's code (nothing where its code does not open the scenario)
		if shown, err = side("main", nil); err != nil {
			return nil, err
		}
		base = plan
		ids := r.Tasks
		if len(ids) == 0 {
			seen := map[string]bool{}
			for _, p := range append(append([]jsonval.Dict{}, open...), plans...) {
				if id := p.Value("task_id"); id != nil && !seen[jsonval.Str(id)] {
					seen[jsonval.Str(id)] = true
					ids = append(ids, jsonval.Str(id))
				}
			}
		}
		each = []any{}
		for _, id := range ids {
			task, err := store.Task(ctx, data, id)
			if apperr.Is(err, apperr.NotFound) {
				continue // a task deleted, or a typo in the address: the others still show
			}
			if err != nil {
				return nil, err
			}
			plan := planOf(task.Value("id"))
			var one jsonval.Dict
			if plan != nil && !hasCode(task.Value("id")) {
				// only planned: the plan's logic, no code yet
				one = jsonval.NewDict("source", "plan", "sources", []any{})
			} else if one, err = side("task", task.Value("id")); err != nil {
				return nil, err
			}
			one.Set("kind", "code")
			if plan != nil {
				logic, _ := store.PlanLogic(plan, r.Scenario)
				one.Set("plan_logic", logic)
				one.Set("plan_before", store.PlanBefore(plan, r.Scenario))
				one.Set("plan_proposal", jsonval.NewDict("id", plan.Value("id"), "version", plan.Value("version"),
					"status", plan.Value("status")))
				if !hasCode(task.Value("id")) {
					one.Set("kind", "plan")
					one.Set("logic", ojson.Clone(logic))
				}
			}
			one.Set("task_id", task.Value("id"))
			one.Set("label", store.Str(task, "label"))
			withParent(ctx, data, one, task)
			each = append(each, one)
		}
	case "draft":
		p, err := store.Proposal(ctx, r.Draft, nil, false)
		if err != nil {
			return nil, err
		}
		if shown, err = draftSide(ctx, r, "draft", p, r.Version); err != nil {
			return nil, err
		}
		base = plan
	}
	out := jsonval.NewDict("project_id", r.ProjectID, "scenario", r.Scenario, "source", r.Source, "revision",
		unitsAnswer.Value("revision"))
	for _, key := range []string{"logic", "sources", "proposal", "task_id", "run", "note", "in_code"} {
		if v, ok := shown.Get(key); ok {
			out.Set(key, v)
		}
	}
	if base != nil {
		out.Set("base", base)
	}
	if each != nil {
		out.Set("tasks", each)
	}
	// What the view can switch to.
	tasks := []any{}
	seen := map[string]bool{}
	hasMain := main != nil
	for _, p := range append(append([]jsonval.Dict{}, open...), plans...) {
		id := p.Value("task_id")
		if seen[jsonval.Str(id)] {
			continue
		}
		seen[jsonval.Str(id)] = true
		kind := "code"
		if !hasCode(id) {
			kind = "plan"
		}
		choice := jsonval.NewDict("task_id", id, "label", "", "proposal_id", p.Value("id"), "version", p.Value("version"),
			"kind", kind, "planned", planOf(id) != nil)
		if task, err := store.Task(ctx, data, id); err == nil {
			choice.Set("label", store.Str(task, "label"))
			withParent(ctx, data, choice, task)
		}
		tasks = append(tasks, choice)
	}
	if !hasMain {
		run, err := lastRun(ctx, r.ProjectID, nil)
		if err != nil {
			return nil, err
		}
		hasMain = run != nil
	}
	out.Set("choices", jsonval.NewDict("main", hasMain, "tasks", tasks))
	return out, nil
}

// planTaskDrafts are the tasks' plans that change a scenario's logic, newest first: open (pending, or sent back for
// changes), or approved while their task is open.
func planTaskDrafts(ctx context.Context, data jsonval.Dict, all []any, scenario string) []jsonval.Dict {
	var out []jsonval.Dict
	for _, p := range store.Dicts(all) {
		if !store.TaskPlan(p) {
			continue
		}
		switch jsonval.Str(p.Value("status")) {
		case "pending", "changes_requested", "approved":
		default:
			continue
		}
		if t, err := store.Task(ctx, data, p.Value("task_id")); err != nil || !open(t) {
			continue
		}
		if _, ok := store.PlanLogic(p, scenario); ok {
			out = append(out, p)
		}
	}
	return out
}

// liveTaskDrafts are the drafts of the tasks' logic the view lays over main, newest first: open (pending, or sent
// back for changes), or approved while the task is still open, waiting for the merge that brings it into main.
func liveTaskDrafts(ctx context.Context, data jsonval.Dict, all []any) []jsonval.Dict {
	var out []jsonval.Dict
	for _, p := range store.Dicts(all) {
		if !store.TaskLogic(p) || p.Value("logic_ref") != nil {
			continue
		}
		switch jsonval.Str(p.Value("status")) {
		case "pending", "changes_requested":
		case "approved":
			if t, err := store.Task(ctx, data, p.Value("task_id")); err != nil || !open(t) {
				continue
			}
		default:
			continue
		}
		out = append(out, p)
	}
	return out
}

// mainSide is the logic of a scenario in main's code (logic_main), with the commits it was read at. A project whose
// main was generated before main kept its own logic falls back to its last run, whose logic is the plan's.
func mainSide(ctx context.Context, r ViewRequest, main jsonval.Dict, planLogic any) (jsonval.Dict, error) {
	if main == nil {
		return runSide(ctx, r, "main", nil, planLogic)
	}
	logic, ok := mainScenario(main, r.Scenario)
	out := jsonval.NewDict("source", "main", "logic", logic, "sources", ojson.Clone(main.Value("sources")), "in_code", ok,
		"run", jsonval.NewDict("status", "applied", "created_at", main.Value("created_at")))
	if !ok {
		out.Set("note", i18n.T(ctx, "The code of main does not open this scenario yet: it is only planned."))
	}
	return out, nil
}

// withParent names the parent of a task on its entry: a change across several repositories is a parent task with a
// subtask for each repository (assumption z-zadanie-jedno-repo), and choosing the parent in the view chooses them all.
func withParent(ctx context.Context, data jsonval.Dict, entry, task jsonval.Dict) {
	parent := task.Value("parent")
	if parent == nil || parent == "" {
		return
	}
	entry.Set("parent", parent)
	if p, err := store.Task(ctx, data, parent); err == nil {
		entry.Set("parent_label", store.Str(p, "label"))
	}
}

// lastRun is the newest run of main (task nil) or of a task's branch, a generation before a check or a dry run,
// which keep no logic; nil without one.
func lastRun(ctx context.Context, projectID string, task any) (jsonval.Dict, error) {
	var out jsonval.Dict
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		table, err := store.Row(tx, "SELECT name FROM sqlite_master WHERE type='table' AND name='logic_runs'")
		if err != nil || table == nil {
			return err
		}
		query := "SELECT * FROM logic_runs WHERE project_id=? AND task_id IS NULL"
		args := []any{projectID}
		if task != nil {
			query = "SELECT * FROM logic_runs WHERE project_id=? AND task_id=?"
			args = append(args, jsonval.Str(task))
		}
		row, err := store.Row(tx, query+" ORDER BY kind='generate' DESC, id DESC LIMIT 1", args...)
		if err != nil || row == nil {
			return err
		}
		if src, err := store.Load(store.Str(row, "sources")); err == nil {
			row.Set("sources", src)
		}
		out = row
		return nil
	})
	return out, err
}

// scenarioLogic is the logic of a scenario in a model, nil without one.
func scenarioLogic(units jsonval.Dict, id string) any {
	for _, s := range store.Dicts(store.List(units, "scenarios")) {
		if store.Str(s, "id") == id {
			if v := s.Value("logic"); v != nil {
				return ojson.Clone(v)
			}
		}
	}
	return nil
}

// draftSide is the logic of a scenario as a draft would leave it, with the sources it was generated from.
func draftSide(ctx context.Context, r ViewRequest, source string, p jsonval.Dict, version any) (jsonval.Dict, error) {
	answer, err := store.UnitsDraft(ctx, r.ProjectID, p.Value("id"), version)
	if err != nil {
		return nil, err
	}
	units, _ := answer.Value("units").(jsonval.Dict)
	summary, _ := answer.Value("proposal").(jsonval.Dict)
	versioned := p
	if version != nil {
		if v, err := store.Proposal(ctx, p.Value("id"), version, false); err == nil {
			versioned = v
		}
	}
	sources := versioned.Value("logic_source")
	if sources == nil {
		sources = []any{}
	}
	out := jsonval.NewDict("source", source, "logic", scenarioLogic(units, r.Scenario), "sources", ojson.Clone(sources),
		"proposal", jsonval.NewDict("id", summary.Value("id"), "version", summary.Value("version"), "latest",
			summary.Value("latest"), "status", summary.Value("status"), "author", summary.Value("author"),
			"updated_at", summary.Value("updated_at")))
	if task := p.Value("task_id"); task != nil {
		out.Set("task_id", task)
	}
	return out, nil
}

// runSide is a source without an open draft: the last generation of main or of the task's branch says whether the
// code has the logic of the map (unchanged), or why there is nothing to show.
func runSide(ctx context.Context, r ViewRequest, source string, task, planLogic any) (jsonval.Dict, error) {
	out := jsonval.NewDict("source", source, "logic", nil, "sources", []any{})
	if task != nil {
		out.Set("task_id", task)
	}
	last, err := lastRun(ctx, r.ProjectID, task)
	if err != nil {
		return nil, err
	}
	if last == nil {
		out.Set("note", i18n.T(ctx, "No logic was generated from this code yet. An agent runs logic_generate (with "+
			"task_id for the branch of a task) or tenetmap logic."))
		return out, nil
	}
	out.Set("sources", last.Value("sources"))
	out.Set("run", jsonval.NewDict("id", last.Value("id"), "status", last.Value("status"), "kind", last.Value("kind"),
		"created_at", last.Value("created_at"), "proposal_id", last.Value("proposal_id")))
	switch last.Value("status") {
	case "unchanged", "applied":
		out.Set("logic", planLogic)
		out.Set("note", i18n.T(ctx, "The code gives the planned logic."))
	case "proposed":
		// its draft is no longer open: approved, it is the map's logic now
		if p, err := store.Proposal(ctx, last.Value("proposal_id"), nil, false); err == nil && p.Value("status") == "approved" {
			out.Set("logic", planLogic)
			out.Set("note", i18n.T(ctx, "The draft of the last generation was approved: it is the planned logic now."))
		} else {
			out.Set("note", i18n.T(ctx, "The draft of the last generation was rejected or withdrawn. Generate the logic again."))
		}
	case "failed":
		out.Set("note", i18n.T(ctx, "The last generation found errors in the @logic annotations, so it made no draft. "+
			"logic_check names them."))
	default:
		out.Set("note", i18n.T(ctx, "The last generation was a check or a dry run, which keep no logic. Generate it "+
			"without dry_run."))
	}
	return out, nil
}

package logicrepo

import (
	"context"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// ViewRequest asks for the logic of one scenario from one source, as the view Logic shows it (TEN-72):
//
//	plan   the logic in the accepted map
//	main   the logic of the code on the main branches: the open draft logic_generate made without a task
//	task   the logic of a task's branch (Task): the open draft logic_generate made for the task
//	draft  the logic as one draft (Draft, Version: nil for its newest) would leave it, from a link of its review
//	tasks  the logic of main and, in tasks, that of each task's branch (Tasks; empty: every task with an open draft
//	       of logic), for the view to lay the changes of one or several tasks over main
type ViewRequest struct {
	ProjectID, Scenario, Source string
	Task, Draft, Version        any
	Tasks                       []string
}

// Sources of the view Logic.
var viewSources = map[string]bool{"plan": true, "main": true, "task": true, "draft": true, "tasks": true}

// View is the logic of a scenario from a source and the logic it is compared with (base): a task's branch with
// main (the draft of main, or the map without one), main and a draft with the map. Each side names the repository,
// ref and commit it was read at (sources, with the paths of the annotated files of each repository) and its draft.
// choices are what the view can switch to: main when it was generated, and the tasks with an open draft of logic.
func View(ctx context.Context, r ViewRequest) (py.Dict, error) {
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
	units, _ := unitsAnswer.Value("units").(py.Dict)
	planLogic := scenarioLogic(units, r.Scenario)
	all, err := store.Proposals(ctx, r.ProjectID)
	if err != nil {
		return nil, err
	}
	data, err := store.MapData(ctx, r.ProjectID)
	if err != nil {
		return nil, err
	}
	// The open drafts of logic_generate, newest first.
	var open []py.Dict
	for _, p := range store.Dicts(all) {
		status := py.Str(p.Value("status"))
		if (status == "pending" || status == "changes_requested") && p.Value("logic_source") != nil && p.Value("logic_ref") == nil {
			open = append(open, p)
		}
	}
	plan := py.NewDict("source", "plan", "logic", planLogic, "sources", []any{})
	side := func(source string, task any) (py.Dict, error) {
		for _, p := range open {
			if (task == nil && p.Value("task_id") == nil) || (task != nil && py.Equal(p.Value("task_id"), task)) {
				return draftSide(ctx, r, source, p, nil)
			}
		}
		return runSide(ctx, r, source, task, planLogic)
	}
	var shown, base py.Dict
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
		if !py.Truthy(r.Task) {
			return nil, apperr.Invalidf(i18n.T(ctx, "Give the task whose branch to read."))
		}
		task, err := store.Task(ctx, data, r.Task)
		if err != nil {
			return nil, err
		}
		if shown, err = side("task", task.Value("id")); err != nil {
			return nil, err
		}
		main, err := side("main", nil)
		if err != nil {
			return nil, err
		}
		base = plan
		if main.Value("logic") != nil {
			base = main
		}
	case "tasks":
		// main is what the changes of the tasks are laid over: its logic, else the map's
		if shown, err = side("main", nil); err != nil {
			return nil, err
		}
		if shown.Value("logic") == nil {
			shown = plan
		}
		base = plan
		ids := r.Tasks
		if len(ids) == 0 {
			seen := map[string]bool{}
			for _, p := range open {
				if id := p.Value("task_id"); id != nil && !seen[py.Str(id)] {
					seen[py.Str(id)] = true
					ids = append(ids, py.Str(id))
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
			one, err := side("task", task.Value("id"))
			if err != nil {
				return nil, err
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
	out := py.NewDict("project_id", r.ProjectID, "scenario", r.Scenario, "source", r.Source, "revision",
		unitsAnswer.Value("revision"))
	for _, key := range []string{"logic", "sources", "proposal", "task_id", "run", "note"} {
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
	hasMain := false
	for _, p := range open {
		id := p.Value("task_id")
		if id == nil {
			hasMain = true
			continue
		}
		if seen[py.Str(id)] {
			continue
		}
		seen[py.Str(id)] = true
		choice := py.NewDict("task_id", id, "label", "", "proposal_id", p.Value("id"), "version", p.Value("version"))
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
	out.Set("choices", py.NewDict("main", hasMain, "tasks", tasks))
	return out, nil
}

// withParent names the parent of a task on its entry: a change across several repositories is a parent task with a
// subtask for each repository (assumption z-zadanie-jedno-repo), and choosing the parent in the view chooses them all.
func withParent(ctx context.Context, data py.Dict, entry, task py.Dict) {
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
func lastRun(ctx context.Context, projectID string, task any) (py.Dict, error) {
	var out py.Dict
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		table, err := store.Row(tx, "SELECT name FROM sqlite_master WHERE type='table' AND name='logic_runs'")
		if err != nil || table == nil {
			return err
		}
		query := "SELECT * FROM logic_runs WHERE project_id=? AND task_id IS NULL"
		args := []any{projectID}
		if task != nil {
			query = "SELECT * FROM logic_runs WHERE project_id=? AND task_id=?"
			args = append(args, py.Str(task))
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
func scenarioLogic(units py.Dict, id string) any {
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
func draftSide(ctx context.Context, r ViewRequest, source string, p py.Dict, version any) (py.Dict, error) {
	answer, err := store.UnitsDraft(ctx, r.ProjectID, p.Value("id"), version)
	if err != nil {
		return nil, err
	}
	units, _ := answer.Value("units").(py.Dict)
	summary, _ := answer.Value("proposal").(py.Dict)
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
	out := py.NewDict("source", source, "logic", scenarioLogic(units, r.Scenario), "sources", ojson.Clone(sources),
		"proposal", py.NewDict("id", summary.Value("id"), "version", summary.Value("version"), "latest",
			summary.Value("latest"), "status", summary.Value("status"), "author", summary.Value("author"),
			"updated_at", summary.Value("updated_at")))
	if task := p.Value("task_id"); task != nil {
		out.Set("task_id", task)
	}
	return out, nil
}

// runSide is a source without an open draft: the last generation of main or of the task's branch says whether the
// code has the logic of the map (unchanged), or why there is nothing to show.
func runSide(ctx context.Context, r ViewRequest, source string, task, planLogic any) (py.Dict, error) {
	out := py.NewDict("source", source, "logic", nil, "sources", []any{})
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
	out.Set("run", py.NewDict("id", last.Value("id"), "status", last.Value("status"), "kind", last.Value("kind"),
		"created_at", last.Value("created_at"), "proposal_id", last.Value("proposal_id")))
	switch last.Value("status") {
	case "unchanged":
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

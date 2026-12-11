package logicrepo

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/logicgen"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// The logic of main (TEN-72, assumption z-plan-z-zadania): the code of main is merged, so the server keeps its logic
// as main's, apart from the plan, and writes it into the plan without anyone's decision. The view Code draws main's
// logic; the plan differs from it only where a task plans what the code does not have yet.
//
// logic_main keeps the newest logic of main of each project: the scenarios its code opens with their logic, and the
// repositories, refs and commits it was read from. Like logic_runs it is made when it is first needed.
const mainTable = `CREATE TABLE IF NOT EXISTS logic_main(
    project_id TEXT PRIMARY KEY, logic TEXT NOT NULL, sources TEXT NOT NULL, created_at TEXT NOT NULL,
    pins TEXT NOT NULL DEFAULT '[]')`

// pinsColumn adds to a logic_main made before it the tasks' plans main kept (pins), the drafts whose task closing
// makes main write itself again.
const pinsColumn = `ALTER TABLE logic_main ADD COLUMN pins TEXT NOT NULL DEFAULT '[]'`

// mainBranch is whether a generation reads main: no task and no other ref.
func mainBranch(r Request, task jsonval.Dict) bool {
	return task == nil && !jsonval.Truthy(r.Ref)
}

// codeScenarios are the scenarios of the model the code opens.
func codeScenarios(units jsonval.Dict, res logicgen.Result) []string {
	known := map[string]bool{}
	for _, s := range store.Dicts(store.List(units, "scenarios")) {
		known[store.Str(s, "id")] = true
	}
	var out []string
	for id := range res.Scenarios {
		if known[id] {
			out = append(out, id)
		}
	}
	return out
}

// saveMain keeps the logic of main: each scenario the code opens with its logic as merged into the model, and the
// tasks' plans it kept instead (pins).
func saveMain(ctx context.Context, projectID string, merged jsonval.Dict, scenarios []string, srcs []Source, pins []string) error {
	logic := logicOf(merged, scenarios)
	return store.Quiet(ctx, true, func(tx *store.Tx) error {
		if _, err := tx.Exec(mainTable); err != nil {
			return err
		}
		cols, err := store.Rows(tx, "SELECT name FROM pragma_table_info('logic_main') WHERE name='pins'")
		if err != nil {
			return err
		}
		if len(cols) == 0 {
			if _, err := tx.Exec(pinsColumn); err != nil {
				return err
			}
		}
		_, err = tx.Exec(`INSERT INTO logic_main(project_id,logic,sources,created_at,pins) VALUES(?,?,?,?,?)
            ON CONFLICT(project_id) DO UPDATE SET logic=excluded.logic,sources=excluded.sources,
            created_at=excluded.created_at,pins=excluded.pins`, projectID, store.JSON(logic), store.JSON(toAny(srcs)),
			store.Now(), store.JSON(toAny(pins)))
		return err
	})
}

// MainLogic is the newest logic of main of a project (store.MainLogic), nil before the first generation of main
// under this model.
func MainLogic(ctx context.Context, projectID string) (jsonval.Dict, error) {
	return store.MainLogic(ctx, projectID)
}

// mainScenario is the logic of one scenario in main's code, and whether the code opens it.
func mainScenario(main jsonval.Dict, scenario string) (any, bool) {
	logic, _ := main.Value("logic").(jsonval.Dict)
	if logic == nil {
		return nil, false
	}
	v, ok := logic.Get(scenario)
	if !ok {
		return nil, false
	}
	return ojson.Clone(v), true
}

// applyMain writes the merged model into the plan at once, in the server's name, when it differs from it (the logic
// of a scenario, or the lines of the code items): a draft approved at once, so the history keeps it. An open draft of
// main from before this model is closed. It says whether the plan changed.
func applyMain(ctx context.Context, r Request, merged jsonval.Dict, revision any, srcs []Source, changed []string) (bool, error) {
	var refs []string
	for _, s := range srcs {
		c := s.Commit
		if len(c) > 7 {
			c = c[:7]
		}
		refs = append(refs, s.Repo+"@"+s.Ref+" ("+c+")")
	}
	what := strings.Join(changed, ", ")
	if what == "" {
		what = i18n.T(ctx, "lines of the code")
	}
	reason := i18n.T(ctx, "Logic of main from the code ({source}): {scenarios}.", i18n.P{
		"source": strings.Join(refs, ", "), "scenarios": what})
	answer, err := store.ProposeUnits(ctx, r.ProjectID, merged, WatchActor, reason, revision, true,
		store.ProposeArgs{Fields: jsonval.NewDict("logic_source", toAny(srcs))})
	if err != nil {
		return false, err
	}
	if err := closeMainDrafts(ctx, r.ProjectID); err != nil {
		return false, err
	}
	p, _ := answer.Value("proposal").(jsonval.Dict)
	return p != nil, nil
}

// planMove is a task's plan of a scenario moved onto main's new code by itself: no step of it changed in main since
// the plan was made (TEN-103). planHold is one whose step main changed too: it waits for its task to build it again.
type planMove struct {
	proposal      jsonval.Dict
	scenario      string
	label         string
	before, after any
}

type planHold struct {
	proposal jsonval.Dict
	scenario string
	steps    []store.TaskConflict
}

// keepPlanned lays the approved plans of the open tasks ("Planned · task") over the logic of main's code, for each
// scenario the code opens, and names the scenarios that differ from the code and the plans (pins). The plan waits for
// its task's code: that merge closes the task, and main then writes itself without the pin. The merge of another
// task does not take it away: like git, a plan whose steps main did not change moves onto the new code by itself
// (moves), one that changes a step main changed too is held (holds) and the scenario takes main's code until the
// task builds its plan again on it (TEN-103). Only the newest plan of a task for a scenario counts.
func keepPlanned(ctx context.Context, projectID string, plan, merged jsonval.Dict, scenarios []string) ([]string, []string,
	[]planMove, []planHold, error) {
	all, err := store.Proposals(ctx, projectID)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	data, err := store.MapData(ctx, projectID)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	pinned := store.PinnedPlans(ctx, data, all)
	if len(pinned) == 0 {
		return nil, nil, nil, nil, nil
	}
	into := map[string]jsonval.Dict{}
	for _, s := range store.Dicts(store.List(merged, "scenarios")) {
		into[store.Str(s, "id")] = s
	}
	var kept, pins []string
	var moves []planMove
	var holds []planHold
	for _, id := range scenarios {
		m := into[id]
		if m == nil {
			continue
		}
		// the newest plan of each task for this scenario, oldest first, each on the plans made before it
		code := ojson.Clone(m.Value("logic"))
		cur, folds := store.FoldPlans(code, pinned, id, func(task string) bool {
			return store.CodeLanded(ctx, data, all, task, id, code)
		})
		if len(folds) == 0 {
			continue
		}
		for _, f := range folds {
			if f.Landed {
				continue
			}
			if len(f.Conflicts) > 0 {
				holds = append(holds, planHold{proposal: f.Proposal, scenario: id, steps: []store.TaskConflict{{
					Task: jsonval.Str(f.Proposal.Value("task_id")), Scenario: id, ScenarioLabel: scenarioName(plan, id), Steps: f.Conflicts, Main: true}}})
				continue
			}
			if f.Moved {
				moves = append(moves, planMove{proposal: f.Proposal, scenario: id, label: scenarioName(plan, id), before: f.On, after: ojson.Clone(f.Next)})
			}
			pins = append(pins, store.Str(f.Proposal, "id"))
		}
		if !jsonval.Equal(cur, code) {
			m.Set("logic", cur)
			kept = append(kept, id)
		}
	}
	sort.Strings(kept)
	sort.Strings(pins)
	return kept, slices.Compact(pins), moves, holds, nil
}

// scenarioName is the name of a scenario of a model, its id without one.
func scenarioName(units jsonval.Dict, id string) string {
	for _, s := range store.Dicts(store.List(units, "scenarios")) {
		if store.Str(s, "id") == id {
			if n := store.Str(s, "n"); n != "" {
				return n
			}
		}
	}
	return id
}

// notePlans keeps with each moved plan the logic it stands on now and tells its task, and asks the task of each held
// plan, once for each code of main, to build it again: until then its drafts wait (TEN-103).
func notePlans(ctx context.Context, projectID string, srcs []Source, moves []planMove, holds []planHold) {
	var refs []string
	for _, s := range srcs {
		c := s.Commit
		if len(c) > 7 {
			c = c[:7]
		}
		refs = append(refs, s.Repo+"@"+s.Ref+" ("+c+")")
	}
	sig := strings.Join(refs, ", ")
	for _, mv := range moves {
		if err := store.MarkPlan(ctx, mv.proposal.Value("id"), "rebased", mv.scenario, jsonval.NewDict("before", mv.before,
			"after", mv.after, "at", sig)); err != nil {
			fmt.Fprintf(os.Stderr, "keeping the moved plan %v: %v\n", mv.proposal.Value("id"), err)
			continue
		}
		if err := serverComment(ctx, projectID, mv.proposal.Value("task_id"), "decision", nil,
			i18n.N_("The plan of the scenario {scenario} moved onto the new code of main ({source}) by itself: main "+
				"changed no step it changes."), i18n.P{"scenario": mv.label, "source": sig}); err != nil {
			fmt.Fprintf(os.Stderr, "telling task %v of its moved plan: %v\n", mv.proposal.Value("task_id"), err)
		}
	}
	for _, h := range holds {
		if store.ConflictNoted(h.proposal, h.scenario) == sig {
			continue
		}
		var mentions []string
		data, err := store.MapData(ctx, projectID)
		if err == nil {
			if t, err := store.Task(ctx, data, h.proposal.Value("task_id")); err == nil && t != nil && store.Str(t, "owner") != "" {
				mentions = []string{store.Str(t, "owner")}
			}
		}
		if err := serverComment(ctx, projectID, h.proposal.Value("task_id"), "finding", mentions,
			i18n.N_("⚠ Conflict with main after a merge ({source}): {steps}. Main changed the same steps as the "+
				"plan of this task, so the scenario takes main's code for now and the drafts of this task wait. Build the plan "+
				"again on the logic of main and send it as a new draft for this task."), i18n.P{"source": sig,
				"steps": store.ConflictSteps(h.steps)}); err != nil {
			fmt.Fprintf(os.Stderr, "telling task %v of its conflict: %v\n", h.proposal.Value("task_id"), err)
			continue
		}
		if err := store.MarkPlan(ctx, h.proposal.Value("id"), "conflict_noted", h.scenario, sig); err != nil {
			fmt.Fprintf(os.Stderr, "keeping the conflict of %v: %v\n", h.proposal.Value("id"), err)
		}
	}
}

// serverComment writes the server's comment on a task: its text in English, as agents read it, and its template and
// parameters for the interface to show in the reader's language (TEN-103).
func serverComment(ctx context.Context, projectID string, task any, kind string, mentions []string, text string,
	params i18n.P) error {
	english := i18n.T(i18n.With(ctx, "en"), text, params)
	_, err := store.CommentTask(ctx, projectID, task, WatchActor, english, store.Comment{Kind: kind, Mentions: mentions,
		Local: &store.Local{Text: text, Params: params}})
	return err
}

// closeMainDrafts rejects the open drafts of main's logic made before main refreshed itself.
func closeMainDrafts(ctx context.Context, projectID string) error {
	for {
		p, err := openLogicDraft(ctx, projectID, nil)
		if err != nil || p == nil {
			return err
		}
		note := i18n.T(ctx, "The logic of main refreshes itself now: the code is merged, so no one decides it.")
		if _, err := store.Decide(ctx, p.Value("id"), p.Value("version"), "reject", WatchActor, note, false); err != nil {
			return err
		}
	}
}

// scenarioLogics are the logic of each scenario in the plan of a project, by id.
func scenarioLogics(data jsonval.Dict) map[string]any {
	out := map[string]any{}
	units := store.ElementsToUnits(store.List(data, "nodes"), store.List(data, "edges"))
	for _, s := range store.Dicts(store.List(units, "scenarios")) {
		out[store.Str(s, "id")] = s.Value("logic")
	}
	return out
}

// planAfter is the logic a task's plan gives a scenario, nil when it gives none.
func planAfter(d jsonval.Dict, id string) any {
	v, _ := store.PlanLogic(d, id)
	return v
}

// moveWaitingPlans writes each task's plan that waits for a decision again on the System as it is now, after main
// wrote itself: a draft of single elements is refreshed from its operations, and the logic of a scenario main changed
// since merges with it when they touch different steps (TEN-103). A plan that touches a step main changed too stays
// as it was: its conflict shows on the task and its approval waits (store.PlanConflicts), and its task is told once.
func moveWaitingPlans(ctx context.Context, projectID string, srcs []Source) error {
	all, err := store.Proposals(ctx, projectID)
	if err != nil {
		return err
	}
	data, err := store.MapData(ctx, projectID)
	if err != nil {
		return err
	}
	revision := data.Value("revision")
	for _, p := range store.Dicts(all) {
		if p.Value("status") != "pending" || !store.TaskPlan(p) || p.Value("unit_operations") == nil {
			continue
		}
		if t, err := store.Task(ctx, data, p.Value("task_id")); err != nil || !open(t) {
			continue
		}
		if jsonval.Equal(p.Value("base_revision"), revision) || len(store.PlanScenarios(p)) == 0 {
			continue
		}
		// whether main's code changed a scenario of the plan: only then the task hears of it
		touched := false
		now := scenarioLogics(data)
		for _, sc := range store.PlanScenarios(p) {
			if !store.SameLogic(store.PlanBefore(p, sc), now[sc]) {
				touched = true
			}
		}
		_, err := store.Decide(ctx, p.Value("id"), p.Value("version"), "rebase", WatchActor, "", false)
		short := store.Str(p, "id")
		if len(short) > 8 {
			short = short[:8]
		}
		if err == nil && !touched {
			continue
		}
		if err == nil {
			if err := serverComment(ctx, projectID, p.Value("task_id"), "decision", nil,
				i18n.N_("The draft of the plan {draft} was written again on the System after main's new code by "+
					"itself: main changed no step it changes."), i18n.P{"draft": short}); err != nil {
				fmt.Fprintf(os.Stderr, "telling task %v of its moved draft: %v\n", p.Value("task_id"), err)
			}
			continue
		}
		if !apperr.Is(err, apperr.Conflict) {
			fmt.Fprintf(os.Stderr, "moving the draft %v: %v\n", p.Value("id"), err)
			continue
		}
		sig := jsonval.Str(revision)
		if store.ConflictNoted(p, "*") == sig {
			continue
		}
		var mentions []string
		if t, err := store.Task(ctx, data, p.Value("task_id")); err == nil && store.Str(t, "owner") != "" {
			mentions = []string{store.Str(t, "owner")}
		}
		if err := serverComment(ctx, projectID, p.Value("task_id"), "finding", mentions,
			i18n.N_("⚠ The draft of the plan {draft} conflicts with the System after main's new code: {error} "+
				"Its approval waits until the task sends the plan again, built on the logic now."), i18n.P{"draft": short,
				"error": err.Error()}); err == nil {
			_ = store.MarkPlan(ctx, p.Value("id"), "conflict_noted", "*", sig)
		}
	}
	return nil
}

package logicrepo

import (
	"context"
	"sort"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/logicgen"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// The logic of main (TEN-72, assumption z-plan-z-zadania): the code of main is merged, so the server keeps its logic
// as main's, apart from the plan, and writes it into the plan without anyone's decision. The view Code draws main's
// logic; the plan differs from it only where a task plans what the code does not have yet.
//
// logic_main keeps the newest logic of main of each project: the scenarios its code opens with their logic, and the
// repositories, refs and commits it was read from. Like logic_runs it is made when it is first needed.
const mainTable = `CREATE TABLE IF NOT EXISTS logic_main(
    project_id TEXT PRIMARY KEY, logic TEXT NOT NULL, sources TEXT NOT NULL, created_at TEXT NOT NULL)`

// mainBranch is whether a generation reads main: no task and no other ref.
func mainBranch(r Request, task py.Dict) bool {
	return task == nil && !py.Truthy(r.Ref)
}

// codeScenarios are the scenarios of the model the code opens.
func codeScenarios(units py.Dict, res logicgen.Result) []string {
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

// saveMain keeps the logic of main: each scenario the code opens with its logic as merged into the model.
func saveMain(ctx context.Context, projectID string, merged py.Dict, scenarios []string, srcs []Source) error {
	logic := logicOf(merged, scenarios)
	return store.Quiet(ctx, true, func(tx *store.Tx) error {
		if _, err := tx.Exec(mainTable); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO logic_main(project_id,logic,sources,created_at) VALUES(?,?,?,?)
            ON CONFLICT(project_id) DO UPDATE SET logic=excluded.logic,sources=excluded.sources,
            created_at=excluded.created_at`, projectID, store.JSON(logic), store.JSON(toAny(srcs)), store.Now())
		return err
	})
}

// MainLogic is the newest logic of main of a project (store.MainLogic), nil before the first generation of main
// under this model.
func MainLogic(ctx context.Context, projectID string) (py.Dict, error) {
	return store.MainLogic(ctx, projectID)
}

// mainScenario is the logic of one scenario in main's code, and whether the code opens it.
func mainScenario(main py.Dict, scenario string) (any, bool) {
	logic, _ := main.Value("logic").(py.Dict)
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
func applyMain(ctx context.Context, r Request, merged py.Dict, revision any, srcs []Source, changed []string) (bool, error) {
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
		store.ProposeArgs{Fields: py.NewDict("logic_source", toAny(srcs))})
	if err != nil {
		return false, err
	}
	if err := closeMainDrafts(ctx, r.ProjectID); err != nil {
		return false, err
	}
	p, _ := answer.Value("proposal").(py.Dict)
	return p != nil, nil
}

// keepPlanned puts back into the merged model the plan's logic of each scenario the code opens whose plan differs
// from the logic main had before (a person approved a plan for it since) while main's code of it did not change
// (no merge touched it yet), and names those scenarios. A merge that changes the scenario's code brings the code in:
// the planned work came. Before the first logic of main nothing is kept: the plan was the code's then.
func keepPlanned(ctx context.Context, projectID string, plan, merged py.Dict, scenarios []string) ([]string, error) {
	prev, err := store.MainLogic(ctx, projectID)
	if err != nil || prev == nil {
		return nil, err
	}
	planned := map[string]py.Dict{}
	for _, s := range store.Dicts(store.List(plan, "scenarios")) {
		planned[store.Str(s, "id")] = s
	}
	into := map[string]py.Dict{}
	for _, s := range store.Dicts(store.List(merged, "scenarios")) {
		into[store.Str(s, "id")] = s
	}
	var kept []string
	for _, id := range scenarios {
		was, ok := mainScenario(prev, id)
		p, m := planned[id], into[id]
		if !ok || p == nil || m == nil || p.Value("logic") == nil || py.Equal(p.Value("logic"), was) ||
			!py.Equal(m.Value("logic"), was) {
			continue
		}
		m.Set("logic", ojson.Clone(p.Value("logic")))
		kept = append(kept, id)
	}
	sort.Strings(kept)
	return kept, nil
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

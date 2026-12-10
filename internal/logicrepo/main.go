package logicrepo

import (
	"context"
	"slices"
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
    project_id TEXT PRIMARY KEY, logic TEXT NOT NULL, sources TEXT NOT NULL, created_at TEXT NOT NULL,
    pins TEXT NOT NULL DEFAULT '[]')`

// pinsColumn adds to a logic_main made before it the tasks' plans main kept (pins), the drafts whose task closing
// makes main write itself again.
const pinsColumn = `ALTER TABLE logic_main ADD COLUMN pins TEXT NOT NULL DEFAULT '[]'`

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

// saveMain keeps the logic of main: each scenario the code opens with its logic as merged into the model, and the
// tasks' plans it kept instead (pins).
func saveMain(ctx context.Context, projectID string, merged py.Dict, scenarios []string, srcs []Source, pins []string) error {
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

// keepPlanned puts back into the merged model the plan's logic of each scenario the code opens that an open task's
// approved plan changes ("Planned · task"), and names those scenarios and the plans (pins). The plan waits for that
// task's code: its merge closes the task, and main then writes itself without the pin; the merge of another task does
// not take it away.
func keepPlanned(ctx context.Context, projectID string, plan, merged py.Dict, scenarios []string) ([]string, []string, error) {
	all, err := store.Proposals(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	data, err := store.MapData(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	pinned := store.PinnedPlans(ctx, data, all)
	if len(pinned) == 0 {
		return nil, nil, nil
	}
	planned := map[string]py.Dict{}
	for _, s := range store.Dicts(store.List(plan, "scenarios")) {
		planned[store.Str(s, "id")] = s
	}
	into := map[string]py.Dict{}
	for _, s := range store.Dicts(store.List(merged, "scenarios")) {
		into[store.Str(s, "id")] = s
	}
	var kept, pins []string
	seen := map[string]bool{}
	for _, id := range scenarios {
		p, m := planned[id], into[id]
		if p == nil || m == nil || p.Value("logic") == nil {
			continue
		}
		for _, d := range pinned {
			if _, ok := store.PlanLogic(d, id); !ok {
				continue
			}
			if !py.Equal(p.Value("logic"), m.Value("logic")) && !seen[id] {
				m.Set("logic", ojson.Clone(p.Value("logic")))
				kept = append(kept, id)
				seen[id] = true
			}
			if seen[id] {
				pins = append(pins, store.Str(d, "id"))
			}
		}
	}
	sort.Strings(kept)
	sort.Strings(pins)
	return kept, slices.Compact(pins), nil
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

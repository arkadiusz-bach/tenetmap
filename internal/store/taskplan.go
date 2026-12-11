package store

import (
	"context"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// The plan of a task (TEN-72): a draft of the plan or the model sent for a task stays pinned to it once approved,
// "Planned · task", until the task closes. Code for it on the task's branch shows as "In the code · branch" (the
// task's logic, TaskLogic); the merge brings it into main, which writes itself; a canceled task takes its plan back.

// TaskPlan is whether a draft is a task's plan: sent for a task, not generated from code.
func TaskPlan(item jsonval.Dict) bool {
	// an assumption from the answer to a question is never a task's plan (it has no task; older ones may name one)
	return item.Value("logic_source") == nil && item.Value("from_question") == nil && jsonval.Truthy(item.Value("task_id"))
}

// taskOpen is whether a task of the map is still open: not done, canceled or deleted.
func taskOpen(ctx context.Context, data jsonval.Dict, id any) bool {
	t, err := Task(ctx, data, id)
	return err == nil && t != nil && !TaskClosed(t.Value("status")) && !jsonval.Truthy(t.Value("deleted_at"))
}

// PinnedPlans are the approved plans of the open tasks among the drafts, newest first.
func PinnedPlans(ctx context.Context, data jsonval.Dict, all []any) []jsonval.Dict {
	var out []jsonval.Dict
	for _, p := range Dicts(all) {
		if p.Value("status") == "approved" && TaskPlan(p) && taskOpen(ctx, data, p.Value("task_id")) {
			out = append(out, p)
		}
	}
	return out
}

// rebasedOf is the plan of a scenario moved onto a newer main by the server (MoveTaskPlans, TEN-103): the logic it was
// moved onto (before) and the plan on it (after), kept with the approved draft.
func rebasedOf(p jsonval.Dict, scenario string) jsonval.Dict {
	all, _ := p.Value("rebased").(jsonval.Dict)
	if all == nil {
		return nil
	}
	one, _ := all.Value(scenario).(jsonval.Dict)
	return one
}

// PlanLogic is the logic a task's plan gives a scenario, when it changes it: the scenario's logic after the draft, or
// after the plan moved onto a newer main.
func PlanLogic(p jsonval.Dict, scenario string) (any, bool) {
	if r := rebasedOf(p, scenario); r != nil {
		return ojson.Clone(r.Value("after")), true
	}
	for _, c := range Dicts(List(p, "changes")) {
		if Str(c, "kind") != "node" || Str(c, "id") != "w-"+scenario {
			continue
		}
		logicOf := func(key string) any {
			node, _ := c.Value(key).(jsonval.Dict)
			if node == nil {
				return nil
			}
			unit, _ := node.Value("unit").(jsonval.Dict)
			if unit == nil {
				return nil
			}
			return unit.Value("logic")
		}
		after := logicOf("after")
		if after == nil || sameJSON(logicOf("before"), after) {
			return nil, false
		}
		return ojson.Clone(after), true
	}
	return nil, false
}

// PlanBefore is the logic of a scenario a task's plan was made on (the "before" of its change), nil for a scenario
// the plan gives logic first. The view Code counts and marks a plan against it, so a task shows its own change and
// not another task's plan approved before it (TEN-72).
func PlanBefore(p jsonval.Dict, scenario string) any {
	if r := rebasedOf(p, scenario); r != nil {
		return ojson.Clone(r.Value("before"))
	}
	for _, c := range Dicts(List(p, "changes")) {
		if Str(c, "kind") != "node" || Str(c, "id") != "w-"+scenario {
			continue
		}
		node, _ := c.Value("before").(jsonval.Dict)
		if node == nil {
			return nil
		}
		unit, _ := node.Value("unit").(jsonval.Dict)
		if unit == nil {
			return nil
		}
		return ojson.Clone(unit.Value("logic"))
	}
	return nil
}

// PlanScenarios are the scenarios whose logic a task's plan changes.
func PlanScenarios(p jsonval.Dict) []string {
	var out []string
	for _, c := range Dicts(List(p, "changes")) {
		id := Str(c, "id")
		if Str(c, "kind") == "node" && strings.HasPrefix(id, "w-") {
			if _, ok := PlanLogic(p, strings.TrimPrefix(id, "w-")); ok {
				out = append(out, strings.TrimPrefix(id, "w-"))
			}
		}
	}
	return out
}

// revertChanges is the map as it was before a draft's changes, where they still stand: each element the draft
// changed that is now as the draft left it goes back to how it was before. It returns the map so turned back and the
// operations that turn it back; an element someone changed since keeps its newer state.
func revertChanges(ctx context.Context, data jsonval.Dict, changes []jsonval.Dict) (jsonval.Dict, []any) {
	base := CopyDict(data)
	var adds, updates, removes []any
	tables := map[string]jsonval.Dict{}
	fields := map[string]string{"node": "nodes", "edge": "edges"}
	for kind, field := range fields {
		tables[kind] = Index(List(base, field))
	}
	for _, c := range changes {
		kind := Str(c, "kind")
		table := tables[kind]
		if table == nil {
			continue // a task's anchors are not part of the plan
		}
		id := Str(c, "id")
		before, _ := c.Value("before").(jsonval.Dict)
		after, _ := c.Value("after").(jsonval.Dict)
		var now jsonval.Dict
		if Has(table, id) {
			now = Item(table, id)
		}
		if !sameJSON(now, after) {
			continue
		}
		values := func() jsonval.Dict {
			out := jsonval.NewDict()
			allowed := allowedFields(kind)
			for _, k := range before.Keys() {
				if k != "id" && allowed[k] {
					out.Set(k, ojson.Clone(before.Value(k)))
				}
			}
			if now != nil {
				for _, k := range now.Keys() {
					if k != "id" && allowed[k] && !Has(before, k) {
						out.Set(k, nil)
					}
				}
			}
			return out
		}
		switch {
		case before == nil:
			table.Delete(id)
			removes = append([]any{jsonval.NewDict("op", "remove", "kind", kind, "id", id)}, removes...)
		case now == nil:
			table.Set(id, ojson.Clone(before))
			adds = append(adds, jsonval.NewDict("op", "add", "kind", kind, "id", id, "values", values()))
		default:
			updates = append(updates, jsonval.NewDict("op", "update", "kind", kind, "id", id, "values", values()))
			table.Set(id, ojson.Clone(before))
		}
	}
	for kind, field := range fields {
		list := []any{}
		for _, k := range tables[kind].Keys() {
			list = append(list, tables[kind].Value(k))
		}
		base.Set(field, list)
	}
	ops := append(append(adds, updates...), removes...)
	return base, ops
}

// RevertTaskPlans takes back the approved plans of a canceled task, newest first, where they still stand: a draft
// approved at once in the server's name, so the history keeps it. It names the drafts it took back, and those it
// left because everything they changed was changed again since (kept).
func RevertTaskPlans(ctx context.Context, projectID string, taskID any, actor string) (done, kept []string, err error) {
	all, err := Proposals(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range Dicts(all) {
		if p.Value("status") != "approved" || !TaskPlan(p) || !jsonval.Equal(p.Value("task_id"), taskID) {
			continue
		}
		data, err := MapData(ctx, projectID)
		if err != nil {
			return done, kept, err
		}
		_, ops := revertChanges(ctx, data, Dicts(List(p, "changes")))
		if len(ops) == 0 {
			kept = append(kept, Str(p, "id"))
			continue
		}
		reason := t(ctx, "The plan of the canceled task {task} taken back: {reason}", i18n.P{"task": taskID, "reason": p.Value("reason")})
		draft, err := Propose(ctx, projectID, data.Value("revision"), ops, actor, reason, ProposeArgs{})
		if err != nil {
			return done, kept, err
		}
		if _, err := Decide(ctx, draft.Value("id"), draft.Value("version"), "approve", actor,
			t(ctx, "The task was canceled, so its plan is taken back."), true); err != nil {
			return done, kept, err
		}
		done = append(done, Str(p, "id"))
	}
	return done, kept, nil
}

// MarkPlan keeps a value by scenario with the newest version of a task's plan, under key: "rebased" (the plan moved
// onto a newer main, {before, after, at}) or "conflict_noted" (the main the task was told it conflicts with). The
// version keeps it beside what was decided; nothing in the System changes.
func MarkPlan(ctx context.Context, proposalID any, key, scenario string, value any) error {
	return Quiet(ctx, true, func(tx *Tx) error {
		row, err := Row(tx, "SELECT version FROM proposals WHERE id=?", jsonval.Str(proposalID))
		if err != nil || row == nil {
			return err
		}
		body, err := Row(tx, "SELECT body FROM versions WHERE proposal_id=? AND number=?", jsonval.Str(proposalID), sqlArg(row.Value("version")))
		if err != nil || body == nil {
			return err
		}
		item, err := LoadDict(Str(body, "body"))
		if err != nil {
			return err
		}
		all, _ := item.Value(key).(jsonval.Dict)
		if all == nil {
			all = jsonval.NewDict()
		}
		all.Set(scenario, value)
		item.Set(key, all)
		_, err = tx.Exec("UPDATE versions SET body=? WHERE proposal_id=? AND number=?", JSON(item), jsonval.Str(proposalID),
			sqlArg(row.Value("version")))
		return err
	})
}

// ConflictNoted is the main a task's plan of a scenario was last told it conflicts with ("" when never).
func ConflictNoted(p jsonval.Dict, scenario string) string {
	all, _ := p.Value("conflict_noted").(jsonval.Dict)
	if all == nil {
		return ""
	}
	return jsonval.Str(all.Value(scenario))
}

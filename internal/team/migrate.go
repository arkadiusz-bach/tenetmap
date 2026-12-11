package team

// The move of a project into the System: the model by services and the links of the map's product functions go in
// as one draft of the map, approved at once when asked; then every task pinned to a linked element gets the System
// addresses beside its anchors, so its work shows in the System. Nothing is removed. The counts of tasks and
// assumptions before and after come back with the result.

import (
	"context"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// MigrateToSystem moves a project into the System. units nil takes the model the project has; links names, for
// elements of the map, the System addresses that carry them out.
func MigrateToSystem(ctx context.Context, projectID string, units any, links map[string][]string, actor, reason any,
	approve bool) (jsonval.Dict, error) {
	model, ok := units.(jsonval.Dict)
	if !ok || model == nil {
		current, err := store.Units(ctx, projectID)
		if err != nil {
			return nil, err
		}
		if current.Value("source") == "map" {
			return nil, conflict(ctx, "The project is already in the System.")
		}
		model, _ = current.Value("units").(jsonval.Dict)
	}
	before, err := counts(ctx, projectID)
	if err != nil {
		return nil, err
	}
	draft, err := store.ProposeSystem(ctx, projectID, model, links, actor, reason, approve)
	if err != nil {
		return nil, err
	}
	pinned := int64(0)
	if draft.Value("status") == "approved" {
		err = write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
			for _, task := range store.Dicts(store.List(data, "tasks")) {
				anchors := store.StrList(task.Value("anchors"))
				have := map[string]bool{}
				for _, a := range anchors {
					have[a] = true
				}
				added := []any{}
				for _, a := range anchors {
					for _, address := range links[a] {
						anchor := store.UnitAnchorPrefix + address
						if !have[anchor] {
							have[anchor] = true
							added = append(added, anchor)
						}
					}
				}
				if len(added) == 0 {
					continue
				}
				list := []any{}
				for _, a := range anchors {
					list = append(list, a)
				}
				task.Set("anchors", append(list, added...))
				pinned++
			}
			if pinned == 0 {
				return nil
			}
			store.History(data, "tasks_pinned_to_system", actor, "proposal_id", draft.Value("id"), "count", pinned)
			return store.Save(tx, data)
		})
		if err != nil {
			return nil, err
		}
	}
	after, err := counts(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return jsonval.NewDict("project_id", projectID, "proposal", draft, "tasks_pinned", pinned, "before", before,
		"after", after), nil
}

func counts(ctx context.Context, projectID string) (jsonval.Dict, error) {
	out, err := store.AssumptionCounts(ctx, projectID)
	if err != nil {
		return nil, err
	}
	data, err := store.MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	open := 0
	tasks := store.Dicts(store.List(data, "tasks"))
	for _, task := range tasks {
		if task.Value("status") != "done" {
			open++
		}
	}
	out.Set("tasks", int64(len(tasks)))
	out.Set("open_tasks", int64(open))
	out.Set("revision", data.Value("revision"))
	return out, nil
}

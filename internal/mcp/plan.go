package mcp

import (
	"context"

	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

// projectPlan is what the project works towards now (team.Plan, measured against the server's day), which get_inbox
// hands an agent under plan; {} when the project has no plan.
func projectPlan(ctx context.Context, project string) (py.Dict, error) {
	data, err := store.MapData(ctx, project)
	if err != nil {
		return nil, err
	}
	return team.Plan(data, team.Today()), nil
}

// withTaskPlan adds to an answer about a task (res, a copy when it changes) where the task stands in the project's
// plan (team.TaskPlan): the cycle and the milestone it carries, as long as the project still has them.
func withTaskPlan(ctx context.Context, project string, res, task py.Dict) (py.Dict, error) {
	if store.Str(task, "cycle") == "" && store.Str(task, "milestone") == "" {
		return res, nil // most tasks: the document need not be read again
	}
	data, err := store.MapData(ctx, project)
	if err != nil {
		return nil, err
	}
	if plan := team.TaskPlan(data, task); plan.Len() > 0 {
		out := copyDict(res)
		setReadExtra(out, "plan", plan)
		return out, nil
	}
	return res, nil
}

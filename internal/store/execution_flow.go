package store

import (
	"context"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// Check the finished model so a draft can add a step and the connections to it in either order.
func checkExecutionFlow(ctx context.Context, units py.Dict) error {
	for _, function := range Dicts(List(units, "functions")) {
		if err := checkStepConnections(ctx, function); err != nil {
			return err
		}
	}
	for _, meeting := range Dicts(List(units, "sync")) {
		mode := meeting.Value("mode")
		if mode != nil && mode != "spawn" {
			return invalid(ctx, "The mode of meeting point {meeting} must be spawn when set.",
				i18n.P{"meeting": "s-" + Str(meeting, "id")})
		}
	}
	return nil
}

func checkStepConnections(ctx context.Context, function py.Dict) error {
	id := Str(function, "id")
	steps := Dicts(List(function, "steps"))
	var addresses map[string]bool
	for i, step := range steps {
		raw := step.Value("next")
		if raw == nil {
			continue // In older models the steps follow their order in the function.
		}
		from := stepAddress(id, step, i)
		connections, ok := raw.([]any)
		if !ok {
			return invalid(ctx, "The field next of step {step} must be a list of connections.", i18n.P{"step": from})
		}
		if len(connections) == 0 {
			continue // An explicit empty list ends the path.
		}
		if addresses == nil {
			addresses = make(map[string]bool, len(steps))
			for j, other := range steps {
				addresses[stepAddress(id, other, j)] = true
			}
		}
		seen := map[string]bool{}
		for j, raw := range connections {
			connection, _ := raw.(py.Dict)
			to := Str(connection, "to")
			if !stepIDForm.MatchString(to) {
				return invalid(ctx, "Connection {connection} of step {step} needs to with a step address.",
					i18n.P{"connection": j + 1, "step": from})
			}
			params := i18n.P{"step": from, "to": to}
			if !addresses[to] {
				return invalid(ctx, "The connection from {step} to {to} must point to a step of the same function.", params)
			}
			if seen[to] {
				return invalid(ctx, "Step {step} connects more than once to {to}.", params)
			}
			if label, has := connection.Get("label"); has {
				if _, ok := label.(string); !ok {
					return invalid(ctx, "The label of the connection from {step} to {to} must be text.", params)
				}
			}
			seen[to] = true
		}
	}
	return nil
}

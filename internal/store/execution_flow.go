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
		for i, step := range Dicts(List(function, "steps")) {
			if err := checkStepFlow(ctx, stepAddress(Str(function, "id"), step, i), step.Value("flow")); err != nil {
				return err
			}
		}
	}
	for _, meeting := range Dicts(List(units, "sync")) {
		mode := meeting.Value("mode")
		if mode != nil && mode != "spawn" {
			return invalid(ctx, "The mode of meeting point {meeting} must be spawn when set.",
				i18n.P{"meeting": "s-" + Str(meeting, "id")})
		}
	}
	return checkScenarioExecutions(ctx, units)
}

// A scenario can show one thread's execution as an ordered set of its functions.
func checkScenarioExecutions(ctx context.Context, units py.Dict) error {
	var threads map[string]string
	for _, scenario := range Dicts(List(units, "scenarios")) {
		raw := scenario.Value("execution")
		if raw == nil {
			continue
		}
		ids := anyList(raw)
		address := "w-" + Str(scenario, "id")
		if len(ids) == 0 {
			return invalid(ctx, "The execution of scenario {scenario} must be a non-empty list of function IDs.",
				i18n.P{"scenario": address})
		}
		if threads == nil {
			threads = executionFunctionThreads(units)
		}
		seen := map[string]bool{}
		var thread string
		for _, rawID := range ids {
			id, ok := rawID.(string)
			if !ok || id == "" {
				return invalid(ctx, "The execution of scenario {scenario} must be a non-empty list of function IDs.",
					i18n.P{"scenario": address})
			}
			home := threads[id]
			params := i18n.P{"scenario": address, "function": id}
			if home == "" {
				return invalid(ctx, "The execution of scenario {scenario} names an unknown function: {function}.", params)
			}
			if seen[id] {
				return invalid(ctx, "Function {function} occurs more than once in the execution of scenario {scenario}.", params)
			}
			if thread != "" && home != thread {
				return invalid(ctx, "The functions in the execution of scenario {scenario} must belong to the same thread.",
					i18n.P{"scenario": address})
			}
			seen[id] = true
			thread = home
		}
	}
	return nil
}

// A function belongs to the thread in which UnitsToElements will store it.
func executionFunctionThreads(units py.Dict) map[string]string {
	threads := map[string]string{}
	for _, function := range Dicts(List(units, "functions")) {
		threads[Str(function, "id")] = ""
	}
	for _, service := range Dicts(List(units, "services")) {
		for _, process := range Dicts(List(service, "procs")) {
			for _, thread := range Dicts(List(process, "threads")) {
				address := "t-" + Str(service, "id") + "-" + Str(thread, "id")
				for _, id := range StrList(thread.Value("f")) {
					if _, exists := threads[id]; exists {
						threads[id] = address
					}
				}
			}
		}
	}
	return threads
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

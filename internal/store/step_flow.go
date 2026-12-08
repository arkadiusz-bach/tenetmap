package store

import (
	"context"
	"regexp"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

var stepFlowNodeID = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
var stepFlowKinds = set("action", "decision", "end", "blocked")

// A step can document its local logic without adding steps to the enclosing function or sequence.
func checkStepFlow(ctx context.Context, step string, raw any) error {
	if raw == nil {
		return nil
	}
	flow, _ := raw.(py.Dict)
	entry := Str(flow, "entry")
	nodes := List(flow, "nodes")
	if entry == "" || len(nodes) == 0 {
		return invalid(ctx, "The flow of step {step} needs an entry node and a non-empty list of nodes.", i18n.P{"step": step})
	}

	byID := make(map[string]py.Dict, len(nodes))
	order := make([]string, 0, len(nodes))
	for _, rawNode := range nodes {
		node, _ := rawNode.(py.Dict)
		id, kind, name := Str(node, "id"), Str(node, "kind"), Str(node, "n")
		_, duplicate := byID[id]
		if !stepFlowNodeID.MatchString(id) || duplicate || py.Strip(name) == "" || !stepFlowKinds[kind] {
			return invalid(ctx, "Node {node} in the flow of step {step} needs a unique ID, a name and a valid kind.",
				i18n.P{"node": id, "step": step})
		}
		if d, present := node.Get("d"); present {
			if _, ok := d.(string); !ok {
				return invalid(ctx, "The description of node {node} in the flow of step {step} must be text.",
					i18n.P{"node": id, "step": step})
			}
		}
		byID[id] = node
		order = append(order, id)
	}
	if _, ok := byID[entry]; !ok {
		return invalid(ctx, "The flow of step {step} starts at the unknown node {node}.", i18n.P{"step": step, "node": entry})
	}

	outgoing := make(map[string][]string, len(byID))
	for _, id := range order {
		node := byID[id]
		kind := Str(node, "kind")
		if next, _ := node.Get("next"); !validStepFlowConnections(kind, next) {
			return invalid(ctx, "Node {node} in the flow of step {step} needs a list of outgoing connections matching its kind.",
				i18n.P{"node": id, "step": step})
		}
		seen := map[string]bool{}
		for i, rawConnection := range List(node, "next") {
			connection, _ := rawConnection.(py.Dict)
			to := Str(connection, "to")
			_, exists := byID[to]
			var rawLabel any
			var labelled bool
			if connection != nil {
				rawLabel, labelled = connection.Get("label")
			}
			label, text := rawLabel.(string)
			if !exists || seen[to] || (labelled && !text) || (kind == "decision" && py.Strip(label) == "") {
				return invalid(ctx, "Connection {connection} of node {node} in the flow of step {step} needs a unique target in the flow and a label for a decision.",
					i18n.P{"connection": i + 1, "node": id, "step": step})
			}
			seen[to] = true
			outgoing[id] = append(outgoing[id], to)
		}
	}
	return checkStepFlowPaths(ctx, step, entry, order, outgoing)
}

func validStepFlowConnections(kind string, raw any) bool {
	connections, ok := raw.([]any)
	if !ok && raw != nil {
		return false
	}
	switch kind {
	case "action":
		return len(connections) == 1
	case "decision":
		return len(connections) >= 2
	default:
		return len(connections) == 0
	}
}

// Decision diagrams are acyclic: each reachable path must finish at an outcome on this step.
func checkStepFlowPaths(ctx context.Context, step, entry string, order []string, outgoing map[string][]string) error {
	const (
		visiting = 1
		finished = 2
	)
	state := make(map[string]int, len(order))
	var visit func(string) error
	visit = func(id string) error {
		switch state[id] {
		case visiting:
			return invalid(ctx, "The flow of step {step} contains a loop at node {node}.", i18n.P{"step": step, "node": id})
		case finished:
			return nil
		}
		state[id] = visiting
		for _, to := range outgoing[id] {
			if err := visit(to); err != nil {
				return err
			}
		}
		state[id] = finished
		return nil
	}
	if err := visit(entry); err != nil {
		return err
	}
	for _, id := range order {
		if state[id] != finished {
			return invalid(ctx, "Node {node} in the flow of step {step} is unreachable from its entry.",
				i18n.P{"node": id, "step": step})
		}
	}
	return nil
}

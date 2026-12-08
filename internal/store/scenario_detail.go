package store

import (
	"context"
	"strconv"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// A scenario keeps its annotations on the occurrence of a call inside a named step.
// Check the finished model so a single draft can add the deciding step and its reference
// in either order. The same check catches a deletion that would orphan an outcome.
func checkScenarioDetails(ctx context.Context, units py.Dict) error {
	var tree *unitTree
	for _, w := range Dicts(List(units, "scenarios")) {
		if Get(w, "details") == nil {
			continue
		}
		if tree == nil {
			tree = indexUnits(units)
		}
		v := scenarioValidator{ctx: ctx, id: "w-" + Str(w, "id"), tree: tree}
		if err := v.checkMessages(w); err != nil {
			return err
		}
	}
	return nil
}

type scenarioValidator struct {
	ctx  context.Context
	id   string
	tree *unitTree
}

func (v scenarioValidator) shape(path, expected string) error {
	return invalid(v.ctx, "Scenario {scenario} needs {shape} at {path}.",
		i18n.P{"scenario": v.id, "shape": expected, "path": path})
}

func (v scenarioValidator) address(path string, value any, kind string) error {
	name, _ := value.(string)
	if ref := v.tree.refs[name]; ref == nil || ref.kind != kind {
		return invalid(v.ctx, "Scenario {scenario} has an unresolved {kind} address at {path}: {address}. Update the reference in the same change.",
			i18n.P{"scenario": v.id, "kind": kind, "path": path, "address": JSON(value)})
	}
	return nil
}

func (v scenarioValidator) checkMessages(scenario py.Dict) error {
	details, ok := scenario.Value("details").(py.Dict)
	if !ok {
		return v.shape("details", "{k-…: […]}")
	}
	// Match exactly the same (step, from, to, label) that the scenario reader opens.
	type call struct{ step, from, to, label string }
	calls := map[call]bool{}
	for _, m := range List(scenario, "m") {
		q, ok := m.([]any)
		if !ok || len(q) < 5 {
			continue
		}
		fn := v.tree.refs["f-"+py.Str(q[3])]
		n := py.IntOr(q[4], 0)
		if fn != nil && n > 0 && n <= int64(len(fn.children)) {
			calls[call{fn.children[n-1], py.Str(q[0]), py.Str(q[1]), py.Str(q[2])}] = true
		}
	}
	seen := map[string]bool{}
	for _, group := range details.Keys() {
		entries, ok := details.Value(group).([]any)
		if !ok {
			return v.shape("details."+group, "[{id, from, to, label, …}]")
		}
		for i, raw := range entries {
			message, _ := raw.(py.Dict)
			mid := Str(message, "id")
			path := "details." + group + "[" + strconv.Itoa(i) + "]"
			if strings.TrimSpace(mid) == "" || seen[mid] {
				return v.shape(path+".id", "unique id")
			}
			seen[mid] = true
			c := call{group, Str(message, "from"), Str(message, "to"), Str(message, "label")}
			if !calls[c] {
				return invalid(v.ctx, "The detail {path} in scenario {scenario} has no matching message at its step. Match from, to and label to the scenario message.", i18n.P{"scenario": v.id, "path": path})
			}
			if Has(message, "receiver") {
				if err := v.address(path+".receiver", message.Value("receiver"), UnitFunction); err != nil {
					return err
				}
			}
			if !Has(message, "outcomes") {
				continue
			}
			outcomes, ok := message.Value("outcomes").([]any)
			if !ok {
				return v.shape(path+".outcomes", "[{id, label, description, …}]")
			}
			outcomeIDs := map[string]bool{}
			for j, item := range outcomes {
				o, _ := item.(py.Dict)
				oid := Str(o, "id")
				path := path + ".outcomes[" + strconv.Itoa(j) + "]"
				if strings.TrimSpace(oid) == "" || outcomeIDs[oid] {
					return v.shape(path+".id", "unique id")
				}
				outcomeIDs[oid] = true
				if err := v.checkOutcome(path, o); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (v scenarioValidator) checkOutcome(path string, o py.Dict) error {
	if _, ok := Get(o, "description").(string); !ok || strings.TrimSpace(Str(o, "label")) == "" {
		return v.shape(path, "{id, label, description, …}")
	}
	for _, key := range []string{"next", "cause"} {
		if Has(o, key) {
			if err := v.address(path+"."+key, o.Value(key), UnitStep); err != nil {
				return err
			}
		}
	}
	if Has(o, "sources") {
		sources, ok := o.Value("sources").([]any)
		if !ok {
			return v.shape(path+".sources", "[{field, step}]")
		}
		for i, src := range sources {
			source, _ := src.(py.Dict)
			fieldPath := path + ".sources[" + strconv.Itoa(i) + "]"
			if strings.TrimSpace(Str(source, "field")) == "" {
				return v.shape(fieldPath, "{field, step}")
			}
			if err := v.address(fieldPath+".step", source.Value("step"), UnitStep); err != nil {
				return err
			}
		}
	}
	if Has(o, "evidence") {
		evidence, _ := o.Value("evidence").(py.Dict)
		if strings.TrimSpace(Str(evidence, "test")) == "" {
			return v.shape(path+".evidence", "{test: string, result?: string, revision?: string}")
		}
		for _, key := range []string{"result", "revision"} {
			if Has(evidence, key) && strings.TrimSpace(Str(evidence, key)) == "" {
				return v.shape(path+".evidence."+key, "string")
			}
		}
	}
	return nil
}

package store

// The example of the System diagrams for agents (get_units_example): the model of the test shop, which keeps every
// rule of unitstyle.go, with the schema of the fields the scenario map draws and the checklist an agent follows. An
// agent copies its style instead of guessing it from the views.

import (
	"context"
	_ "embed"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// The model of the test shop, built by go run ./examples/sklep-testowy/model: the pattern lives in the code of the
// server, not in a project of the database, so it stays when the project Sklep testowy is deleted. The tests of the
// views (tests/scenarioRules.test.mjs) and of the rules (unitstyle_test.go) read the same file.
//
//go:embed pattern/units-sklep-testowy.json
var shopUnits []byte

//go:embed unitschema.json
var unitSchema []byte

// ExampleScenario is the scenario the example shows when none is asked for: it has error branches, frames, code at
// the ends of steps and logic, and with the services it fits the read budget.
const ExampleScenario = "platnosc"

func loadExample() (jsonval.Dict, jsonval.Dict) {
	model, err := ojson.Loads(shopUnits)
	if err != nil {
		panic(err)
	}
	schema, err := ojson.Loads(unitSchema)
	if err != nil {
		panic(err)
	}
	return model.(jsonval.Dict), schema.(jsonval.Dict)
}

// UnitsExample answers the example. Without a scenario: the checklist, the schema, the systems and services of the
// shop and one scenario; with one: that scenario alone, the rest is in the first answer.
func UnitsExample(ctx context.Context, scenario any) (jsonval.Dict, error) {
	model, schema := loadExample()
	name := ExampleScenario
	asked := scenario != nil && scenario != ""
	if asked {
		name = jsonval.Str(scenario)
	}
	var chosen jsonval.Dict
	var list []any
	for _, sc := range Dicts(List(model, "scenarios")) {
		steps := List(sc, "steps")
		list = append(list, jsonval.NewDict("id", Str(sc, "id"), "n", Str(sc, "n"), "steps", int64(len(steps)),
			"logic", Has(sc, "logic")))
		if Str(sc, "id") == name {
			chosen = sc
		}
	}
	if chosen == nil {
		ids := []string{}
		for _, item := range list {
			ids = append(ids, Str(item.(jsonval.Dict), "id"))
		}
		return nil, invalid(ctx, "The example has no scenario {scenario}; it has: {scenarios}.",
			i18n.P{"scenario": name, "scenarios": strings.Join(ids, ", ")})
	}
	if asked {
		return jsonval.NewDict("scenario", chosen, "scenarios", list,
			"note", t(ctx, "One scenario of the test shop. get_units_example without a scenario gives the checklist, "+
				"the schema and the services it runs through.")), nil
	}
	example := jsonval.NewDict("format", model.Value("format"), "project", model.Value("project"),
		"systems", model.Value("systems"), "services", model.Value("services"), "scenarios", []any{chosen})
	return jsonval.NewDict(
		"about", t(ctx, "The style of the System diagrams in Tenetmap, on the model of the test shop (Sklep "+
			"testowy). Write a model the same way: put_units checks these rules and refuses a model that breaks "+
			"them; check_only: true checks without writing."),
		"checklist", exampleChecklist(ctx),
		"schema", schema,
		"example", example,
		"scenarios", list,
		"note", t(ctx, "The example holds one scenario; pass scenario with an id from scenarios for another."),
	), nil
}

// exampleChecklist is what an agent does before put_units; docs/agents.md says the same.
func exampleChecklist(ctx context.Context) []any {
	return []any{
		t(ctx, "Read get_rules: the assumptions zs-* of the group Mapa scenariuszy (System) bind the diagrams."),
		t(ctx, "C4 roles: c4 person, ext or cont; a container belongs to a system (sys); components and tables "+
			"(parts, k comp or table) live only inside a container."),
		t(ctx, "No places: send no x, y, w or h; the map lays everything out (layout: manual only on purpose)."),
		t(ctx, "Every element has a name n and a description d: systems, services, parts, code and scenarios."),
		t(ctx, "A scenario: steps {a, b, l, k: call|ret|async|self, d}, a and b a service or service/part; an "+
			"answer is its own step with k ret."),
		t(ctx, "Error branches: the steps of a branch carry err with its name, the first of them after with the "+
			"number of the main step it leaves after; the main path must have steps."),
		t(ctx, "Frames {t: alt|opt|bg, c, a, b} span the numbers of the steps, 1-based and inclusive."),
		t(ctx, "The code level is optional: code and links of the components that matter, af / bf on the steps "+
			"naming 'Class.method' at their ends."),
		t(ctx, "Logic only for a scenario with steps: lanes of elements of the model, nodes as a tree in the order "+
			"of the code, s with the numbers of the steps a node does, to naming a method the code has."),
		t(ctx, "Check first: put_units with check_only: true, fix every error at its path, then write; warnings "+
			"come back with the answer."),
	}
}

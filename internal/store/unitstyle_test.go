package store

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

func shopModel(t *testing.T) jsonval.Dict {
	t.Helper()
	raw, err := os.ReadFile("pattern/units-sklep-testowy.json")
	if err != nil {
		t.Fatal(err)
	}
	v, err := ojson.Loads(raw)
	if err != nil {
		t.Fatal(err)
	}
	return v.(jsonval.Dict)
}

func indexOf(t *testing.T, list []any, id string) int {
	t.Helper()
	for i, item := range list {
		if Str(item.(jsonval.Dict), "id") == id {
			return i
		}
	}
	t.Fatalf("no %s", id)
	return -1
}

func paths(problems []any) []string {
	out := []string{}
	for _, p := range problems {
		out = append(out, Str(p.(jsonval.Dict), "path"))
	}
	return out
}

// The test shop is the example get_units_example gives agents: it keeps every rule, without a warning.
func TestTheShopKeepsTheRulesOfTheSystemDiagrams(t *testing.T) {
	errs, warns := CheckUnitStyle(context.Background(), shopModel(t))
	if len(errs) > 0 || len(warns) > 0 {
		t.Fatalf("errors %s, warnings %s", JSON(errs), JSON(warns))
	}
}

// A model by services without the scenario map (threads, functions, exchanges) is not checked by these rules.
func TestModelsWithoutTheScenarioMapAreNotCheckedByItsRules(t *testing.T) {
	raw, err := os.ReadFile("testdata/units-tenetmap.json")
	if err != nil {
		t.Fatal(err)
	}
	v, err := ojson.Loads(raw)
	if err != nil {
		t.Fatal(err)
	}
	if errs, warns := CheckUnitStyle(context.Background(), v.(jsonval.Dict)); errs != nil || warns != nil {
		t.Fatalf("errors %s, warnings %s", JSON(errs), JSON(warns))
	}
}

// Each broken rule is an error at the path of its field, in the language of the request.
func TestBrokenRulesOfTheSystemDiagramsNameTheirField(t *testing.T) {
	type broken struct {
		name, path string
		change     func(m jsonval.Dict, sc jsonval.Dict, steps []jsonval.Dict)
	}
	m0 := shopModel(t)
	order := indexOf(t, List(m0, "scenarios"), "zamowienie")
	api := indexOf(t, List(m0, "services"), "api")
	client := indexOf(t, List(m0, "services"), "klient")
	sc := "scenarios[" + jsonval.Str(int64(order)) + "]"
	firstAfter := -1
	for j, st := range Dicts(List(Dicts(List(m0, "scenarios"))[order], "steps")) {
		if firstAfter < 0 && Has(st, "after") {
			firstAfter = j
		}
	}
	cases := []broken{
		{"a step to a missing element", sc + ".steps[2].b", func(_ jsonval.Dict, _ jsonval.Dict, s []jsonval.Dict) { s[2].Set("b", "api/nie-ma") }},
		{"a step to a system", sc + ".steps[2].a", func(_ jsonval.Dict, _ jsonval.Dict, s []jsonval.Dict) { s[2].Set("a", "sklep") }},
		{"a bad step kind", sc + ".steps[3].k", func(_ jsonval.Dict, _ jsonval.Dict, s []jsonval.Dict) { s[3].Set("k", "request") }},
		{"a step without a label", sc + ".steps[3].l", func(_ jsonval.Dict, _ jsonval.Dict, s []jsonval.Dict) { s[3].Set("l", "") }},
		{"code missing at an end", sc + ".steps[4].bf", func(_ jsonval.Dict, _ jsonval.Dict, s []jsonval.Dict) {
			s[4].Set("b", "api/zam-svc")
			s[4].Set("bf", "OrderService.Nope")
		}},
		{"a frame out of the steps", sc + ".frames[0]", func(_ jsonval.Dict, sc jsonval.Dict, s []jsonval.Dict) {
			Dicts(List(sc, "frames"))[0].Set("b", int64(len(s)+1))
		}},
		{"a frame backwards", sc + ".frames[0]", func(_ jsonval.Dict, sc jsonval.Dict, _ []jsonval.Dict) {
			f := Dicts(List(sc, "frames"))[0]
			f.Set("a", int64(9))
			f.Set("b", int64(3))
		}},
		{"a bad frame kind", sc + ".frames[0].t", func(_ jsonval.Dict, sc jsonval.Dict, _ []jsonval.Dict) { Dicts(List(sc, "frames"))[0].Set("t", "loop") }},
		{"a variant without a main path", sc + ".steps", func(_ jsonval.Dict, _ jsonval.Dict, s []jsonval.Dict) {
			for _, st := range s {
				if Str(st, "err") == "" {
					st.Set("err", "Wszystko")
				}
			}
		}},
		{"a branch after a step the main path lacks", sc + ".steps[" + jsonval.Str(int64(firstAfter)) + "].after", func(_ jsonval.Dict, _ jsonval.Dict, s []jsonval.Dict) {
			for _, st := range s {
				if Has(st, "after") {
					st.Set("after", int64(500))
				}
			}
		}},
		{"logic without steps", sc + ".logic", func(_ jsonval.Dict, sc jsonval.Dict, _ []jsonval.Dict) { sc.Set("steps", []any{}) }},
		{"logic calling a missing method", sc + ".logic.nodes[2].to", func(_ jsonval.Dict, sc jsonval.Dict, _ []jsonval.Dict) {
			Dicts(List(sc.Value("logic").(jsonval.Dict), "nodes"))[2].Set("to", "OrderService.Nope")
		}},
		{"logic calling missing code", sc + ".logic.nodes[2].to", func(_ jsonval.Dict, sc jsonval.Dict, _ []jsonval.Dict) {
			Dicts(List(sc.Value("logic").(jsonval.Dict), "nodes"))[2].Set("to", "Nope.Create")
		}},
		{"a lane of a missing element", sc + ".logic.lanes[0].el", func(_ jsonval.Dict, sc jsonval.Dict, _ []jsonval.Dict) {
			Dicts(List(sc.Value("logic").(jsonval.Dict), "lanes"))[0].Set("el", "api/nie-ma")
		}},
		{"a node in a missing lane", sc + ".logic.nodes[0].in", func(_ jsonval.Dict, sc jsonval.Dict, _ []jsonval.Dict) {
			Dicts(List(sc.Value("logic").(jsonval.Dict), "nodes"))[0].Set("in", "zz")
		}},
		{"a node naming a missing step", sc + ".logic.nodes[0].s", func(_ jsonval.Dict, sc jsonval.Dict, _ []jsonval.Dict) {
			Dicts(List(sc.Value("logic").(jsonval.Dict), "nodes"))[0].Set("s", []any{int64(999)})
		}},
		{"a node of a bad kind", sc + ".logic.nodes[0].t", func(_ jsonval.Dict, sc jsonval.Dict, _ []jsonval.Dict) {
			Dicts(List(sc.Value("logic").(jsonval.Dict), "nodes"))[0].Set("t", "while")
		}},
		{"a component without a container", "services[" + jsonval.Str(int64(client)) + "].parts", func(m jsonval.Dict, _ jsonval.Dict, _ []jsonval.Dict) {
			Dicts(List(m, "services"))[client].Set("parts", []any{jsonval.NewDict("id", "x", "n", "X", "k", "comp", "d", "X.")})
		}},
		{"a container in a missing system", "services[" + jsonval.Str(int64(api)) + "].sys", func(m jsonval.Dict, _ jsonval.Dict, _ []jsonval.Dict) {
			Dicts(List(m, "services"))[api].Set("sys", "nie-ma")
		}},
		{"a hierarchy cycle: a service with the id of its system", "services[" + jsonval.Str(int64(api)) + "].id", func(m jsonval.Dict, _ jsonval.Dict, _ []jsonval.Dict) {
			Dicts(List(m, "services"))[api].Set("id", "sklep")
		}},
		{"a part twice in a container", "services[" + jsonval.Str(int64(api)) + "].parts[1].id", func(m jsonval.Dict, _ jsonval.Dict, _ []jsonval.Dict) {
			parts := Dicts(List(Dicts(List(m, "services"))[api], "parts"))
			parts[1].Set("id", Str(parts[0], "id"))
		}},
		{"a bad C4 role", "services[" + jsonval.Str(int64(api)) + "].c4", func(m jsonval.Dict, _ jsonval.Dict, _ []jsonval.Dict) {
			Dicts(List(m, "services"))[api].Set("c4", "container")
		}},
	}
	for _, c := range cases {
		m := shopModel(t)
		scenario := Dicts(List(m, "scenarios"))[order]
		c.change(m, scenario, Dicts(List(scenario, "steps")))
		errs, _ := CheckUnitStyle(context.Background(), m)
		found := false
		for _, p := range paths(errs) {
			found = found || p == c.path
		}
		if !found {
			t.Errorf("%s: no error at %s, got %v", c.name, c.path, errs)
		}
	}
}

// Places without layout: manual and elements without a description come back as warnings, and the model is taken.
func TestPlacesAndMissingDescriptionsAreWarnings(t *testing.T) {
	m := shopModel(t)
	api := indexOf(t, List(m, "services"), "api")
	service := Dicts(List(m, "services"))[api]
	service.Set("x", int64(440))
	service.Set("w", int64(260))
	service.Set("d", "")
	errs, warns := CheckUnitStyle(context.Background(), m)
	want := []string{"services[" + jsonval.Str(int64(api)) + "].d", "services[" + jsonval.Str(int64(api)) + "].x",
		"services[" + jsonval.Str(int64(api)) + "].w"}
	if len(errs) > 0 || strings.Join(paths(warns), " ") != strings.Join(want, " ") {
		t.Fatalf("errors %v, warnings %v", errs, paths(warns))
	}
	m.Set("layout", "manual")
	if _, warns := CheckUnitStyle(context.Background(), m); len(warns) != 1 {
		t.Fatalf("with layout manual the places are kept: %v", warns)
	}
}

// The messages come in the language of the request, Polish and English, and a refused model lists them with paths.
func TestRulesOfTheSystemDiagramsSpeakBothLanguages(t *testing.T) {
	m := shopModel(t)
	Dicts(List(Dicts(List(m, "scenarios"))[0], "steps"))[0].Set("k", "request")
	en, _ := CheckUnitStyle(i18n.With(context.Background(), "en"), m)
	pl, _ := CheckUnitStyle(i18n.With(context.Background(), "pl"), m)
	if len(en) != 1 || len(pl) != 1 {
		t.Fatalf("en %v pl %v", en, pl)
	}
	enText, plText := Str(en[0].(jsonval.Dict), "message"), Str(pl[0].(jsonval.Dict), "message")
	if !strings.Contains(enText, "it must be call, ret, async or self") || enText == plText ||
		!strings.Contains(plText, "request") {
		t.Fatalf("en %q pl %q", enText, plText)
	}
	err := styleRefusal(i18n.With(context.Background(), "pl"), pl)
	if !strings.Contains(err.Error(), "scenarios[0].steps[0].k: "+plText) {
		t.Fatalf("refusal: %v", err)
	}
}

// put_units with check_only writes nothing and answers every problem; a model with errors is refused when written.
func TestCheckOnlyWritesNothingAndPutUnitsRefusesBrokenModels(t *testing.T) {
	ctx := unitsDB(t)
	m := shopModel(t)
	Dicts(List(Dicts(List(m, "scenarios"))[0], "steps"))[0].Set("b", "nie-ma")
	out, err := CheckUnits(ctx, "", m)
	if err != nil || out.Value("ok") != false || len(List(out, "errors")) != 1 {
		t.Fatalf("check: %v %v", out, err)
	}
	if ok, err := CheckUnits(ctx, "", shopModel(t)); err != nil || ok.Value("ok") != true || len(List(ok, "warnings")) != 0 {
		t.Fatalf("the shop: %v %v", ok, err)
	}
	if _, err := PutUnits(ctx, "p", m, "agent", nil); err == nil || !strings.Contains(err.Error(), "scenarios[0].steps[0].b") {
		t.Fatalf("put: %v", err)
	}
}

// Every scenario of the example agents read can be asked for, and an unknown one is refused. (The read budget of
// main, internal/store/budget.go, is not on this branch.)
func TestTheExampleAnswersEveryScenario(t *testing.T) {
	ctx := context.Background()
	first, err := UnitsExample(ctx, nil)
	if err != nil || len(List(first, "checklist")) == 0 {
		t.Fatalf("%v %v", first, err)
	}
	for _, sc := range Dicts(List(first, "scenarios")) {
		if _, err := UnitsExample(ctx, Str(sc, "id")); err != nil {
			t.Fatalf("%s: %v", Str(sc, "id"), err)
		}
	}
	if _, err := UnitsExample(ctx, "nie-ma"); err == nil {
		t.Fatal("an unknown scenario is refused")
	}
}

// The pattern lives in the server, not in the database: on an empty database, with no project Sklep testowy, the
// example still answers whole, and its model keeps every rule without a warning.
func TestThePatternNeedsNoProjectInTheDatabase(t *testing.T) {
	ctx := unitsDB(t)
	projects, err := Projects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range projects {
		if p.Value("id") == "sklep-testowy" {
			t.Fatal("a new database has the project Sklep testowy")
		}
	}
	out, err := UnitsExample(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	example := out.Value("example").(jsonval.Dict)
	if len(List(example, "services")) == 0 || len(List(example, "scenarios")) != 1 || out.Value("schema") == nil {
		t.Fatalf("the example: %s", JSON(out))
	}
	model, _ := loadExample()
	if errs, warns := CheckUnitStyle(ctx, model); len(errs)+len(warns) > 0 {
		t.Fatalf("errors %s, warnings %s", JSON(errs), JSON(warns))
	}
}

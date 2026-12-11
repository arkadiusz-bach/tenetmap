package store

import (
	"context"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// A small model in the form of the System map and the product functions of its old map: two top groups, a sub-group,
// a function without a link and one whose link leads nowhere.
func featureFixture() (jsonval.Dict, []any) {
	units := jsonval.NewDict(
		"systems", []any{jsonval.NewDict("id", "shop", "n", "Shop", "d", "A shop.")},
		"services", []any{
			jsonval.NewDict("id", "buyer", "n", "Buyer", "c4", "person", "d", "Buys."),
			jsonval.NewDict("id", "api", "n", "API", "c4", "cont", "sys", "shop", "d", "The API.", "parts", []any{
				jsonval.NewDict("id", "orders", "n", "Orders", "k", "comp", "d", "Orders.", "file", "api/orders"),
			}),
			jsonval.NewDict("id", "web", "n", "Web", "c4", "cont", "sys", "shop", "d", "The page."),
		},
		"functions", []any{
			jsonval.NewDict("id", "api-order", "n", "Order", "svc", "api", "ref", "api/orders/service.go:Place", "v", "kod",
				"steps", []any{jsonval.NewDict("id", "k-api-order-1", "n", "Save")}),
			jsonval.NewDict("id", "web-cart", "n", "Cart", "svc", "web", "ref", "web/cart.ts", "v", "plan"),
		},
		"scenarios", []any{
			jsonval.NewDict("id", "buy", "n", "Buying", "m", []any{[]any{"web", "api", "POST /orders", "api-order", 1}},
				"steps", []any{jsonval.NewDict("a", "web", "b", "api/orders", "k", "call", "l", "POST /orders")}),
		},
	)
	features := []any{
		jsonval.NewDict("id", "g1", "label", "Buying", "type", "group", "parent", nil, "path", []any{}, "system", nil),
		jsonval.NewDict("id", "g1a", "label", "Cart", "type", "group", "parent", "g1", "path", []any{"Buying"}, "system", nil),
		jsonval.NewDict("id", "a1", "label", "Add to cart", "type", "action", "parent", "g1a", "path", []any{"Buying", "Cart"},
			"system", []any{"f-web-cart"}, "d", "The buyer adds a product."),
		jsonval.NewDict("id", "a2", "label", "Check the cart?", "type", "decision", "parent", "g1a", "path", []any{"Buying", "Cart"},
			"system", nil),
		jsonval.NewDict("id", "a3", "label", "Place the order", "type", "action", "parent", "g1", "path", []any{"Buying"},
			"system", []any{"k-api-order-1", "u-api"}),
		jsonval.NewDict("id", "g2", "label", "Ideas", "type", "group", "parent", nil, "path", []any{}, "system", nil),
		jsonval.NewDict("id", "b1", "label", "Gift cards", "type", "action", "parent", "g2", "path", []any{"Ideas"}, "system", nil),
	}
	return units, features
}

func TestProductFunctionsBecomeScenariosOfTheSystemMap(t *testing.T) {
	units, features := featureFixture()
	scenarios, report := FeatureScenarios(units, features)
	if len(scenarios) != 1 {
		t.Fatalf("scenarios: %v", scenarios)
	}
	sc := scenarios[0].(jsonval.Dict)
	if Str(sc, "id") != "fp-g1" || Str(sc, "n") != "Buying" || Str(sc, "g") != FeatureScenarioGroup || Str(sc, "v") != "plan" {
		t.Fatalf("scenario: %v", sc)
	}
	if !strings.Contains(Str(sc, "d"), "Buying") {
		t.Fatalf("the scenario that runs the same function is named: %q", Str(sc, "d"))
	}
	steps := Dicts(List(sc, "steps"))
	want := [][3]string{{"web", "web", "Add to cart"}, {"web", "web", "Check the cart?"}, {"api/orders", "api/orders", "Place the order"}}
	if len(steps) != len(want) {
		t.Fatalf("steps: %v", steps)
	}
	for i, w := range want {
		if Str(steps[i], "a") != w[0] || Str(steps[i], "b") != w[1] || Str(steps[i], "l") != w[2] || Str(steps[i], "k") != "self" {
			t.Fatalf("step %d: %v, want %v", i+1, steps[i], w)
		}
	}
	if !strings.Contains(Str(steps[0], "d"), "The buyer adds a product.") || !strings.Contains(Str(steps[0], "d"), "Cart") {
		t.Fatalf("the description keeps the text and the link: %q", Str(steps[0], "d"))
	}
	if !strings.Contains(Str(steps[2], "d"), "Order › Save") || !strings.Contains(Str(steps[2], "d"), "API") {
		t.Fatalf("every link is named: %q", Str(steps[2], "d"))
	}
	frames := Dicts(List(sc, "frames"))
	if len(frames) != 1 || Str(frames[0], "t") != "bg" || Str(frames[0], "c") != "Cart" ||
		jsonval.IntOr(frames[0].Value("a"), 0) != 1 || jsonval.IntOr(frames[0].Value("b"), 0) != 2 {
		t.Fatalf("frames: %v", frames)
	}
	if jsonval.IntOr(report.Value("functions"), 0) != 3 || jsonval.IntOr(report.Value("groups"), 0) != 1 {
		t.Fatalf("report: %v", report)
	}
	if u := StrList(report.Value("unresolved")); len(u) != 1 || u[0] != "Check the cart?" {
		t.Fatalf("unresolved: %v", report.Value("unresolved"))
	}
	if s := Dicts(List(report, "skipped")); len(s) != 1 || Str(s[0], "group") != "Ideas" {
		t.Fatalf("a group with no link is reported, not drawn: %v", report.Value("skipped"))
	}

	// The model with the new scenarios keeps the rules of the System diagrams.
	units.Set("scenarios", append(List(units, "scenarios"), scenarios...))
	if errs, _ := CheckUnitStyle(context.Background(), units); len(errs) != 0 {
		t.Fatalf("style: %v", errs)
	}
	// Run again on the migrated model, nothing new comes.
	again, report := FeatureScenarios(units, features)
	if len(again) != 0 || len(StrList(report.Value("existing"))) != 1 {
		t.Fatalf("again: %v %v", again, report)
	}
}

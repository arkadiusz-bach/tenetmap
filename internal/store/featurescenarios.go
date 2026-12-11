package store

import (
	"context"
	"regexp"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// The product functions of the map (productFeatures: the groups and steps of the old map, linked to the System by
// unit.system) move into the System map as scenarios, so the System map is the one place that says what the product
// does (TEN-77). FeatureScenarios is the pure part, MigrateFeatures writes it to a project as an accepted draft.
//
//   - a group at the top of the old map is a scenario of the group Funkcje produktu (id fp-<node id>);
//   - each product function below it, in the order of the map, is a step of that scenario: a self step at the C4
//     element its first link leads to (u-<service> the service; f-<function> and k-<step> the service of the
//     function, or the part of that service whose file holds the function's code), labelled with the function's
//     name and described with its place on the old map and every element it is linked to;
//   - a group below the top one is a frame bg over its steps;
//   - a function without a link to the System takes the element of the step before it in its scenario, or the
//     first element of its scenario after it; a group without a linked function anywhere is reported, not drawn;
//   - the existing scenarios whose messages run the same functions are named in the description of the new one.
//
// A scenario whose id is already in the model is left as it is, so running the migration again changes nothing.

// FeatureScenarioGroup is the group of the System map's scenario picker that the migrated scenarios go to.
const FeatureScenarioGroup = "Funkcje produktu"

var featureIDCleaner = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

// FeatureScenarios turns the product functions into scenarios of the model. It answers the new scenarios and a report:
// functions (the product functions that became steps), groups (the top groups that became scenarios), frames,
// skipped (a top group with no linked function, with the labels it holds), existing (scenario ids already in the
// model, left alone) and unresolved (functions whose links lead to no element; they took a neighbour's element).
func FeatureScenarios(units jsonval.Dict, features []any) ([]any, jsonval.Dict) {
	services := map[string]jsonval.Dict{}
	for _, s := range Dicts(List(units, "services")) {
		services[Str(s, "id")] = s
	}
	functions := map[string]jsonval.Dict{}
	stepFunction := map[string]string{}
	for _, f := range Dicts(List(units, "functions")) {
		functions[Str(f, "id")] = f
		for _, st := range Dicts(List(f, "steps")) {
			stepFunction[Str(st, "id")] = Str(f, "id")
		}
	}
	existing := map[string]bool{}
	runs := map[string][]string{} // function id → names of the scenarios whose messages run it
	for _, sc := range Dicts(List(units, "scenarios")) {
		existing[Str(sc, "id")] = true
		seen := map[string]bool{}
		for _, m := range List(sc, "m") {
			msg, _ := m.([]any)
			if len(msg) > 3 {
				if fn, ok := msg[3].(string); ok && !seen[fn] {
					seen[fn] = true
					runs[fn] = append(runs[fn], Str(sc, "n"))
				}
			}
		}
	}

	// element is the C4 element an address of the System leads to, and the function it names ("" for a service).
	element := func(address string) (string, string) {
		kind, id, ok := strings.Cut(address, "-")
		if !ok {
			return "", ""
		}
		fn := ""
		switch kind {
		case "u":
			id, _, _ = strings.Cut(id, "/")
			if services[id] != nil {
				return id, ""
			}
			return "", ""
		case "f":
			fn = id
		case "k":
			fn = stepFunction[address]
		default:
			return "", ""
		}
		f := functions[fn]
		svc := Str(f, "svc")
		if f == nil || services[svc] == nil {
			return "", fn
		}
		return partOf(services[svc], Str(f, "ref")), fn
	}
	name := func(address string) string {
		kind, id, _ := strings.Cut(address, "-")
		switch kind {
		case "u":
			if s := services[strings.SplitN(id, "/", 2)[0]]; s != nil && Str(s, "n") != "" {
				return Str(s, "n")
			}
		case "f":
			if f := functions[id]; f != nil && Str(f, "n") != "" {
				return Str(f, "n")
			}
		case "k":
			for _, st := range Dicts(List(functions[stepFunction[address]], "steps")) {
				if Str(st, "id") == address && Str(st, "n") != "" {
					return Str(functions[stepFunction[address]], "n") + " › " + Str(st, "n")
				}
			}
		}
		return address
	}

	type item struct {
		f        jsonval.Dict
		sub      string // the group below the top one it is in, "" for none
		el       string
		fns      []string
		links    []string
		resolved bool
	}
	type group struct {
		node  jsonval.Dict
		items []*item
	}
	var order []string
	groups := map[string]*group{}
	tops := map[string]bool{}
	parents := map[string]bool{}
	for _, f := range Dicts(features) {
		if len(List(f, "path")) == 0 && len(StrList(f.Value("system"))) == 0 {
			tops[Str(f, "label")] = true
		}
		if p := Str(f, "parent"); p != "" {
			parents[p] = true
		}
	}
	report := jsonval.NewDict("functions", int64(0), "groups", int64(0), "frames", int64(0), "skipped", []any{}, "existing", []any{},
		"unresolved", []any{})
	for _, f := range Dicts(features) {
		path := List(f, "path")
		links := StrList(f.Value("system"))
		var top, sub string
		switch {
		case len(path) == 0 && len(links) == 0:
			// a top group: it becomes the scenario
			key := Str(f, "label")
			if groups[key] == nil {
				groups[key] = &group{}
				order = append(order, key)
			}
			groups[key].node = f
			continue
		case len(path) == 0:
			top = Str(f, "label") // a linked function at the top: a scenario of its own
		default:
			top = jsonval.Str(path[0])
			if len(path) > 1 {
				sub = jsonval.Str(path[1])
			}
		}
		if len(links) == 0 && parents[Str(f, "id")] {
			continue // a group below the top one: its functions name it as their frame
		}
		if !tops[top] && len(path) > 0 {
			top = strings.Join(StrList(path), " › ")
		}
		if groups[top] == nil {
			groups[top] = &group{}
			order = append(order, top)
		}
		it := &item{f: f, sub: sub, links: links}
		for _, address := range links {
			el, fn := element(address)
			if fn != "" && !contains(it.fns, fn) {
				it.fns = append(it.fns, fn)
			}
			if it.el == "" && el != "" {
				it.el, it.resolved = el, true
			}
		}
		groups[top].items = append(groups[top].items, it)
	}

	var out []any
	for _, key := range order {
		g := groups[key]
		if len(g.items) == 0 {
			continue
		}
		linked := false
		for _, it := range g.items {
			linked = linked || it.resolved
		}
		if !linked {
			labels := []any{}
			for _, it := range g.items {
				labels = append(labels, Str(it.f, "label"))
			}
			report.Set("skipped", append(List(report, "skipped"), jsonval.NewDict("group", key, "functions", labels)))
			continue
		}
		// A function without an element takes the one before it, or the first one after it.
		for i, it := range g.items {
			if it.el != "" {
				continue
			}
			for j := i - 1; j >= 0 && it.el == ""; j-- {
				it.el = g.items[j].el
			}
			for j := i + 1; j < len(g.items) && it.el == ""; j++ {
				it.el = g.items[j].el
			}
			report.Set("unresolved", append(List(report, "unresolved"), Str(it.f, "label")))
		}
		id := "fp-" + strings.Trim(featureIDCleaner.ReplaceAllString(Str(g.node, "id"), "-"), "-")
		if g.node == nil {
			id = "fp-" + strings.Trim(featureIDCleaner.ReplaceAllString(Str(g.items[0].f, "id"), "-"), "-")
		}
		if existing[id] {
			report.Set("existing", append(List(report, "existing"), id))
			continue
		}
		steps := []any{}
		frames := []any{}
		var also []string
		allCode := true
		for i, it := range g.items {
			place := strings.Join(StrList(List(it.f, "path")), " › ")
			d := "Funkcja produktu z dawnej mapy"
			if place != "" {
				d += " (" + place + ")"
			}
			d += "."
			if text := strings.TrimSpace(Str(it.f, "d")); text != "" {
				d += " " + text
			}
			if len(it.links) > 0 {
				names := make([]string, 0, len(it.links))
				for _, a := range it.links {
					names = append(names, name(a))
				}
				d += " W Systemie: " + strings.Join(names, "; ") + "."
			} else {
				d += " Bez powiązania z Systemem: stoi przy elemencie sąsiedniego kroku."
			}
			steps = append(steps, jsonval.NewDict("a", it.el, "b", it.el, "k", "self", "l", Str(it.f, "label"), "d", d))
			for _, fn := range it.fns {
				for _, sc := range runs[fn] {
					if !contains(also, sc) {
						also = append(also, sc)
					}
				}
				if Str(functions[fn], "v") != "kod" {
					allCode = false
				}
			}
			if len(it.fns) == 0 {
				allCode = false
			}
			// a frame bg over the steps of one group below the top one
			if it.sub != "" && (i == 0 || g.items[i-1].sub != it.sub) {
				end := i
				for end+1 < len(g.items) && g.items[end+1].sub == it.sub {
					end++
				}
				if it.sub != key {
					frames = append(frames, jsonval.NewDict("t", "bg", "c", it.sub, "a", i+1, "b", end+1))
				}
			}
		}
		title := key
		if g.node != nil {
			title = Str(g.node, "label")
		}
		d := "Funkcje produktu z dawnej mapy projektu, grupa „" + title + "”: każda funkcja jest krokiem przy elemencie " +
			"Systemu, z którym była powiązana."
		if len(frames) > 0 {
			d += " Ramki to podgrupy dawnej mapy."
		}
		if len(also) > 0 {
			d += " Przebieg tych funkcji pokazują też scenariusze: " + strings.Join(also, ", ") + "."
		}
		v := "plan"
		if allCode {
			v = "kod"
		}
		sc := jsonval.NewDict("id", id, "n", title, "g", FeatureScenarioGroup, "d", d, "v", v, "steps", steps)
		if len(frames) > 0 {
			sc.Set("frames", frames)
		}
		out = append(out, sc)
		report.Set("groups", jsonval.IntOr(report.Value("groups"), 0)+1)
		report.Set("functions", jsonval.IntOr(report.Value("functions"), 0)+int64(len(g.items)))
		report.Set("frames", jsonval.IntOr(report.Value("frames"), 0)+int64(len(frames)))
	}
	return out, report
}

// partOf is the service, or its part whose file holds one of the files of a function's ref ("a.go:Sym; b.go").
func partOf(service jsonval.Dict, ref string) string {
	id := Str(service, "id")
	for _, entry := range strings.Split(ref, ";") {
		file, _, _ := strings.Cut(strings.TrimSpace(entry), ":")
		if file == "" {
			continue
		}
		for _, p := range Dicts(List(service, "parts")) {
			pf := strings.TrimSuffix(Str(p, "file"), "/")
			if pf != "" && (file == pf || strings.HasPrefix(file, pf+"/")) {
				return id + "/" + Str(p, "id")
			}
		}
	}
	return id
}


// MigrateFeatures moves the product functions of a project into its System map as scenarios (FeatureScenarios) and
// accepts the change at once as a draft of the actor, so the history keeps it. dryRun answers the report and the
// scenarios without writing. A project without product functions, or whose scenarios are there already, is left as
// it is.
func MigrateFeatures(ctx context.Context, projectID, actor string, dryRun bool) (jsonval.Dict, error) {
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	units := ElementsToUnits(List(data, "nodes"), List(data, "edges"))
	if units == nil {
		return nil, apperr.Invalidf("The project " + projectID + " has no System in its map.")
	}
	scenarios, report := FeatureScenarios(units, productFeatures(List(data, "nodes")))
	report.Set("project_id", projectID)
	report.Set("scenarios", scenarios)
	if dryRun || len(scenarios) == 0 {
		return report, nil
	}
	units.Set("scenarios", append(List(units, "scenarios"), scenarios...))
	answer, err := ProposeUnits(ctx, projectID, units, actor,
		"Funkcje produktu przeniesione na scenariusze mapy Systemu (TEN-77)", data.Value("revision"), true)
	if err != nil {
		return nil, err
	}
	report.Set("answer", answer)
	return report, nil
}

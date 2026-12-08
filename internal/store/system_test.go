package store

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// tenetmapUnits is the model by services of Tenetmap itself, as the System view read it before it moved into the map.
func tenetmapUnits(t *testing.T) py.Dict {
	t.Helper()
	raw, err := os.ReadFile("testdata/units-tenetmap.json")
	if err != nil {
		t.Fatal(err)
	}
	v, err := ojson.Loads(raw)
	if err != nil {
		t.Fatal(err)
	}
	return v.(py.Dict)
}

// plain is a value without the order of keys, for comparing two models.
func plain(t *testing.T, v any) any {
	t.Helper()
	var out any
	if err := json.Unmarshal([]byte(JSON(v)), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// withStepIDs is the model as it comes back from the map: every step has its id, k-<function>-<n> at first, and
// the assumptions of the project are those of the map, with the model's own kept as earlier_assumptions.
func withStepIDs(t *testing.T, units py.Dict, project ...any) any {
	t.Helper()
	copied := ojson.Clone(units).(py.Dict)
	if p, ok := copied.Value("project").(py.Dict); ok {
		if own := anyList(p.Value("assumptions")); len(own) > 0 {
			p.Set("earlier_assumptions", own)
		}
		p.Set("assumptions", append([]any{}, project...))
	}
	for _, f := range Dicts(List(copied, "functions")) {
		for i, step := range Dicts(List(f, "steps")) {
			step.Set("id", stepAddress(Str(f, "id"), step, i))
		}
	}
	return plain(t, copied)
}

func TestUnitsBecomeElementsAndBackWithoutLoss(t *testing.T) {
	ctx := unitsDB(t)
	units := tenetmapUnits(t)
	nodes, edges, err := UnitsToElements(ctx, units)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range nodes {
		if Str(n, "type") == "diagram" {
			for _, m := range anyList(Get(unitOf(n), "m")) {
				if q, ok := m.([]any); ok && len(q) > 4 && !strings.HasPrefix(py.Str(q[4]), "k-") {
					t.Fatalf("a message of %s names its step by number, not by id: %v", Str(n, "id"), q)
				}
			}
		}
	}
	back := ElementsToUnits(dictsToAny(nodes), dictsToAny(edges))
	if got, want := plain(t, back), withStepIDs(t, units); !reflect.DeepEqual(got, want) {
		t.Fatalf("the model changed on the way through the map at %s", firstDifference("", got, want))
	}
}

func dictsToAny(items []py.Dict) []any {
	out := make([]any, len(items))
	for i, d := range items {
		out[i] = d
	}
	return out
}

func TestProposeUnitsDraftsTheSystemAndApprovesOnRequest(t *testing.T) {
	ctx := unitsDB(t)
	projects, err := Projects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	id := py.Str(projects[0].Value("id"))
	units := tenetmapUnits(t)

	draft, err := ProposeUnits(ctx, id, units, "agent-a", "", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	proposal := draft.Value("proposal").(py.Dict)
	if proposal.Value("status") != "pending" {
		t.Fatalf("a draft without approve waits for review: %v", proposal)
	}
	before, err := Units(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if before.Value("source") == "map" {
		t.Fatalf("a pending draft does not change the map: %v", before.Value("source"))
	}

	approved, err := ProposeUnits(ctx, id, units, "Ola", "Model of Tenetmap", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if st := approved.Value("proposal").(py.Dict).Value("status"); st != "approved" {
		t.Fatalf("approve accepts the draft at once: %v", st)
	}
	read, err := Units(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if read.Value("source") != "map" {
		t.Fatalf("the model is read from the map: %v", read.Value("source"))
	}
	model := ojson.Clone(read.Value("units")).(py.Dict)
	if features := List(model, "features"); len(features) == 0 {
		t.Fatal("the model lends the product functions of the map")
	}
	model.Delete("features")
	if got, want := plain(t, model), withStepIDs(t, units); !reflect.DeepEqual(got, want) {
		t.Fatalf("the model read from the map differs from the model sent at %s", firstDifference("", got, want))
	}

	// The same model again is no draft; a changed step is one update, at the revision the writer read.
	same, err := ProposeUnits(ctx, id, read.Value("units"), "agent-a", "", read.Value("revision"), true)
	if err != nil || same.Value("proposal") != nil {
		t.Fatalf("an unchanged model: %v %v", same, err)
	}
	changed := ojson.Clone(read.Value("units")).(py.Dict)
	step := Dicts(List(Dicts(List(changed, "functions"))[0], "steps"))[0]
	step.Set("v", "kod")
	step.Set("ref", "main.go:29")
	stale := py.IntOr(read.Value("revision"), 0) - 1
	if _, err := ProposeUnits(ctx, id, changed, "agent-a", "", stale, true); err == nil || !strings.Contains(err.Error(), "revision") {
		t.Fatalf("a model read at an older revision is rejected: %v", err)
	}
	next, err := ProposeUnits(ctx, id, changed, "agent-a", "Step checked in the code", read.Value("revision"), true)
	if err != nil {
		t.Fatal(err)
	}
	if ops := next.Value("proposal").(py.Dict).Value("operations"); ops != int64(1) {
		t.Fatalf("one changed step is one operation: %v", ops)
	}
}

func TestSystemElementsKeepTheirPlaces(t *testing.T) {
	ctx := unitsDB(t)
	projects, _ := Projects(ctx)
	id := py.Str(projects[0].Value("id"))
	units := tenetmapUnits(t)
	// A function that is in no thread cannot be placed.
	broken := ojson.Clone(units).(py.Dict)
	broken.Set("functions", append(List(broken, "functions"), py.NewDict("id", "lost", "n", "Lost", "steps", []any{})))
	if _, err := ProposeUnits(ctx, id, broken, "agent-a", "", nil, false); err == nil {
		t.Fatal("a function outside every thread is rejected")
	}
	if _, err := ProposeUnits(ctx, id, units, "Ola", "", nil, true); err != nil {
		t.Fatal(err)
	}
	data, err := MapData(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	nodes := Index(List(data, "nodes"))
	// A thread put straight under a service breaks the order service, process, thread, function.
	bad := ojson.Clone(Item(nodes, "t-srv-main")).(py.Dict)
	bad.Set("parent", "u-srv")
	err = ValidateElements(ctx, replaced(t, data, "nodes", bad), Index(List(data, "edges")), Index(List(data, "tasks")))
	if err == nil {
		t.Fatal("a thread belongs to a process")
	}
}

func replaced(t *testing.T, data py.Dict, table string, item py.Dict) *ojson.Object {
	t.Helper()
	index := Index(ojson.Clone(List(data, table)).([]any))
	index.Set(Str(item, "id"), item)
	return index
}

// firstDifference is the path of the first place where two plain values differ.
func firstDifference(path string, a, b any) string {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok {
			return path + " (type)"
		}
		for k := range x {
			if _, found := y[k]; !found {
				return path + "." + k + " (only in the first)"
			}
		}
		for k := range y {
			if _, found := x[k]; !found {
				return path + "." + k + " (only in the second)"
			}
			if d := firstDifference(path+"."+k, x[k], y[k]); d != "" {
				return d
			}
		}
		return ""
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return path + " (length)"
		}
		for i := range x {
			if d := firstDifference(path+"["+strconv.Itoa(i)+"]", x[i], y[i]); d != "" {
				return d
			}
		}
		return ""
	}
	if !reflect.DeepEqual(a, b) {
		return path + ": " + fmt.Sprint(a) + " ≠ " + fmt.Sprint(b)
	}
	return ""
}

func TestDraftsOfTheSystemShowTheModelTheyWouldLeave(t *testing.T) {
	ctx := unitsDB(t)
	projects, _ := Projects(ctx)
	id := py.Str(projects[0].Value("id"))
	units := tenetmapUnits(t)
	if _, err := ProposeUnits(ctx, id, units, "Ola", "", nil, true); err != nil {
		t.Fatal(err)
	}
	none, err := UnitsDrafts(ctx, id)
	if err != nil || len(List(none, "drafts")) != 0 {
		t.Fatalf("no open drafts: %v %v", none, err)
	}
	read, _ := Units(ctx, id)
	changed := ojson.Clone(read.Value("units")).(py.Dict)
	fn := Dicts(List(changed, "functions"))[0]
	step := Dicts(List(fn, "steps"))[0]
	step.Set("n", "Renamed step")
	fn.Set("steps", List(fn, "steps")[1:]) // the first step goes away...
	fn.Set("steps", append([]any{step}, List(fn, "steps")...))
	step2 := ojson.Clone(step).(py.Dict)
	step2.Delete("id")
	step2.Set("n", "A new step")
	fn.Set("steps", append(List(fn, "steps"), step2))
	draft, err := ProposeUnits(ctx, id, changed, "agent-a", "Rename and add a step", read.Value("revision"), false)
	if err != nil {
		t.Fatal(err)
	}
	pid := draft.Value("proposal").(py.Dict).Value("id")
	list, err := UnitsDrafts(ctx, id)
	if err != nil || len(List(list, "drafts")) != 1 {
		t.Fatalf("one open draft of the System: %v %v", list, err)
	}
	preview, err := UnitsDraft(ctx, id, pid, nil)
	if err != nil {
		t.Fatal(err)
	}
	what := map[string]string{}
	for _, c := range Dicts(List(preview, "changes")) {
		what[Str(c, "address")] = Str(c, "change")
	}
	first := Str(step, "id")
	if what[first] != "changed" || len(what) != 2 {
		t.Fatalf("one changed and one added step: %v", what)
	}
	fns := Dicts(List(preview.Value("units").(py.Dict), "functions"))
	steps := Dicts(List(fns[0], "steps"))
	if Str(steps[0], "n") != "Renamed step" || Str(steps[len(steps)-1], "n") != "A new step" {
		t.Fatalf("the preview shows the model of the draft: %v", JSON(steps))
	}
	now, _ := Units(ctx, id)
	if Str(Dicts(List(Dicts(List(now.Value("units").(py.Dict), "functions"))[0], "steps"))[0], "n") == "Renamed step" {
		t.Fatal("a preview does not change the map")
	}
}

func TestRulesReadTheAssumptionsOfTheSystemByAddress(t *testing.T) {
	ctx := unitsDB(t)
	projects, _ := Projects(ctx)
	id := py.Str(projects[0].Value("id"))
	if _, err := ProposeUnits(ctx, id, tenetmapUnits(t), "Ola", "", nil, true); err != nil {
		t.Fatal(err)
	}
	all, err := ProjectRules(ctx, id, RulesQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if py.IntOr(all.Value("system_assumptions"), 0) < 10 {
		t.Fatalf("the index counts the assumptions of the System: %v", all.Value("system_assumptions"))
	}
	if md := RulesMarkdown(ctx, all, "http://127.0.0.1:8765/", 0); !strings.Contains(md, "u-srv") {
		t.Fatal("the list at the start of a session names how to read the System")
	}
	srv, err := ProjectRules(ctx, id, RulesQuery{IDs: []any{"u-srv"}})
	if err != nil {
		t.Fatal(err)
	}
	levels := map[string]int{}
	for _, item := range Dicts(List(srv, "system")) {
		levels[Str(item, "level")]++
		if path := StrList(item.Value("path")); len(path) == 0 || path[0] != "Serwer tenetmap" {
			t.Fatalf("a path starts at the service: %v", path)
		}
	}
	if levels["service"] != 1 || levels["step"] < 5 {
		t.Fatalf("the service and its steps: %v", levels)
	}
	md := RulesMarkdown(ctx, srv, "http://127.0.0.1:8765/", 0)
	if !strings.Contains(md, "## System › Serwer tenetmap · `u-srv`") {
		t.Fatalf("the assumptions of the service are listed: %s", md)
	}
	// The element assumptions of a step come up in check_change on the way up from the step.
	check, err := CheckChange(ctx, id, "zmiana kroku", CheckArgs{ElementIDs: []any{"k-srv-main-start-1"}})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, note := range Dicts(anyList(check.Value("element_assumptions"))) {
		seen[Str(note, "id")] = true
	}
	if len(seen) == 0 {
		t.Fatalf("check_change names the assumptions of the step and the service: %v", check.Keys())
	}
}

func TestTheHistoryOfAnElementNamesEachChange(t *testing.T) {
	ctx := unitsDB(t)
	projects, _ := Projects(ctx)
	id := py.Str(projects[0].Value("id"))
	if _, err := ProposeUnits(ctx, id, tenetmapUnits(t), "Ola", "Model of Tenetmap", nil, true); err != nil {
		t.Fatal(err)
	}
	read, _ := Units(ctx, id)
	changed := ojson.Clone(read.Value("units")).(py.Dict)
	step := Dicts(List(Dicts(List(changed, "functions"))[0], "steps"))[0]
	address := Str(step, "id")
	step.Set("v", "brak")
	if _, err := ProposeUnits(ctx, id, changed, "agent-a", "The step is not in the code", read.Value("revision"), true); err != nil {
		t.Fatal(err)
	}
	read, _ = Units(ctx, id)
	again := ojson.Clone(read.Value("units")).(py.Dict)
	Dicts(List(Dicts(List(again, "functions"))[0], "steps"))[0].Set("n", "Waiting")
	if _, err := ProposeUnits(ctx, id, again, "agent-b", "Rename", read.Value("revision"), false); err != nil {
		t.Fatal(err)
	}
	history, err := UnitHistory(ctx, id, address)
	if err != nil {
		t.Fatal(err)
	}
	entries := Dicts(List(history, "entries"))
	if len(entries) != 2 || Str(entries[0], "change") != "changed" || Str(entries[1], "change") != "added" {
		t.Fatalf("the change and the start, newest first: %v", JSON(entries))
	}
	if Str(entries[0], "author") != "agent-a" || entries[0].Value("revision") == nil || Str(entries[0], "reason") != "The step is not in the code" {
		t.Fatalf("who, when and why: %v", JSON(entries[0]))
	}
	if open := Dicts(List(history, "open")); len(open) != 1 || Str(open[0], "author") != "agent-b" {
		t.Fatalf("the open draft that would rename the step: %v", JSON(open))
	}
	function := "f-" + Str(Dicts(List(read.Value("units").(py.Dict), "functions"))[0], "id")
	whole, _ := UnitHistory(ctx, id, function)
	if len(List(whole, "entries")) <= len(entries) {
		t.Fatal("the history of a function holds that of its steps")
	}
}

func TestADraftOfAProjectAssumptionIsADraftOfTheSystem(t *testing.T) {
	ctx := unitsDB(t)
	projects, _ := Projects(ctx)
	id := py.Str(projects[0].Value("id"))
	if _, err := ProposeUnits(ctx, id, tenetmapUnits(t), "Ola", "", nil, true); err != nil {
		t.Fatal(err)
	}
	data, err := MapData(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	rule := "z-test"
	setup := []any{
		py.NewDict("op", "add", "kind", "node", "id", "z-set", "values", py.NewDict("label", "Założenia", "type", "group", "x", 900, "y", 0)),
		py.NewDict("op", "add", "kind", "node", "id", rule, "values", py.NewDict("label", "A rule", "type", "assumption",
			"parent", "z-set", "description", "Text.", "x", 920, "y", 40)),
	}
	first, err := Propose(ctx, id, data.Value("revision"), setup, "Ola", "Rules", ProposeArgs{UI: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decide(ctx, first.Value("id"), first.Value("version"), "approve", "Ola", "", true); err != nil {
		t.Fatal(err)
	}
	if data, err = MapData(ctx, id); err != nil {
		t.Fatal(err)
	}
	ops := []any{py.NewDict("op", "update", "kind", "node", "id", rule, "values", py.NewDict("rationale", "Because of the docs."))}
	draft, err := Propose(ctx, id, data.Value("revision"), ops, "Ola", "Reasons", ProposeArgs{UI: true})
	if err != nil {
		t.Fatal(err)
	}
	list, _ := UnitsDrafts(ctx, id)
	if len(List(list, "drafts")) != 1 {
		t.Fatalf("the draft is listed in the System: %v", JSON(list))
	}
	preview, err := UnitsDraft(ctx, id, draft.Value("id"), nil)
	if err != nil {
		t.Fatal(err)
	}
	changes := Dicts(List(preview, "changes"))
	if len(changes) != 1 || Str(changes[0], "address") != rule || Str(changes[0], "type") != "assumption" {
		t.Fatalf("one changed assumption: %v", JSON(changes))
	}
	found := false
	for _, a := range Dicts(List(preview.Value("units").(py.Dict).Value("project").(py.Dict), "assumptions")) {
		if Str(a, "id") == rule {
			found = Str(a, "why") == "Because of the docs."
		}
	}
	if !found {
		t.Fatal("the preview carries the new reason of the assumption")
	}
}

func TestTheOwnerLinksAProductFunctionThroughADraft(t *testing.T) {
	ctx := unitsDB(t)
	projects, _ := Projects(ctx)
	id := py.Str(projects[0].Value("id"))
	if _, err := ProposeUnits(ctx, id, tenetmapUnits(t), "Ola", "", nil, true); err != nil {
		t.Fatal(err)
	}
	read, err := Units(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var feature string
	for _, f := range Dicts(List(read.Value("units").(py.Dict), "features")) {
		if Str(f, "type") != "group" {
			feature = Str(f, "id")
			break
		}
	}
	if feature == "" {
		t.Fatal("the project has a product function")
	}
	service := Str(Dicts(List(tenetmapUnits(t), "services"))[0], "id")
	links := func() any {
		data, err := MapData(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return Item(Index(List(data, "nodes")), feature).Value("unit")
	}
	decide := func(addresses []string) {
		t.Helper()
		draft, err := ProposeFeatureLink(ctx, id, feature, addresses, "Ola", "Link")
		if err != nil {
			t.Fatal(err)
		}
		if draft.Value("status") != "pending" {
			t.Fatalf("the link waits for a decision: %v", draft.Value("status"))
		}
		preview, err := UnitsDraft(ctx, id, draft.Value("id"), nil)
		if err != nil {
			t.Fatal(err)
		}
		if changes := Dicts(List(preview, "changes")); len(changes) != 1 || Str(changes[0], "address") != feature {
			t.Fatalf("the link is a change of the System: %v", JSON(List(preview, "changes")))
		}
		if len(List(preview.Value("units").(py.Dict), "features")) == 0 {
			t.Fatal("the preview of the draft keeps the product functions")
		}
		if _, err := Decide(ctx, draft.Value("id"), draft.Value("version"), "approve", "Ola", "", true); err != nil {
			t.Fatal(err)
		}
	}
	decide([]string{"u-" + service, "u-" + service})
	if got := JSON(links()); got != `{"system":["u-`+service+`"]}` {
		t.Fatalf("the function is linked once: %s", got)
	}
	decide(nil)
	if got := links(); got != nil {
		t.Fatalf("an empty list unlinks the function: %s", JSON(got))
	}
	if _, err := ProposeFeatureLink(ctx, id, feature, []string{"nowhere"}, "Ola", ""); err == nil {
		t.Fatal("an address outside the System is refused")
	}
	if _, err := ProposeFeatureLink(ctx, id, "u-"+service, []string{"u-" + service}, "Ola", ""); err == nil {
		t.Fatal("an element of the System is no product function")
	}
}

func TestADraftOfAProductFunctionIsADraftOfTheSystem(t *testing.T) {
	ctx := unitsDB(t)
	projects, _ := Projects(ctx)
	id := py.Str(projects[0].Value("id"))
	if _, err := ProposeUnits(ctx, id, tenetmapUnits(t), "Ola", "", nil, true); err != nil {
		t.Fatal(err)
	}
	data, err := MapData(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	ops := []any{
		py.NewDict("op", "add", "kind", "node", "id", "pf-group", "values", py.NewDict("label", "Sharing", "type", "group", "x", 1200, "y", 0)),
		py.NewDict("op", "add", "kind", "node", "id", "pf-link", "values", py.NewDict("label", "Share a link", "type", "action",
			"parent", "pf-group", "description", "", "x", 1220, "y", 40)),
	}
	draft, err := Propose(ctx, id, data.Value("revision"), ops, "Ola", "A new product function", ProposeArgs{UI: true})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := UnitsDraft(ctx, id, draft.Value("id"), nil)
	if err != nil {
		t.Fatal(err)
	}
	changes := Dicts(List(preview, "changes"))
	if len(changes) != 2 || Str(changes[0], "change") != "added" {
		t.Fatalf("the new group and function are changes of the System: %v", JSON(changes))
	}
	found := false
	for _, f := range Dicts(List(preview.Value("units").(py.Dict), "features")) {
		if Str(f, "id") == "pf-link" {
			found = JSON(f.Value("path")) == `["Sharing"]`
		}
	}
	if !found {
		t.Fatal("the preview lists the new product function in its group")
	}
}

func TestTheOwnerEditsTheAssumptionsOfAServiceThroughADraft(t *testing.T) {
	ctx := unitsDB(t)
	projects, _ := Projects(ctx)
	id := py.Str(projects[0].Value("id"))
	if _, err := ProposeUnits(ctx, id, tenetmapUnits(t), "Ola", "", nil, true); err != nil {
		t.Fatal(err)
	}
	data, err := MapData(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	service := Str(Dicts(List(tenetmapUnits(t), "services"))[0], "id")
	node := Item(Index(List(data, "nodes")), "u-"+service)
	unit := ojson.Clone(node.Value("unit")).(py.Dict)
	unit.Set("as_meta", []any{py.NewDict("v", "plan", "src", "docs/plan.md")})
	ops := []any{py.NewDict("op", "update", "kind", "node", "id", "u-"+service, "values",
		py.NewDict("assumptions", []any{"Only one writer at a time."}, "unit", unit))}
	draft, err := Propose(ctx, id, data.Value("revision"), ops, "Ola", "Assumptions", ProposeArgs{UI: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decide(ctx, draft.Value("id"), draft.Value("version"), "approve", "Ola", "", true); err != nil {
		t.Fatal(err)
	}
	read, err := Units(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range Dicts(List(read.Value("units").(py.Dict), "services")) {
		if Str(s, "id") == service {
			if got := JSON(s.Value("as")); got != `[{"v":"plan","src":"docs/plan.md","t":"Only one writer at a time."}]` {
				t.Fatalf("the service carries the new assumption with its state and source: %s", got)
			}
			return
		}
	}
	t.Fatal("the service is still in the model")
}

func TestTheProjectHistoryListsApprovedDraftsWithTheirElements(t *testing.T) {
	ctx := unitsDB(t)
	projects, _ := Projects(ctx)
	id := py.Str(projects[0].Value("id"))
	if _, err := ProposeUnits(ctx, id, tenetmapUnits(t), "Ola", "The model", nil, true); err != nil {
		t.Fatal(err)
	}
	data, err := MapData(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	ops := []any{py.NewDict("op", "add", "kind", "node", "id", "h-new", "values", py.NewDict("label", "Export a report",
		"type", "action", "x", 1400, "y", 0))}
	draft, err := Propose(ctx, id, data.Value("revision"), ops, "Ola", "A report", ProposeArgs{UI: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decide(ctx, draft.Value("id"), draft.Value("version"), "approve", "Jan", "", true); err != nil {
		t.Fatal(err)
	}
	list, err := ProjectHistory(ctx, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	revisions := Dicts(List(list, "revisions"))
	if len(revisions) < 2 || Str(revisions[0], "reason") != "A report" || Str(revisions[0], "reviewer") != "Jan" {
		t.Fatalf("the newest approved draft comes first: %v", JSON(revisions[0]))
	}
	changes := Dicts(List(revisions[0], "changes"))
	if len(changes) != 1 || Str(changes[0], "address") != "h-new" || Str(changes[0], "change") != "added" || changes[0].Value("after") != nil {
		t.Fatalf("the list names the changed element without its differences: %v", JSON(changes))
	}
	one, err := ProjectHistory(ctx, id, py.IntOr(revisions[0].Value("revision"), 0))
	if err != nil {
		t.Fatal(err)
	}
	if Dicts(List(Dicts(List(one, "revisions"))[0], "changes"))[0].Value("after") == nil {
		t.Fatal("the chosen revision carries its differences")
	}
}

// The test shop of the scenario map (examples/sklep-testowy) keeps its C4 fields on the way through the map: the
// systems at the root, c4, sys and parts of a service, the steps and frames of a scenario.
func TestScenarioMapFieldsSurviveTheMap(t *testing.T) {
	ctx := unitsDB(t)
	raw, err := os.ReadFile("testdata/units-sklep-testowy.json")
	if err != nil {
		t.Fatal(err)
	}
	v, err := ojson.Loads(raw)
	if err != nil {
		t.Fatal(err)
	}
	units := v.(py.Dict)
	nodes, edges, err := UnitsToElements(ctx, units)
	if err != nil {
		t.Fatal(err)
	}
	back := ElementsToUnits(dictsToAny(nodes), dictsToAny(edges))
	if got, want := plain(t, back), withStepIDs(t, units); !reflect.DeepEqual(got, want) {
		t.Fatalf("the shop changed on the way through the map at %s", firstDifference("", got, want))
	}
	api := plain(t, Dicts(List(back, "services"))[4]).(map[string]any)
	if api["id"] != "api" || api["c4"] != "cont" || api["sys"] != "sklep" || len(api["parts"].([]any)) != 11 {
		t.Fatalf("the API lost its C4 fields: %v", api)
	}
}

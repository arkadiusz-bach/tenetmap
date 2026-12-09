package store

// The System: the project's model by services, kept as elements of the map document so it shares the map's drafts,
// review, revisions and history. Its elements:
//
//	system              group     the root; its unit field keeps the participants, the project notes and other lists
//	u-<service>         service   a program, a data store, a shared part or an external system
//	p-<service>-<proc>  process   a process of a service
//	t-<service>-<thr>   thread    a thread (goroutine, event loop) of a process
//	f-<function>        function  what a thread does for a caller, in steps
//	k-<function>-<n>    action    a step of a function; the id stays when the steps move
//	w-<scenario>        diagram   an exchange step by step across services (diagram_kind sequence)
//	x-<exchange>        edge      what flows between two services (relation exchange)
//	s-<meeting>         edge      where two threads meet (relation sync)
//
// Each element keeps the fields of the views that the map has no column for in its unit object. get_units turns
// the elements back into the JSON the System view reads, and put_units turns a model into a draft of the map.

import (
	"context"
	"sort"
	"strconv"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// SystemRoot is the id of the group that holds the System of a project.
const SystemRoot = "system"

// SystemTypes are the node types of the System; a step is an action and an exchange step by step a diagram.
var SystemTypes = set("service", "process", "thread", "function")

// SystemRelations are the relations of System edges.
var SystemRelations = set("exchange", "sync")

// unitMaxBytes limits the unit field of one element.
const unitMaxBytes = 200_000

// systemParents: the type of the parent each System type needs.
var systemParents = map[string]string{"process": "service", "thread": "process", "function": "thread"}

func validateSystem(ctx context.Context, nodes, edges *ojson.Object) error {
	for _, table := range []*ojson.Object{nodes, edges} {
		for _, key := range table.Keys() {
			item := Item(table, key)
			if v, ok := item.Get("unit"); ok && v != nil {
				d, isDict := v.(py.Dict)
				if !isDict {
					return invalid(ctx, "The field unit of {id} must be an object.", i18n.P{"id": key})
				}
				if len(JSON(d)) > unitMaxBytes {
					return invalid(ctx, "The field unit of {id} is larger than {limit} bytes.", i18n.P{"id": key, "limit": unitMaxBytes})
				}
			}
		}
	}
	for _, key := range nodes.Keys() {
		node := Item(nodes, key)
		typ := Str(node, "type")
		if !SystemTypes[typ] {
			continue
		}
		parent := Item(nodes, py.Str(node.Value("parent")))
		if typ == "service" {
			if parent == nil || Str(parent, "id") != SystemRoot || Str(parent, "type") != "group" {
				return invalid(ctx, "A service belongs to the group {root}.", i18n.P{"root": SystemRoot})
			}
			continue
		}
		if want := systemParents[typ]; parent == nil || Str(parent, "type") != want {
			return invalid(ctx, "Element {id} of type {type} belongs to an element of type {parent}.",
				i18n.P{"id": key, "type": typ, "parent": want})
		}
	}
	for _, key := range edges.Keys() {
		edge := Item(edges, key)
		relation, _ := edge.Value("relation").(string)
		if !SystemRelations[relation] {
			continue
		}
		want := map[string]string{"exchange": "service", "sync": "thread"}[relation]
		for _, end := range []string{"source", "target"} {
			if Str(Item(nodes, py.Str(edge.Value(end))), "type") != want {
				return invalid(ctx, "Arrow {id} with the relation {relation} joins elements of type {type}.",
					i18n.P{"id": key, "relation": relation, "type": want})
			}
		}
	}
	return nil
}

// without copies d without the given keys.
func without(d py.Dict, keys ...string) py.Dict {
	skip := set(keys...)
	out := ojson.NewObject()
	if d == nil {
		return out
	}
	for _, k := range d.Keys() {
		if !skip[k] {
			out.Set(k, ojson.Clone(d.Value(k)))
		}
	}
	return out
}

func coordinate(v any) any {
	if _, ok := py.Number(v); ok {
		return v
	}
	return int64(0)
}

func systemNode(id, typ, label, parent string, unit py.Dict) py.Dict {
	var p any
	if parent != "" {
		p = parent
	}
	return py.NewDict("id", id, "label", label, "type", typ, "x", int64(0), "y", int64(0), "description", "",
		"assumptions", []any{}, "parent", p, "unit", unit)
}

// stepAddress is the id of a step: its own id, or the function and its position for a step that has none yet.
func stepAddress(fn string, step py.Dict, i int) string {
	if id, ok := step.Value("id").(string); ok && id != "" {
		return id
	}
	return "k-" + fn + "-" + strconv.Itoa(i+1)
}

// UnitsToElements turns a model by services into the nodes and edges of the System, in the order the views list them.
func UnitsToElements(ctx context.Context, units py.Dict) ([]py.Dict, []py.Dict, error) {
	if err := checkUnits(ctx, units); err != nil {
		return nil, nil, err
	}
	if err := checkUnitLists(ctx, units); err != nil {
		return nil, nil, err
	}
	if err := checkSteps(ctx, units, nil); err != nil {
		return nil, nil, err
	}
	if err := checkUnitValues(ctx, units); err != nil {
		return nil, nil, err
	}
	if err := checkExecutionFlow(ctx, units); err != nil {
		return nil, nil, err
	}
	if err := checkScenarioDetails(ctx, units); err != nil {
		return nil, nil, err
	}
	var nodes, edges []py.Dict
	nodes = append(nodes, systemNode(SystemRoot, "group", "System", "", rootUnit(units)))
	functions := map[string]py.Dict{}
	for _, f := range Dicts(List(units, "functions")) {
		functions[Str(f, "id")] = f
	}
	threadOf := map[string]string{} // function -> thread node
	order := map[string]int{}       // function -> place in its thread
	for _, s := range Dicts(List(units, "services")) {
		sid := Str(s, "id")
		// The assumptions of a service are the element assumptions of its node, as those of a step; their id,
		// source and state stay beside them in the unit field.
		unit := without(s, "id", "n", "procs", "as")
		texts, meta := []any{}, []any{}
		for _, a := range anyList(s.Value("as")) {
			d, ok := a.(py.Dict)
			if !ok {
				texts = append(texts, py.Str(a))
				meta = append(meta, ojson.NewObject())
				continue
			}
			texts = append(texts, py.Str(d.Value("t")))
			meta = append(meta, without(d, "t"))
		}
		if _, had := s.Get("as"); had {
			unit.Set("as_meta", meta)
		}
		node := systemNode("u-"+sid, "service", Str(s, "n"), SystemRoot, unit)
		node.Set("assumptions", texts)
		node.Set("x", coordinate(s.Value("x")))
		node.Set("y", coordinate(s.Value("y")))
		nodes = append(nodes, node)
		for _, p := range Dicts(List(s, "procs")) {
			pid := "p-" + sid + "-" + Str(p, "id")
			nodes = append(nodes, systemNode(pid, "process", Str(p, "n"), "u-"+sid, without(p, "id", "n", "threads")))
			for _, th := range Dicts(List(p, "threads")) {
				tid := "t-" + sid + "-" + Str(th, "id")
				nodes = append(nodes, systemNode(tid, "thread", Str(th, "n"), pid, without(th, "id", "n", "f")))
				for i, f := range StrList(th.Value("f")) {
					threadOf[f] = tid
					order[f] = i
				}
			}
		}
	}
	stepIDs := map[string][]string{}
	for place, f := range Dicts(List(units, "functions")) {
		fid := Str(f, "id")
		tid, ok := threadOf[fid]
		if !ok {
			return nil, nil, invalid(ctx, "Function {id} is in no thread of a service.", i18n.P{"id": fid})
		}
		unit := without(f, "id", "n", "steps", "svc", "th")
		unit.Set("i", int64(order[fid]))
		unit.Set("o", int64(place)) // the place in the list of all functions, which the views keep
		nodes = append(nodes, systemNode("f-"+fid, "function", Str(f, "n"), tid, unit))
		for i, step := range Dicts(List(f, "steps")) {
			id := stepAddress(fid, step, i)
			stepIDs[fid] = append(stepIDs[fid], id)
			su := without(step, "id", "n", "d", "as")
			su.Set("i", int64(i))
			node := systemNode(id, "action", Str(step, "n"), "f-"+fid, su)
			node.Set("description", py.Str(getOr(step, "d", "")))
			rules := []any{}
			for _, a := range anyList(getOr(step, "as", []any{})) {
				rules = append(rules, a)
			}
			node.Set("assumptions", rules)
			nodes = append(nodes, node)
		}
	}
	for _, w := range Dicts(List(units, "scenarios")) {
		unit := without(w, "id", "n", "d")
		messages := []any{}
		for _, m := range anyList(w.Value("m")) {
			q, ok := m.([]any)
			if ok && len(q) > 4 {
				q = append([]any{}, q...)
				if n, isNumber := py.Number(q[4]); isNumber && n >= 1 && int(n) <= len(stepIDs[py.Str(q[3])]) {
					q[4] = stepIDs[py.Str(q[3])][int(n)-1]
				}
				messages = append(messages, q)
				continue
			}
			messages = append(messages, m)
		}
		unit.Set("m", messages)
		node := systemNode("w-"+Str(w, "id"), "diagram", Str(w, "n"), SystemRoot, unit)
		node.Set("diagram_kind", "sequence")
		node.Set("description", py.Str(getOr(w, "d", "")))
		nodes = append(nodes, node)
	}
	for _, x := range Dicts(List(units, "exchanges")) {
		edges = append(edges, py.NewDict("id", Str(x, "id"), "label", py.Str(getOr(x, "pr", "")),
			"source", "u-"+py.Str(x.Value("a")), "target", "u-"+py.Str(x.Value("b")), "condition", "",
			"description", py.Str(getOr(x, "w", "")), "assumptions", []any{}, "relation", "exchange",
			"unit", without(x, "id", "a", "b", "pr", "w")))
	}
	for _, y := range Dicts(List(units, "sync")) {
		end := func(field string) string {
			pair := StrList(y.Value(field))
			if len(pair) < 2 {
				return ""
			}
			f := functions[pair[1]]
			return "t-" + Str(f, "svc") + "-" + pair[0]
		}
		edges = append(edges, py.NewDict("id", "s-"+Str(y, "id"), "label", py.Str(getOr(y, "k", "")),
			"source", end("a"), "target", end("b"), "condition", "", "description", py.Str(getOr(y, "t", "")),
			"assumptions", []any{}, "relation", "sync", "unit", without(y, "id", "k", "t")))
	}
	return nodes, edges, nil
}

// rootUnit is what the root of the System keeps of a model: everything but its lists. The assumptions of the project
// are the assumptions of the map; ones the model brought itself (P1… before the System moved into the map) stay as
// earlier_assumptions, and the ones the map lent to the model (from: map) are not stored again.
func rootUnit(units py.Dict) py.Dict {
	// features are the product functions of the map, which get_units lends to the model; they live on the map.
	unit := without(units, "services", "functions", "sync", "exchanges", "scenarios", "features")
	project, ok := unit.Value("project").(py.Dict)
	if !ok {
		return unit
	}
	own := []any{}
	for _, a := range anyList(project.Value("assumptions")) {
		if d, isDict := a.(py.Dict); isDict && d.Value("from") == "map" {
			continue
		}
		own = append(own, a)
	}
	project.Delete("assumptions")
	if len(own) > 0 {
		project.Set("earlier_assumptions", append(anyList(getOr(project, "earlier_assumptions", []any{})), own...))
	}
	if project.Len() == 0 {
		// The reader adds an empty entry to lend the assumptions of the map (ElementsToUnits); it says nothing.
		unit.Delete("project")
	}
	return unit
}

// storedRootUnit is the unit of a stored root as rootUnit writes one now: an empty project entry, which a root
// written earlier may hold, says nothing, so it is no difference between the root on the map and a new one.
func storedRootUnit(unit any) any {
	d, ok := unit.(py.Dict)
	if !ok {
		return unit
	}
	if project, isDict := d.Value("project").(py.Dict); isDict && project.Len() == 0 {
		return without(d, "project")
	}
	return unit
}

// mapAssumptions are the assumptions of the project on the map as the model by services lists them: level project,
// the state of the rule and the path of groups as the source.
func mapAssumptions(nodes, edges []any) []any {
	index := Index(nodes)
	out := []any{}
	for _, rule := range Dicts(ProjectAssumptions(nodes, edges)) {
		id := Str(rule, "id")
		node := Item(index, id)
		if node == nil {
			continue
		}
		path := []string{}
		for _, parent := range ancestors(index, id) {
			path = append(path, py.Str(Get(Item(index, parent), "label")))
		}
		status := py.Str(getOr(node, "status", "accepted"))
		if status == "" {
			status = "accepted"
		}
		rule := py.NewDict("id", id, "t", node.Value("label"), "d", getOr(node, "description", ""),
			"src", strings.Join(path, " › "), "status", status, "level", "project", "from", "map")
		// The reason and the decision travel with it, so the System shows the whole assumption, not only its title.
		for _, field := range [][2]string{{"rationale", "why"}, {"decided", "decided"}, {"superseded_by", "superseded_by"}} {
			if v := node.Value(field[0]); v != nil && py.Str(v) != "" {
				rule.Set(field[1], v)
			}
		}
		out = append(out, rule)
	}
	return out
}

// systemNodes are the nodes of the System in a document: the root and everything below it.
func systemNodes(nodes []any) []py.Dict {
	index := Index(nodes)
	if Item(index, SystemRoot) == nil {
		return nil
	}
	var out []py.Dict
	for _, n := range Dicts(nodes) {
		for p := n; p != nil; p = Item(index, py.Str(p.Value("parent"))) {
			if Str(p, "id") == SystemRoot {
				out = append(out, n)
				break
			}
		}
	}
	return out
}

func systemEdges(edges []any) []py.Dict {
	var out []py.Dict
	for _, e := range Dicts(edges) {
		if SystemRelations[py.Str(e.Value("relation"))] {
			out = append(out, e)
		}
	}
	return out
}

func unitOf(d py.Dict) py.Dict {
	if u, ok := d.Value("unit").(py.Dict); ok {
		return ojson.Clone(u).(py.Dict)
	}
	return ojson.NewObject()
}

func byPlace(items []py.Dict) {
	sort.SliceStable(items, func(a, b int) bool {
		return py.IntOr(Get(unitOf(items[a]), "i"), 0) < py.IntOr(Get(unitOf(items[b]), "i"), 0)
	})
}

// ElementsToUnits turns the System of a document back into a model by services; nil when the document has none.
func ElementsToUnits(nodes, edges []any) py.Dict {
	own := systemNodes(nodes)
	if own == nil {
		return nil
	}
	children := map[string][]py.Dict{}
	var root py.Dict
	for _, n := range own {
		if Str(n, "id") == SystemRoot {
			root = n
			continue
		}
		children[py.Str(n.Value("parent"))] = append(children[py.Str(n.Value("parent"))], n)
	}
	units := unitOf(root)
	services, functions, scenarios := []any{}, []any{}, []any{}
	stepNumber := map[string]int64{}
	place := map[string]int64{} // function id -> its place in the list of all functions
	for _, s := range children[SystemRoot] {
		if Str(s, "type") != "service" {
			continue
		}
		sid := Str(s, "id")[2:]
		service := unitOf(s)
		service.Set("id", sid)
		service.Set("n", s.Value("label"))
		if meta, had := service.Get("as_meta"); had || py.Truthy(s.Value("assumptions")) {
			list := anyList(meta)
			as := []any{}
			for i, text := range anyList(getOr(s, "assumptions", []any{})) {
				item := ojson.NewObject()
				if i < len(list) {
					if d, ok := list[i].(py.Dict); ok {
						item = ojson.Clone(d).(py.Dict)
					}
				}
				item.Set("t", text)
				as = append(as, item)
			}
			service.Delete("as_meta")
			service.Set("as", as)
		}
		procs := []any{}
		for _, p := range children[Str(s, "id")] {
			proc := unitOf(p)
			proc.Set("id", Str(p, "id")[len("p-"+sid+"-"):])
			proc.Set("n", p.Value("label"))
			threads := []any{}
			for _, th := range children[Str(p, "id")] {
				tid := Str(th, "id")[len("t-"+sid+"-"):]
				thread := unitOf(th)
				thread.Set("id", tid)
				thread.Set("n", th.Value("label"))
				fns := children[Str(th, "id")]
				byPlace(fns)
				ids := []any{}
				for _, f := range fns {
					fid := Str(f, "id")[2:]
					ids = append(ids, fid)
					fn := unitOf(f)
					place[fid] = py.IntOr(fn.Value("o"), int64(len(place)))
					fn.Delete("i")
					fn.Delete("o")
					fn.Set("id", fid)
					fn.Set("svc", sid)
					fn.Set("th", tid)
					fn.Set("n", f.Value("label"))
					steps := children[Str(f, "id")]
					byPlace(steps)
					list := []any{}
					for i, k := range steps {
						step := unitOf(k)
						step.Delete("i")
						step.Set("id", Str(k, "id"))
						step.Set("n", k.Value("label"))
						step.Set("d", getOr(k, "description", ""))
						step.Set("as", ojson.Clone(getOr(k, "assumptions", []any{})))
						stepNumber[Str(k, "id")] = int64(i + 1)
						list = append(list, step)
					}
					fn.Set("steps", list)
					functions = append(functions, fn)
				}
				thread.Set("f", ids)
				threads = append(threads, thread)
			}
			proc.Set("threads", threads)
			procs = append(procs, proc)
		}
		service.Set("procs", procs)
		services = append(services, service)
	}
	for _, w := range children[SystemRoot] {
		if Str(w, "type") != "diagram" {
			continue
		}
		scenario := unitOf(w)
		scenario.Set("id", Str(w, "id")[2:])
		scenario.Set("n", w.Value("label"))
		scenario.Set("d", getOr(w, "description", ""))
		messages := []any{}
		for _, m := range anyList(scenario.Value("m")) {
			if q, ok := m.([]any); ok && len(q) > 4 {
				if n, found := stepNumber[py.Str(q[4])]; found {
					q = append([]any{}, q...)
					q[4] = n
				}
				messages = append(messages, q)
				continue
			}
			messages = append(messages, m)
		}
		scenario.Set("m", messages)
		scenarios = append(scenarios, scenario)
	}
	sort.SliceStable(functions, func(a, b int) bool {
		return place[Str(functions[a].(py.Dict), "id")] < place[Str(functions[b].(py.Dict), "id")]
	})
	exchanges, meetings := []any{}, []any{}
	for _, e := range systemEdges(edges) {
		item := unitOf(e)
		if e.Value("relation") == "exchange" {
			item.Set("id", Str(e, "id"))
			item.Set("a", Str(e, "source")[2:])
			item.Set("b", Str(e, "target")[2:])
			item.Set("pr", e.Value("label"))
			item.Set("w", getOr(e, "description", ""))
			exchanges = append(exchanges, item)
		} else {
			item.Set("id", Str(e, "id")[2:])
			item.Set("k", e.Value("label"))
			item.Set("t", getOr(e, "description", ""))
			meetings = append(meetings, item)
		}
	}
	project, ok := units.Value("project").(py.Dict)
	if !ok {
		project = ojson.NewObject()
		units.Set("project", project)
	}
	// A root stored before the assumptions of the project came from the map still has the model's own.
	if own := anyList(project.Value("assumptions")); len(own) > 0 {
		project.Set("earlier_assumptions", append(anyList(getOr(project, "earlier_assumptions", []any{})), own...))
	}
	project.Set("assumptions", mapAssumptions(nodes, edges))
	units.Set("services", services)
	units.Set("functions", functions)
	units.Set("sync", meetings)
	units.Set("exchanges", exchanges)
	units.Set("scenarios", scenarios)
	return units
}

// nodeValues are the fields of a System node a draft sets; edgeValues the same for an edge.
var (
	nodeValues = []string{"label", "type", "x", "y", "description", "assumptions", "parent", "diagram_kind", "unit"}
	edgeValues = []string{"label", "source", "target", "description", "relation", "unit"}
)

// systemOperations are the draft operations that turn the System of a document into the given elements. An element
// under a removed one goes with it, so it gets no operation of its own.
func systemOperations(data py.Dict, nodes, edges []py.Dict) []any {
	current := Index(List(data, "nodes"))
	currentEdges := Index(List(data, "edges"))
	wanted := map[string]bool{}
	ops := []any{}
	diff := func(kind string, fields []string, table *ojson.Object, item py.Dict) {
		key := Str(item, "id")
		wanted[key] = true
		old := Item(table, key)
		values := ojson.NewObject()
		for _, f := range fields {
			v, ok := item.Get(f)
			if !ok {
				continue
			}
			same := old != nil && py.Equal(old.Value(f), v)
			if !same && old != nil && key == SystemRoot && f == "unit" {
				same = py.Equal(storedRootUnit(old.Value(f)), v)
			}
			if !same {
				values.Set(f, ojson.Clone(v))
			}
		}
		if old == nil {
			ops = append(ops, py.NewDict("op", "add", "kind", kind, "id", key, "values", values))
		} else if values.Len() > 0 {
			ops = append(ops, py.NewDict("op", "update", "kind", kind, "id", key, "values", values))
		}
	}
	for _, n := range nodes {
		diff("node", nodeValues, current, n)
	}
	removed := map[string]bool{}
	for _, n := range systemNodes(List(data, "nodes")) {
		key := Str(n, "id")
		if wanted[key] {
			continue
		}
		removed[key] = true
		if !removed[py.Str(n.Value("parent"))] {
			ops = append(ops, py.NewDict("op", "remove", "kind", "node", "id", key))
		}
	}
	for _, e := range edges {
		diff("edge", edgeValues, currentEdges, e)
	}
	for _, e := range systemEdges(List(data, "edges")) {
		key := Str(e, "id")
		if !wanted[key] && !removed[py.Str(e.Value("source"))] && !removed[py.Str(e.Value("target"))] {
			ops = append(ops, py.NewDict("op", "remove", "kind", "edge", "id", key))
		}
	}
	return ops
}

// ProposeUnits sends a model by services as a draft of the map: the operations that turn the System of the
// accepted map into the model. expected is the revision of the map the writer read; once the map holds a System it is
// required, so an older copy of the model never overwrites newer changes, and the parts of the model the writer left
// out stay as the map has them (kept in the answer). approve accepts the draft at once in the name of the actor; the
// owner allowed this while the System replaces the map, and the draft, its version and the decision stay in the history.
// @logic fn ProposeUnits partial
func ProposeUnits(ctx context.Context, projectID string, units, actor, reason, expected any, approve bool) (py.Dict, error) {
	body, ok := units.(py.Dict)
	if !ok {
		return nil, invalid(ctx, "The model of services must be a JSON object.")
	}
	if len(JSON(body)) > UnitsMaxBytes {
		return nil, invalid(ctx, "The model of services is larger than {limit} bytes.", i18n.P{"limit": UnitsMaxBytes})
	}
	if reason == nil || reason == "" {
		reason = "Model of services"
	}
	// @logic act "Wczytaj mapę" s=13
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	current := Index(List(data, "nodes"))
	inMap := Item(current, SystemRoot) != nil
	var kept []any
	if inMap {
		// @logic if "jest expected_revision?" then=nie else=tak v="Bez expected_revision"
		if expected == nil {
			// @logic end err "invalid: podaj expected_revision" s=27
			return nil, invalid(ctx, "Give expected_revision: the revision get_units returned with the model you "+
				"changed. Without it an older copy of the model would overwrite newer changes.")
		}
		// @logic call "Dołóż brakujące części" -> keepMissingParts s=14
		body, kept, err = keepMissingParts(ctx, body, data)
		if err != nil {
			return nil, err
		}
		if err := checkSteps(ctx, body, current); err != nil {
			return nil, err
		}
	}
	// @logic call "Reguły diagramów" -> CheckUnitStyle into=none s=15
	styleErrs, warnings := CheckUnitStyle(ctx, body)
	// @logic if "są błędy?" v="Model łamie reguły"
	if len(styleErrs) > 0 {
		// @logic end err "styleRefusal: problemy ze ścieżkami" s=28,29
		return nil, styleRefusal(ctx, styleErrs)
	}
	// @logic act "Węzły i krawędzie mapy"
	nodes, edges, err := UnitsToElements(ctx, body)
	if err != nil {
		return nil, err
	}
	keptNote := func(out py.Dict) {
		if len(warnings) > 0 {
			out.Set("warnings", warnings)
		}
		if len(kept) > 0 {
			out.Set("kept", kept)
			out.Set("kept_note", t(ctx, "These parts were missing from the model, so they stay as the map has them: "+
				"{parts}. To remove every element of a list, send it empty.", i18n.P{"parts": strings.Join(StrList(kept), ", ")}))
		}
	}
	// @logic act "Operacje na Systemie mapy" s=16
	ops := systemOperations(data, nodes, edges)
	// @logic if "brak operacji?" v="Bez zmian"
	if len(ops) == 0 {
		out, err := Units(ctx, projectID)
		if err == nil {
			out.Set("proposal", nil)
			// @logic end ok "„The map already has this model”" s=30
			out.Set("note", t(ctx, "The map already has this model; nothing to propose."))
			keptNote(out)
		}
		return out, err
	}
	base := data.Value("revision")
	if inMap {
		base = expected
	}
	// @logic call "Szkic mapy" -> Propose s=17
	draft, err := Propose(ctx, projectID, base, ops, actor, reason, ProposeArgs{})
	if err != nil {
		return nil, err
	}
	// @logic if "approve?" then=tak else=nie
	if approve {
		// @logic call "Zatwierdź od razu" -> Decide into=none
		draft, err = Decide(ctx, draft.Value("id"), draft.Value("version"), "approve", actor,
			t(ctx, "Approved at once while the System replaces the map."), true)
		if err != nil {
			return nil, err
		}
	}
	out, err := Units(ctx, projectID)
	if err != nil {
		return nil, err
	}
	// @logic end ok "model + proposal {id, wersja, operacje}" s=19,20
	out.Set("proposal", py.NewDict("id", draft.Value("id"), "version", draft.Value("version"),
		"status", draft.Value("status"), "operations", int64(len(ops))))
	keptNote(out)
	return out, nil
}

// ProposeSystem is ProposeUnits for the move of a project into the System: the model and, in the same draft, the
// links of the map's own elements (the product functions) to System addresses, kept in their unit field as system.
// Every address must be in the model; elements of the map are only linked, never removed.
func ProposeSystem(ctx context.Context, projectID string, units py.Dict, links map[string][]string, actor, reason any,
	approve bool) (py.Dict, error) {
	nodes, edges, err := UnitsToElements(ctx, units)
	if err != nil {
		return nil, err
	}
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	addresses := map[string]bool{}
	for _, n := range nodes {
		addresses[Str(n, "id")] = true
	}
	for _, e := range edges {
		addresses[Str(e, "id")] = true
	}
	current := Index(List(data, "nodes"))
	ops := systemOperations(data, nodes, edges)
	keys := make([]string, 0, len(links))
	for key := range links {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		node := Item(current, key)
		if node == nil || addresses[key] {
			return nil, notFound(ctx, "Element {id} not found.", i18n.P{"id": key})
		}
		list := []any{}
		for _, address := range links[key] {
			if !addresses[address] {
				return nil, notFound(ctx, "Element {id} not found.", i18n.P{"id": address})
			}
			list = append(list, address)
		}
		unit := unitOf(node)
		unit.Set("system", list)
		ops = append(ops, py.NewDict("op", "update", "kind", "node", "id", key, "values", py.NewDict("unit", unit)))
	}
	draft, err := Propose(ctx, projectID, data.Value("revision"), ops, actor, reason, ProposeArgs{})
	if err != nil {
		return nil, err
	}
	if approve {
		draft, err = Decide(ctx, draft.Value("id"), draft.Value("version"), "approve", actor,
			t(ctx, "Approved at once while the System replaces the map."), true)
		if err != nil {
			return nil, err
		}
	}
	return py.NewDict("id", draft.Value("id"), "version", draft.Value("version"), "status", draft.Value("status"),
		"operations", int64(len(ops))), nil
}

// AssumptionCounts counts the assumptions of a project: those of the project on the map by status, the element
// assumptions written on map elements outside the System, those of the System by level, and the model's own
// project assumptions kept from before (earlier).
func AssumptionCounts(ctx context.Context, projectID string) (py.Dict, error) {
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := py.NewDict("project", int64(0), "binding", int64(0), "map_elements", int64(0), "service", int64(0),
		"step", int64(0), "earlier", int64(0))
	add := func(key string, n int) { out.Set(key, py.IntOr(out.Value(key), 0)+int64(n)) }
	nodes := Index(List(data, "nodes"))
	for _, rule := range Dicts(ProjectAssumptions(List(data, "nodes"), List(data, "edges"))) {
		add("project", 1)
		if Binding(Item(nodes, Str(rule, "id"))) {
			add("binding", 1)
		}
	}
	units, err := Units(ctx, projectID)
	if err != nil {
		return nil, err
	}
	model, _ := units.Value("units").(py.Dict)
	inSystem := units.Value("source") == "map"
	for _, table := range []string{"nodes", "edges"} {
		for _, item := range Dicts(List(data, table)) {
			n := len(anyList(getOr(item, "assumptions", []any{})))
			kind := map[string]string{"nodes": "node", "edges": "edge"}[table]
			if n == 0 || (inSystem && isSystemElement(kind, Str(item, "id"), item, nodes)) {
				continue
			}
			add("map_elements", n)
		}
	}
	if model != nil {
		for _, s := range Dicts(List(model, "services")) {
			add("service", len(anyList(s.Value("as"))))
		}
		for _, f := range Dicts(List(model, "functions")) {
			for _, step := range Dicts(List(f, "steps")) {
				add("step", len(anyList(step.Value("as"))))
			}
		}
		if p, ok := model.Value("project").(py.Dict); ok {
			own := anyList(p.Value("earlier_assumptions"))
			if !inSystem {
				own = anyList(p.Value("assumptions"))
			}
			add("earlier", len(own))
		}
	}
	return out, nil
}

// IsSystemAddress tells whether an address is an element of the System of a project: a node under the System
// root (a service, process, thread, function, step or diagram) or an edge whose both ends are in it.
func IsSystemAddress(data py.Dict, address string) bool {
	nodes := Index(List(data, "nodes"))
	inSystem := func(id string) bool {
		if id == "" || id == SystemRoot || Item(nodes, id) == nil {
			return false
		}
		for _, parent := range ancestors(nodes, id) {
			if parent == SystemRoot {
				return true
			}
		}
		return false
	}
	if inSystem(address) {
		return true
	}
	for _, edge := range Dicts(List(data, "edges")) {
		if Str(edge, "id") == address {
			return SystemRelations[Str(edge, "relation")] && inSystem(Str(edge, "source")) && inSystem(Str(edge, "target"))
		}
	}
	return false
}

// ProposeFeatureLink is the owner's link of one product function to elements of the System, from the page of
// product functions: a draft of the map that sets the field unit.system of that element, or removes it when the
// list is empty. The draft waits for a decision like any other; the other fields of unit stay as they are.
func ProposeFeatureLink(ctx context.Context, projectID, id string, addresses []string, actor, reason any) (py.Dict, error) {
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var feature py.Dict
	for _, f := range Dicts(productFeatures(List(data, "nodes"))) {
		if Str(f, "id") == id && Str(f, "type") != "group" {
			feature = Item(Index(List(data, "nodes")), id)
		}
	}
	if feature == nil {
		return nil, notFound(ctx, "Element {id} not found.", i18n.P{"id": id})
	}
	list := []any{}
	seen := map[string]bool{}
	for _, address := range addresses {
		if seen[address] {
			continue
		}
		if !IsSystemAddress(data, address) {
			return nil, notFound(ctx, "Element {id} not found.", i18n.P{"id": address})
		}
		seen[address] = true
		list = append(list, address)
	}
	unit := unitOf(feature)
	if len(list) > 0 {
		unit.Set("system", list)
	} else {
		unit.Delete("system")
	}
	var value any = unit
	if unit.Len() == 0 {
		value = nil
	}
	ops := []any{py.NewDict("op", "update", "kind", "node", "id", id, "values", py.NewDict("unit", value))}
	return Propose(ctx, projectID, data.Value("revision"), ops, actor, reason, ProposeArgs{UI: true})
}

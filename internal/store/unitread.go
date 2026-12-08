package store

// Reading the model by services one element at a time: a list of rows, one element with what is around it, and an
// outline of the whole. The whole model (get_units) is too large for an agent to hold, and a change of one element
// (unitchange.go) needs only that element.

import (
	"context"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// The limits of a list of elements, of the depth of one element, and of the drafts and the tasks one element lists.
const (
	UnitsListLimit, UnitsListMax = 50, 200
	UnitDepthMax                 = 2
	UnitWorkMax                  = 20
)

// systemModel reads the model of a project and the document it lives in: the map once the project moved into the
// System (source "map"), else the table of models (source "table", no document).
func systemModel(ctx context.Context, projectID string) (data, model py.Dict, revision any, source string, err error) {
	if data, err = MapData(ctx, projectID); err != nil {
		return nil, nil, nil, "", err
	}
	if model = ElementsToUnits(List(data, "nodes"), List(data, "edges")); model != nil {
		return data, model, data.Value("revision"), "map", nil
	}
	read, err := Units(ctx, projectID)
	if err != nil {
		return nil, nil, nil, "", err
	}
	model, _ = read.Value("units").(py.Dict)
	if model == nil {
		model = ojson.NewObject()
	}
	return nil, model, read.Value("revision"), "table", nil
}

// lastChanges are the elements of the map with the newest revision an approved draft changed each of them in.
func lastChanges(data py.Dict) map[string]int64 {
	out := map[string]int64{}
	for _, event := range Dicts(List(data, "history")) {
		if event.Value("event") != "approved" {
			continue
		}
		revision := py.IntOr(event.Value("revision"), 0)
		for _, change := range Dicts(anyList(event.Value("changes"))) {
			out[Str(change, "id")] = revision
		}
	}
	return out
}

// unitFields are the own fields of an element, as a change of it names them: without the elements below it and
// without what says where it stands.
func unitFields(ref *unitRef) py.Dict {
	fields := without(ref.item, unitStructure[ref.kind]...)
	if ref.kind == UnitSystem {
		if project, ok := fields.Value("project").(py.Dict); ok {
			project.Delete("assumptions") // those of the map, lent to the model
		}
	}
	return fields
}

// setStates adds the life state and the verification state of an element to a row.
func (tree *unitTree) setStates(ref *unitRef, row py.Dict) {
	life, verification := tree.states(ref)
	if life == "" {
		return
	}
	row.Set("life", life)
	if verification != "" {
		row.Set("verification", verification)
	} else {
		row.Set("verification", nil)
	}
}

// unitRow is what a list shows of an element.
func unitRow(tree *unitTree, ref *unitRef) py.Dict {
	row := py.NewDict("address", ref.address, "kind", ref.kind, "title", ref.title(), "parent", ref.parent)
	tree.setStates(ref, row)
	// What tells elements apart in a list: the state, the place in the code, the entry of a function and the source
	// of an assumption.
	for _, field := range []string{"v", "ref", "entry", "src"} {
		if field == "src" && ref.kind != UnitAssumption {
			continue
		}
		if text, ok := ref.item.Value(field).(string); ok && text != "" && ref.kind != UnitSystem {
			row.Set(field, text)
		}
	}
	if len(ref.children) > 0 {
		row.Set("children", int64(len(ref.children)))
	}
	if len(ref.assumptions) > 0 {
		row.Set("assumptions", int64(len(ref.assumptions)))
	}
	return row
}

// unitView is an element with its own fields and the elements below it down to depth levels; deeper ones only by
// address.
func unitView(tree *unitTree, ref *unitRef, depth int, changed map[string]int64) py.Dict {
	view := py.NewDict("address", ref.address, "kind", ref.kind, "parent", ref.parent)
	if ref.parent == "" {
		view.Set("parent", nil)
	}
	tree.setStates(ref, view)
	if changed != nil {
		if revision, known := changed[ref.node()]; known {
			view.Set("changed_revision", revision)
		}
	}
	view.Set("fields", unitFields(ref))
	if len(ref.assumptions) > 0 {
		rows := []any{}
		for _, address := range ref.assumptions {
			rows = append(rows, unitRow(tree, tree.refs[address]))
		}
		view.Set("assumptions", rows)
	}
	if len(ref.children) == 0 {
		return view
	}
	if depth <= 0 {
		view.Set("child_addresses", py.Strings(ref.children))
		return view
	}
	children := []any{}
	for _, address := range ref.children {
		children = append(children, unitView(tree, tree.refs[address], depth-1, changed))
	}
	view.Set("children", children)
	return view
}

// noSystem is the answer to a question about an element of a project that has no model.
func noSystem(ctx context.Context, address string) error {
	return notFound(ctx, "Element {id} not found.", i18n.P{"id": address})
}

// GetUnit is one element of the model by services with what an agent needs to work on it: its own fields, the
// elements above it, those below it down to depth levels (0 to 2, 1 when nil), the assumptions around it, the open
// drafts that change it and the open tasks pinned to it or below it. Of the drafts and of the tasks it lists up to
// UnitWorkMax, those at the element itself first, with drafts_total and tasks_total when a list is cut. An
// assumption of a service lives on its service: its drafts are those that change the assumptions of the service,
// its tasks those pinned to the service itself. The address may carry the prefix unit:.
//
// The answer keeps within ReadBudget: when the levels asked for would not fit, it holds fewer of them, the elements
// below the last one by address only. depth is the number of levels it holds, and a note says when that is fewer
// than asked.
func GetUnit(ctx context.Context, projectID string, address, depth any) (py.Dict, error) {
	given, ok := address.(string)
	if !ok || given == "" {
		return nil, invalid(ctx, "Give the address of an element of the System, for example f-<function>.")
	}
	levels := int64(1)
	if depth != nil {
		n, isNumber := py.Int(depth)
		if !isNumber || n < 0 || n > UnitDepthMax {
			return nil, invalid(ctx, "The depth is a whole number from 0 to {max}.", i18n.P{"max": UnitDepthMax})
		}
		levels = n
	}
	data, model, revision, source, err := systemModel(ctx, projectID)
	if err != nil {
		return nil, err
	}
	tree := indexUnits(model)
	ref := tree.refs[plainAddress(given)]
	if ref == nil {
		return nil, noSystem(ctx, given)
	}
	var changed map[string]int64
	if data != nil {
		changed = lastChanges(data)
	}
	path := []any{}
	for _, above := range tree.path(ref.address) {
		path = append(path, py.NewDict("address", above.address, "kind", above.kind, "title", above.title()))
	}
	out := py.NewDict("project_id", projectID, "revision", revision, "source", source, "depth", levels,
		"unit", nil, "path", path)

	// The assumptions that bind work here: those of the project by number, those of the service by title, and the
	// number of those written on the steps at and below the element. get_rules returns their text.
	around := py.NewDict()
	if data != nil {
		nodes := Index(List(data, "nodes"))
		binding := int64(0)
		for _, rule := range Dicts(ProjectAssumptions(List(data, "nodes"), List(data, "edges"))) {
			if Binding(Item(nodes, Str(rule, "id"))) {
				binding++
			}
		}
		around.Set("project", binding)
	}
	if service := tree.service(ref.address); service != nil && service != ref && ref.kind != UnitAssumption {
		rows := []any{}
		for _, a := range service.assumptions {
			rows = append(rows, unitRow(tree, tree.refs[a]))
		}
		around.Set("service", rows)
	}
	steps := int64(0)
	for _, a := range append([]string{ref.address}, tree.below(ref.address)...) {
		if at := tree.refs[a]; at.kind == UnitStep {
			steps += int64(len(anyList(at.item.Value("as"))))
		}
	}
	around.Set("steps", steps)
	around.Set("read", t(ctx, "get_rules with ids [{address}] returns the text of the assumptions that bind work here.",
		i18n.P{"address": ref.node()}))
	out.Set("assumptions", around)

	own := ref.kind == UnitAssumption
	inside := map[string]bool{ref.node(): true}
	if !own {
		for _, a := range tree.below(ref.node()) {
			inside[a] = true
		}
	}
	drafts, tasks := []any{}, []any{}
	if data != nil {
		if drafts, err = unitDrafts(ctx, projectID, tree, ref.node(), inside, own); err != nil {
			return nil, err
		}
		find := inTables(Index(List(data, "nodes")), Index(List(data, "edges")))
		below := []any{}
		for _, task := range Dicts(List(data, "tasks")) {
			if task.Value("status") == "done" {
				continue
			}
			row := py.NewDict("id", task.Value("id"), "label", brief(Str(task, "label"), rowText),
				"status", task.Value("status"), "owner", task.Value("owner"), "anchors", task.Value("anchors"))
			at, under := false, false
			for _, anchor := range StrList(getOr(task, "anchors", []any{})) {
				target := anchorTarget(find, anchor)
				at = at || target == ref.node()
				under = under || inside[target]
			}
			if at {
				tasks = append(tasks, row)
			} else if under {
				below = append(below, row)
			}
		}
		tasks = append(tasks, below...)
	}
	// A list that is cut says how many it left out: the number of all comes beside it.
	for _, list := range []struct {
		name string
		rows []any
	}{{"drafts", drafts}, {"tasks", tasks}} {
		if len(list.rows) > UnitWorkMax {
			out.Set(list.name, list.rows[:UnitWorkMax])
			out.Set(list.name+"_total", int64(len(list.rows)))
		} else {
			out.Set(list.name, list.rows)
		}
	}
	// The element with the levels below it, as many of them as the answer can hold.
	asked := levels
	for out.Set("unit", unitView(tree, ref, int(levels), changed)); levels > 0 && Size(out) > ReadBudget; {
		levels--
		out.Set("depth", levels)
		out.Set("unit", unitView(tree, ref, int(levels), changed))
	}
	if levels < asked {
		out.Set("note", t(ctx, "The element with {asked} levels below it does not fit an answer, so this one holds {given}. "+
			"Read the elements below by their addresses (child_addresses) or list them with list_units and under.",
			i18n.P{"asked": asked, "given": levels}))
	}
	return out, nil
}

// unitDrafts are the open drafts that change one of the given elements of the map or add an element under one of
// them, each with the addresses it touches there: those that change the element at itself first, then the others,
// in the order of the list of drafts. With own only a change of the assumptions that element keeps counts: an
// assumption of a service is read, and its service holds it.
func unitDrafts(ctx context.Context, projectID string, tree *unitTree, at string, inside map[string]bool, own bool) ([]any, error) {
	all, err := Proposals(ctx, projectID)
	if err != nil {
		return nil, err
	}
	first, rest := []any{}, []any{}
	for _, p := range Dicts(all) {
		if !openStates[py.Str(p.Value("status"))] {
			continue
		}
		parents := map[string]string{} // an element a draft adds, by the parent the draft gives it
		for _, change := range Dicts(List(p, "changes")) {
			if after, ok := change.Value("after").(py.Dict); ok {
				parents[Str(change, "id")] = Str(after, "parent")
			}
		}
		touches := func(change py.Dict) bool {
			id := Str(change, "id")
			if own {
				before, _ := change.Value("before").(py.Dict)
				after, _ := change.Value("after").(py.Dict)
				if id != at || before == nil || after == nil {
					return id == at
				}
				for _, field := range changedFields(before, after) {
					if field == "assumptions" || field == "unit.as_meta" {
						return true
					}
				}
				return false
			}
			for depth := 0; id != "" && depth < 64; depth++ {
				if inside[id] {
					return true
				}
				if ref := tree.refs[id]; ref != nil {
					id = ref.parent
				} else {
					id = parents[id]
				}
			}
			return false
		}
		addresses := []any{}
		here := false
		for _, change := range Dicts(List(p, "changes")) {
			if change.Value("kind") != "task" && touches(change) {
				addresses = append(addresses, change.Value("id"))
				here = here || Str(change, "id") == at
			}
		}
		if len(addresses) == 0 {
			continue
		}
		draft := py.NewDict("id", p.Value("id"), "version", p.Value("version"), "status", p.Value("status"),
			"author", p.Value("author"), "reason", brief(py.Str(getOr(p, "reason", "")), 240),
			"base_revision", p.Value("base_revision"))
		if len(addresses) > UnitWorkMax { // a draft of a whole service touches hundreds of elements
			draft.Set("addresses", addresses[:UnitWorkMax])
			draft.Set("addresses_total", int64(len(addresses)))
		} else {
			draft.Set("addresses", addresses)
		}
		if task := p.Value("task_id"); task != nil {
			draft.Set("task_id", task)
		}
		if here {
			first = append(first, draft)
		} else {
			rest = append(rest, draft)
		}
	}
	return append(first, rest...), nil
}

// UnitQuery narrows a list of elements; every field is optional.
type UnitQuery struct {
	Kind         any // one of UnitKinds
	Under        any // an address: only the elements below it
	Life         any // one of UnitLives
	Verification any // one of UnitVerifications
	Query        any // words the address, the title or the texts of the element hold, all of them
	Limit        any // rows in the answer, UnitsListLimit when nil
	Cursor       any // next_cursor of the answer before
}

// Choice checks an optional argument that is one of the given words; without it the answer is empty.
func Choice(ctx context.Context, value any, name string, options []string) (string, error) {
	if value == nil || value == "" {
		return "", nil
	}
	if s, ok := value.(string); ok && contains(options, s) {
		return s, nil
	}
	return "", invalid(ctx, "The filter {name} is one of {options}.", i18n.P{"name": name, "options": strings.Join(options, ", ")})
}

// unitText is the text of an element a search looks in, in lower case.
func unitText(ref *unitRef) string {
	parts := []string{ref.address, ref.title()}
	for _, field := range []string{"d", "goal", "entry", "ref", "tech", "run", "where", "note", "w", "t", "src", "id"} {
		if s, ok := ref.item.Value(field).(string); ok {
			parts = append(parts, s)
		}
	}
	return strings.ToLower(strings.Join(parts, "\n"))
}

// ListUnits lists the elements of the model by services as rows, in the order of the tree: services with their
// processes, threads, functions and steps, then exchanges, meeting points and scenarios. The assumptions of services
// come only when the kind asks for them. The answer is a page (Page.Paged): up to Limit rows, fewer when they would
// not fit PageBudget, and next_cursor when more follow.
func ListUnits(ctx context.Context, projectID string, q UnitQuery) (py.Dict, error) {
	kind, err := Choice(ctx, q.Kind, "kind", UnitKinds)
	if err != nil {
		return nil, err
	}
	life, err := Choice(ctx, q.Life, "life", UnitLives)
	if err != nil {
		return nil, err
	}
	verification, err := Choice(ctx, q.Verification, "verification", UnitVerifications)
	if err != nil {
		return nil, err
	}
	page := Page{Limit: q.Limit, Cursor: q.Cursor}
	if _, _, err := page.bounds(ctx, UnitsListLimit, UnitsListMax); err != nil {
		return nil, err
	}
	var words []string
	if q.Query != nil {
		text, ok := q.Query.(string)
		if !ok {
			return nil, invalid(ctx, "Invalid field “{field}”.", i18n.P{"field": "query"})
		}
		words = strings.Fields(strings.ToLower(text))
	}
	_, model, revision, source, err := systemModel(ctx, projectID)
	if err != nil {
		return nil, err
	}
	tree := indexUnits(model)
	candidates := tree.order[1:] // without the root
	if under, ok := q.Under.(string); ok && under != "" {
		if tree.refs[plainAddress(under)] == nil {
			return nil, noSystem(ctx, under)
		}
		candidates = tree.below(plainAddress(under))
	} else if q.Under != nil && q.Under != "" {
		return nil, invalid(ctx, "Give the address of an element of the System, for example f-<function>.")
	}
	if kind == UnitAssumption {
		var own []string
		within := map[string]bool{}
		if under, ok := q.Under.(string); ok && under != "" {
			within[plainAddress(under)] = true
		}
		for _, a := range candidates {
			within[a] = true
		}
		for _, a := range tree.order {
			if ref := tree.refs[a]; ref.kind == UnitService && within[a] {
				own = append(own, ref.assumptions...)
			}
		}
		candidates = own
	}
	rows := []any{}
	for _, address := range candidates {
		ref := tree.refs[address]
		if kind != "" && ref.kind != kind {
			continue
		}
		if life != "" || verification != "" {
			is, checked := tree.states(ref)
			if (life != "" && is != life) || (verification != "" && checked != verification) {
				continue
			}
		}
		if len(words) > 0 {
			text := unitText(ref)
			found := true
			for _, w := range words {
				found = found && strings.Contains(text, w)
			}
			if !found {
				continue
			}
		}
		rows = append(rows, unitRow(tree, ref))
	}
	out := py.NewDict("project_id", projectID, "revision", revision, "source", source)
	return page.Paged(ctx, out, "units", rows, PageBudget)
}

// UnitsOutline is the model by services without its texts: the services with their threads and functions, the
// exchanges, the meeting points and the scenarios, each with its address, name and states, and the numbers of the
// rest. It is what get_units answers, for a model too large to read whole.
//
// The outline keeps within PageBudget as the model grows: first it leaves out the functions (a thread then says how
// many it has, as functions_total), then the threads (threads_total), and at last it cuts its lists, each with the
// number of all its rows (<list>_total). left_out names the kinds it left out; ListUnits lists them in pages.
func UnitsOutline(ctx context.Context, projectID string) (py.Dict, error) {
	_, model, revision, source, err := systemModel(ctx, projectID)
	if err != nil {
		return nil, err
	}
	tree := indexUnits(model)
	counts := py.NewDict()
	for _, kind := range UnitKinds {
		counts.Set(kind, int64(0))
	}
	for _, ref := range tree.refs {
		if ref.kind != UnitSystem {
			counts.Set(ref.kind, py.IntOr(counts.Value(ref.kind), 0)+1)
		}
	}
	row := func(ref *unitRef, fields ...string) py.Dict {
		row := py.NewDict("address", ref.address, "title", ref.title())
		tree.setStates(ref, row)
		for _, field := range fields {
			if v, has := ref.item.Get(field); has && v != nil && v != "" {
				row.Set(field, ojson.Clone(v))
			}
		}
		return row
	}
	// detail 3: services, threads and functions; 2: without the functions; 1: without the threads.
	build := func(detail int) py.Dict {
		services, exchanges, meetings, scenarios := []any{}, []any{}, []any{}, []any{}
		for _, address := range tree.refs[SystemRoot].children {
			ref := tree.refs[address]
			switch ref.kind {
			case UnitService:
				service := row(ref, "k")
				if n := len(ref.assumptions); n > 0 {
					service.Set("assumptions", int64(n))
				}
				threads := []any{}
				for _, process := range ref.children {
					for _, thread := range tree.refs[process].children {
						th := tree.refs[thread]
						line := row(th)
						line.Set("process", process)
						if detail < 3 {
							line.Set("functions_total", int64(len(th.children)))
						} else {
							functions := []any{}
							for _, fn := range th.children {
								f := row(tree.refs[fn], "entry")
								f.Set("steps", int64(len(tree.refs[fn].children)))
								functions = append(functions, f)
							}
							line.Set("functions", functions)
						}
						threads = append(threads, line)
					}
				}
				if detail < 2 && len(threads) > 0 {
					service.Set("threads_total", int64(len(threads)))
				} else if len(threads) > 0 {
					service.Set("threads", threads)
				}
				services = append(services, service)
			case UnitExchange:
				exchanges = append(exchanges, row(ref, "a", "b"))
			case UnitMeeting:
				meetings = append(meetings, row(ref))
			case UnitScenario:
				scenarios = append(scenarios, row(ref))
			}
		}
		return py.NewDict("counts", counts, "services", services, "exchanges", exchanges, "meetings", meetings,
			"scenarios", scenarios)
	}
	detail := 3
	outline := build(detail)
	for detail > 1 && Size(outline) > PageBudget {
		detail--
		outline = build(detail)
	}
	leftOut := []any{}
	if detail < 3 && py.IntOr(counts.Value(UnitFunction), 0) > 0 {
		leftOut = append(leftOut, UnitFunction)
	}
	if detail < 2 && py.IntOr(counts.Value(UnitThread), 0) > 0 {
		leftOut = append(leftOut, UnitThread)
	}
	cut := false
	if Size(outline) > PageBudget { // a model of hundreds of services: the lists themselves are cut
		for _, list := range []struct {
			key   string
			share int
		}{{"services", 55}, {"exchanges", 15}, {"meetings", 10}, {"scenarios", 20}} {
			Shorten(outline, list.key, List(outline, list.key), PageBudget*list.share/100)
			cut = cut || Has(outline, list.key+"_total")
		}
	}
	if len(leftOut) > 0 {
		outline.Set("left_out", leftOut)
	}
	if commit := model.Value("commit"); commit != nil && commit != "" {
		outline.Set("commit", commit)
	}
	note := t(ctx, "This is the outline, not the model. Read one element with get_unit, search with list_units and "+
		"change elements with propose_unit_change; get_units with full: true returns the whole model.")
	if len(leftOut) > 0 || cut {
		note += " " + t(ctx, "The outline of this model does not fit an answer whole: list_units with kind and under "+
			"lists what it leaves out, in pages.")
	}
	return py.NewDict("project_id", projectID, "revision", revision, "source", source, "outline", outline,
		"note", note), nil
}

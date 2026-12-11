package store

// Drafts of the map seen from the System: which open drafts change its elements, and the model by services as one
// version of a draft would leave it, with the changed elements by address. The System view shows a draft on its
// diagrams and in a list and decides it with the usual decision (Decide) on that version.

import (
	"context"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// openStates are the states of a draft that still waits for a decision.
var openStates = set("pending", "changes_requested")

// isSystemElement: a node under the System root or an arrow with a System relation, in either of the given maps.
func isSystemElement(kind, id string, item jsonval.Dict, indexes ...*ojson.Object) bool {
	if kind == "edge" {
		return item != nil && SystemRelations[jsonval.Str(item.Value("relation"))]
	}
	for _, index := range indexes {
		for p := Item(index, id); p != nil; p = Item(index, jsonval.Str(p.Value("parent"))) {
			if Str(p, "id") == SystemRoot {
				return true
			}
		}
	}
	return false
}

// withChanges is a copy of the map with the after values of the changes: added and changed elements replaced,
// removed ones gone.
func withChanges(data jsonval.Dict, changes []jsonval.Dict) jsonval.Dict {
	out := ojson.Clone(data).(jsonval.Dict)
	for _, table := range []string{"nodes", "edges"} {
		kind := map[string]string{"nodes": "node", "edges": "edge"}[table]
		items := List(out, table)
		index := map[string]int{}
		for i, item := range Dicts(items) {
			index[Str(item, "id")] = i
		}
		gone := map[string]bool{}
		for _, change := range changes {
			if Str(change, "kind") != kind {
				continue
			}
			id := Str(change, "id")
			after, _ := change.Value("after").(jsonval.Dict)
			if after == nil {
				gone[id] = true
				continue
			}
			if i, ok := index[id]; ok {
				items[i] = ojson.Clone(after)
			} else {
				index[id] = len(items)
				items = append(items, ojson.Clone(after))
			}
		}
		kept := []any{}
		for _, item := range Dicts(items) {
			if !gone[Str(item, "id")] {
				kept = append(kept, item)
			}
		}
		out.Set(table, kept)
	}
	return out
}

// systemChanges are the changes of a draft that touch the System, each with its address and what happened to it.
func systemChanges(data, proposed jsonval.Dict, changes []jsonval.Dict) []any {
	before := Index(List(data, "nodes"))
	after := Index(List(proposed, "nodes"))
	// The assumptions of the project are the top level of the System's assumptions, so their changes belong here too.
	rules := map[string]bool{}
	for _, doc := range []jsonval.Dict{data, proposed} {
		for _, rule := range Dicts(ProjectAssumptions(List(doc, "nodes"), List(doc, "edges"))) {
			rules[Str(rule, "id")] = true
		}
	}
	// The product functions of the map are a page of the System too: adding, renaming, moving or removing one shows.
	features := map[string]bool{}
	for _, doc := range []jsonval.Dict{data, proposed} {
		for _, f := range Dicts(productFeatures(List(doc, "nodes"))) {
			features[Str(f, "id")] = true
		}
	}
	out := []any{}
	for _, change := range changes {
		kind, id := Str(change, "kind"), Str(change, "id")
		old, _ := change.Value("before").(jsonval.Dict)
		item, _ := change.Value("after").(jsonval.Dict)
		look := item
		if look == nil {
			look = old
		}
		if !isSystemElement(kind, id, look, before, after) && !(kind == "node" && (rules[id] || features[id])) &&
			!(kind == "node" && !jsonval.Equal(systemLinks(old), systemLinks(item))) {
			continue
		}
		what := "changed"
		if old == nil {
			what = "added"
		} else if item == nil {
			what = "removed"
		}
		fields := []any{}
		if what == "changed" {
			for _, key := range unionKeys(old, item) {
				if !jsonval.Equal(old.Value(key), item.Value(key)) {
					fields = append(fields, key)
				}
			}
		}
		out = append(out, jsonval.NewDict("address", id, "kind", kind, "type", look.Value("type"),
			"relation", look.Value("relation"), "change", what, "label", look.Value("label"), "fields", fields,
			"before", cloneOrNil(old), "after", cloneOrNil(item)))
	}
	return out
}

func unionKeys(a, b jsonval.Dict) []string {
	seen := map[string]bool{}
	var keys []string
	for _, d := range []jsonval.Dict{a, b} {
		for _, k := range d.Keys() {
			if !seen[k] {
				seen[k] = true
				keys = append(keys, k)
			}
		}
	}
	return keys
}

// draftSummary is what a list of drafts shows of one. main is the logic of main's code (MainLogic, nil before it):
// a task's logic is counted against it, as the view Code lays the task over it (TEN-72).
func draftSummary(p jsonval.Dict, changes []any, main jsonval.Dict) jsonval.Dict {
	out := jsonval.NewDict("id", p.Value("id"), "version", p.Value("version"), "status", p.Value("status"),
		"author", p.Value("author"), "reason", p.Value("reason"), "created_at", p.Value("created_at"),
		"updated_at", p.Value("updated_at"), "base_revision", p.Value("base_revision"),
		"feedback", p.Value("feedback"), "review", p.Value("review"), "changes", int64(len(changes)))
	if title := p.Value("title"); title != nil {
		out.Set("title", title) // the short title of the draft (TEN-125)
	}
	if task := p.Value("task_id"); task != nil {
		out.Set("task_id", task) // the task a change of single elements was sent for
		// the addresses it changes (w-<scenario> for a scenario), so the map and the sequence list a task's draft
		// only where it changes something (TEN-72)
		addresses := []any{}
		for _, c := range Dicts(changes) {
			if a := Str(c, "address"); a != "" {
				addresses = append(addresses, a)
			}
		}
		out.Set("addresses", addresses)
	}
	if list := modelConflicts(p); len(list) > 0 {
		out.Set("conflicts", ojson.Clone(list)) // elements changed since its base, kept newer (TEN-103)
	}
	if from, ok := p.Value("from_question").(jsonval.Dict); ok {
		out.Set("from_question", ojson.Clone(from)) // an assumption from the answer to a question, in words
	}
	if src := p.Value("logic_source"); src != nil {
		out.Set("logic_source", ojson.Clone(src)) // a draft of logic_generate: the repositories it read
		if ref := p.Value("logic_ref"); ref != nil {
			out.Set("logic_ref", ref) // generated from another ref than main or the task's branch
		}
		// the scenarios whose logic it changes, for the signals on the task and the scenario (TEN-72)
		scenarios := []any{}
		for _, c := range Dicts(changes) {
			id := Str(c, "address")
			if Str(c, "type") == "diagram" && strings.HasPrefix(id, "w-") {
				logicOf := func(key string) any {
					node, _ := c.Value(key).(jsonval.Dict)
					if node == nil {
						return nil
					}
					unit, _ := node.Value("unit").(jsonval.Dict)
					if unit == nil {
						return nil
					}
					return unit.Value("logic")
				}
				before := logicOf("before")
				if main != nil {
					before = nil // a scenario main's code does not open: everything of the task is new
					if code, _ := main.Value("logic").(jsonval.Dict); code != nil {
						before = code.Value(strings.TrimPrefix(id, "w-"))
					}
				}
				// the branch counted from the main it started from: what main got since is not the task's (TEN-103)
				if base, _ := p.Value("logic_base").(jsonval.Dict); base != nil {
					if v, ok := base.Get(strings.TrimPrefix(id, "w-")); ok && v != nil {
						before = v
					}
				}
				n := LogicDiff(before, logicOf("after"))
				scenarios = append(scenarios, jsonval.NewDict("id", strings.TrimPrefix(id, "w-"), "label", c.Value("label"),
					"change", c.Value("change"), "added", n.Added, "changed", n.Changed, "removed", n.Removed, "moved", n.Moved))
			}
		}
		out.Set("scenarios", scenarios)
	}
	return out
}

// TaskDrafts are the drafts sent for a task (a change of single elements with its task), newest first, each with its
// state, so the task shows what became of the changes made for it.
func TaskDrafts(ctx context.Context, projectID string, taskID any) ([]any, error) {
	all, err := Proposals(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, p := range Dicts(all) {
		if task := p.Value("task_id"); task != nil && jsonval.Equal(task, taskID) {
			out = append(out, jsonval.NewDict("id", p.Value("id"), "version", p.Value("version"), "status", p.Value("status"),
				"author", p.Value("author"), "reason", p.Value("reason"), "updated_at", p.Value("updated_at")))
		}
	}
	return out, nil
}

// UnitsDrafts are the open drafts of a project that change the System, newest first.
func UnitsDrafts(ctx context.Context, projectID string) (jsonval.Dict, error) {
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	all, err := Proposals(ctx, projectID)
	if err != nil {
		return nil, err
	}
	main, err := MainLogic(ctx, projectID)
	if err != nil {
		return nil, err
	}
	drafts := []any{}
	for _, p := range Dicts(all) {
		// a task's logic approved for the merge stays with the task until it closes, as in the view Code
		waiting := p.Value("status") == "approved" && (TaskLogic(p) && p.Value("logic_ref") == nil || TaskPlan(p))
		if waiting {
			if t, err := Task(ctx, data, p.Value("task_id")); err != nil || t == nil || TaskClosed(t.Value("status")) || jsonval.Truthy(t.Value("deleted_at")) {
				waiting = false
			}
		}
		if !openStates[jsonval.Str(p.Value("status"))] && !waiting {
			continue
		}
		full, err := Proposal(ctx, p.Value("id"), nil, false)
		if err != nil {
			return nil, err
		}
		changes := Dicts(List(full, "changes"))
		touched := systemChanges(data, withChanges(data, changes), changes)
		pinned := full.Value("status") == "approved" && TaskPlan(full)
		if pinned {
			// a task's plan in the map already: its changes against the map before it
			before, _ := revertChanges(ctx, data, changes)
			touched = systemChanges(before, data, changes)
		}
		// a task's draft is decided in its window, so it is listed there even when it changes nothing of the System
		if len(touched) > 0 || jsonval.Truthy(full.Value("task_id")) {
			summary := draftSummary(full, touched, main)
			if TaskPlan(full) {
				// the other scenarios that run a step the plan changes (shared code), named in the draft (TEN-103)
				elsewhere := []any{}
				seen := map[string]bool{}
				for _, scenario := range PlanScenarios(full) {
					before, after, _ := draftChange(full, scenario)
					for _, e := range Elsewhere(data, scenario, before, after) {
						if id := Str(e.(jsonval.Dict), "id"); !seen[id] && !planChanges(full, id) {
							seen[id] = true
							elsewhere = append(elsewhere, e)
						}
					}
				}
				if len(elsewhere) > 0 {
					summary.Set("elsewhere", elsewhere)
				}
			}
			if pinned {
				summary.Set("pinned", true) // "Planned · task" until the task closes
			}
			drafts = append(drafts, summary)
		}
	}
	// what each open task changes and where it meets another task or main (TEN-103)
	work := projectConflicts(ctx, data, all, main)
	return jsonval.NewDict("project_id", projectID, "revision", data.Value("revision"), "drafts", drafts,
		"tasks", work.Value("tasks")), nil
}

// planChanges is whether a draft changes the logic of a scenario itself.
func planChanges(p jsonval.Dict, scenario string) bool {
	_, ok := PlanLogic(p, scenario)
	return ok
}

// UnitsDraft is the model by services as a version of a draft (nil: the newest) would leave it, with the changes
// of the System by address and the numbers of all versions of the draft.
func UnitsDraft(ctx context.Context, projectID string, proposalID, version any) (jsonval.Dict, error) {
	p, err := Proposal(ctx, proposalID, version, false)
	if err != nil {
		return nil, err
	}
	if jsonval.Str(p.Value("project_id")) != projectID {
		return nil, notFound(ctx, "Proposal {id} not found.", i18n.P{"id": proposalID})
	}
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	changes := Dicts(List(p, "changes"))
	proposed := withChanges(data, changes)
	touched := systemChanges(data, proposed, changes)
	// A task's plan approved already stands in the map: its changes are those against the map before it, which the
	// map and the sequence lay it over (base_units), for as long as the task is open.
	var before jsonval.Dict
	if p.Value("status") == "approved" && TaskPlan(p) {
		before, _ = revertChanges(ctx, data, changes)
		proposed = data
		touched = systemChanges(before, data, changes)
	}
	latest, err := Proposal(ctx, proposalID, nil, false)
	if err != nil {
		return nil, err
	}
	versions := []any{}
	for n := int64(1); n <= jsonval.IntOr(latest.Value("version"), 1); n++ {
		versions = append(versions, n)
	}
	units := ElementsToUnits(List(proposed, "nodes"), List(proposed, "edges"))
	if units == nil {
		units = ojson.NewObject()
	}
	main, err := MainLogic(ctx, projectID)
	if err != nil {
		return nil, err
	}
	summary := draftSummary(p, touched, main)
	summary.Set("latest", latest.Value("version"))
	summary.Set("versions", versions)
	summary.Set("rule_changes", ojson.Clone(getOr(p, "rule_changes", []any{})))
	summary.Set("other_changes", int64(len(changes)-len(touched)))
	out := jsonval.NewDict("project_id", projectID, "revision", data.Value("revision"), "proposal", summary,
		"changes", touched, "units", units)
	if before != nil {
		if base := ElementsToUnits(List(before, "nodes"), List(before, "edges")); base != nil {
			out.Set("base_units", base)
		}
	}
	return out, nil
}

func cloneOrNil(d jsonval.Dict) any {
	if d == nil {
		return nil
	}
	return ojson.Clone(d)
}

// UnitHistory is the history of a System element and of everything below it, removed elements included: each
// accepted change with who proposed and approved it, when, in which draft and version, and the element before and
// after; then the open drafts that would change it. Newest first.
func UnitHistory(ctx context.Context, projectID, address string) (jsonval.Dict, error) {
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	nodes := Index(List(data, "nodes"))
	type accepted struct{ draft, event jsonval.Dict }
	var done []accepted // newest first
	history := Dicts(List(data, "history"))
	for i := len(history) - 1; i >= 0; i-- {
		event := history[i]
		if event.Value("event") != "approved" || event.Value("proposal_id") == nil {
			continue
		}
		p, err := Proposal(ctx, event.Value("proposal_id"), event.Value("version"), false)
		if err != nil {
			continue // a draft that is gone leaves only its event
		}
		done = append(done, accepted{p, event})
	}
	// An element that is gone stays under the parent its last change left it, so the removal of a step stays in the
	// history of its function, thread and service.
	gone := map[string]string{}
	for i := len(done) - 1; i >= 0; i-- {
		for _, change := range Dicts(List(done[i].draft, "changes")) {
			id := Str(change, "id")
			if change.Value("kind") != "node" || Item(nodes, id) != nil {
				continue
			}
			for _, side := range []string{"before", "after"} {
				if state, ok := change.Value(side).(jsonval.Dict); ok && Str(state, "parent") != "" {
					gone[id] = Str(state, "parent")
				}
			}
		}
	}
	parentOf := func(id string) string {
		if node := Item(nodes, id); node != nil {
			return Str(node, "parent")
		}
		return gone[id]
	}
	under := func(parent string) bool {
		for depth := 0; parent != "" && depth < 64; depth++ {
			if parent == address {
				return true
			}
			parent = parentOf(parent)
		}
		return false
	}
	// within: the change is of the element or of one below it, now or, for an element that moved, before the change.
	within := func(change jsonval.Dict) bool {
		id := Str(change, "id")
		if id == address || under(parentOf(id)) {
			return true
		}
		for _, side := range []string{"before", "after"} {
			if state, ok := change.Value(side).(jsonval.Dict); ok && under(Str(state, "parent")) {
				return true
			}
		}
		return false
	}
	entries := []any{}
	pick := func(p jsonval.Dict, event jsonval.Dict, state string) {
		for _, change := range Dicts(List(p, "changes")) {
			id := Str(change, "id")
			if !within(change) {
				continue
			}
			old, _ := change.Value("before").(jsonval.Dict)
			item, _ := change.Value("after").(jsonval.Dict)
			look := item
			if look == nil {
				look = old
			}
			what := "changed"
			if old == nil {
				what = "added"
			} else if item == nil {
				what = "removed"
			}
			fields := []any{}
			if what == "changed" {
				for _, key := range unionKeys(old, item) {
					if !jsonval.Equal(old.Value(key), item.Value(key)) {
						fields = append(fields, key)
					}
				}
			}
			entry := jsonval.NewDict("state", state, "address", id, "kind", change.Value("kind"), "label", look.Value("label"),
				"change", what, "fields", fields, "before", cloneOrNil(old), "after", cloneOrNil(item),
				"proposal_id", p.Value("id"), "version", p.Value("version"), "author", p.Value("author"),
				"reason", p.Value("reason"))
			if event != nil {
				entry.Set("revision", event.Value("revision"))
				entry.Set("time", event.Value("time"))
				entry.Set("reviewer", event.Value("reviewer"))
			} else {
				entry.Set("time", p.Value("updated_at"))
			}
			entries = append(entries, entry)
		}
	}
	for _, a := range done {
		pick(a.draft, a.event, "approved")
	}
	all, err := Proposals(ctx, projectID)
	if err != nil {
		return nil, err
	}
	open := []any{}
	for _, p := range Dicts(all) {
		if !openStates[jsonval.Str(p.Value("status"))] {
			continue
		}
		full, err := Proposal(ctx, p.Value("id"), nil, false)
		if err != nil {
			return nil, err
		}
		before := len(entries)
		pick(full, nil, jsonval.Str(full.Value("status")))
		// Open drafts come first, apart from the accepted history.
		open = append(open, entries[before:]...)
		entries = entries[:before]
	}
	return jsonval.NewDict("project_id", projectID, "address", address, "revision", data.Value("revision"),
		"open", open, "entries", entries), nil
}

// ProjectHistory is every approved draft of a project, newest first: its revision, time, author, reviewer, reason
// and the elements it changed (address, kind, type, label, what and which fields). Only the revision named by detail
// also carries each element before and after, so the list stays small and one revision opens with its differences.
func ProjectHistory(ctx context.Context, projectID string, detail int64) (jsonval.Dict, error) {
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	revisions := []any{}
	history := Dicts(List(data, "history"))
	for i := len(history) - 1; i >= 0; i-- {
		event := history[i]
		if event.Value("event") != "approved" || event.Value("proposal_id") == nil {
			continue
		}
		entry := jsonval.NewDict("revision", event.Value("revision"), "time", event.Value("time"),
			"author", event.Value("author"), "reviewer", event.Value("reviewer"), "reason", event.Value("reason"),
			"proposal_id", event.Value("proposal_id"), "version", event.Value("version"),
			"rule_changes", len(anyList(event.Value("rule_changes"))))
		changes := []any{}
		p, err := Proposal(ctx, event.Value("proposal_id"), event.Value("version"), false)
		if err == nil { // a draft that is gone leaves only its event
			full := jsonval.IntOr(event.Value("revision"), 0) == detail
			for _, change := range Dicts(List(p, "changes")) {
				old, _ := change.Value("before").(jsonval.Dict)
				item, _ := change.Value("after").(jsonval.Dict)
				look := item
				if look == nil {
					look = old
				}
				what := "changed"
				if old == nil {
					what = "added"
				} else if item == nil {
					what = "removed"
				}
				fields := []any{}
				if what == "changed" {
					for _, key := range unionKeys(old, item) {
						if !jsonval.Equal(old.Value(key), item.Value(key)) {
							fields = append(fields, key)
						}
					}
				}
				c := jsonval.NewDict("address", change.Value("id"), "kind", change.Value("kind"), "type", look.Value("type"),
					"label", look.Value("label"), "change", what, "fields", fields)
				if full {
					c.Set("before", cloneOrNil(old))
					c.Set("after", cloneOrNil(item))
				}
				changes = append(changes, c)
			}
		}
		entry.Set("changes", changes)
		revisions = append(revisions, entry)
	}
	return jsonval.NewDict("project_id", projectID, "revision", data.Value("revision"), "revisions", revisions), nil
}

// systemLinks are the System addresses a product function of the map is linked to (its unit.system), nil without.
// A change of them is a change of the System: the page of product functions and the panel show it.
func systemLinks(node jsonval.Dict) any {
	if node == nil {
		return nil
	}
	if unit, ok := node.Value("unit").(jsonval.Dict); ok {
		if links := anyList(unit.Value("system")); len(links) > 0 {
			return links
		}
	}
	return nil
}

// MainLogic is the newest logic of main's code of a project (table logic_main, written by the generation of main,
// package logicrepo): {logic: {scenario: logic}, sources, created_at}, nil before the first one.
func MainLogic(ctx context.Context, projectID string) (jsonval.Dict, error) {
	var out jsonval.Dict
	err := Transaction(ctx, false, func(tx *Tx) error {
		table, err := Row(tx, "SELECT name FROM sqlite_master WHERE type='table' AND name='logic_main'")
		if err != nil || table == nil {
			return err
		}
		row, err := Row(tx, "SELECT * FROM logic_main WHERE project_id=?", projectID)
		if err != nil || row == nil {
			return err
		}
		logic, err := Load(Str(row, "logic"))
		if err != nil {
			return err
		}
		sources, err := Load(Str(row, "sources"))
		if err != nil {
			return err
		}
		out = jsonval.NewDict("logic", logic, "sources", sources, "created_at", row.Value("created_at"), "pins", []any{})
		if raw := Str(row, "pins"); raw != "" {
			// the tasks' plans main kept when it was written, which wait for their task to close
			if pins, err := Load(raw); err == nil {
				out.Set("pins", pins)
			}
		}
		return nil
	})
	return out, err
}

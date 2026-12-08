package store

import (
	"context"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// RuleFields are the fields of an assumption whose change changes the rule.
var RuleFields = append([]string{"label", "type", "description", "assumptions"}, DecisionFields...)

func ruleFields(item py.Dict) py.Dict {
	if !py.Truthy(item) {
		return nil
	}
	out := ojson.NewObject()
	for _, k := range RuleFields {
		out.Set(k, item.Value(k))
	}
	return out
}

// changedRevisions is the last accepted revision that changed each rule, and the rules removed from the binding
// set. Layout-only edits (x, y, tags, moves inside a collection) do not count as a rule change. Events approved
// before rule tracking fall back to comparing each element's rule fields.
func changedRevisions(history []any) (map[string]any, *ojson.Object) {
	changed, removed := map[string]any{}, ojson.NewObject()
	for _, event := range Dicts(history) {
		if Has(event, "rule_changes") {
			// Recorded at approval with full membership rules (moving a group out of a collection counts).
			for _, item := range Dicts(List(event, "rule_changes")) {
				if item.Value("scope") != "project" {
					continue
				}
				id := Str(item, "id")
				changed[id] = event.Value("revision")
				if item.Value("action") == "removed" {
					removed.Set(id, py.NewDict("id", item.Value("id"), "label", item.Value("label"),
						"removed_revision", event.Value("revision")))
				} else {
					removed.Delete(id)
				}
			}
			continue
		}
		for _, change := range Dicts(anyList(getOr(event, "changes", []any{}))) {
			before, _ := change.Value("before").(py.Dict)
			after, _ := change.Value("after").(py.Dict)
			if py.Equal(ruleFields(before), ruleFields(after)) {
				continue
			}
			id := Str(change, "id")
			changed[id] = event.Value("revision")
			wasRule := Get(before, "type") == "assumption"
			isRule := Get(after, "type") == "assumption"
			if wasRule && !isRule {
				removed.Set(id, py.NewDict("id", change.Value("id"), "label", getOr(before, "label", ""),
					"removed_revision", event.Value("revision")))
			} else if isRule {
				removed.Delete(id)
			}
		}
	}
	return changed, removed
}

func statusFields(nodes *ojson.Object, node py.Dict) py.Dict {
	fields := py.NewDict("status", node.Value("status"))
	if successor := node.Value("superseded_by"); py.Truthy(successor) {
		fields.Set("superseded_by", successor)
		fields.Set("superseded_by_label", Get(Item(nodes, py.Str(successor)), "label"))
	}
	return fields
}

func merge(d py.Dict, other py.Dict) {
	for _, k := range other.Keys() {
		d.Set(k, other.Value(k))
	}
}

// RulesQuery narrows project_rules: Ids lists rules or groups of rules (full text) and other elements whose
// assumptions are asked for, Query searches the text, SinceRevision lists what changed after a revision. Nil fields
// are not given.
type RulesQuery struct {
	IDs           any
	SinceRevision any
	Query         any
	Full          bool
}

// rules are the project assumptions of one accepted project state (see ProjectRules).
//
// rules lists binding assumptions. Proposed and superseded ones go to not_binding, or into rules with their status
// when ids or query asks for them; since_revision reports them together with removed rules.
//
// ids names what the lock on a result names (ruleDrift), so every id it lists can be read: an assumption of the
// project or a group of them (rules), an element of the System (system: what binds work there), another element of
// the map (elements: the assumptions written on it) and an element that is no longer on the map (removed: the
// revision that removed it and the assumptions it last had).
func rules(ctx context.Context, data py.Dict, q RulesQuery) (py.Dict, error) {
	nodes := Index(List(data, "nodes"))
	changed, removed := changedRevisions(List(data, "history"))
	var members []string
	for _, rule := range Dicts(ProjectAssumptions(List(data, "nodes"), List(data, "edges"))) {
		members = append(members, Str(rule, "id"))
	}
	memberSet := set(members...)
	var wanted map[string]bool
	placed := []any{} // assumptions of System elements asked for by address
	own := []any{}    // assumptions written on other elements of the map asked for by id
	asked := []any{}  // elements asked for by id that are no longer on the map
	if q.IDs != nil {
		wanted = map[string]bool{}
		ids, err := IDs(ctx, q.IDs)
		if err != nil {
			return nil, err
		}
		edges := Index(List(data, "edges"))
		for _, given := range ids {
			key := given // an element of the System also by its anchor unit:<address>
			if target := anchorTarget(inIndex(nodes), given); target != "" {
				key = target
			}
			covered := false
			for _, rule := range members {
				if rule == key || contains(ancestors(nodes, rule), key) {
					wanted[rule] = true
					covered = true
				}
			}
			if covered {
				continue
			}
			if isSystemElement("node", key, nil, nodes) {
				placed = append(placed, systemAssumptions(List(data, "nodes"), nodes, key)...)
				continue
			}
			if item := inTables(nodes, edges)(key); item != nil {
				written := elementAssumptions(data, key, item)
				own = append(own, py.NewDict("id", key, "label", getOr(item, "label", ""),
					"assumptions", ojson.Clone(written.Value("values")), "changed_revision", written.Value("revision")))
				continue
			}
			if item := removedElement(data, key); item != nil {
				asked = append(asked, item)
				continue
			}
			return nil, notFound(ctx, "“{id}” is neither an assumption of the project, nor a group of assumptions, nor an "+
				"element the map has or had.", i18n.P{"id": given})
		}
	}
	needle := ""
	if q.Query != nil {
		text, err := Text(ctx, q.Query, "query", true)
		if err != nil {
			return nil, err
		}
		needle = py.Casefold(py.Strip(text))
	}
	var since float64
	hasSince := q.SinceRevision != nil
	if hasSince {
		since, _ = py.Number(q.SinceRevision)
	}
	explicit := q.IDs != nil || q.Query != nil
	result := []any{}
	retired := []any{}
	for _, key := range members {
		node := Item(nodes, key)
		var revision any = int64(0)
		if r, ok := changed[key]; ok {
			revision = r
		}
		if hasSince {
			if r, _ := py.Number(revision); r <= since {
				continue
			}
		}
		if wanted != nil && !wanted[key] {
			continue
		}
		if q.Query != nil {
			parts := []string{Str(node, "label"), py.Str(getOr(node, "description", ""))}
			for _, a := range anyList(getOr(node, "assumptions", []any{})) {
				parts = append(parts, py.Str(a))
			}
			parts = append(parts, py.Str(getOr(node, "rationale", "")))
			if !strings.Contains(py.Casefold(strings.Join(parts, " ")), needle) {
				continue
			}
		}
		if !Binding(node) && !explicit {
			stamp := "changed_revision"
			if hasSince {
				stamp = "removed_revision"
			}
			item := py.NewDict("id", key, "label", node.Value("label"), stamp, revision)
			merge(item, statusFields(nodes, node))
			retired = append(retired, item)
			continue
		}
		trail := ancestors(nodes, key)
		var group any
		path := []any{}
		if len(trail) > 0 {
			group = trail[len(trail)-1]
		}
		for _, parent := range trail {
			path = append(path, Get(Item(nodes, parent), "label"))
		}
		item := py.NewDict("id", key, "label", node.Value("label"), "group_id", group, "path", path,
			"changed_revision", revision)
		if !Binding(node) {
			merge(item, statusFields(nodes, node))
		}
		if q.Full || explicit {
			item.Set("description", getOr(node, "description", ""))
			item.Set("assumptions", getOr(node, "assumptions", []any{}))
			for _, field := range []string{"rationale", "decided"} {
				if py.Truthy(node.Value(field)) {
					item.Set(field, node.Value(field))
				}
			}
		}
		result = append(result, item)
	}
	total := 0
	for _, key := range members {
		if Binding(Item(nodes, key)) {
			total++
		}
	}
	out := py.NewDict("project_id", data.Value("id"), "name", data.Value("name"), "revision", data.Value("revision"),
		"total", total, "count", len(result), "rules", result)
	if Item(nodes, SystemRoot) != nil {
		out.Set("system_assumptions", len(systemAssumptions(List(data, "nodes"), nodes, SystemRoot)))
	}
	if len(placed) > 0 {
		out.Set("system", placed)
	}
	if len(own) > 0 {
		out.Set("elements", own)
	}
	if hasSince {
		out.Set("since_revision", q.SinceRevision)
		gone := []any{}
		for _, key := range removed.Keys() {
			item := Item(removed, key)
			if r, _ := py.Number(item.Value("removed_revision")); r > since && !memberSet[key] {
				gone = append(gone, item)
			}
		}
		out.Set("removed", append(gone, retired...))
	} else if len(retired) > 0 {
		out.Set("not_binding", retired)
	}
	if len(asked) > 0 {
		out.Set("removed", append(asked, List(out, "removed")...))
	}
	return out, nil
}

// removedElement tells what the history holds of an element that is no longer on the map: its label, the revision
// that removed it and the assumptions it last had, which are those it took out of what binds the work around it.
// Nil when no approved change removed an element with this id.
func removedElement(data py.Dict, id string) py.Dict {
	var out py.Dict
	last := []any{}
	for _, event := range Dicts(List(data, "history")) {
		for _, change := range Dicts(anyList(getOr(event, "changes", []any{}))) {
			if kind := change.Value("kind"); (kind != "node" && kind != "edge") || Str(change, "id") != id {
				continue
			}
			before, _ := change.Value("before").(py.Dict)
			after, _ := change.Value("after").(py.Dict)
			for _, state := range []py.Dict{before, after} {
				if texts := anyList(Get(state, "assumptions")); len(texts) > 0 {
					last = texts
				}
			}
			if before != nil && after == nil {
				out = py.NewDict("id", id, "label", getOr(before, "label", ""))
				if text := getOr(before, "description", ""); py.Truthy(text) {
					out.Set("description", text)
				}
				out.Set("removed_revision", event.Value("revision"))
			}
		}
	}
	if out != nil {
		out.Set("assumptions", ojson.Clone(last))
	}
	return out
}

// ProjectRules are the binding project assumptions for agents.
//
// Without arguments: a compact index. IDs accepts rule ids or ids of groups that contain rules and returns full
// text. Query searches rule text. SinceRevision lists rules whose text changed after that revision, plus rules
// removed since then.
func ProjectRules(ctx context.Context, projectID string, q RulesQuery) (py.Dict, error) {
	if q.SinceRevision != nil {
		if _, err := Revision(ctx, q.SinceRevision); err != nil {
			return nil, err
		}
	}
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return rules(ctx, data, q)
}

// RulesPage is ProjectRules as a read tool answers it, in pages. The rules the query selects come first, then what
// else it found: the assumptions of the System it asked for by address (system), those written on other elements it
// asked for (elements), what was removed (removed: the elements it asked for that are no longer on the map and, with
// SinceRevision, the rules removed since) and the assumptions that do not bind (not_binding); all of them are read
// together as one list (Page.Split), so an answer with full texts stays within the budget and the next page follows
// by cursor. binding is the number of binding assumptions of the project; total counts the rows the query found and
// count those given.
func RulesPage(ctx context.Context, projectID string, q RulesQuery, page Page) (py.Dict, error) {
	found, err := ProjectRules(ctx, projectID, q)
	if err != nil {
		return nil, err
	}
	out := py.NewDict("project_id", found.Value("project_id"), "name", found.Value("name"),
		"revision", found.Value("revision"), "binding", found.Value("total"))
	for _, key := range []string{"system_assumptions", "since_revision"} {
		if Has(found, key) {
			out.Set(key, found.Value(key))
		}
	}
	entries := []Entry{}
	keys := []string{"rules"}
	for _, key := range []string{"rules", "system", "elements", "removed", "not_binding"} {
		for _, item := range List(found, key) {
			entries = append(entries, Entry{key, item})
		}
		if key == "removed" && Has(found, key) {
			keys = append(keys, key)
		}
	}
	return page.Split(ctx, out, entries, PageBudget, keys...)
}

var (
	statusNotes = map[string]string{"proposed": i18n.N_("proposal, not binding"), "superseded": i18n.N_("superseded")}
	statusHeads = map[string]string{"proposed": i18n.N_("PROPOSAL"), "superseded": i18n.N_("SUPERSEDED")}
)

func statusNote(ctx context.Context, rule py.Dict) string {
	status, _ := rule.Value("status").(string)
	note, ok := statusNotes[status]
	if !ok {
		return ""
	}
	if successor := rule.Value("superseded_by"); py.Truthy(successor) { // only a superseded rule has a successor
		text := strings.TrimRightFunc("`"+py.Str(successor)+"` "+py.Str(getOr(rule, "superseded_by_label", "")), py.IsSpace)
		return " (" + t(ctx, "superseded by {successor}", i18n.P{"successor": text}) + ")"
	}
	return " (" + t(ctx, note) + ")"
}

func ruleLines(ctx context.Context, rule py.Dict, full bool) []string {
	if !full {
		return []string{"- " + py.Str(rule.Value("label")) + statusNote(ctx, rule)}
	}
	lines := []string{"- `" + py.Str(rule.Value("id")) + "` " + py.Str(rule.Value("label")) + statusNote(ctx, rule)}
	if d := rule.Value("description"); py.Truthy(d) {
		lines = append(lines, "  "+py.Str(d))
	}
	for _, text := range anyList(rule.Value("assumptions")) {
		lines = append(lines, "  - "+py.Str(text))
	}
	if r := rule.Value("rationale"); py.Truthy(r) {
		lines = append(lines, "  "+t(ctx, "Rationale: {text}", i18n.P{"text": r}))
	}
	if d := rule.Value("decided"); py.Truthy(d) {
		lines = append(lines, "  "+t(ctx, "Decided on: {date}", i18n.P{"date": d}))
	}
	return lines
}

func baseURL(url string) string {
	if url == "" {
		return "http://127.0.0.1:8765"
	}
	return strings.TrimRight(url, "/")
}

// shorten cuts a text to limit characters at a line end, as the hooks need.
func shorten(ctx context.Context, text string, limit int) string {
	end := limit - 40
	if end < 0 {
		end = 0
	}
	cut := py.Slice(text, 0, end)
	if i := strings.LastIndex(cut, "\n"); i >= 0 {
		cut = cut[:i]
	}
	return cut + "\n… (" + t(ctx, "list shortened") + ")\n"
}

// RulesMarkdown renders ProjectRules for an agent session. limit (0: none) caps the text for hook outputs.
func RulesMarkdown(ctx context.Context, rules py.Dict, url string, limit int) string {
	items := Dicts(List(rules, "rules"))
	full := false
	for _, rule := range items {
		if Has(rule, "description") {
			full = true
		}
	}
	project := py.Str(rules.Value("project_id"))
	since, hasSince := rules.Get("since_revision")
	fetch := baseURL(url)
	binding := t(ctx, "The project map in Tenetmap is the source of truth, not the code or .md files. Do not change or work "+
		"around these assumptions on your own. When a task needs to depart from an assumption, stop: ask a person "+
		"or propose a change of the map with MCP `propose_map_change`.")
	var head []string
	switch {
	case hasSince && since != nil:
		head = []string{"# " + t(ctx, "Changed assumptions of the project “{name}” · revisions {since} → {revision}",
			i18n.P{"name": rules.Value("name"), "since": since, "revision": rules.Value("revision")}), "", binding, ""}
	case full:
		head = []string{"# " + t(ctx, "Assumptions of the project “{name}” · {count} of {total} · revision {revision}",
			i18n.P{"name": rules.Value("name"), "count": rules.Value("count"), "total": rules.Value("total"),
				"revision": rules.Value("revision")}), "", binding, ""}
	default:
		line := t(ctx, "Binding assumptions: {count}.", i18n.P{"count": rules.Value("total")}) + " " + binding
		if py.Truthy(rules.Value("not_binding")) {
			line += " " + t(ctx, "The proposals and superseded assumptions in the list at the end are not binding.")
		}
		if n := py.IntOr(rules.Value("system_assumptions"), 0); n > 0 {
			line += "\n\n" + t(ctx, "The System of the project (services, threads, functions and steps) holds {count} assumptions "+
				"of services and steps, binding like these. Read those of a place with `get_rules` and `ids` = [its address, "+
				"for example u-srv or f-srv-http-claim]; `check_change` with `element_ids` lists them on the way up.",
				i18n.P{"count": n})
		}
		head = []string{
			"# " + t(ctx, "Assumptions of the project “{name}” · Tenetmap, revision {revision}",
				i18n.P{"name": rules.Value("name"), "revision": rules.Value("revision")}),
			"",
			line,
			"",
			t(ctx, "Before you change something in the area of a group below, read the full text of its assumptions: MCP "+
				"`get_rules` with `ids` = [ID of the group or the assumption] or `curl -s '{rules_url}'`. Search: "+
				"`query` in MCP or `&q=word`. Before a specific change, describe it in MCP `check_change` or "+
				"`curl -sG {check_url} -d project={project} -d format=md --data-urlencode 'text=DESCRIPTION OF THE "+
				"CHANGE'`: you get the assumptions it may touch. Map: {map_url}",
				i18n.P{"rules_url": fetch + "/api/rules?project=" + project + "&format=md&ids=ID",
					"check_url": fetch + "/api/check", "project": project, "map_url": fetch + "/?project=" + project}),
			"",
		}
	}
	type group struct {
		key   any
		items []py.Dict
	}
	var groups []*group
	byKey := map[string]*group{}
	for _, rule := range items {
		k := py.Repr(rule.Value("group_id"))
		g, ok := byKey[k]
		if !ok {
			g = &group{key: rule.Value("group_id")}
			byKey[k] = g
			groups = append(groups, g)
		}
		g.items = append(g.items, rule)
	}
	var paths [][]any
	for _, rule := range items {
		if p := anyList(rule.Value("path")); len(p) > 0 {
			paths = append(paths, p)
		}
	}
	common := 0
	if len(paths) > 0 {
		firsts := map[string]bool{}
		allLong := true
		for _, p := range paths {
			firsts[py.Repr(p[:1])] = true
			if len(p) <= 1 {
				allLong = false
			}
		}
		if len(firsts) == 1 && allLong {
			common = 1
		}
	}
	heading := func(g *group) string {
		if g.key == nil {
			return "## " + t(ctx, "On the main map")
		}
		path := anyList(g.items[0].Value("path"))
		var parts []string
		if common < len(path) {
			for _, p := range path[common:] {
				parts = append(parts, py.Str(p))
			}
		}
		return "## " + strings.Join(parts, " › ") + " · `" + py.Str(g.key) + "`"
	}
	body := func(detail, labels bool) []string {
		var lines []string
		for _, g := range groups {
			if labels || g.key == nil {
				lines = append(lines, "", heading(g))
				for _, rule := range g.items {
					if g.key != nil || detail {
						lines = append(lines, ruleLines(ctx, rule, detail)...)
					} else {
						lines = append(lines, "- `"+py.Str(rule.Value("id"))+"` "+py.Str(rule.Value("label")))
					}
				}
			} else {
				lines = append(lines, heading(g)+" — "+py.Str(len(g.items)))
			}
		}
		for _, item := range Dicts(anyList(rules.Value("removed"))) {
			if py.Truthy(item.Value("status")) {
				h := statusHeads[py.Str(item.Value("status"))]
				lines = append(lines, "- "+t(ctx, "{status} since revision {revision}:",
					i18n.P{"status": t(ctx, h), "revision": item.Value("removed_revision")})+
					" `"+py.Str(item.Value("id"))+"` "+py.Str(item.Value("label"))+statusNote(ctx, item))
			} else {
				lines = append(lines, "- "+t(ctx, "REMOVED in revision {revision}:", i18n.P{"revision": item.Value("removed_revision")})+
					" `"+py.Str(item.Value("id"))+"` "+py.Str(item.Value("label")))
				for _, text := range anyList(item.Value("assumptions")) { // an element asked for by id: what it last said
					lines = append(lines, "  - "+py.Str(text))
				}
			}
		}
		retired := Dicts(anyList(rules.Value("not_binding")))
		if len(retired) > 0 && labels {
			lines = append(lines, "", "## "+t(ctx, "Not binding ({count})", i18n.P{"count": len(retired)}))
			for _, item := range retired {
				lines = append(lines, "- `"+py.Str(item.Value("id"))+"` "+py.Str(item.Value("label"))+statusNote(ctx, item))
			}
		} else if len(retired) > 0 {
			lines = append(lines, "## "+t(ctx, "Not binding — {count}", i18n.P{"count": len(retired)}))
		}
		return lines
	}
	render := func(parts ...[]string) string {
		var all []string
		for _, p := range parts {
			all = append(all, p...)
		}
		return strings.TrimRightFunc(strings.Join(all, "\n"), py.IsSpace) + "\n"
	}
	if placed := Dicts(anyList(rules.Value("system"))); len(placed) > 0 {
		var lines []string
		for _, item := range placed {
			lines = append(lines, "", "## System › "+strings.Join(StrList(item.Value("path")), " › ")+" · `"+Str(item, "address")+"`")
			for _, text := range anyList(item.Value("assumptions")) {
				lines = append(lines, "- "+py.Str(text))
			}
		}
		head = append(head, lines...)
	}
	for _, item := range Dicts(anyList(rules.Value("elements"))) {
		head = append(head, "", "## "+strings.TrimSpace(py.Str(item.Value("label"))+" · `"+Str(item, "id")+"`"))
		for _, text := range anyList(item.Value("assumptions")) {
			head = append(head, "- "+py.Str(text))
		}
	}
	text := render(head, body(full, true))
	if limit <= 0 || py.Len(text) <= limit {
		return text
	}
	note := []string{t(ctx, "The full list exceeds {limit} characters. A summary follows; get the rest with `ids` or `query`.",
		i18n.P{"limit": limit}), ""}
	for _, labels := range []bool{true, false} {
		text = render(head, note, body(false, labels))
		if py.Len(text) <= limit {
			return text
		}
	}
	return shorten(ctx, text, limit)
}

// ruleImpact tells which binding assumptions a change set adds, removes or rewrites.
//
// Project scope: rules returned by get_rules. Element scope: the assumptions list of a step or arrow.
func ruleImpact(beforeNodes, beforeEdges, afterNodes, afterEdges []any, changes []any) []any {
	beforeRules, afterRules := map[string]bool{}, map[string]bool{}
	for _, r := range Dicts(ProjectAssumptions(beforeNodes, beforeEdges)) {
		beforeRules[Str(r, "id")] = true
	}
	for _, r := range Dicts(ProjectAssumptions(afterNodes, afterEdges)) {
		afterRules[Str(r, "id")] = true
	}
	beforeIndex, afterIndex := Index(beforeNodes), Index(afterNodes)
	impact := []any{}
	for _, key := range unique(append(beforeIndex.Keys(), afterIndex.Keys()...)) {
		if !beforeRules[key] && !afterRules[key] {
			continue
		}
		old, newer := Item(beforeIndex, key), Item(afterIndex, key)
		var action string
		fields := []any{}
		switch {
		case !beforeRules[key]:
			action = "added"
		case !afterRules[key]:
			action = "removed"
		default:
			for _, f := range RuleFields {
				if !py.Equal(Get(old, f), Get(newer, f)) {
					fields = append(fields, f)
				}
			}
			if len(fields) == 0 {
				continue
			}
			action = "updated"
		}
		source := newer
		if !py.Truthy(source) {
			source = old
		}
		impact = append(impact, py.NewDict("id", key, "kind", "node", "scope", "project", "action", action,
			"fields", fields, "label", source.Value("label")))
	}
	for _, change := range Dicts(changes) {
		kind := change.Value("kind")
		id := Str(change, "id")
		if (kind != "node" && kind != "edge") || beforeRules[id] || afterRules[id] {
			continue
		}
		if impactItem := elementImpact(change); impactItem != nil {
			impact = append(impact, impactItem)
		}
	}
	return impact
}

func orEmpty(v any) py.Dict {
	if d, ok := v.(py.Dict); ok && py.Truthy(d) {
		return d
	}
	return ojson.NewObject()
}

// elementImpact is the change of the assumptions written on a step or an arrow, or nil.
func elementImpact(change py.Dict) py.Dict {
	old, newer := orEmpty(change.Value("before")), orEmpty(change.Value("after"))
	if py.Equal(getOr(old, "assumptions", []any{}), getOr(newer, "assumptions", []any{})) {
		return nil
	}
	action := "updated"
	if !py.Truthy(old.Value("assumptions")) {
		action = "added"
	} else if !py.Truthy(newer.Value("assumptions")) {
		action = "removed"
	}
	source := newer
	if !py.Truthy(source) {
		source = old
	}
	label := getOr(source, "label", "")
	if !py.Truthy(label) {
		label = change.Value("id")
	}
	return py.NewDict("id", change.Value("id"), "kind", change.Value("kind"), "scope", "element", "action", action,
		"fields", []any{"assumptions"}, "label", label)
}

// ruleImpactFromChanges approximates ruleImpact from a stored diff alone, for versions saved before rule tracking.
func ruleImpactFromChanges(changes any) []any {
	impact := []any{}
	for _, change := range Dicts(anyList(changes)) {
		kind := change.Value("kind")
		if kind != "node" && kind != "edge" {
			continue
		}
		old, newer := orEmpty(change.Value("before")), orEmpty(change.Value("after"))
		if old.Value("type") == "assumption" || newer.Value("type") == "assumption" {
			var action string
			fields := []any{}
			switch {
			case old.Value("type") != "assumption":
				action = "added"
			case newer.Value("type") != "assumption":
				action = "removed"
			default:
				for _, f := range RuleFields {
					if !py.Equal(old.Value(f), newer.Value(f)) {
						fields = append(fields, f)
					}
				}
				action = "updated"
			}
			if len(fields) > 0 || action != "updated" {
				source := newer
				if !py.Truthy(source) {
					source = old
				}
				impact = append(impact, py.NewDict("id", change.Value("id"), "kind", kind, "scope", "project",
					"action", action, "fields", fields, "label", getOr(source, "label", "")))
			}
		} else if item := elementImpact(change); item != nil {
			impact = append(impact, item)
		}
	}
	return impact
}

// ruleDrift lists the rules that changed after the revision an agent last read them, for one claimed task: the
// assumptions of the project, and the assumptions that bind work on the elements the task is pinned to. An entry of
// an element says what happened to it: nothing more when its assumptions were written, changed or cleared, removed
// when it left the map with them, binds false when it is on the map but no longer binds the task, and binds true
// when it binds the task now and did not before (boundChanges).
func ruleDrift(ctx context.Context, data, task py.Dict, baseline int64) ([]any, error) {
	drift := []any{}
	current, err := rules(ctx, data, RulesQuery{SinceRevision: baseline})
	if err != nil {
		return nil, err
	}
	for _, rule := range Dicts(List(current, "rules")) {
		drift = append(drift, py.NewDict("id", rule.Value("id"), "label", rule.Value("label"), "scope", "project",
			"changed_revision", rule.Value("changed_revision")))
	}
	for _, item := range Dicts(List(current, "removed")) {
		drift = append(drift, py.NewDict("id", item.Value("id"), "label", item.Value("label"), "scope", "project",
			"changed_revision", item.Value("removed_revision")))
	}
	// The assumptions of each element the task is pinned to, in either form of its anchor; for an element of the
	// System also those of the elements above and below it (boundElements).
	now := stateOf(List(data, "nodes"), List(data, "edges"))
	revisions := assumptionRevisions(data)
	seen := map[string]bool{}   // elements looked at
	listed := map[string]bool{} // elements with an entry
	for _, anchor := range StrList(getOr(task, "anchors", []any{})) {
		for _, element := range boundElements(now.list, now.elements, now.nodes, anchor) {
			key := Str(element, "id")
			if seen[key] {
				continue
			}
			seen[key] = true
			revision, ok := revisions[key]
			if !ok {
				revision = int64(1) // never changed since the element came, as elementAssumptions counts it
			}
			if r, _ := py.Number(revision); r > float64(baseline) {
				listed[key] = true
				drift = append(drift, py.NewDict("id", key, "label", getOr(element, "label", ""), "scope", "element",
					"changed_revision", revision))
			}
		}
		// A node with assumptions that was removed from below a pinned element of the System took them out of the
		// set that binds the work.
		if key := AnchorElement(now.elements, anchor); key != "" && Has(now.nodes, key) && inSystem(inIndex(now.nodes), key) {
			for _, item := range removedBelow(data, now.nodes, key, baseline) {
				if id := Str(item, "id"); !seen[id] {
					seen[id], listed[id] = true, true
					drift = append(drift, py.NewDict("id", id, "label", item.Value("label"), "scope", "element",
						"changed_revision", item.Value("revision"), "removed", true))
				}
			}
		}
	}
	// What the two rules above do not see: the set itself is another one than at the baseline, because an element
	// with assumptions was moved, the task lost an anchor, an element was removed after its assumptions were
	// cleared, or the task is pinned to the root of the System.
	for _, item := range boundChanges(data, task, baseline, listed) {
		drift = append(drift, item)
	}
	return drift, nil
}

// TaskDrift lists rules changed after the revision the task's assignee worked from. Empty for idle tasks.
func TaskDrift(ctx context.Context, data, task py.Dict) ([]any, error) {
	baseline := max(py.IntOr(task.Value("claimed_revision"), 0), py.IntOr(task.Value("rules_revision"), 0))
	status := task.Value("status")
	if (status != "in_progress" && status != "review" && status != "blocked") || baseline == 0 {
		return nil, nil
	}
	return ruleDrift(ctx, data, task, baseline)
}

// systemAssumptions are the element assumptions that bind work on a System element: its own, those of the elements
// above it and of everything below it (systemScope), in the order of the document. Services and steps carry them,
// each with its address, level and path from the service down.
func systemAssumptions(list []any, nodes *ojson.Object, key string) []any {
	out := []any{}
	for _, node := range systemScope(list, nodes, key) {
		id := Str(node, "id")
		up := ancestors(nodes, id)
		texts := anyList(getOr(node, "assumptions", []any{}))
		if len(texts) == 0 {
			continue
		}
		level := map[string]string{"service": "service", "action": "step"}[Str(node, "type")]
		if level == "" {
			level = Str(node, "type")
		}
		path := []any{}
		for _, parent := range up { // from the root down
			if parent != SystemRoot {
				path = append(path, Get(Item(nodes, parent), "label"))
			}
		}
		path = append(path, node.Value("label"))
		out = append(out, py.NewDict("address", id, "label", node.Value("label"), "level", level, "path", path,
			"assumptions", ojson.Clone(texts)))
	}
	return out
}

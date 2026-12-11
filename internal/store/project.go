package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// Project reads a project document in a transaction.
func Project(tx *Tx, key string) (jsonval.Dict, error) {
	if _, err := ID(tx.Ctx, key); err != nil {
		return nil, err
	}
	var body string
	err := tx.QueryRow("SELECT body FROM projects WHERE id=?", key).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notFound(tx.Ctx, "Project {project} not found.", i18n.P{"project": key})
	}
	if err != nil {
		return nil, err
	}
	return LoadDict(body)
}

// Projects lists id, name and revision of every project.
func Projects(ctx context.Context) ([]jsonval.Dict, error) {
	var out []jsonval.Dict
	err := Transaction(ctx, false, func(tx *Tx) error {
		var err error
		out, err = Rows(tx, "SELECT id,name,revision FROM projects ORDER BY rowid")
		return err
	})
	return out, err
}

// DiscardAttachments removes the stored files of attachments whose rows are gone (set by internal/attachments, which
// this package cannot import).
var DiscardAttachments func(ids []string)

// DeleteProject removes a project with its drafts, results, connections and attachments, after the owner confirmed
// its name.
func DeleteProject(ctx context.Context, projectID, expectedRevision, confirmedName any) (jsonval.Dict, error) {
	key, err := ID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	expected, err := Revision(ctx, expectedRevision)
	if err != nil {
		return nil, err
	}
	name, err := Text(ctx, confirmedName, "confirmed_name", true)
	if err != nil {
		return nil, err
	}
	var attached []string
	var result jsonval.Dict
	err = Transaction(ctx, true, func(tx *Tx) error {
		row, err := Row(tx, "SELECT name,revision FROM projects WHERE id=?", key)
		if err != nil {
			return err
		}
		if row == nil {
			return notFound(ctx, "Project {project} not found.", i18n.P{"project": key})
		}
		if jsonval.IntOr(row.Value("revision"), -1) != expected {
			return conflict(ctx, "The project changed after you confirmed. Refresh it before you delete it.")
		}
		if row.Value("name") != name {
			return invalid(ctx, "The name in the confirmation differs from the name of the project.")
		}
		files, err := Rows(tx, "SELECT id FROM attachments WHERE project_id=?", key)
		if err != nil {
			return err
		}
		for _, f := range files {
			attached = append(attached, Str(f, "id"))
		}
		for _, q := range []string{
			"DELETE FROM decisions WHERE proposal_id IN (SELECT id FROM proposals WHERE project_id=?)",
			"DELETE FROM versions WHERE proposal_id IN (SELECT id FROM proposals WHERE project_id=?)",
			"DELETE FROM proposals WHERE project_id=?",
			"DELETE FROM results WHERE project_id=?",
			"DELETE FROM members WHERE project_id=?",
			"DELETE FROM attachments WHERE project_id=?",
			"DELETE FROM projects WHERE id=?",
		} {
			if _, err := tx.Exec(q, key); err != nil {
				return err
			}
		}
		result = jsonval.NewDict("deleted_id", key)
		return nil
	})
	if err == nil && DiscardAttachments != nil {
		DiscardAttachments(attached)
	}
	return result, err
}

// AssumptionCollectionNames make an ordinary root node the global assumption collection of the project, in
// English and in Polish. src/assumptions.mjs keeps the same list.
var AssumptionCollectionNames = []string{"assumptions", "project assumptions", "general assumptions",
	"założenia", "założenia projektu", "założenia ogólne"}

// IsAssumptionCollection tells whether a node collects the project's assumptions.
func IsAssumptionCollection(node jsonval.Dict) bool {
	if node == nil {
		return false
	}
	if node.Value("type") == "diagram" {
		return node.Value("diagram_kind") == "assumptions"
	}
	label, _ := node.Value("label").(string)
	return contains(AssumptionCollectionNames, jsonval.Casefold(jsonval.Strip(label)))
}

func diagramDirectory(ctx context.Context, project jsonval.Dict) jsonval.Dict {
	diagrams := []any{jsonval.NewDict("id", nil, "label", t(ctx, "Main diagram"), "kind", "flow", "parent_id", nil,
		"tags", []any{}, "actors", []any{})}
	parents := map[any]bool{}
	for _, node := range Dicts(List(project, "nodes")) {
		parents[node.Value("parent")] = true
	}
	for _, node := range Dicts(List(project, "nodes")) {
		hub := IsAssumptionCollection(node)
		if node.Value("type") == "diagram" || hub || parents[node.Value("id")] {
			kind := node.Value("diagram_kind")
			if !jsonval.Truthy(kind) {
				kind = "flow"
				if hub {
					kind = "assumptions"
				}
			}
			tags, ok := node.Get("tags")
			if !ok {
				tags = []any{}
			}
			actors, ok := node.Get("actors")
			if !ok {
				actors = []any{}
			}
			diagrams = append(diagrams, jsonval.NewDict("id", node.Value("id"), "label", node.Value("label"), "kind", kind,
				"parent_id", node.Value("parent"), "tags", tags, "actors", actors))
		}
	}
	return jsonval.NewDict("project_id", project.Value("id"), "main_diagram_id", nil, "diagrams", diagrams)
}

// ListProjectDiagrams lists the main map, named diagrams, parents and assumption collections.
func ListProjectDiagrams(ctx context.Context, projectID string) (jsonval.Dict, error) {
	var out jsonval.Dict
	err := Transaction(ctx, false, func(tx *Tx) error {
		project, err := Project(tx, projectID)
		if err != nil {
			return err
		}
		out = diagramDirectory(ctx, project)
		return nil
	})
	return out, err
}

// ProjectAssumptions are the assumptions that belong to the project's collections (see get_rules).
func ProjectAssumptions(nodes, edges []any) []any {
	hubs := map[string]bool{}
	var hubOrder []string
	for _, n := range Dicts(nodes) {
		if n.Value("parent") == nil && IsAssumptionCollection(n) {
			id := Str(n, "id")
			if !hubs[id] {
				hubOrder = append(hubOrder, id)
			}
			hubs[id] = true
		}
	}
	groupsByParent := map[any][]string{}
	for _, n := range Dicts(nodes) {
		if n.Value("type") == "group" && !IsAssumptionCollection(n) {
			groupsByParent[n.Value("parent")] = append(groupsByParent[n.Value("parent")], Str(n, "id"))
		}
	}
	containers := map[string]bool{}
	for k := range hubs {
		containers[k] = true
	}
	pending := append([]string{}, hubOrder...)
	for len(pending) > 0 {
		last := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, group := range groupsByParent[last] {
			if !containers[group] {
				containers[group] = true
				pending = append(pending, group)
			}
		}
	}
	included := map[string]bool{}
	for _, n := range Dicts(nodes) {
		if n.Value("type") == "assumption" {
			parent := n.Value("parent")
			if p, ok := parent.(string); parent == nil || (ok && containers[p]) {
				included[Str(n, "id")] = true
			}
		}
	}
	for _, e := range Dicts(edges) {
		if e.Value("relation") == "assumption" && !jsonval.Equal(e.Value("source"), e.Value("target")) {
			if s, ok := e.Value("source").(string); ok && hubs[s] {
				included[jsonval.Str(e.Value("target"))] = true
			}
			if t, ok := e.Value("target").(string); ok && hubs[t] {
				included[jsonval.Str(e.Value("source"))] = true
			}
		}
	}
	out := []any{}
	for _, n := range Dicts(nodes) {
		if !included[jsonval.Str(n.Value("id"))] {
			continue
		}
		description, ok := n.Get("description")
		if !ok {
			description = ""
		}
		item := jsonval.NewDict("id", n.Value("id"), "label", n.Value("label"), "description", description)
		if jsonval.Truthy(n.Value("status")) {
			item.Set("status", n.Value("status"))
		}
		out = append(out, item)
	}
	return out
}

// Binding tells whether an assumption binds agents: accepted, or without a status.
func Binding(node jsonval.Dict) bool {
	status := node.Value("status")
	return status == nil || status == "accepted"
}

// MapDataTx is the accepted map with its diagram directory and project assumptions.
func MapDataTx(tx *Tx, projectID string) (jsonval.Dict, error) {
	project, err := Project(tx, projectID)
	if err != nil {
		return nil, err
	}
	return withDirectory(tx.Ctx, project), nil
}

func withDirectory(ctx context.Context, project jsonval.Dict) jsonval.Dict {
	directory := diagramDirectory(ctx, project)
	for _, k := range directory.Keys() {
		project.Set(k, directory.Value(k))
	}
	project.Set("project_assumptions", ProjectAssumptions(List(project, "nodes"), List(project, "edges")))
	return project
}

// MapData reads the accepted map of a project.
func MapData(ctx context.Context, projectID string) (jsonval.Dict, error) {
	var project jsonval.Dict
	err := Transaction(ctx, false, func(tx *Tx) error {
		var err error
		project, err = Project(tx, projectID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return withDirectory(ctx, project), nil
}

// UISnapshot reads one consistent generation for the browser, sending draft details only for the open project.
func UISnapshot(ctx context.Context, projectID, since string, hasSince bool) (jsonval.Dict, error) {
	var result jsonval.Dict
	err := Transaction(ctx, false, func(tx *Tx) error {
		var generation int64
		if err := tx.QueryRow("SELECT value FROM generation WHERE id=1").Scan(&generation); err != nil {
			return err
		}
		if hasSince && strconv.FormatInt(generation, 10) == since {
			result = jsonval.NewDict("unchanged", true, "generation", generation)
			return nil
		}
		projects, err := Rows(tx, "SELECT id,name,revision FROM projects ORDER BY rowid")
		if err != nil {
			return err
		}
		var project jsonval.Dict
		for _, p := range projects {
			if p.Value("id") == projectID {
				if project, err = Project(tx, projectID); err != nil {
					return err
				}
				break
			}
		}
		if project != nil {
			for _, task := range Dicts(List(project, "tasks")) {
				drift, err := TaskDrift(ctx, project, task) // reads the full history, so before it is trimmed
				if err != nil {
					return err
				}
				if len(drift) > 0 {
					task.Set("rules_drift", drift)
				}
			}
			for _, event := range Dicts(List(project, "history")) {
				event.Delete("changes") // the full diff is available via its proposal_id
			}
		}
		proposals, err := Rows(tx, `
            SELECT p.id,p.project_id,p.version,p.status,json_extract(v.body,'$.reason') AS reason,
                   json_extract(v.body,'$.author') AS author,json_extract(v.body,'$.project_name') AS project_name,
                   json_array_length(v.body,'$.rule_changes') AS rule_changes,json_extract(v.body,'$.source') AS source
            FROM proposals p JOIN versions v ON v.proposal_id=p.id AND v.number=p.version
            ORDER BY p.updated DESC,p.rowid DESC`)
		if err != nil {
			return err
		}
		items := make([]any, 0, len(proposals))
		for _, item := range proposals {
			if item.Value("status") == "pending" && item.Value("project_id") == projectID {
				elements, err := draftElements(tx, Str(item, "id"), item.Value("version"))
				if err != nil {
					return err
				}
				item.Set("elements", jsonval.Strings(elements))
			}
			items = append(items, item)
		}
		listed := make([]any, len(projects))
		for i, p := range projects {
			listed[i] = p
		}
		var projectValue any
		if project != nil {
			projectValue = project
		}
		result = jsonval.NewDict("projects", listed, "project", projectValue, "proposals", items, "generation", generation,
			"requested_id", projectID)
		return nil
	})
	return result, err
}

// draftElements are the elements a waiting draft changes, so the map can mark them: nodes, edges and the anchors
// of tasks it relinks. A new arrow also names the steps it joins and a new step its group.
func draftElements(tx *Tx, proposalID string, number any) ([]string, error) {
	rows, err := Rows(tx, `
        SELECT json_extract(c.value,'$.kind') AS kind,json_extract(c.value,'$.id') AS id,
               json_extract(c.value,'$.before') IS NULL AS added,json_extract(c.value,'$.after.source') AS source,
               json_extract(c.value,'$.after.target') AS target,json_extract(c.value,'$.after.parent') AS parent,
               json_extract(c.value,'$.before.anchors') AS before,json_extract(c.value,'$.after.anchors') AS after
        FROM versions v,json_each(v.body,'$.changes') c WHERE v.proposal_id=? AND v.number=?`, proposalID, number)
	if err != nil {
		return nil, err
	}
	var elements []string
	for _, row := range rows {
		if row.Value("kind") == "task" {
			parse := func(v any) map[string]bool {
				out := map[string]bool{}
				text, _ := v.(string)
				if text == "" {
					text = "[]"
				}
				list, _ := Load(text)
				for _, x := range anyList(list) {
					out[jsonval.Str(x)] = true
				}
				return out
			}
			before, after := parse(row.Value("before")), parse(row.Value("after"))
			diff := map[string]bool{}
			for k := range before {
				if !after[k] {
					diff[k] = true
				}
			}
			for k := range after {
				if !before[k] {
					diff[k] = true
				}
			}
			elements = append(elements, sortedKeys(diff)...)
		} else {
			elements = append(elements, jsonval.Str(row.Value("id")))
			if jsonval.Truthy(row.Value("added")) {
				for _, key := range []string{"source", "target", "parent"} {
					if jsonval.Truthy(row.Value(key)) {
						elements = append(elements, jsonval.Str(row.Value(key)))
					}
				}
			}
		}
	}
	return unique(elements), nil
}

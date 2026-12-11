// Package transfer exports a project to one JSON document and imports such a document into another database. It is
// the Go version of transfer.py.
//
// The document holds what belongs to the project: the map with its tasks, questions and history, every draft with
// all its versions and review decisions, and the stored task results. It never holds agent connections or tokens.
// Those belong to one installation, and the history names people and agents by name.
package transfer

import (
	"context"
	"slices"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/attachments"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

const (
	Format        = "tenetmap-project"
	FormatVersion = 1
	MaxBytes      = 64_000_000 // the largest document the server accepts for import
)

var draftStates = map[string]bool{"pending": true, "changes_requested": true, "approved": true, "rejected": true}
var decisions = map[string]bool{"approve": true, "reject": true, "request_changes": true}

func invalid(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.Invalidf(i18n.T(ctx, text, params...))
}

// Export is the project as a document that Import accepts.
func Export(ctx context.Context, projectID string) (jsonval.Dict, error) {
	var project jsonval.Dict
	drafts, results := []any{}, []any{}
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		var err error
		if project, err = store.Project(tx, projectID); err != nil {
			return err
		}
		rows, err := store.Rows(tx, "SELECT id,version,status,feedback,updated FROM proposals WHERE project_id=? ORDER BY rowid",
			projectID)
		if err != nil {
			return err
		}
		for _, row := range rows {
			versionRows, err := store.Rows(tx, "SELECT number,body FROM versions WHERE proposal_id=? ORDER BY number",
				row.Value("id"))
			if err != nil {
				return err
			}
			versions := []any{}
			for _, v := range versionRows {
				body, err := store.Load(store.Str(v, "body"))
				if err != nil {
					return err
				}
				versions = append(versions, jsonval.NewDict("number", v.Value("number"), "body", body))
			}
			decisionRows, err := store.Rows(tx, "SELECT number,action,reviewer,feedback,at,revision FROM decisions "+
				"WHERE proposal_id=? ORDER BY rowid", row.Value("id"))
			if err != nil {
				return err
			}
			list := []any{}
			for _, d := range decisionRows {
				list = append(list, d)
			}
			drafts = append(drafts, row.Set("versions", versions).Set("decisions", list))
		}
		resultRows, err := store.Rows(tx, "SELECT actor,request_id,task_id,result FROM results WHERE project_id=? ORDER BY rowid",
			projectID)
		for _, r := range resultRows {
			results = append(results, r)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return jsonval.NewDict("format", Format, "format_version", int64(FormatVersion), "exported_at", store.Now(),
		"schema", int64(store.SchemaVersion), "project", project, "drafts", drafts, "results", results), nil
}

// Import adds an exported project to this database. An existing project is never replaced.
//
// projectID (nil: the document's own) imports a copy under another id. Its drafts then get new ids, so the copy can
// sit next to the original in one database. name (nil: keep) renames the imported project. dryRun only checks the
// document.
func Import(ctx context.Context, document any, projectID, name any, dryRun bool) (jsonval.Dict, error) {
	project, drafts, results, err := checked(ctx, ojson.Clone(document))
	if err != nil {
		return nil, err
	}
	attached, err := files(ctx, document)
	if err != nil {
		return nil, err
	}
	source := jsonval.Str(project.Value("id"))
	target := source
	if projectID != nil {
		if target, err = store.ID(ctx, projectID); err != nil {
			return nil, err
		}
	}
	if name != nil {
		text, err := store.Text(ctx, name, "name", true)
		if err != nil {
			return nil, err
		}
		project.Set("name", jsonval.Strip(text))
	}
	if target != source {
		// Draft ids are global. History and questions refer to them, so every reference moves with the draft.
		renames := map[string]string{}
		for _, d := range drafts {
			renames[jsonval.Str(d.Value("id"))] = store.UUIDHex()
		}
		project = replace(project, renames).(jsonval.Dict)
		for i, d := range drafts {
			drafts[i] = replace(d, renames).(jsonval.Dict)
		}
		// Attachment ids are global too: a copy gets new ones, and the texts that link the files link the new ids.
		moved := map[string]string{}
		for i := range attached {
			id := attachments.NewID()
			moved[attached[i].id] = id
			attached[i].id = id
		}
		project = relink(project, moved).(jsonval.Dict)
		for i, d := range drafts {
			drafts[i] = relink(d, moved).(jsonval.Dict)
		}
		project.Set("id", target)
		for _, d := range drafts {
			for _, v := range d.Value("versions").([]any) {
				v.(jsonval.Dict).Value("body").(jsonval.Dict).Set("project_id", target)
			}
		}
	}
	var added []string
	err = store.Transaction(ctx, !dryRun, func(tx *store.Tx) error {
		row, err := store.Row(tx, "SELECT 1 AS found FROM projects WHERE id=?", target)
		if err != nil {
			return err
		}
		if row != nil {
			return apperr.Conflictf(i18n.T(ctx, "Project {project} already exists. Import a copy under another project ID "+
				"or delete the existing project first.", i18n.P{"project": target}))
		}
		var taken int64
		for _, d := range drafts {
			row, err := store.Row(tx, "SELECT 1 AS found FROM proposals WHERE id=?", d.Value("id"))
			if err != nil {
				return err
			}
			if row != nil {
				taken++
			}
		}
		if taken > 0 {
			return apperr.Conflictf(i18n.Nf(ctx, "{count} draft from this file already belongs to another project in this "+
				"database. Import a copy under another project ID.",
				"{count} drafts from this file already belong to another project in this "+
					"database. Import a copy under another project ID.", taken))
		}
		if taken, err := takenFiles(tx, attached); err != nil {
			return err
		} else if taken > 0 {
			return apperr.Conflictf(i18n.Nf(ctx, "{count} attachment from this file already belongs to another project in "+
				"this database. Import a copy under another project ID.",
				"{count} attachments from this file already belong to another project in this "+
					"database. Import a copy under another project ID.", taken))
		}
		if dryRun {
			return nil
		}
		if err := store.Save(tx, project); err != nil {
			return err
		}
		for _, d := range drafts {
			if _, err := tx.Exec("INSERT INTO proposals VALUES(?,?,?,?,?,?)", d.Value("id"), target, d.Value("version"),
				d.Value("status"), d.Value("feedback"), d.Value("updated")); err != nil {
				return err
			}
			for _, v := range d.Value("versions").([]any) {
				version := v.(jsonval.Dict)
				if _, err := tx.Exec("INSERT INTO versions VALUES(?,?,?)", d.Value("id"), version.Value("number"),
					store.JSON(version.Value("body"))); err != nil {
					return err
				}
			}
			for _, x := range d.Value("decisions").([]any) {
				decision := x.(jsonval.Dict)
				if _, err := tx.Exec("INSERT INTO decisions VALUES(?,?,?,?,?,?,?)", d.Value("id"), decision.Value("number"),
					decision.Value("action"), decision.Value("reviewer"), decision.Value("feedback"), decision.Value("at"),
					decision.Value("revision")); err != nil {
					return err
				}
			}
		}
		for _, r := range results {
			if _, err := tx.Exec("INSERT INTO results VALUES(?,?,?,?,?)", target, r.Value("actor"), r.Value("request_id"),
				r.Value("task_id"), r.Value("result")); err != nil {
				return err
			}
		}
		added, err = addFiles(ctx, tx, target, attached)
		return err
	})
	if err != nil {
		attachments.Discard(ctx, added)
		return nil, err
	}
	return Summary(project, drafts, results).Set("attachments", int64(len(attached))).Set("imported", !dryRun).
		Set("new_draft_ids", target != source), nil
}

// Summary are the counts that tell the owner what a document holds.
func Summary(project jsonval.Dict, drafts, results []jsonval.Dict) jsonval.Dict {
	var pending int64
	for _, d := range drafts {
		if d.Value("status") == "pending" {
			pending++
		}
	}
	count := func(field string) int64 { return int64(len(store.List(project, field))) }
	return jsonval.NewDict("project_id", project.Value("id"), "name", project.Value("name"), "revision", project.Value("revision"),
		"nodes", count("nodes"), "edges", count("edges"), "tasks", count("tasks"), "history", count("history"),
		"drafts", int64(len(drafts)), "pending", pending, "results", int64(len(results)))
}

func replace(value any, renames map[string]string) any {
	switch v := value.(type) {
	case string:
		if r, ok := renames[v]; ok {
			return r
		}
		return v
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = replace(x, renames)
		}
		return out
	case jsonval.Dict:
		out := ojson.NewObject()
		for _, k := range v.Keys() {
			out.Set(k, replace(v.Value(k), renames))
		}
		return out
	}
	return value
}

// --- checks: as strict as the app's own writes, so an import cannot leave a project the app cannot open ----------

// missing is Python's KeyError of a field the document lacks; broken its TypeError of a value of the wrong kind.
type missing string
type broken struct{}

func (m missing) Error() string { return "missing " + string(m) }
func (broken) Error() string    { return "broken" }

func field(d jsonval.Dict, key string) any {
	v, ok := d.Get(key)
	if !ok {
		panic(missing(key))
	}
	return v
}

// hashable is a value Python can look up in a set; a list or a dict raises TypeError.
func hashable(v any) any {
	switch v.(type) {
	case []any, jsonval.Dict:
		panic(broken{})
	}
	return v
}

func checked(ctx context.Context, value any) (project jsonval.Dict, drafts, results []jsonval.Dict, err error) {
	document, ok := value.(jsonval.Dict)
	if !ok || document == nil || document.Value("format") != Format {
		return nil, nil, nil, invalid(ctx, "This is not a Tenetmap project export.")
	}
	version, ok := document.Value("format_version").(int64)
	if !ok || version < 1 {
		return nil, nil, nil, invalid(ctx, "The export file gives no valid format version.")
	}
	if version > FormatVersion {
		return nil, nil, nil, invalid(ctx, "The file comes from a newer Tenetmap (format {version}; this version reads "+
			"format {supported}). Update Tenetmap.", i18n.P{"version": version, "supported": FormatVersion})
	}
	defer func() {
		r := recover()
		switch x := r.(type) {
		case nil:
		case missing:
			err = invalid(ctx, "The export file lacks the field {field}.", i18n.P{"field": jsonval.Repr(string(x))})
		case broken:
			err = invalid(ctx, "The export file has an invalid structure.")
		default:
			panic(r)
		}
	}()
	if project, err = checkProject(ctx, document.Value("project")); err != nil {
		return nil, nil, nil, err
	}
	list, err := objects(ctx, orDefault(document, "drafts", []any{}), "drafts")
	if err != nil {
		return nil, nil, nil, err
	}
	for _, item := range list {
		d, err := draft(ctx, item, jsonval.Str(project.Value("id")))
		if err != nil {
			return nil, nil, nil, err
		}
		drafts = append(drafts, d)
	}
	if list, err = objects(ctx, orDefault(document, "results", []any{}), "results"); err != nil {
		return nil, nil, nil, err
	}
	for _, item := range list {
		r, err := result(ctx, item)
		if err != nil {
			return nil, nil, nil, err
		}
		results = append(results, r)
	}
	seen := map[string]bool{}
	for _, d := range drafts {
		if seen[jsonval.Str(d.Value("id"))] {
			return nil, nil, nil, invalid(ctx, "The export file repeats draft IDs.")
		}
		seen[jsonval.Str(d.Value("id"))] = true
	}
	return project, drafts, results, nil
}

func orDefault(d jsonval.Dict, key string, def any) any {
	if v, ok := d.Get(key); ok {
		return v
	}
	return def
}

func objects(ctx context.Context, value any, label string) ([]jsonval.Dict, error) {
	list, ok := value.([]any)
	out := []jsonval.Dict{}
	for _, item := range list {
		d, isDict := item.(jsonval.Dict)
		if !isDict || d == nil {
			ok = false
			break
		}
		out = append(out, d)
	}
	if !ok {
		return nil, invalid(ctx, "The field “{field}” in the export file should be a list of objects.", i18n.P{"field": label})
	}
	return out, nil
}

func indexed(ctx context.Context, items any, label string) (*ojson.Object, error) {
	list, err := objects(ctx, items, label)
	if err != nil {
		return nil, err
	}
	table := ojson.NewObject()
	for _, item := range list {
		key, err := store.ID(ctx, field(item, "id"))
		if err != nil {
			return nil, err
		}
		if _, ok := table.Get(key); ok {
			return nil, invalid(ctx, "Item {id} appears twice in the export file.", i18n.P{"id": key})
		}
		table.Set(key, item)
	}
	return table, nil
}

func checkProject(ctx context.Context, value any) (jsonval.Dict, error) {
	project, ok := value.(jsonval.Dict)
	if !ok || project == nil {
		return nil, invalid(ctx, "The export file holds no project.")
	}
	if _, err := store.ID(ctx, field(project, "id")); err != nil {
		return nil, err
	}
	if _, err := store.Text(ctx, field(project, "name"), "name", true); err != nil {
		return nil, err
	}
	if _, err := store.Revision(ctx, field(project, "revision")); err != nil {
		return nil, err
	}
	for _, f := range []string{"tasks", "history"} {
		if _, ok := project.Get(f); !ok {
			project.Set(f, []any{}) // maps seeded before tasks or history existed
		}
	}
	var tables [3]*ojson.Object
	for i, f := range []string{"nodes", "edges", "tasks"} {
		table, err := indexed(ctx, field(project, f), f)
		if err != nil {
			return nil, err
		}
		tables[i] = table
	}
	if err := store.ValidateElements(ctx, tables[0], tables[1], tables[2]); err != nil {
		return nil, err
	}
	for _, k := range tables[2].Keys() {
		task := tables[2].Value(k).(jsonval.Dict)
		if _, err := store.Text(ctx, field(task, "label"), "label", true); err != nil {
			return nil, err
		}
		s := hashable(orDefault(task, "status", "todo"))
		if str, ok := s.(string); !ok || !store.TaskStates[str] {
			return nil, invalid(ctx, "Task {id} has an unknown status.", i18n.P{"id": task.Value("id")})
		}
	}
	if _, err := objects(ctx, project.Value("history"), "history"); err != nil {
		return nil, err
	}
	if _, err := objects(ctx, orDefault(project, "questions", []any{}), "questions"); err != nil {
		return nil, err
	}
	if err := checkPlanning(ctx, project); err != nil {
		return nil, err
	}
	if err := checkBoard(ctx, project); err != nil {
		return nil, err
	}
	return project, nil
}

// checkBoard checks the project options and counters on the board as the app writes them, so an import never shows
// an option the server does not apply: key matches store.ProjectKey, stale_hours is a whole number of hours from 1
// to store.MaxStaleHours, the other store.ProjectOptions are true or false, and each of store.BoardCounters is a whole number of at least 0. A document without a board, or without one
// of them, passes.
func checkBoard(ctx context.Context, project jsonval.Dict) error {
	value, ok := project.Get("board")
	if !ok {
		return nil
	}
	board, isObject := value.(jsonval.Dict)
	if !isObject || board == nil {
		return invalid(ctx, "The export file has an invalid structure.")
	}
	if key, ok := board.Get("key"); ok {
		if s, isText := key.(string); !isText || !store.ProjectKey.MatchString(s) {
			return invalid(ctx, "A project key has 1 to 7 capital letters or digits and starts with a letter.")
		}
	}
	for _, option := range store.ProjectOptions {
		if option == "key" {
			continue // a text, checked above
		}
		if option == "stale_hours" {
			if v, ok := board.Get(option); ok && !store.ValidStaleHours(v) {
				return invalid(ctx, "The option stale_hours is a whole number of hours from 1 to {max}.", i18n.P{"max": store.MaxStaleHours})
			}
			continue
		}
		if v, ok := board.Get(option); ok {
			if _, isBool := v.(bool); !isBool {
				return invalid(ctx, "The option {name} is true or false.", i18n.P{"name": option})
			}
		}
	}
	for _, counter := range store.BoardCounters {
		if v, ok := board.Get(counter); ok {
			if n, whole := jsonval.Int(v); !whole || n < 0 {
				return invalid(ctx, "The board counter {name} is a whole number of at least 0.", i18n.P{"name": counter})
			}
		}
	}
	return nil
}

// checkPlanning checks the shapes of the planning data: cycles, milestones, the about card, status updates and saved
// views. Each is optional, so a document from before they existed passes unchanged. A completed cycle's closed record
// is an object that tells at least when the cycle was completed (at), since the app reads any closed record as a
// completed cycle.
func checkPlanning(ctx context.Context, project jsonval.Dict) error {
	date := func(v any) bool {
		_, err := store.TaskDate(ctx, v, "date")
		return err == nil
	}
	text := func(v any) bool {
		s, ok := v.(string)
		return ok && jsonval.Strip(s) != ""
	}
	oneOf := func(v any, options []string) bool {
		s, ok := v.(string)
		return ok && slices.Contains(options, s)
	}
	lists := []struct {
		field string
		valid func(item jsonval.Dict) bool
	}{
		{"cycles", func(c jsonval.Dict) bool {
			_, numbered := c.Value("number").(int64)
			if closed, ok := c.Get("closed"); ok {
				if record, isObject := closed.(jsonval.Dict); !isObject || !text(record.Value("at")) {
					return false
				}
			}
			return numbered && date(c.Value("start")) && date(c.Value("end"))
		}},
		{"milestones", func(m jsonval.Dict) bool { return text(m.Value("name")) }},
		{"updates", func(u jsonval.Dict) bool {
			return oneOf(u.Value("health"), store.UpdateHealth) && text(u.Value("text"))
		}},
		{"views", func(v jsonval.Dict) bool { return text(v.Value("name")) && oneOf(v.Value("layout"), store.ViewLayouts) }},
	}
	for _, l := range lists {
		value, ok := project.Get(l.field)
		if !ok {
			continue
		}
		items, err := indexed(ctx, value, l.field)
		if err != nil {
			return err
		}
		for _, k := range items.Keys() {
			if !l.valid(items.Value(k).(jsonval.Dict)) {
				return invalid(ctx, "The export file has an invalid structure.")
			}
		}
	}
	if about, ok := project.Get("about"); ok {
		if _, isObject := about.(jsonval.Dict); !isObject {
			return invalid(ctx, "The export file has an invalid structure.")
		}
	}
	return nil
}

func draft(ctx context.Context, d jsonval.Dict, projectID string) (jsonval.Dict, error) {
	key, err := store.ID(ctx, field(d, "id"))
	if err != nil {
		return nil, err
	}
	version := field(d, "version")
	if _, err := store.Revision(ctx, version); err != nil {
		return nil, err
	}
	if s, ok := hashable(field(d, "status")).(string); !ok || !draftStates[s] {
		return nil, invalid(ctx, "Draft {id} has an unknown status.", i18n.P{"id": key})
	}
	for _, f := range []string{"feedback", "updated"} {
		if _, ok := field(d, f).(string); !ok {
			return nil, invalid(ctx, "Draft {id} has an invalid field “{field}”.", i18n.P{"id": key, "field": f})
		}
	}
	versions, err := objects(ctx, field(d, "versions"), "versions")
	if err != nil {
		return nil, err
	}
	var numbers []int64
	for _, v := range versions {
		body := field(v, "body")
		number := field(v, "number")
		n, err := store.Revision(ctx, number)
		if err != nil {
			return nil, err
		}
		b, ok := body.(jsonval.Dict)
		if !ok || b == nil || !jsonval.Equal(b.Value("id"), key) || !jsonval.Equal(b.Value("project_id"), projectID) ||
			!jsonval.Equal(b.Value("version"), number) {
			return nil, invalid(ctx, "Version {number} of draft {id} does not match the draft or the project.",
				i18n.P{"number": number, "id": key})
		}
		numbers = append(numbers, n)
	}
	complete := len(numbers) > 0
	if complete {
		lowest, highest, seen := numbers[0], numbers[0], map[int64]bool{}
		for _, n := range numbers {
			lowest, highest = min(lowest, n), max(highest, n)
			if seen[n] {
				complete = false
			}
			seen[n] = true
		}
		v, _ := jsonval.Int(version)
		complete = complete && lowest >= 1 && highest == v
	}
	if !complete {
		return nil, invalid(ctx, "Draft {id} lacks some of its versions.", i18n.P{"id": key})
	}
	decisionList, err := objects(ctx, field(d, "decisions"), "decisions")
	if err != nil {
		return nil, err
	}
	for _, decision := range decisionList {
		n, err := store.Revision(ctx, field(decision, "number"))
		if err != nil {
			return nil, err
		}
		known := false
		for _, x := range numbers {
			if x == n {
				known = true
			}
		}
		action, isString := hashable(field(decision, "action")).(string)
		if !known || !isString || !decisions[action] {
			return nil, invalid(ctx, "A decision on draft {id} does not match its versions.", i18n.P{"id": key})
		}
		if _, err := store.Text(ctx, field(decision, "reviewer"), "reviewer", true); err != nil {
			return nil, err
		}
		if _, err := store.Text(ctx, field(decision, "feedback"), "feedback", false); err != nil {
			return nil, err
		}
		_, atText := field(decision, "at").(string)
		revision := field(decision, "revision")
		if !atText || (revision != nil && !jsonval.IsInt(revision)) {
			return nil, invalid(ctx, "A decision on draft {id} has an invalid date or revision.", i18n.P{"id": key})
		}
	}
	return jsonval.NewDict("id", key, "version", version, "status", d.Value("status"), "feedback", d.Value("feedback"),
		"updated", d.Value("updated"), "versions", d.Value("versions"), "decisions", d.Value("decisions")), nil
}

func result(ctx context.Context, r jsonval.Dict) (jsonval.Dict, error) {
	if _, err := store.ID(ctx, field(r, "request_id")); err != nil {
		return nil, err
	}
	if _, err := store.ID(ctx, field(r, "task_id")); err != nil {
		return nil, err
	}
	for _, k := range []string{"actor", "result"} {
		if s, ok := field(r, k).(string); !ok || s == "" {
			return nil, invalid(ctx, "A task result in the export file has empty fields.")
		}
	}
	return jsonval.NewDict("actor", r.Value("actor"), "request_id", r.Value("request_id"), "task_id", r.Value("task_id"),
		"result", r.Value("result")), nil
}

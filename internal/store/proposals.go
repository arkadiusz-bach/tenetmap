package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// UUIDHex is uuid.uuid4().hex: 32 random hex digits.
func UUIDHex() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return hex.EncodeToString(b[:])
}

// sqlArg turns a JSON value into a value the database driver accepts, as Python's sqlite3 would bind it.
func sqlArg(v any) any {
	switch t := v.(type) {
	case nil, string, int64, float64:
		return t
	case int:
		return int64(t)
	case bool:
		if t {
			return int64(1)
		}
		return int64(0)
	}
	return jsonval.Str(v)
}

func proposalTx(tx *Tx, key any, version any) (jsonval.Dict, error) {
	ctx := tx.Ctx
	id, err := ID(ctx, key)
	if err != nil {
		return nil, err
	}
	row, err := Row(tx, "SELECT * FROM proposals WHERE id=?", id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, notFound(ctx, "Proposal {id} not found.", i18n.P{"id": id})
	}
	number := version
	if version == nil {
		number = row.Value("version")
	}
	payload, err := Row(tx, "SELECT body FROM versions WHERE proposal_id=? AND number=?", id, sqlArg(number))
	if err != nil {
		return nil, err
	}
	if payload == nil {
		return nil, notFound(ctx, "Version {number} not found.", i18n.P{"number": number})
	}
	data, err := LoadDict(Str(payload, "body"))
	if err != nil {
		return nil, err
	}
	if !Has(data, "rule_changes") {
		// Versions stored before rule tracking: judge each changed element on its own.
		data.Set("rule_changes", ruleImpactFromChanges(getOr(data, "changes", []any{})))
	}
	decision, err := Row(tx, `SELECT action,reviewer,feedback,at,revision FROM decisions
           WHERE proposal_id=? AND number=? ORDER BY rowid DESC LIMIT 1`, id, sqlArg(number))
	if err != nil {
		return nil, err
	}
	if decision != nil {
		data.Set("review", decision)
		data.Set("feedback", decision.Value("feedback"))
	}
	if jsonval.Equal(number, row.Value("version")) {
		data.Set("status", row.Value("status"))
		data.Set("feedback", row.Value("feedback"))
		data.Set("updated_at", row.Value("updated"))
	} else {
		data.Set("status", "superseded")
		data.Set("updated_at", data.Value("created_at"))
	}
	return data, nil
}

// movementReviewBase recovers the diagram an older move proposal was drawn on, including its unchanged parents.
func movementReviewBase(tx *Tx, item jsonval.Dict) (jsonval.Dict, error) {
	moved := false
	for _, change := range Dicts(List(item, "changes")) {
		before, _ := change.Value("before").(jsonval.Dict)
		after, _ := change.Value("after").(jsonval.Dict)
		if change.Value("kind") == "node" && jsonval.Truthy(before) && jsonval.Truthy(after) {
			for _, key := range []string{"x", "y", "parent"} {
				if !jsonval.Equal(before.Value(key), after.Value(key)) {
					moved = true
				}
			}
			if moved {
				break
			}
		}
	}
	if !moved {
		return nil, nil
	}
	project, err := base(tx, item.Value("project_id"), item.Value("project_name"))
	if err != nil {
		return nil, err
	}
	revision := jsonval.IntOr(project.Value("revision"), 0)
	target := item.Value("base_revision")
	status := item.Value("status")
	if jsonval.Equal(revision, target) && (status == "pending" || status == "changes_requested") {
		return nil, nil
	}
	targetNumber, _ := jsonval.Number(target)
	tables := map[string]*ojson.Object{}
	for _, k := range Kinds {
		tables[k.Field] = Index(List(project, k.Field))
	}
	history := Dicts(List(project, "history"))
	for i := len(history) - 1; i >= 0; i-- {
		event := history[i]
		if float64(revision) <= targetNumber {
			break
		}
		if event.Value("event") != "approved" {
			continue
		}
		if !jsonval.Equal(event.Value("revision"), revision) || !Has(event, "changes") {
			return nil, nil
		}
		changes := Dicts(List(event, "changes"))
		for j := len(changes) - 1; j >= 0; j-- {
			change := changes[j]
			table := tables[fieldOf(Str(change, "kind"))]
			if change.Value("before") == nil {
				table.Delete(Str(change, "id"))
			} else {
				table.Set(Str(change, "id"), change.Value("before"))
			}
		}
		revision--
	}
	if !jsonval.Equal(revision, target) {
		return nil, nil
	}
	result := blank(Str(project, "id"), Str(project, "name"))
	result.Set("name", project.Value("name"))
	result.Set("revision", target)
	for _, k := range Kinds {
		result.Set(k.Field, Values(tables[k.Field]))
	}
	return result, nil
}

// Proposal reads a draft, the current version or the given one. includeDiagram adds the map an older move
// proposal was drawn on.
func Proposal(ctx context.Context, id any, version any, includeDiagram bool) (jsonval.Dict, error) {
	var item jsonval.Dict
	err := Transaction(ctx, false, func(tx *Tx) error {
		var err error
		if item, err = proposalTx(tx, id, version); err != nil {
			return err
		}
		if includeDiagram {
			b, err := movementReviewBase(tx, item)
			if err != nil {
				return err
			}
			if b != nil {
				item.Set("diagram_base", b)
			}
		}
		return nil
	})
	return item, err
}

// Proposals lists drafts, newest first; projectID nil lists every project's.
func Proposals(ctx context.Context, projectID any) ([]any, error) {
	out := []any{}
	err := Transaction(ctx, false, func(tx *Tx) error {
		query := "SELECT id FROM proposals"
		var args []any
		if projectID != nil {
			key, err := ID(ctx, projectID)
			if err != nil {
				return err
			}
			query += " WHERE project_id=?"
			args = append(args, key)
		}
		rows, err := Rows(tx, query+" ORDER BY updated DESC,rowid DESC", args...)
		if err != nil {
			return err
		}
		for _, row := range rows {
			item, err := proposalTx(tx, row.Value("id"), nil)
			if err != nil {
				return err
			}
			out = append(out, item)
		}
		return nil
	})
	return out, err
}

func checkVersion(ctx context.Context, old jsonval.Dict, version any) error {
	if _, err := Revision(ctx, version); err != nil {
		return err
	}
	if !jsonval.Equal(version, old.Value("version")) {
		return conflict(ctx, "A newer version of the draft exists. Open the current comparison.")
	}
	if s, _ := old.Value("status").(string); FinalStates[s] {
		return conflict(ctx, "This proposal is already decided.")
	}
	return nil
}

// base is the project a draft applies to, or a blank one for a draft that creates the project.
func base(tx *Tx, key, name any) (jsonval.Dict, error) {
	id, err := ID(tx.Ctx, key)
	if err != nil {
		return nil, err
	}
	project, err := Project(tx, id)
	if err == nil || !apperr.Is(err, apperr.NotFound) {
		return project, err
	}
	if !jsonval.Truthy(name) {
		return nil, err
	}
	text, terr := Text(tx.Ctx, name, "project_name", true)
	if terr != nil {
		return nil, terr
	}
	return blank(id, text), nil
}

// @logic fn storeVersion partial
func storeVersion(tx *Tx, item jsonval.Dict) (jsonval.Dict, error) {
	// @logic act "INSERT versions" s=7
	if _, err := tx.Exec("INSERT INTO versions VALUES(?,?,?)", item.Value("id"), sqlArg(item.Value("version")), JSON(item)); err != nil {
		return nil, err
	}
	// @logic act "INSERT proposals … pending" s=8
	if _, err := tx.Exec(`INSERT INTO proposals VALUES(?,?,?,?,?,?)
           ON CONFLICT(id) DO UPDATE SET version=excluded.version,status=excluded.status,
               feedback=excluded.feedback,updated=excluded.updated`,
		item.Value("id"), item.Value("project_id"), sqlArg(item.Value("version")), "pending", "", item.Value("created_at")); err != nil {
		return nil, err
	}
	return proposalTx(tx, item.Value("id"), nil)
}

// ProposeArgs are the optional arguments of Propose.
type ProposeArgs struct {
	ProposalID      any // nil: a new draft
	ExpectedVersion any
	ProjectName     any
	// UI marks a draft from the map editor in the local browser. Its author is the owner's name at that time,
	// so after a rename the owner still continues it.
	UI bool
	// Build writes the operations of the draft from the map as it is inside the transaction, and returns fields to
	// keep with the version beside them. With it the draft stands on the current revision whatever baseRevision
	// says: the builder itself refuses what the map moved under (ProposeUnitChange).
	Build func(data jsonval.Dict) (operations []any, fields jsonval.Dict, err error)
	// Fields are kept with the version beside the operations, as those Build returns (e.g. task_id, logic_source).
	Fields jsonval.Dict
	// Refresh revises a draft whoever wrote it: the logic of the same code read again (logic_generate, and the
	// server after a push), which belongs to its branch rather than to the one who generated it first.
	Refresh bool
	// TaskID is the task the draft belongs to, an open one; a new version keeps the task of the one before.
	TaskID any
	// Title is the draft's short title for the inbox and the head of its page (TEN-125): one line of at most
	// TitleMax characters, optional. A new version without one keeps the title of the one before.
	Title any
	// NeedTask refuses a draft of an existing project without a task: every draft an agent or a person files belongs
	// to an open task and is decided in it (assumption z-plan-z-zadania). The callers that file them set it (MCP,
	// the API of the app); the server's own drafts approved at once need none.
	NeedTask bool
}

// TitleMax is the most characters a draft's title may have.
const TitleMax = 100

// draftTitle checks the title of a draft: nil or "" for none, else one line of at most TitleMax characters, its
// spaces at the ends trimmed.
func draftTitle(ctx context.Context, value any) (string, error) {
	if value == nil {
		return "", nil
	}
	s, ok := value.(string)
	s = strings.TrimSpace(s)
	if !ok || strings.ContainsAny(s, "\r\n") || jsonval.Len(s) > TitleMax {
		return "", invalid(ctx, "The title of a draft is one line of at most {limit} characters.", i18n.P{"limit": TitleMax})
	}
	return s, nil
}

// Propose stores a draft for review.
// @logic fn Propose partial
func Propose(ctx context.Context, projectID, baseRevision, operations, author, reason any, opts ProposeArgs) (jsonval.Dict, error) {
	// @logic act "Rewizja bazowa" only=szkic
	baseNumber, err := Revision(ctx, baseRevision)
	if err != nil {
		return nil, err
	}
	if _, err := Text(ctx, author, "author", true); err != nil {
		return nil, err
	}
	if _, err := Text(ctx, reason, "reason", true); err != nil {
		return nil, err
	}
	title, err := draftTitle(ctx, opts.Title)
	if err != nil {
		return nil, err
	}
	var result jsonval.Dict
	// @logic tx "transakcja zapisu (BEGIN IMMEDIATE)"
	err = Transaction(ctx, true, func(tx *Tx) error {
		number := int64(1)
		projectName := opts.ProjectName
		var previous jsonval.Dict
		if opts.ProposalID != nil {
			old, err := proposalTx(tx, opts.ProposalID, nil)
			previous = old
			if err != nil {
				return err
			}
			if err := checkVersion(ctx, old, opts.ExpectedVersion); err != nil {
				return err
			}
			own := jsonval.Equal(old.Value("author"), author) || (opts.UI && fromUI(old)) || opts.Refresh
			if !own || !jsonval.Equal(old.Value("project_id"), projectID) {
				return forbidden(ctx, "Only its author can revise a draft, in the same project.")
			}
			projectName = old.Value("project_name")
			number = jsonval.IntOr(old.Value("version"), 0) + 1
		}
		// @logic act "Wczytaj projekt" s=5 only=szkic
		data, err := base(tx, projectID, projectName)
		if err != nil {
			return err
		}
		var fields jsonval.Dict
		if opts.Build != nil {
			built, more, err := opts.Build(data)
			if err != nil {
				return err
			}
			operations, fields, baseRevision = built, more, data.Value("revision")
		} else if !jsonval.Equal(data.Value("revision"), baseNumber) { // @logic if "projekt nowszy niż base_revision?" v="Mapa nowsza" only=szkic
			// @logic end err "conflict: projekt jest już na nowszej rewizji" s=25,26
			return conflict(ctx, "The project is already at revision {revision}. Read the current project and compare the changes.",
				i18n.P{"revision": data.Value("revision")})
		}
		task, err := draftTask(ctx, data, jsonval.IntOr(data.Value("revision"), 0), opts, previous)
		if err != nil {
			return err
		}
		// @logic call "Operacje na kopii: różnica i zmiany założeń" -> applyWithImpact s=6 only=szkic
		changes, ruleChanges, err := applyWithImpact(ctx, data, operations)
		if err != nil {
			return err
		}
		id := opts.ProposalID
		if !jsonval.Truthy(id) {
			id = UUIDHex() // @logic act "Nowy id szkicu" only=szkic
		}
		item := jsonval.NewDict("id", id, "project_id", projectID, "project_name", data.Value("name"),
			"base_revision", baseRevision, "version", number, "author", author, "reason", reason,
			"operations", operations, "changes", changes, "rule_changes", ruleChanges, "feedback", "",
			"created_at", Now())
		if opts.UI {
			item.Set("source", "ui")
		}
		if title == "" && previous != nil {
			title = Str(previous, "title")
		}
		if title != "" {
			item.Set("title", title)
		}
		for _, more := range []jsonval.Dict{opts.Fields, fields} {
			if more != nil {
				for _, k := range more.Keys() {
					item.Set(k, more.Value(k))
				}
			}
		}
		if task != nil {
			item.Set("task_id", task)
		}
		// @logic act "INSERT versions, proposals" s=18 only=model
		// @logic call "Zapisz wersję" -> storeVersion only=szkic
		result, err = storeVersion(tx, item)
		return err
	})
	return result, err
}

// TaskLogic is whether a draft is a task's logic generated from a branch (logic_generate with task_id), which is
// approved for the merge and decided in the task's window: the plan takes logic only from main's code.
func TaskLogic(item jsonval.Dict) bool {
	return item.Value("logic_source") != nil && jsonval.Truthy(item.Value("task_id"))
}

// draftTask is the task a draft belongs to: the one given (TaskID, or task_id among the fields), else the task of
// the version before. With NeedTask a draft of an existing project without one is refused.
func draftTask(ctx context.Context, data jsonval.Dict, base int64, opts ProposeArgs, previous jsonval.Dict) (any, error) {
	given := opts.TaskID
	if !jsonval.Truthy(given) && opts.Fields != nil {
		given = opts.Fields.Value("task_id")
	}
	if !jsonval.Truthy(given) && previous != nil {
		given = previous.Value("task_id")
	}
	if !jsonval.Truthy(given) {
		if !opts.NeedTask || base == 0 {
			return nil, nil
		}
		return nil, invalid(ctx, "Give task_id: every draft of the plan, the model or the assumptions belongs to an "+
			"open task and is decided in it.")
	}
	task, err := Task(ctx, data, given)
	if err != nil {
		return nil, err
	}
	if jsonval.Truthy(task.Value("deleted_at")) || TaskClosed(task.Value("status")) {
		return nil, invalid(ctx, "Task {id} is closed: a draft belongs to an open task.", i18n.P{"id": task.Value("id")})
	}
	return task.Value("id"), nil
}

// fromUI tells a draft from the local map editor, including drafts saved before drafts recorded a source.
func fromUI(item jsonval.Dict) bool {
	author := item.Value("author")
	return item.Value("source") == "ui" || author == LocalReviewer || author == FormerLocalReviewer
}

func applyWithImpact(ctx context.Context, data jsonval.Dict, operations any) ([]any, []any, error) {
	beforeNodes, beforeEdges := Copy(List(data, "nodes")).([]any), Copy(List(data, "edges")).([]any)
	changes, err := Apply(ctx, data, operations)
	if err != nil {
		return nil, nil, err
	}
	return changes, ruleImpact(beforeNodes, beforeEdges, List(data, "nodes"), List(data, "edges"), changes), nil
}

// History appends an event to the project history.
func History(data jsonval.Dict, event string, actor any, fields ...any) {
	entry := jsonval.NewDict("event", event, "actor", actor, "time", Now(), "revision", data.Value("revision"))
	for i := 0; i+1 < len(fields); i += 2 {
		entry.Set(fields[i].(string), fields[i+1])
	}
	data.Set("history", append(List(data, "history"), entry))
}

// Decide records a reviewer's decision: approve, reject, request_changes, or rebase onto the current map.
//
// confirmRules: the reviewer explicitly accepted that this version changes binding assumptions. The browser API
// passes the reviewer's checkbox; approving such a version without it is refused.
func Decide(ctx context.Context, id, version, action, reviewer, feedback any, confirmRules bool) (jsonval.Dict, error) {
	return decideAs(ctx, id, version, action, reviewer, feedback, confirmRules, false)
}

// RefreshHeld writes a waiting draft again on the System as it is now, like rebase, for the watcher of main's code: a
// draft that meets a newer change is held as it is and the conflict is returned, instead of going back to its author,
// so its task hears of it and its plan is written again from the task's branch (TEN-103).
func RefreshHeld(ctx context.Context, id, version, actor any) (jsonval.Dict, error) {
	return decideAs(ctx, id, version, "rebase", actor, "", false, true)
}

// @logic fn Decide partial
func decideAs(ctx context.Context, id, version, action, reviewer, feedback any, confirmRules, hold bool) (jsonval.Dict, error) {
	if _, err := Text(ctx, reviewer, "reviewer", true); err != nil {
		return nil, err
	}
	if _, err := Text(ctx, feedback, "feedback", false); err != nil {
		return nil, err
	}
	if action == "approve" {
		if err := heldByConflict(ctx, id); err != nil {
			return nil, err
		}
	}
	var result jsonval.Dict
	// @logic tx "transakcja zapisu"
	err := Transaction(ctx, true, func(tx *Tx) error {
		// @logic act "Wczytaj szkic i sprawdź wersję" s=17
		item, err := proposalTx(tx, id, nil)
		if err != nil {
			return err
		}
		if err := checkVersion(ctx, item, version); err != nil {
			return err
		}
		key := Str(item, "id")
		number, _ := jsonval.Int(version)
		if action == "rebase" {
			// Never reinterpret a new project proposal against another project with the same ID.
			data, err := base(tx, item.Value("project_id"), item.Value("project_name"))
			if err != nil {
				return err
			}
			if jsonval.Equal(item.Value("base_revision"), int64(0)) && !jsonval.Equal(data.Value("revision"), int64(0)) {
				return conflict(ctx, "The ID of the new project is already taken. Create the draft with another ID.")
			}
			if item.Value("status") != "pending" {
				return conflict(ctx, "The author has to send a revised draft first.")
			}
			// A draft of single elements of the System is written again from its element operations on the model as
			// it is now, so it keeps what others changed in the same elements' neighbours; an element that changed
			// under it since its base is refused, and its author sends a new version.
			if unitOps, has := item.Get("unit_operations"); has && unitOps != nil {
				ops, _, _, err := unitChangeOperations(ctx, data, unitOps, jsonval.IntOr(item.Value("base_revision"), 0))
				if apperr.Is(err, apperr.Conflict) && !hold {
					// a change meets a newer one: the draft goes back to its author (z-jeden-szkic, TEN-139)
					result, err = sendBack(ctx, tx, item, number, reviewer, feedback, err.Error())
					return err
				}
				if err != nil {
					return err
				}
				item.Set("operations", ops)
			} else if !jsonval.Equal(item.Value("base_revision"), data.Value("revision")) {
				// a draft of the whole model: an element changed since its base is never overwritten by the refresh
				// (TEN-103), and no change of the draft is left out in silence either: with any conflict the draft goes
				// back to its author, who sends a new version on the current System (z-jeden-szkic, TEN-139)
				ops, conflicts := withoutNewer(data, anyList(item.Value("operations")), jsonval.IntOr(item.Value("base_revision"), 0))
				if len(conflicts) > 0 {
					why := t(ctx, "Changes of this draft meet newer changes of the System: {elements}. Send a new "+
						"version on the current System.", i18n.P{"elements": conflictNames(conflicts)})
					if hold {
						return apperr.Conflictf(why)
					}
					result, err = sendBack(ctx, tx, item, number, reviewer, feedback, why)
					return err
				}
				item.Set("operations", ops)
			}
			changes, ruleChanges, err := applyWithImpact(ctx, data, item.Value("operations"))
			if err != nil {
				return err
			}
			item.Set("base_revision", data.Value("revision"))
			item.Set("changes", changes)
			item.Set("rule_changes", ruleChanges)
			item.Set("version", number+1)
			item.Set("created_at", Now())
			for _, k := range []string{"review", "status", "updated_at"} {
				item.Delete(k)
			}
			result, err = storeVersion(tx, item)
			return err
		}
		states := map[any]string{"approve": "approved", "reject": "rejected", "request_changes": "changes_requested"}
		state, ok := "", false
		if s, isString := action.(string); isString {
			state, ok = states[s]
		}
		if !ok {
			return invalid(ctx, "Unknown decision.")
		}
		var revision any
		// @logic if "action = approve?" then=approve else=request_changes ev="Poprawki"
		if action == "approve" {
			if item.Value("status") != "pending" {
				return conflict(ctx, "This version waits for changes from its author.")
			}
			ruleChanges := List(item, "rule_changes")
			// @logic if "zmienia założenia bez confirm_rules?" v="Bez potwierdzenia założeń"
			if len(ruleChanges) > 0 && !confirmRules {
				// @logic end err "invalid: potwierdź zmianę założeń" s=27,28
				return invalid(ctx, "This version changes assumptions ({count}). Confirm the change of the assumptions "+
					"before you approve it.", i18n.P{"count": len(ruleChanges)})
			}
			// A task's logic from its branch is approved for the merge: the plan takes it from main's code after the
			// merge, so approving it changes nothing now (assumption z-plan-z-zadania).
			if !TaskLogic(item) {
				// @logic act "Wczytaj projekt"
				data, err := base(tx, item.Value("project_id"), item.Value("project_name"))
				if err != nil {
					return err
				}
				// @logic if "projekt zmienił się od base_revision?" v="Mapa zmieniona"
				if !jsonval.Equal(data.Value("revision"), item.Value("base_revision")) {
					// @logic end err "conflict: projekt się zmienił, odśwież porównanie" s=29,30
					return conflict(ctx, "The System has changed since the draft. Refresh the comparison before you approve.")
				}
				// @logic act "Zastosuj operacje" s=18
				changes, err := Apply(ctx, data, item.Value("operations"))
				if err != nil {
					return err
				}
				if !jsonval.Equal(changes, item.Value("changes")) {
					return conflict(ctx, "Related data has changed. Refresh the comparison before you approve.")
				}
				next := jsonval.IntOr(data.Value("revision"), 0) + 1
				data.Set("revision", next) // @logic act "Rewizja + 1"
				revision = next
				summary := make([]any, 0, len(ruleChanges))
				for _, c := range Dicts(ruleChanges) {
					summary = append(summary, jsonval.NewDict("id", c.Value("id"), "label", c.Value("label"),
						"scope", c.Value("scope"), "action", c.Value("action")))
				}
				// @logic act "Historia: approved"
				History(data, "approved", reviewer, "proposal_id", key, "version", version, "author", item.Value("author"),
					"reviewer", reviewer, "reason", item.Value("reason"), "changes", changes, "rule_changes", summary)
				// @logic act "Zapisz projekt" s=19
				if err := Save(tx, data); err != nil {
					return err
				}
			}
		}
		at := Now()
		// @logic act "INSERT decisions" s=20
		if _, err := tx.Exec("INSERT INTO decisions VALUES(?,?,?,?,?,?,?)", key, number, action, reviewer, feedback, at,
			revision); err != nil {
			return err
		}
		// @logic act "UPDATE proposals SET status" s=21,33
		if _, err := tx.Exec("UPDATE proposals SET status=?,feedback=?,updated=? WHERE id=?", state, feedback, at, key); err != nil {
			return err
		}
		result, err = proposalTx(tx, key, nil)
		return err
	})
	return result, err
}

// elementAssumptions are the assumptions written on an element and the last revision that changed them.
func elementAssumptions(data jsonval.Dict, key string, item jsonval.Dict) jsonval.Dict {
	var version any = int64(1)
	rules := getOr(item, "assumptions", []any{})
	for _, event := range Dicts(List(data, "history")) {
		for _, change := range Dicts(anyList(getOr(event, "changes", []any{}))) {
			if change.Value("id") == key && assumptionsChanged(change) {
				version = event.Value("revision")
			}
		}
	}
	return jsonval.NewDict("revision", version, "values", rules)
}

// ElementContext is an element of the map with its neighbourhood: its groups, the elements it connects to, its
// assumptions and the tasks pinned to it.
func ElementContext(ctx context.Context, projectID string, elementID any) (jsonval.Dict, error) {
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	nodes, edges := Index(List(data, "nodes")), Index(List(data, "edges"))
	given, _ := elementID.(string)
	if _, err := ID(ctx, elementID); err != nil {
		return nil, err
	}
	find := inTables(nodes, edges)
	key := anchorTarget(find, given) // an element of the System also by its anchor unit:<address>
	kind := "edge"
	if Has(nodes, key) {
		kind = "node"
	}
	table := edges
	if kind == "node" {
		table = nodes
	}
	item := Item(table, key)
	if key == "" || item == nil {
		return nil, notFound(ctx, "Element {id} not found.", i18n.P{"id": given})
	}
	var connected, neighbors []any
	var groupNodes []jsonval.Dict
	if kind == "edge" {
		connected = []any{item}
		source, target := Item(nodes, Str(item, "source")), Item(nodes, Str(item, "target"))
		neighbors = []any{source, target}
		groupNodes = []jsonval.Dict{source, target}
	} else {
		connected = []any{}
		var adjacent []string
		for _, k := range edges.Keys() {
			edge := Item(edges, k)
			if edge.Value("source") == key || edge.Value("target") == key {
				connected = append(connected, edge)
				for _, end := range []string{"source", "target"} {
					if n := Str(edge, end); n != key {
						adjacent = append(adjacent, n)
					}
				}
			}
		}
		neighbors = []any{}
		for _, n := range unique(adjacent) {
			neighbors = append(neighbors, Item(nodes, n))
		}
		groupNodes = []jsonval.Dict{item}
	}
	paths := ojson.NewObject()
	for _, node := range groupNodes {
		paths.Set(Str(node, "id"), jsonval.Strings(ancestors(nodes, Str(node, "id"))))
	}
	tasks := []any{}
	for _, task := range Dicts(List(data, "tasks")) {
		for _, anchor := range StrList(getOr(task, "anchors", []any{})) {
			if anchorTarget(find, anchor) == key {
				tasks = append(tasks, task)
				break
			}
		}
	}
	return jsonval.NewDict("project_id", projectID, "revision", data.Value("revision"), "kind", kind, "element", item,
		"group_paths", paths, "neighbors", neighbors, "edges", connected,
		"assumptions", elementAssumptions(data, key, item), "project_assumptions", data.Value("project_assumptions"),
		"tasks", tasks), nil
}

// ancestors are the groups that hold a node, outermost first.
func ancestors(nodes *ojson.Object, key string) []string {
	var path []string
	parent := Get(Item(nodes, key), "parent")
	for jsonval.Truthy(parent) {
		p := jsonval.Str(parent)
		path = append(path, p)
		parent = Get(Item(nodes, p), "parent")
	}
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	return path
}

// WaitingTaskDrafts are the drafts of a task that still wait for a decision (pending or with changes asked), read in
// the transaction that is about to close the task: a task with a change of its diagrams waiting is not closed nor its
// result accepted until that change is approved or rejected (TEN-72).
func WaitingTaskDrafts(tx *Tx, projectID string, taskID any) ([]jsonval.Dict, error) {
	rows, err := Rows(tx, "SELECT id FROM proposals WHERE project_id=? AND status IN ('pending','changes_requested')", projectID)
	if err != nil {
		return nil, err
	}
	var out []jsonval.Dict
	for _, row := range rows {
		item, err := proposalTx(tx, row.Value("id"), nil)
		if err != nil {
			return nil, err
		}
		if jsonval.Truthy(taskID) && jsonval.Equal(item.Value("task_id"), taskID) && item.Value("from_question") == nil {
			out = append(out, item)
		}
	}
	return out, nil
}

// heldByConflict refuses to approve a task's draft while the task's plan conflicts with main: a plan whose step main
// changed since it was made, or the code of a task whose approved plan is held so (TEN-103). The task builds its plan
// again on main first.
func heldByConflict(ctx context.Context, id any) error {
	item, err := Proposal(ctx, id, nil, false)
	if err != nil || !(TaskPlan(item) || TaskLogic(item)) {
		return nil // an unknown draft is refused by the decision itself
	}
	projectID := Str(item, "project_id")
	data, err := MapData(ctx, projectID)
	if err != nil {
		return err
	}
	all, err := Proposals(ctx, projectID)
	if err != nil {
		return err
	}
	main, err := MainLogic(ctx, projectID)
	if err != nil {
		return err
	}
	var held []TaskConflict
	for _, c := range MainConflicts(ctx, data, all, main, item.Value("task_id")) {
		if (TaskLogic(item) && c.Main) || c.Proposal == Str(item, "id") {
			held = append(held, c)
		}
	}
	if len(held) == 0 {
		return nil
	}
	for _, c := range held {
		if c.Other != "" {
			return conflict(ctx, "Conflict with {other}: {steps}. The approved plan of {other} changed the same steps since "+
				"this draft was written. The task builds its plan again on the System now and sends it as a new draft; "+
				"then it can be approved.", i18n.P{"steps": ConflictSteps([]TaskConflict{c}), "other": c.Other})
		}
	}
	return conflict(ctx, "Conflict with main: {steps}. Main changed the same steps since the plan of task {task} was "+
		"made. The task builds its plan again on the logic of main and sends it as a new draft; then it can be approved.",
		i18n.P{"steps": ConflictSteps(held), "task": item.Value("task_id")})
}

// sendBack returns a draft whose refresh meets a newer change to its author: no new version, the status
// changes_requested and the conflict as the feedback, after the reviewer's own words (z-jeden-szkic, TEN-139).
func sendBack(ctx context.Context, tx *Tx, item jsonval.Dict, number int64, reviewer, feedback any, why string) (jsonval.Dict, error) {
	text := why
	if own, _ := feedback.(string); strings.TrimSpace(own) != "" {
		text = strings.TrimSpace(own) + "\n\n" + why
	}
	key, at := Str(item, "id"), Now()
	if _, err := tx.Exec("INSERT INTO decisions VALUES(?,?,?,?,?,?,?)", key, number, "request_changes", reviewer, text, at,
		nil); err != nil {
		return nil, err
	}
	if _, err := tx.Exec("UPDATE proposals SET status=?,feedback=?,updated=? WHERE id=?", "changes_requested", text, at,
		key); err != nil {
		return nil, err
	}
	return proposalTx(tx, key, nil)
}

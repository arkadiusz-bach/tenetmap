// Package inbox lists what waits for someone. Waiting is the owner's inbox across all projects (inbox.py): drafts
// of the map to decide, new tasks in triage, results to accept, proposed changes of tasks and questions from agents,
// so the owner does not have to look through the proposals and the task board of every project. Agent is what waits for one agent
// connection (agent_inbox.py), so it notices it by itself: the session hooks and the MCP tool get_inbox show it.
//
// Agents always come to the server (MCP, hooks); the server never connects to them or starts them. Nothing waits in
// memory: the state of the work lives on the task (log, result, code, review feedback), so any new session picks it
// up.
package inbox

import (
	"context"
	"sort"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

// Limit is the number of items in the owner's list; the counts cover everything.
const Limit = 200

func taskLabel(task jsonval.Dict) any {
	if label := task.Value("label"); jsonval.Truthy(label) {
		return label
	}
	return task.Value("id")
}

func or(v, def any) any {
	if jsonval.Truthy(v) {
		return v
	}
	return def
}

// project is a project as the inbox reads it: its row in the project list (id, name and revision) and its document.
type project struct {
	id        string
	row       jsonval.Dict
	data      jsonval.Dict
	conflicts jsonval.Dict // task id -> {scenarios, conflicts}: what the open tasks change and where they meet (TEN-103)
}

// withConflicts reads, after the transaction, where the open tasks of each project conflict (store.ProjectConflicts).
// A project whose conflicts cannot be read shows none.
func withConflicts(ctx context.Context, projects []project) {
	for i := range projects {
		if out, err := store.ProjectConflicts(ctx, projects[i].id); err == nil {
			projects[i].conflicts, _ = out.Value("tasks").(jsonval.Dict)
		}
	}
}

// workspace reads every project, in the order of the project list, and the drafts that wait for a decision.
func workspace(tx *store.Tx) (projects []project, drafts []jsonval.Dict, err error) {
	rows, err := store.Rows(tx, "SELECT id,name,revision,body FROM projects ORDER BY rowid")
	if err != nil {
		return nil, nil, err
	}
	for _, row := range rows {
		data, err := store.LoadDict(store.Str(row, "body"))
		if err != nil {
			return nil, nil, err
		}
		projects = append(projects, project{id: store.Str(row, "id"),
			row: jsonval.NewDict("id", row.Value("id"), "name", row.Value("name"), "revision", row.Value("revision")), data: data})
	}
	drafts, err = store.Rows(tx, `
            SELECT p.id,p.project_id,p.updated,json_extract(v.body,'$.reason') AS reason,
                   json_extract(v.body,'$.author') AS author,json_extract(v.body,'$.task_id') AS task_id,
                   json_type(v.body,'$.logic_source') IS NOT NULL AS logic,
                   json_type(v.body,'$.logic_ref') IS NOT NULL AS logic_ref,
                   coalesce(json_array_length(v.body,'$.changes'),0) AS changes,
                   coalesce(json_array_length(v.body,'$.rule_changes'),0) AS rules,v.number AS version,
                   json_extract(v.body,'$.from_question') AS from_question,
                   json_extract(v.body,'$.title') AS title,json_extract(v.body,'$.base_revision') AS base_revision,
                   (SELECT json_group_array(coalesce(json_extract(value,'$.label'),json_extract(value,'$.id')))
                      FROM (SELECT value FROM json_each(v.body,'$.rule_changes') LIMIT 4)) AS rule_labels,
                   (SELECT json_group_array(coalesce(json_extract(value,'$.label'),json_extract(value,'$.after.label'),
                           json_extract(value,'$.before.label'),json_extract(value,'$.address'),json_extract(value,'$.id')))
                      FROM (SELECT value FROM json_each(v.body,'$.changes') LIMIT 4)) AS change_labels
            FROM proposals p JOIN versions v ON v.proposal_id=p.id AND v.number=p.version
            WHERE p.status='pending'`)
	return projects, drafts, err
}

// newestFirst sorts the items by at, newest first; items of the same at by project, kind and id, so their order
// does not hang on the order they were read in (TEN-150).
func newestFirst(items []any) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i].(jsonval.Dict), items[j].(jsonval.Dict)
		for _, k := range []string{"at", "project_id", "kind", "id"} {
			x, y := jsonval.Str(or(a.Value(k), "")), jsonval.Str(or(b.Value(k), ""))
			if x != y {
				if k == "at" {
					return x > y
				}
				return x < y
			}
		}
		return false
	})
}

// Waiting is what waits for the owner, newest first, and the number of items per project. A task in triage waits
// for the owner's decision from the time it was filed, until the owner accepts it into to do or backlog or cancels it.
func Waiting(ctx context.Context, owner string) (jsonval.Dict, error) {
	var projects []project
	var drafts []jsonval.Dict
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		var err error
		projects, drafts, err = workspace(tx)
		return err
	})
	if err != nil {
		return nil, err
	}
	withConflicts(ctx, projects)
	items, counts := waitingItems(projects, drafts, owner)
	newestFirst(items)
	total := int64(0)
	for _, k := range counts.Keys() {
		total += counts.Value(k).(int64)
	}
	if len(items) > Limit {
		items = items[:Limit]
	}
	return jsonval.NewDict("items", items, "counts", counts, "total", total), nil
}

// Projects is the workspace list for the Projects page: {"items": [team.Summary of each project]}, in the order of
// the project list, each with the number of items it has in the owner's inbox. It reads everything in one
// transaction and writes nothing.
func Projects(ctx context.Context) (jsonval.Dict, error) {
	var projects []project
	var drafts []jsonval.Dict
	var owner string
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		var err error
		if owner, err = team.OwnerNameIn(tx); err != nil {
			return err
		}
		projects, drafts, err = workspace(tx)
		return err
	})
	if err != nil {
		return nil, err
	}
	withConflicts(ctx, projects)
	_, counts := waitingItems(projects, drafts, owner)
	today := team.Today() // the day agents' plans and list_work's current cycle are measured from, too
	items := make([]any, 0, len(projects))
	for _, p := range projects {
		waiting, _ := counts.Value(p.id).(int64)
		items = append(items, team.Summary(p.row, p.data, waiting, today))
	}
	return jsonval.NewDict("items", items), nil
}

// waitingItems is everything that waits for the owner, in the order found, and the number of items per project.
func waitingItems(projects []project, drafts []jsonval.Dict, owner string) ([]any, *ojson.Object) {
	names := map[string]string{}
	for _, p := range projects {
		names[p.id] = store.Str(p.row, "name")
	}
	items := []any{}
	counts := ojson.NewObject()
	add := func(projectID string, fields ...any) {
		n, _ := counts.Value(projectID).(int64)
		counts.Set(projectID, n+1)
		name, ok := names[projectID]
		if !ok {
			name = projectID
		}
		item := jsonval.NewDict(append([]any{"project_id", projectID, "project_name", name}, fields...)...)
		items = append(items, item)
	}
	byID := map[string]project{}
	for _, p := range projects {
		byID[p.id] = p
	}
	for _, row := range drafts {
		pid := store.Str(row, "project_id")
		if _, ok := names[pid]; ok {
			if !decidable(row, byID[pid]) {
				continue
			}
			add(pid, append([]any{"kind", "draft", "id", row.Value("id"), "label", or(row.Value("reason"), row.Value("id")),
				"actor", row.Value("author"), "at", row.Value("updated")}, draftFacts(row, byID[pid])...)...)
		}
	}
	for _, p := range projects {
		created := map[string]any{} // when each task was filed, from the history
		for _, event := range store.Dicts(anyList(p.data.Value("history"))) {
			if event.Value("event") == "task_created" {
				created[store.Str(event, "task_id")] = event.Value("time")
			}
		}
		for _, task := range store.Dicts(anyList(getOr(p.data, "tasks", []any{}))) {
			if jsonval.Truthy(task.Value("deleted_at")) {
				continue
			}
			// A new task in triage carries its version: the inbox's Accept and Decline send it back, so a row one
			// poll out of date cannot undo a decision taken elsewhere.
			if task.Value("status") == "triage" {
				add(p.id, "kind", "triage", "id", task.Value("id"), "task_id", task.Value("id"), "label", taskLabel(task),
					"actor", task.Value("created_by"), "at", or(created[store.Str(task, "id")], or(task.Value("updated_at"), "")),
					"updated_at", task.Value("updated_at"))
			}
			reviewer := task.Value("reviewer")
			if task.Value("status") == "review" && (!jsonval.Truthy(reviewer) || reviewer == owner) {
				add(p.id, "kind", "result", "id", task.Value("id"), "task_id", task.Value("id"), "label", taskLabel(task),
					"actor", task.Value("owner"), "at", or(task.Value("updated_at"), ""))
			}
			// an open task that changes the same step as another open task, or whose plan main overtook (TEN-103)
			if p.conflicts != nil && !store.TaskClosed(task.Value("status")) {
				if work, _ := p.conflicts.Value(store.Str(task, "id")).(jsonval.Dict); work != nil {
					if list := anyList(work.Value("conflicts")); len(list) > 0 {
						add(p.id, "kind", "conflict", "id", "conflict-"+store.Str(task, "id"), "task_id", task.Value("id"),
							"label", taskLabel(task), "conflicts", list, "at", or(task.Value("updated_at"), ""))
					}
				}
			}
			for _, proposal := range store.Dicts(anyList(task.Value("proposals"))) {
				if proposal.Value("state") == "pending" {
					add(p.id, "kind", "task_change", "id", proposal.Value("id"), "task_id", task.Value("id"),
						"label", taskLabel(task), "actor", proposal.Value("author"), "at", or(proposal.Value("time"), ""),
						// what it changes, old and new value of each field, and why: the entry shows the diff (TEN-133)
						"changes", or(proposal.Value("changes"), jsonval.NewDict()), "reason", or(proposal.Value("reason"), ""))
				}
			}
		}
		for _, question := range store.Dicts(anyList(getOr(p.data, "questions", []any{}))) {
			if question.Value("status") == "open" {
				add(p.id, "kind", "question", "id", question.Value("id"), "task_id", question.Value("task_id"),
					"element_id", question.Value("element_id"), "label", or(question.Value("question"), question.Value("id")),
					"actor", question.Value("asked_by"), "at", or(question.Value("asked_at"), ""))
			}
		}
	}
	return foldTasks(items, counts)
}

// foldPriority is which entry of a task stands for it when several wait (TEN-72): the result to accept first, then a
// conflict with another task or main (TEN-103), a new task in Triage, a proposed change of the task, a question, and a draft.
var foldPriority = map[any]int{"result": 0, "conflict": 1, "triage": 2, "task_change": 3, "question": 4, "draft": 5}

// foldTasks keeps one entry for a task (TEN-72): whatever of a task waits — its result, drafts decided in its window,
// proposed changes, questions — goes into one entry, also while the task is in progress. The entry is the most
// urgent of them, with the rest in also [{kind, id, label, actor, at, ...}] and the drafts in drafts [{id,
// draft_kinds}], which keep its result from being accepted. at is the newest of them, and the task counts once.
func foldTasks(items []any, counts *ojson.Object) ([]any, *ojson.Object) {
	key := func(item jsonval.Dict) string {
		task := item.Value("task_id")
		if task == nil || jsonval.Str(task) == "" {
			return ""
		}
		if item.Value("kind") == "draft" && item.Value("in_task") != true {
			return "" // a draft of a deleted task is decided on its own page
		}
		return store.Str(item, "project_id") + "\x00" + jsonval.Str(task)
	}
	groups := map[string][]jsonval.Dict{}
	for _, it := range store.Dicts(items) {
		if k := key(it); k != "" {
			groups[k] = append(groups[k], it)
		}
	}
	out := []any{}
	done := map[string]bool{}
	for _, it := range store.Dicts(items) {
		k := key(it)
		if k == "" {
			out = append(out, it)
			continue
		}
		if done[k] {
			continue
		}
		done[k] = true
		group := groups[k]
		sort.SliceStable(group, func(i, j int) bool {
			return foldPriority[group[i].Value("kind")] < foldPriority[group[j].Value("kind")]
		})
		head := group[0]
		if len(group) == 1 {
			out = append(out, head)
			continue
		}
		also, drafts := []any{}, anyList(head.Value("drafts"))
		newest := jsonval.Str(or(head.Value("at"), ""))
		for _, other := range group[1:] {
			also = append(also, other)
			if other.Value("kind") == "draft" {
				d := jsonval.NewDict("id", other.Value("id"), "draft_kinds", other.Value("draft_kinds"), "reason", other.Value("label"))
				// what tells it apart from the other drafts of the task (TEN-125)
				for _, k := range []string{"title", "subjects", "base_revision", "revision"} {
					if v := other.Value(k); v != nil {
						d.Set(k, v)
					}
				}
				drafts = append(drafts, d)
			}
			if at := jsonval.Str(or(other.Value("at"), "")); at > newest {
				newest = at
			}
		}
		for _, other := range group {
			if other.Value("kind") == "conflict" {
				head.Set("conflicts", other.Value("conflicts")) // the ⚠ of the task, whichever entry stands for it
			}
		}
		head.Set("also", also)
		if len(drafts) > 0 {
			head.Set("drafts", drafts)
		}
		head.Set("at", newest)
		if head.Value("task_label") == nil {
			for _, other := range group {
				if l := other.Value("task_label"); l != nil {
					head.Set("task_label", l)
					break
				}
			}
		}
		pid := store.Str(head, "project_id")
		n, _ := counts.Value(pid).(int64)
		counts.Set(pid, n-int64(len(group)-1))
		out = append(out, head)
	}
	return out, counts
}

// TaskTimeline is what happened in a task, newest first, for its entry in the inbox (TEN-72): the history of the
// task (results, decisions, questions and answers, comments of agents and people) and its drafts with their state.
// Each entry is {at, event, actor, text} with id, status or kind where they say more.
func TaskTimeline(ctx context.Context, projectID string, taskID any) ([]any, error) {
	data, err := store.MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if _, err := store.Task(ctx, data, taskID); err != nil {
		return nil, err
	}
	out := []jsonval.Dict{}
	history := store.Dicts(store.List(data, "history"))
	for i := len(history) - 1; i >= 0; i-- { // newest first also within the same moment
		e := history[i]
		if !jsonval.Equal(e.Value("task_id"), taskID) {
			continue
		}
		text := ""
		for _, k := range []string{"comment", "feedback", "note", "answer", "result", "summary", "label"} {
			if v := jsonval.Str(or(e.Value(k), "")); v != "" {
				text = v
				break
			}
		}
		entry := jsonval.NewDict("at", e.Value("time"), "event", e.Value("event"), "actor", e.Value("actor"), "text", short(text, 600))
		for _, k := range []string{"kind", "status", "question_id", "proposal_id", "comment_id"} {
			if v := e.Value(k); v != nil {
				entry.Set(k, v)
			}
		}
		out = append(out, entry)
	}
	err = store.Transaction(ctx, false, func(tx *store.Tx) error {
		rows, err := store.Rows(tx, `
            SELECT p.id,p.status,p.updated,p.version,json_extract(v.body,'$.reason') AS reason,
                   json_extract(v.body,'$.author') AS author,json_type(v.body,'$.logic_source') IS NOT NULL AS logic
            FROM proposals p JOIN versions v ON v.proposal_id=p.id AND v.number=p.version
            WHERE p.project_id=? AND CAST(json_extract(v.body,'$.task_id') AS TEXT)=?`, projectID, jsonval.Str(taskID))
		if err != nil {
			return err
		}
		for _, r := range rows {
			kind := "plan"
			if jsonval.Truthy(r.Value("logic")) {
				kind = "logic"
			}
			out = append(out, jsonval.NewDict("at", r.Value("updated"), "event", "draft",
				"actor", r.Value("author"), "text", short(or(r.Value("reason"), ""), 600), "id", r.Value("id"),
				"status", r.Value("status"), "kind", kind, "version", r.Value("version")))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		return jsonval.Str(or(out[i].Value("at"), "")) > jsonval.Str(or(out[j].Value("at"), ""))
	})
	list := make([]any, 0, len(out))
	for _, e := range out {
		list = append(list, e)
	}
	return list, nil
}

func anyList(v any) []any {
	l, _ := v.([]any)
	return l
}

func getOr(d jsonval.Dict, key string, def any) any {
	if v, ok := d.Get(key); ok {
		return v
	}
	return def
}

// Kinds of the items of an agent's inbox, most urgent first.
var Kinds = []string{"changes", "mention", "assigned"}

const (
	// AgentLimit is the number of items the hooks show.
	AgentLimit = 8
	// Chars caps the text the hooks add to a session.
	Chars = 3000
)

// WorkQueue is the prompt work_queue: the steps of working through an agent's inbox.
const WorkQueue = `Work through what waits for you in Tenetmap, in this order, and stop when nothing is left:
1. Changes requested: a person did not accept your result. Read the task with get_task: review_feedback says what
   to change; your earlier result, code and work log say where you stopped. Fix it, log the steps with
   comment_task, and submit a new result with record_result and a new request_id.
2. Mentions: answer each in its comment's thread (comment_task with reply_to) or mark it with ack_mention.
3. Tasks assigned to you in To do: claim the first one you may take (claim_task), in the order of get_inbox.
   A task of yours already In progress (list_work) comes before a new one: continue it from its last work log entry.
get_inbox lists all of it. Follow the binding rules (get_rules, check_change) as always.
Keep the whole state of the work in the app, never only in your session: the next session may be a fresh agent
that knows nothing but the task. The description, criteria, work log, result and code changes must be enough to go
on. Before you stop or pause, add a comment_task entry with where you stopped and what comes next, with the
branch and commits.`

func last(history []jsonval.Dict, taskID any, events ...string) jsonval.Dict {
	for i := len(history) - 1; i >= 0; i-- {
		event := history[i]
		if jsonval.Equal(event.Value("task_id"), taskID) {
			for _, e := range events {
				if event.Value("event") == e {
					return event
				}
			}
		}
	}
	return nil
}

// Agent is what waits for this member, most urgent first: [{kind, task_id, label, time, ...}].
func Agent(ctx context.Context, projectID, name string) ([]any, error) {
	data, err := store.MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	history := store.Dicts(store.List(data, "history"))
	items := []any{}
	for _, task := range store.Dicts(store.TaskQueue(store.List(data, "tasks"))) {
		if task.Value("owner") != name {
			continue
		}
		switch {
		case task.Value("status") == "in_progress" && jsonval.Truthy(task.Value("review_feedback")):
			event := last(history, task.Value("id"), "task_changes_requested")
			var by any
			at := task.Value("updated_at")
			if event != nil {
				by, at = event.Value("actor"), event.Value("time")
			}
			items = append(items, jsonval.NewDict("kind", "changes", "task_id", task.Value("id"), "label", task.Value("label"),
				"feedback", task.Value("review_feedback"), "by", by, "time", at))
		case task.Value("status") == "todo":
			event := last(history, task.Value("id"), "task_created", "task_edited", "task_reopened", "task_updated")
			at := getOr(task, "updated_at", "")
			if event != nil {
				at = event.Value("time")
			}
			items = append(items, jsonval.NewDict("kind", "assigned", "task_id", task.Value("id"), "label", task.Value("label"),
				"priority", task.Value("priority"), "due", task.Value("due"), "time", at))
		}
	}
	mentions, err := team.ListMentions(ctx, projectID, name, true, "")
	if err != nil {
		return nil, err
	}
	for _, m := range store.Dicts(mentions) {
		items = append(items, jsonval.NewDict("kind", "mention", "task_id", m.Value("task_id"), "label", m.Value("task_label"),
			"comment_id", m.Value("comment_id"), "by", m.Value("actor"), "comment", m.Value("comment"), "time", m.Value("time")))
	}
	rank := func(item any) int {
		kind := item.(jsonval.Dict).Value("kind")
		for i, k := range Kinds {
			if k == kind {
				return i
			}
		}
		return len(Kinds)
	}
	sort.SliceStable(items, func(i, j int) bool { return rank(items[i]) < rank(items[j]) })
	return items, nil
}

func short(text any, size int) string {
	s := strings.Join(jsonval.Split(jsonval.Str(or(text, ""))), " ")
	if jsonval.Len(s) <= size {
		return s
	}
	return jsonval.Slice(s, 0, size-1) + "…"
}

func line(item jsonval.Dict) string {
	v := func(key string) string { return jsonval.Str(item.Value(key)) }
	switch item.Value("kind") {
	case "changes":
		return "- CHANGES REQUESTED on " + v("task_id") + " „" + v("label") + "” by " + jsonval.Str(or(item.Value("by"), "the owner")) +
			": " + short(item.Value("feedback"), 200)
	case "mention":
		return "- MENTION on " + v("task_id") + " „" + jsonval.Str(or(item.Value("label"), "")) + "” by " + v("by") +
			" (comment_id " + v("comment_id") + "): " + short(item.Value("comment"), 200)
	}
	extra := ""
	for _, key := range []string{"priority", "due"} {
		if jsonval.Truthy(item.Value(key)) {
			extra += ", " + key + " " + v(key)
		}
	}
	return "- ASSIGNED TO YOU in To do: " + v("task_id") + " „" + v("label") + "”" + extra
}

// AgentMarkdown is the inbox as context for the agent; empty when there is nothing. intro "" takes the default.
func AgentMarkdown(items []any, name, intro string) string {
	if len(items) == 0 {
		return ""
	}
	if intro == "" {
		intro = "Waiting for you in Tenetmap (your connection: " + name + "):"
	}
	lines := []string{intro}
	for i, item := range store.Dicts(items) {
		if i == AgentLimit {
			break
		}
		lines = append(lines, line(item))
	}
	if len(items) > AgentLimit {
		lines = append(lines, "- … and "+jsonval.Str(len(items)-AgentLimit)+" more (get_inbox).")
	}
	lines = append(lines, "", "Handle it before other work unless the user asks otherwise: requested changes first (get_task shows "+
		"the feedback, your result and log), then mentions, then claim assigned tasks. The prompt work_queue "+
		"has the steps.")
	return jsonval.Slice(strings.Join(lines, "\n"), 0, Chars)
}

// draftFacts is what the inbox says of a draft beside its title (TEN-72): what it changes (logic of the code,
// assumptions, elements of the map), how many changes it has, its version and the task it was made for.
func draftFacts(row jsonval.Dict, p project) []any {
	kinds := []any{}
	logic := jsonval.Truthy(row.Value("logic"))
	changes := jsonval.IntOr(row.Value("changes"), 0)
	rules := jsonval.IntOr(row.Value("rules"), 0)
	if logic {
		kinds = append(kinds, "logic")
	}
	if rules > 0 {
		kinds = append(kinds, "assumptions")
	}
	if !logic && changes > 0 {
		kinds = append(kinds, "elements")
	}
	out := []any{"draft_kinds", kinds, "changes", changes + rules, "version", row.Value("version")}
	// what tells drafts of one task apart without opening them (TEN-125): the short title the author gave, and the
	// names of the first elements or assumptions it changes
	if title := jsonval.Str(or(row.Value("title"), "")); title != "" {
		out = append(out, "title", title)
	}
	if subjects := draftSubjects(row, rules); len(subjects) > 0 {
		out = append(out, "subjects", subjects)
	}
	// a draft read on an older revision of the map: its approval may meet a conflict (TEN-125)
	if base, ok := row.Value("base_revision").(int64); ok {
		if now, ok := p.row.Value("revision").(int64); ok && base < now && !logic {
			out = append(out, "base_revision", base, "revision", now)
		}
	}
	if raw, ok := row.Value("from_question").(string); ok && raw != "" {
		// an assumption from the answer to a question, said in words: the assumption, its group, the question and answer
		if from, err := store.LoadDict(raw); err == nil {
			out = append(out, "assumption", jsonval.NewDict("text", from.Value("assumption"), "group", from.Value("group"),
				"question", from.Value("question"), "answer", from.Value("answer")))
		}
	}
	if task := row.Value("task_id"); task != nil {
		out = append(out, "task_id", task)
		for _, t := range store.Dicts(anyList(getOr(p.data, "tasks", []any{}))) {
			if jsonval.Equal(t.Value("id"), task) {
				out = append(out, "task_label", taskLabel(t))
				if !jsonval.Truthy(t.Value("deleted_at")) {
					// every draft of a task is decided in the task's window (TEN-72, assumption z-plan-z-zadania)
					out = append(out, "in_task", true)
				} else {
					out = append(out, "task_deleted", true) // its task is in the trash (TEN-125)
				}
				return out
			}
		}
		// a deleted task waits in the trash of the project (team.DeleteTask): its draft says so (TEN-125)
		for _, t := range store.Dicts(anyList(getOr(p.data, "trash", []any{}))) {
			if jsonval.Equal(t.Value("id"), task) {
				out = append(out, "task_label", taskLabel(t), "task_deleted", true)
				break
			}
		}
	}
	return out
}

// draftSubjects are the names of the first elements a draft changes, its assumptions when it changes some: at most
// three, and "+N" for the rest (changes counts them all).
func draftSubjects(row jsonval.Dict, rules int64) []any {
	key, total := "change_labels", jsonval.IntOr(row.Value("changes"), 0)
	if rules > 0 {
		key, total = "rule_labels", rules
	}
	raw, _ := row.Value(key).(string)
	if raw == "" {
		return nil
	}
	parsed, err := store.Load(raw)
	list, ok := parsed.([]any)
	if err != nil || !ok {
		return nil
	}
	out := []any{}
	for _, v := range list {
		if s := jsonval.Str(or(v, "")); s != "" && len(out) < 3 {
			out = append(out, s)
		}
	}
	if more := total - int64(len(out)); more > 0 && len(out) > 0 {
		out = append(out, "+"+jsonval.Str(more))
	}
	return out
}

// decidable says whether a draft waits for the owner now. The logic a task's branch gives (logic_generate with the
// task) is a preview while the work goes on, refreshed after each push: it waits for a decision once the task waits
// for review (TEN-72). Other drafts wait from the time they are sent.
func decidable(row jsonval.Dict, p project) bool {
	task := row.Value("task_id")
	if task == nil || !jsonval.Truthy(row.Value("logic")) {
		return true
	}
	for _, t := range store.Dicts(anyList(getOr(p.data, "tasks", []any{}))) {
		if jsonval.Equal(t.Value("id"), task) {
			// a closed or deleted task leaves its draft to the owner too, when no watcher closed it
			return t.Value("status") == "review" || store.TaskClosed(t.Value("status")) || jsonval.Truthy(t.Value("deleted_at"))
		}
	}
	return true
}

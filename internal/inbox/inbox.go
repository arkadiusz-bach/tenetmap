// Package inbox lists what waits for someone. Waiting is the owner's inbox across all projects (inbox.py): drafts
// of the map to decide, results to accept, proposed changes of tasks and questions from agents, so the owner does
// not have to look through the proposals and the task board of every project. Agent is what waits for one agent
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

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

// Limit is the number of items in the owner's list; the counts cover everything.
const Limit = 200

func taskLabel(task py.Dict) any {
	if label := task.Value("label"); py.Truthy(label) {
		return label
	}
	return task.Value("id")
}

func or(v, def any) any {
	if py.Truthy(v) {
		return v
	}
	return def
}

// Waiting is what waits for the owner, newest first, and the number of items per project.
func Waiting(ctx context.Context, owner string) (py.Dict, error) {
	type project struct {
		id, name string
		data     py.Dict
	}
	var projects []project
	var drafts []py.Dict
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		rows, err := store.Rows(tx, "SELECT id,name,body FROM projects ORDER BY rowid")
		if err != nil {
			return err
		}
		for _, row := range rows {
			data, err := store.LoadDict(store.Str(row, "body"))
			if err != nil {
				return err
			}
			projects = append(projects, project{store.Str(row, "id"), store.Str(row, "name"), data})
		}
		drafts, err = store.Rows(tx, `
            SELECT p.id,p.project_id,p.updated,json_extract(v.body,'$.reason') AS reason,
                   json_extract(v.body,'$.author') AS author
            FROM proposals p JOIN versions v ON v.proposal_id=p.id AND v.number=p.version
            WHERE p.status='pending'`)
		return err
	})
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, p := range projects {
		names[p.id] = p.name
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
		item := py.NewDict(append([]any{"project_id", projectID, "project_name", name}, fields...)...)
		items = append(items, item)
	}
	for _, row := range drafts {
		pid := store.Str(row, "project_id")
		if _, ok := names[pid]; ok {
			add(pid, "kind", "draft", "id", row.Value("id"), "label", or(row.Value("reason"), row.Value("id")),
				"actor", row.Value("author"), "at", row.Value("updated"))
		}
	}
	for _, p := range projects {
		for _, task := range store.Dicts(anyList(getOr(p.data, "tasks", []any{}))) {
			if py.Truthy(task.Value("deleted_at")) {
				continue
			}
			reviewer := task.Value("reviewer")
			if task.Value("status") == "review" && (!py.Truthy(reviewer) || reviewer == owner) {
				add(p.id, "kind", "result", "id", task.Value("id"), "task_id", task.Value("id"), "label", taskLabel(task),
					"actor", task.Value("owner"), "at", or(task.Value("updated"), ""))
			}
			for _, proposal := range store.Dicts(anyList(task.Value("proposals"))) {
				if proposal.Value("state") == "pending" {
					add(p.id, "kind", "task_change", "id", proposal.Value("id"), "task_id", task.Value("id"),
						"label", taskLabel(task), "actor", proposal.Value("author"), "at", or(proposal.Value("time"), ""))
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
	sort.SliceStable(items, func(i, j int) bool {
		return py.Str(or(items[i].(py.Dict).Value("at"), "")) > py.Str(or(items[j].(py.Dict).Value("at"), ""))
	})
	total := int64(0)
	for _, k := range counts.Keys() {
		total += counts.Value(k).(int64)
	}
	if len(items) > Limit {
		items = items[:Limit]
	}
	return py.NewDict("items", items, "counts", counts, "total", total), nil
}

func anyList(v any) []any {
	l, _ := v.([]any)
	return l
}

func getOr(d py.Dict, key string, def any) any {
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

func last(history []py.Dict, taskID any, events ...string) py.Dict {
	for i := len(history) - 1; i >= 0; i-- {
		event := history[i]
		if py.Equal(event.Value("task_id"), taskID) {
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
		case task.Value("status") == "in_progress" && py.Truthy(task.Value("review_feedback")):
			event := last(history, task.Value("id"), "task_changes_requested")
			var by any
			at := task.Value("updated_at")
			if event != nil {
				by, at = event.Value("actor"), event.Value("time")
			}
			items = append(items, py.NewDict("kind", "changes", "task_id", task.Value("id"), "label", task.Value("label"),
				"feedback", task.Value("review_feedback"), "by", by, "time", at))
		case task.Value("status") == "todo":
			event := last(history, task.Value("id"), "task_created", "task_edited", "task_reopened", "task_updated")
			at := getOr(task, "updated_at", "")
			if event != nil {
				at = event.Value("time")
			}
			items = append(items, py.NewDict("kind", "assigned", "task_id", task.Value("id"), "label", task.Value("label"),
				"priority", task.Value("priority"), "due", task.Value("due"), "time", at))
		}
	}
	mentions, err := team.ListMentions(ctx, projectID, name, true, "")
	if err != nil {
		return nil, err
	}
	for _, m := range store.Dicts(mentions) {
		items = append(items, py.NewDict("kind", "mention", "task_id", m.Value("task_id"), "label", m.Value("task_label"),
			"comment_id", m.Value("comment_id"), "by", m.Value("actor"), "comment", m.Value("comment"), "time", m.Value("time")))
	}
	rank := func(item any) int {
		kind := item.(py.Dict).Value("kind")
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
	s := strings.Join(py.Split(py.Str(or(text, ""))), " ")
	if py.Len(s) <= size {
		return s
	}
	return py.Slice(s, 0, size-1) + "…"
}

func line(item py.Dict) string {
	v := func(key string) string { return py.Str(item.Value(key)) }
	switch item.Value("kind") {
	case "changes":
		return "- CHANGES REQUESTED on " + v("task_id") + " „" + v("label") + "” by " + py.Str(or(item.Value("by"), "the owner")) +
			": " + short(item.Value("feedback"), 200)
	case "mention":
		return "- MENTION on " + v("task_id") + " „" + py.Str(or(item.Value("label"), "")) + "” by " + v("by") +
			" (comment_id " + v("comment_id") + "): " + short(item.Value("comment"), 200)
	}
	extra := ""
	for _, key := range []string{"priority", "due"} {
		if py.Truthy(item.Value(key)) {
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
		lines = append(lines, "- … and "+py.Str(len(items)-AgentLimit)+" more (get_inbox).")
	}
	lines = append(lines, "", "Handle it before other work unless the user asks otherwise: requested changes first (get_task shows "+
		"the feedback, your result and log), then mentions, then claim assigned tasks. The prompt work_queue "+
		"has the steps.")
	return py.Slice(strings.Join(lines, "\n"), 0, Chars)
}

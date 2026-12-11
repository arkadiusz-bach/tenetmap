package team

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/auth"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// Tasks: the owner's side. Agents create, claim and submit tasks over MCP (store); the owner decides.

// review is a person's decision on a result: accept it or ask for changes. With logging in on, an agent's API key may
// write through the API, but never decides on a result, neither with action review nor by a move on the board
// (TEN-89). Without logging in there is no principal: writes come only from the local browser.
func review(ctx context.Context, tx *store.Tx, data, task jsonval.Dict, actor any, decision string, feedback string) error {
	if p := auth.FromContext(ctx); p != nil && p.IsAgent {
		return apperr.Forbiddenf(i18n.T(ctx, "Only a person accepts a result or asks for changes."))
	}
	feedback = jsonval.Strip(feedback)
	if decision != "accept" && decision != "request_changes" {
		return invalid(ctx, "Unknown decision on a result.")
	}
	if decision == "request_changes" && feedback == "" {
		return invalid(ctx, "Write what needs to change.")
	}
	if task.Value("status") != "review" {
		return conflict(ctx, "This task does not wait for review. Refresh the view.")
	}
	if decision == "accept" {
		if err := noWaitingDrafts(ctx, tx, data, task); err != nil {
			return err
		}
	}
	now := store.Now()
	var note []any
	if feedback != "" {
		note = []any{"feedback", feedback}
	}
	fields := append([]any{"task_id", task.Value("id"), "label", task.Value("label")}, note...)
	if decision == "accept" {
		task.Set("status", "done")
		task.Set("accepted_by", actor)
		task.Set("accepted_at", now)
		task.Set("updated_at", now)
		task.Delete("review_feedback") // settled; the history keeps it
		store.History(data, "task_accepted", actor, fields...)
	} else {
		task.Set("status", "in_progress")
		task.Set("review_feedback", feedback)
		task.Set("updated_at", now)
		store.History(data, "task_changes_requested", actor, fields...)
	}
	return nil
}

// noWaitingDrafts refuses to close a task, or accept its result, while a draft of it (a change of the plan, the model
// or its Logic) waits for a decision: the task window shows it, and it is approved or rejected first (TEN-72).
func noWaitingDrafts(ctx context.Context, tx *store.Tx, data, task jsonval.Dict) error {
	waiting, err := store.WaitingTaskDrafts(tx, store.Str(data, "id"), task.Value("id"))
	if err != nil || len(waiting) == 0 {
		return err
	}
	ids := make([]string, 0, len(waiting))
	for _, d := range waiting {
		id := store.Str(d, "id")
		if len(id) > 8 {
			id = id[:8]
		}
		ids = append(ids, id)
	}
	return conflict(ctx, "A change of the diagrams of this task waits for a decision ({drafts}): approve or reject it in the "+
		"task window before the task is closed.", i18n.P{"drafts": strings.Join(ids, ", ")})
}

func expected(task jsonval.Dict, expectedUpdatedAt any, err error) error {
	if expectedUpdatedAt != nil && !jsonval.Equal(task.Value("updated_at"), expectedUpdatedAt) {
		return err
	}
	return nil
}

// write runs fn on a project document in a write transaction; fn saves the document when it changed it.
func write(ctx context.Context, projectID string, fn func(tx *store.Tx, data jsonval.Dict) error) error {
	return store.Transaction(ctx, true, func(tx *store.Tx) error {
		data, err := store.Project(tx, projectID)
		if err != nil {
			return err
		}
		return fn(tx, data)
	})
}

// ReviewTask is the owner's decision on a result that waits for review.
//
// accept closes the task as done. request_changes returns it to its assignee with the feedback, which an agent
// reads in list_work, get_task and get_element_context before a new record_result.
func ReviewTask(ctx context.Context, projectID string, taskID, actor, decision, feedback, expectedUpdatedAt any) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	text, err := store.Text(ctx, feedback, "feedback", false)
	if err != nil {
		return nil, err
	}
	var result jsonval.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		task, err := store.Task(ctx, data, taskID)
		if err != nil {
			return err
		}
		if task.Value("status") == "review" {
			if err := expected(task, expectedUpdatedAt, conflict(ctx,
				"The assignee changed the result in the meantime. Read it again before you decide.")); err != nil {
				return err
			}
		}
		d, _ := decision.(string)
		if err := review(ctx, tx, data, task, actor, d, text); err != nil {
			return err
		}
		result = task
		return store.Save(tx, data)
	})
	return result, err
}

// The owner's board: tasks added, edited, moved between columns and reordered by a person in the app. A person
// closes a task by accepting its result or with a result of their own (CloseTask), and only an assignee submits one.

// TaskEditFields are the fields the owner edits on the board.
var TaskEditFields = []string{"label", "description", "criteria", "owner", "reviewer", "anchors", "depends", "priority",
	"labels", "checklist", "start", "due", "pulls", "parent", "estimate", "related", "cycle", "milestone", "code_ref",
	"no_code"}

// shortFields keep their old and new values in a task_edited event (in before_after: "changes" is the diff of a
// map proposal, which the board does not get). Long texts and lists of steps only name the field.
var shortFields = map[string]bool{"label": true, "owner": true, "reviewer": true, "priority": true, "labels": true,
	"start": true, "due": true, "anchors": true, "depends": true, "pulls": true, "parent": true, "estimate": true,
	"related": true, "cycle": true, "milestone": true, "code_ref": true, "no_code": true}

// TrashDays is how long the trash keeps a deleted task.
const TrashDays = 30

const changedElsewhere = "Someone changed this task in the meantime. Look at it again and repeat the change."

func person(ctx context.Context, value any, kind string) (any, error) {
	if value == nil || value == "" {
		return nil, nil
	}
	return MemberName(ctx, value, kind)
}

func checkDepends(ctx context.Context, data jsonval.Dict, taskID string, depends []string) error {
	tasks := store.Index(store.List(data, "tasks"))
	for _, d := range depends {
		if d == taskID {
			return invalid(ctx, "A task cannot depend on itself.")
		}
	}
	var missing []string
	for _, d := range depends {
		if !store.Has(tasks, d) {
			missing = append(missing, d)
		}
	}
	if len(missing) > 0 {
		return invalid(ctx, "These required tasks do not exist: {tasks}.", i18n.P{"tasks": strings.Join(missing, ", ")})
	}
	// The new prerequisites must not lead back to this task.
	seen := map[string]bool{}
	stack := append([]string{}, depends...)
	for len(stack) > 0 {
		k := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if k == taskID {
			return invalid(ctx, "These prerequisites would make a cycle: the task would wait for itself.")
		}
		if !seen[k] {
			seen[k] = true
			stack = append(stack, store.StrList(store.Get(store.Item(tasks, k), "depends"))...)
		}
	}
	return nil
}

// checkParent keeps a subtask under an existing task and its chain of parents free of cycles: setting this task
// as the parent of one of its own ancestors would make a loop.
func checkParent(ctx context.Context, data jsonval.Dict, taskID, parentID string) error {
	tasks := store.Index(store.List(data, "tasks"))
	if parentID == taskID {
		return invalid(ctx, "A task cannot be its own parent.")
	}
	if store.Item(tasks, parentID) == nil {
		return invalid(ctx, "The parent task does not exist.")
	}
	seen := map[string]bool{}
	for p := store.Item(tasks, parentID); p != nil && !seen[store.Str(p, "id")]; {
		id := store.Str(p, "id")
		if id == taskID {
			return invalid(ctx, "These tasks would make a cycle: the subtask would sit under itself.")
		}
		seen[id] = true
		p = store.Item(tasks, store.Str(p, "parent"))
	}
	return nil
}

func elementsOf(data jsonval.Dict) *ojson.Object {
	return store.Index(append(append([]any{}, store.List(data, "nodes")...), store.List(data, "edges")...))
}

// checkAnchors keeps a task on existing elements of the map, and on at least one unless the project allows free
// tasks.
func checkAnchors(ctx context.Context, data jsonval.Dict, anchors []string) error {
	if len(anchors) == 0 && !store.FreeTasks(data) {
		return invalid(ctx, "Pin the task to at least one System element.")
	}
	elements := elementsOf(data)
	var unknown []string
	for _, a := range anchors {
		if !store.AnchorExists(elements, a) {
			unknown = append(unknown, a)
		}
	}
	if len(unknown) > 0 {
		return invalid(ctx, "These elements are not in the project: {ids}.", i18n.P{"ids": strings.Join(unknown, ", ")})
	}
	return nil
}

func orEmptyList(v any) any {
	if !jsonval.Truthy(v) {
		return []any{}
	}
	return v
}

func nilIfEmpty(v []any) any {
	if len(v) == 0 {
		return nil
	}
	return v
}

// taskValues checks the fields of a task as the owner edits them; nil or an empty value clears an optional field.
func taskValues(ctx context.Context, values any) (jsonval.Dict, error) {
	d, ok := values.(jsonval.Dict)
	if ok {
		for _, k := range d.Keys() {
			if !containsString(TaskEditFields, k) {
				ok = false
			}
		}
	}
	if !ok {
		return nil, invalid(ctx, "Fields not allowed for {kind}.", i18n.P{"kind": "task"})
	}
	result := ojson.NewObject()
	for _, field := range d.Keys() {
		value := d.Value(field)
		var out any
		var err error
		switch field {
		case "label":
			var s string
			s, err = store.Text(ctx, value, "label", true)
			out = jsonval.Strip(s)
		case "description", "criteria":
			if !jsonval.Truthy(value) {
				value = ""
			}
			var s string
			s, err = store.Text(ctx, value, field, false)
			if s = jsonval.Strip(s); s != "" {
				out = s
			}
		case "owner":
			out, err = person(ctx, value, "")
		case "reviewer":
			out, err = person(ctx, value, "human")
		case "anchors", "depends":
			var ids []string
			ids, err = store.IDs(ctx, orEmptyList(value))
			out = jsonval.Strings(ids)
		case "priority":
			if jsonval.Truthy(value) {
				out, err = store.TaskPriority(ctx, value)
			}
		case "labels":
			var l []any
			l, err = store.TaskLabels(ctx, orEmptyList(value))
			out = nilIfEmpty(l)
		case "checklist":
			var l []any
			l, err = store.TaskChecklist(ctx, orEmptyList(value))
			out = nilIfEmpty(l)
		case "parent", "cycle", "milestone":
			if jsonval.Truthy(value) {
				var id string
				id, err = store.ID(ctx, value)
				out = id
			}
		case "start", "due":
			if jsonval.Truthy(value) {
				out, err = store.TaskDate(ctx, value, field)
			}
		case "pulls":
			var l []any
			l, err = store.TaskPulls(ctx, orEmptyList(value))
			out = nilIfEmpty(l)
		case "estimate":
			if value != nil && value != "" {
				out, err = store.TaskEstimate(ctx, value)
			}
		case "related":
			var l []any
			l, err = store.TaskRelated(ctx, orEmptyList(value))
			out = nilIfEmpty(l)
		case "code_ref":
			var l []any
			l, err = store.TaskCodeRef(ctx, orEmptyList(value))
			out = nilIfEmpty(l)
		case "no_code":
			if value != nil && value != false {
				if value != true {
					err = invalid(ctx, "no_code is true or false.")
				}
				out = true
			}
		}
		if err != nil {
			return nil, err
		}
		result.Set(field, out)
	}
	return result, nil
}

// place puts a task right before another one in the board's order, or at the end of its column.
func place(ctx context.Context, data, task jsonval.Dict, before any) error {
	var order []jsonval.Dict
	for _, item := range store.Dicts(store.TaskQueue(store.List(data, "tasks"))) {
		if item != task {
			order = append(order, item)
		}
	}
	index := -1
	if before != nil {
		for i, item := range order {
			if jsonval.Equal(item.Value("id"), before) {
				index = i
				break
			}
		}
		if index < 0 {
			return notFound(ctx, "Task {id} not found.", i18n.P{"id": before})
		}
	} else {
		last := -1
		for i, item := range order {
			if jsonval.Equal(item.Value("status"), task.Value("status")) {
				last = i
			}
		}
		if last >= 0 {
			index = last + 1
		} else {
			index = len(order)
		}
	}
	order = append(order[:index], append([]jsonval.Dict{task}, order[index:]...)...)
	for rank, item := range order {
		item.Set("rank", int64(rank+1))
	}
	return nil
}

// SetBoard stores the owner's work-in-progress limits. wip maps a column to its limit, which the board shows;
// wipPerOwner caps the tasks one assignee has in progress, and claim_task refuses one more.
func SetBoard(ctx context.Context, projectID string, actor, wip, wipPerOwner any) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	if !jsonval.Truthy(wip) {
		wip = ojson.NewObject()
	}
	limits, ok := wip.(jsonval.Dict)
	if ok {
		for _, k := range limits.Keys() {
			if !store.TaskStates[k] {
				ok = false
			}
		}
	}
	if !ok {
		return nil, invalid(ctx, "Unknown task status.")
	}
	values := []any{}
	for _, k := range limits.Keys() {
		values = append(values, limits.Value(k))
	}
	for _, value := range append(values, wipPerOwner) {
		if value == nil {
			continue
		}
		if n, ok := jsonval.Int(value); !ok || n < 1 || n > 99 {
			return nil, invalid(ctx, "A limit is a whole number from 1 to 99.")
		}
	}
	var result jsonval.Dict
	err := write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		kept := ojson.NewObject()
		for _, k := range limits.Keys() {
			if jsonval.Truthy(limits.Value(k)) {
				kept.Set(k, limits.Value(k))
			}
		}
		data.Set("board", board(data, kept, wipPerOwner, nil))
		result = store.BoardSettings(data)
		return store.Save(tx, data)
	})
	return result, err
}

// board is the project's body.board with these limits, and its project options changed by options (nil: kept). An
// option set to null or false is left out. The counters (store.BoardCounters) stay as they were.
func board(data jsonval.Dict, wip, wipPerOwner any, options jsonval.Dict) jsonval.Dict {
	current := store.BoardSettings(data)
	result := jsonval.NewDict("wip", wip, "wip_per_owner", wipPerOwner)
	for _, option := range store.ProjectOptions {
		value := current.Value(option)
		if store.Has(options, option) {
			value = options.Value(option)
		}
		if value != nil && value != false {
			result.Set(option, value)
		}
	}
	for _, counter := range store.BoardCounters {
		if n, ok := store.Counter(data, counter); ok {
			result.Set(counter, n)
		}
	}
	return result
}

// SetProjectOptions changes the project options (store.ProjectOptions): key is the prefix of the IDs the app gives
// new tasks, free_tasks lets a task go without a place on the map, triage makes a task an agent creates wait in
// triage for the owner's decision, keep_iterations_open stops the server from completing ended iterations
// (CloseEndedIterations), and stale_hours is the number of hours after which the board marks a task in progress
// without movement. null or false removes an option. It returns the board settings.
func SetProjectOptions(ctx context.Context, projectID string, actor any, values jsonval.Dict) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	ok := values != nil
	if ok {
		for _, k := range values.Keys() {
			ok = ok && containsString(store.ProjectOptions, k)
		}
	}
	if !ok {
		return nil, invalid(ctx, "The project options are key, free_tasks, triage, keep_iterations_open and stale_hours.")
	}
	for _, k := range values.Keys() {
		switch v := values.Value(k); {
		case v == nil || v == false:
		case k == "key":
			if s, isString := v.(string); !isString || !store.ProjectKey.MatchString(s) {
				return nil, invalid(ctx, "A project key has 1 to 7 capital letters or digits and starts with a letter.")
			}
		case k == "stale_hours":
			if !store.ValidStaleHours(v) {
				return nil, invalid(ctx, "The option stale_hours is a whole number of hours from 1 to {max}.", i18n.P{"max": store.MaxStaleHours})
			}
		case v != true:
			return nil, invalid(ctx, "The option {name} is true or false.", i18n.P{"name": k})
		}
	}
	var result jsonval.Dict
	err := write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		settings := store.BoardSettings(data)
		data.Set("board", board(data, settings.Value("wip"), settings.Value("wip_per_owner"), values))
		result = store.BoardSettings(data)
		return store.Save(tx, data)
	})
	return result, err
}

// AddTask adds a task the owner made on the board. It gets the next free ID <key>-<n> (store.NumberTask) and joins
// the end of its column, or the place before another task. values holds the other fields of TaskEditFields, in the
// order given, and the status it starts in (store.NewTaskStatuses; todo when not given).
func AddTask(ctx context.Context, projectID string, actor, label, anchors, before any, values jsonval.Dict) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	all := jsonval.NewDict("label", label, "anchors", anchors)
	var status any
	if values != nil {
		for _, k := range values.Keys() {
			if k == "status" {
				status = values.Value(k)
			} else {
				all.Set(k, values.Value(k))
			}
		}
	}
	initial, err := store.NewTaskStatus(ctx, status)
	if err != nil {
		return nil, err
	}
	checked, err := taskValues(ctx, all)
	if err != nil {
		return nil, err
	}
	var result jsonval.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		taskID := store.NumberTask(data)
		parent := store.Str(checked, "parent")
		if parent != "" {
			if err := checkParent(ctx, data, taskID, parent); err != nil {
				return err
			}
		}
		anchorIDs := store.StrList(checked.Value("anchors"))
		if len(anchorIDs) == 0 && parent != "" {
			// A subtask without its own anchors takes the parent's place on the map.
			anchorIDs = store.StrList(store.Get(store.Item(store.Index(store.List(data, "tasks")), parent), "anchors"))
			checked.Set("anchors", jsonval.Strings(anchorIDs))
		}
		if err := checkAnchors(ctx, data, anchorIDs); err != nil {
			return err
		}
		depends := orEmptyList(checked.Value("depends"))
		if err := checkDepends(ctx, data, taskID, store.StrList(depends)); err != nil {
			return err
		}
		if err := store.CheckRelated(ctx, data, taskID, store.StrList(checked.Value("related"))); err != nil {
			return err
		}
		if err := checkPlan(ctx, data, nil, checked); err != nil {
			return err
		}
		task := jsonval.NewDict("id", taskID, "label", checked.Value("label"), "status", initial, "owner", checked.Value("owner"),
			"depends", depends, "anchors", checked.Value("anchors"), "created_by", actor, "updated_at", store.Now())
		for _, k := range checked.Keys() {
			if !store.Has(task, k) && checked.Value(k) != nil {
				task.Set(k, checked.Value(k))
			}
		}
		data.Set("tasks", append(store.List(data, "tasks"), task))
		if err := place(ctx, data, task, before); err != nil {
			return err
		}
		store.History(data, "task_created", actor, "task_id", taskID, "label", task.Value("label"))
		result = task
		return store.Save(tx, data)
	})
	return result, err
}

// applyEdit writes checked values to a task, with a task_edited event, and returns the names of the changed fields.
func applyEdit(ctx context.Context, data, task jsonval.Dict, actor any, values jsonval.Dict, extra ...any) ([]string, error) {
	if store.Has(values, "anchors") {
		if err := checkAnchors(ctx, data, store.StrList(values.Value("anchors"))); err != nil {
			return nil, err
		}
	}
	if store.Has(values, "depends") {
		if err := checkDepends(ctx, data, store.Str(task, "id"), store.StrList(values.Value("depends"))); err != nil {
			return nil, err
		}
	}
	if v, ok := values.Value("parent").(string); ok && v != "" {
		if err := checkParent(ctx, data, store.Str(task, "id"), v); err != nil {
			return nil, err
		}
	}
	if err := store.CheckRelated(ctx, data, store.Str(task, "id"), store.StrList(values.Value("related"))); err != nil {
		return nil, err
	}
	if err := checkPlan(ctx, data, task, values); err != nil {
		return nil, err
	}
	status := task.Value("status")
	if store.Has(values, "owner") && !jsonval.Truthy(values.Value("owner")) && (status == "in_progress" || status == "review") {
		return nil, conflict(ctx, "A task in progress needs an assignee. Move it back to To do first.")
	}
	start, due := task.Value("start"), task.Value("due")
	if v, ok := values.Get("start"); ok {
		start = v
	}
	if v, ok := values.Get("due"); ok {
		due = v
	}
	if jsonval.Truthy(start) && jsonval.Truthy(due) && jsonval.Str(start) > jsonval.Str(due) {
		return nil, invalid(ctx, "The start cannot come after the due date.")
	}
	var changed []string
	for _, field := range TaskEditFields {
		if v, ok := values.Get(field); ok && !jsonval.Equal(v, task.Value(field)) {
			changed = append(changed, field)
		}
	}
	if len(changed) == 0 {
		return nil, nil
	}
	beforeAfter := ojson.NewObject()
	for _, field := range changed {
		if shortFields[field] {
			beforeAfter.Set(field, []any{task.Value(field), values.Value(field)})
		}
	}
	for _, field := range changed {
		v := values.Value(field)
		switch {
		case field == "depends":
			task.Set(field, orEmptyList(v))
		case field == "owner" || v != nil:
			task.Set(field, v)
		default:
			task.Delete(field)
		}
	}
	task.Set("updated_at", store.Now())
	for _, field := range changed {
		if field == "label" || field == "description" || field == "criteria" || field == "anchors" || field == "depends" {
			task.Set("planned_at", task.Value("updated_at")) // the plan changed: an agent's review of it is out of date
			break
		}
	}
	if containsString(changed, "owner") {
		extra = append(extra, "owner", task.Value("owner"))
	}
	fields := append([]any{"task_id", task.Value("id"), "label", task.Value("label"), "fields", jsonval.Strings(changed),
		"before_after", beforeAfter}, extra...)
	store.History(data, "task_edited", actor, fields...)
	return changed, nil
}

// EditTask lets the owner change what a task says, who does and accepts it, where it sits on the map and what it
// waits for.
func EditTask(ctx context.Context, projectID string, taskID, actor, values, expectedUpdatedAt any) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	checked, err := taskValues(ctx, values)
	if err != nil {
		return nil, err
	}
	var result jsonval.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		task, err := store.Task(ctx, data, taskID)
		if err != nil {
			return err
		}
		if err := expected(task, expectedUpdatedAt, conflict(ctx, changedElsewhere)); err != nil {
			return err
		}
		if refs, ok := checked.Get("code_ref"); ok && refs != nil {
			if err := store.CheckCodeRef(ctx, tx, projectID, refs.([]any)); err != nil {
				return err
			}
			if checked.Value("no_code") == true {
				return invalid(ctx, "Give either a branch or no_code: a task that changes a repository has a branch.")
			}
		}
		changed, err := applyEdit(ctx, data, task, actor, checked)
		if err != nil {
			return err
		}
		result = task
		if len(changed) > 0 {
			return store.Save(tx, data)
		}
		return nil
	})
	return result, err
}

// ProposalFields are the fields another member may propose to change in a task; the owner accepts or rejects.
var ProposalFields = []string{"label", "description", "criteria", "labels", "priority", "anchors", "depends", "start",
	"due", "pulls", "checklist", "estimate", "related", "cycle"}

// MaxPendingProposals is the number of proposals a task keeps waiting for the owner.
const MaxPendingProposals = 20

// LinkPull lets the assignee pin a pull request to their task, so its state shows there while the work goes on. The
// task history keeps it as an edit of the field pulls.
func LinkPull(ctx context.Context, projectID string, taskID, actor, pullRequest any) (jsonval.Dict, error) {
	if _, _, ok := store.PullRefOf(pullRequest); !ok {
		return nil, invalid(ctx, "“{value}” is not a pull request. Give its address on GitHub or owner/name#number.",
			i18n.P{"value": jsonval.Slice(jsonval.Str(pullRequest), 0, 120)})
	}
	var result jsonval.Dict
	err := write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		task, err := store.OwnedTask(ctx, data, taskID, actor)
		if err != nil {
			return err
		}
		if task.Value("status") == "done" {
			return conflict(ctx, "The task is done.")
		}
		current, _ := task.Value("pulls").([]any)
		pulls, err := store.TaskPulls(ctx, append(append([]any{}, current...), pullRequest))
		if err != nil {
			return err
		}
		changed, err := applyEdit(ctx, data, task, actor, jsonval.NewDict("pulls", pulls))
		if err != nil {
			return err
		}
		result = task
		if len(changed) > 0 {
			return store.Save(tx, data)
		}
		return nil
	})
	return result, err
}

func taskProposal(ctx context.Context, task jsonval.Dict, proposalID any) (jsonval.Dict, error) {
	for _, item := range store.Dicts(store.List(task, "proposals")) {
		if jsonval.Equal(item.Value("id"), proposalID) {
			return item, nil
		}
	}
	return nil, notFound(ctx, "Proposal {id} not found.", i18n.P{"id": proposalID})
}

func limitedText(ctx context.Context, value any, label string, limit int) (string, error) {
	if !jsonval.Truthy(value) {
		value = ""
	}
	s, err := store.Text(ctx, value, label, false)
	if err != nil {
		return "", err
	}
	return jsonval.Slice(jsonval.Strip(s), 0, limit), nil
}

// ProposeTaskChange lets a member, usually an agent, propose new values of a task's fields. Nothing changes until
// the owner accepts; the proposal keeps the values it replaces, so a field changed in the meantime makes it outdated.
func ProposeTaskChange(ctx context.Context, projectID string, taskID, actor, values, reason any) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	why, err := limitedText(ctx, reason, "reason", 2000)
	if err != nil {
		return nil, err
	}
	d, ok := values.(jsonval.Dict)
	if ok {
		ok = d.Len() > 0
		for _, k := range d.Keys() {
			if !containsString(ProposalFields, k) {
				ok = false
			}
		}
	}
	if !ok {
		return nil, invalid(ctx, "A proposal changes some of these fields: {fields}.",
			i18n.P{"fields": strings.Join(ProposalFields, ", ")})
	}
	checked, err := taskValues(ctx, d)
	if err != nil {
		return nil, err
	}
	var result jsonval.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		task, err := store.Task(ctx, data, taskID)
		if err != nil {
			return err
		}
		if task.Value("status") == "done" {
			return conflict(ctx, "The task is done.")
		}
		if store.Has(checked, "anchors") {
			if err := checkAnchors(ctx, data, store.StrList(checked.Value("anchors"))); err != nil {
				return err
			}
		}
		if store.Has(checked, "depends") {
			if err := checkDepends(ctx, data, store.Str(task, "id"), store.StrList(checked.Value("depends"))); err != nil {
				return err
			}
		}
		if err := store.CheckRelated(ctx, data, store.Str(task, "id"), store.StrList(checked.Value("related"))); err != nil {
			return err
		}
		if err := checkPlan(ctx, data, task, checked); err != nil {
			return err
		}
		changes := ojson.NewObject()
		for _, field := range checked.Keys() {
			if v := checked.Value(field); !jsonval.Equal(v, task.Value(field)) {
				changes.Set(field, []any{task.Value(field), v})
			}
		}
		if changes.Len() == 0 {
			return invalid(ctx, "The proposal changes nothing: the task already says this.")
		}
		proposals := store.List(task, "proposals")
		pending := 0
		for _, item := range store.Dicts(proposals) {
			if item.Value("state") == "pending" {
				pending++
			}
		}
		if pending >= MaxPendingProposals {
			return conflict(ctx, "This task already has {count} proposals waiting for the owner.", i18n.P{"count": pending})
		}
		proposal := jsonval.NewDict("id", "tp-"+store.UUIDHex()[:10], "author", actor, "time", store.Now(), "changes", changes,
			"state", "pending")
		if why != "" {
			proposal.Set("reason", why)
		}
		if !store.Has(task, "proposals") {
			task.Set("proposals", []any{})
		}
		task.Set("proposals", append(store.List(task, "proposals"), proposal))
		fields := []any{"task_id", task.Value("id"), "label", task.Value("label"), "proposal_id", proposal.Value("id"),
			"fields", jsonval.Strings(changes.Keys())}
		if why != "" {
			fields = append(fields, "reason", why)
		}
		store.History(data, "task_change_proposed", actor, fields...)
		result = proposal
		return store.Save(tx, data)
	})
	return result, err
}

// DecideTaskChange lets the owner accept a proposal (its values are written as an edit by the owner, naming the
// author) or reject it with an optional note. A proposal whose fields changed since it was made cannot be accepted.
func DecideTaskChange(ctx context.Context, projectID string, taskID, proposalID, actor any, accept bool, note any) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	text, err := limitedText(ctx, note, "note", 2000)
	if err != nil {
		return nil, err
	}
	var result jsonval.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		task, err := store.Task(ctx, data, taskID)
		if err != nil {
			return err
		}
		proposal, err := taskProposal(ctx, task, proposalID)
		if err != nil {
			return err
		}
		if proposal.Value("state") != "pending" {
			return conflict(ctx, "This proposal was already decided.")
		}
		changes, _ := proposal.Value("changes").(jsonval.Dict)
		if changes == nil {
			changes = ojson.NewObject()
		}
		if accept {
			var stale []string
			values := ojson.NewObject()
			for _, field := range changes.Keys() {
				pair, _ := changes.Value(field).([]any)
				var before, after any
				if len(pair) == 2 {
					before, after = pair[0], pair[1]
				}
				if !jsonval.Equal(task.Value(field), before) {
					stale = append(stale, field)
				}
				values.Set(field, after)
			}
			if len(stale) > 0 {
				return conflict(ctx, "The task changed since the proposal was made ({fields}). Ask for a new one.",
					i18n.P{"fields": strings.Join(stale, ", ")})
			}
			if _, err := applyEdit(ctx, data, task, actor, values, "proposed_by", proposal.Value("author"),
				"proposal_id", proposalID); err != nil {
				return err
			}
		}
		state := "rejected"
		if accept {
			state = "accepted"
		}
		proposal.Set("state", state)
		proposal.Set("decided_by", actor)
		proposal.Set("decided_at", store.Now())
		if text != "" {
			proposal.Set("note", text)
		}
		event := "task_change_rejected"
		if accept {
			event = "task_change_accepted"
		}
		fields := []any{"task_id", task.Value("id"), "label", task.Value("label"), "proposal_id", proposalID,
			"author", proposal.Value("author")}
		if text != "" {
			fields = append(fields, "note", text)
		}
		store.History(data, event, actor, fields...)
		result = task
		return store.Save(tx, data)
	})
	return result, err
}

// MoveTask is a card moved on the board: to another column, to another place in the order, or both.
//
// Moving a result from To review to Done accepts it, and back to In progress asks for changes with the feedback.
// Only an assignee submits a result, so no card moves into To review, and a move closes a task only by accepting
// its result: CloseTask closes it with the owner's own result. Done reopens into any open column but To review.
//
// Any open task but one waiting for review can be canceled: work that will not be done. The feedback is the reason,
// and duplicateOf names the task that does the same work. A canceled task reopens into any open column but To review.
func MoveTask(ctx context.Context, projectID string, taskID, actor, status, before, feedback, duplicateOf, expectedUpdatedAt any) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	if !jsonval.Truthy(feedback) {
		feedback = ""
	}
	text, err := store.Text(ctx, feedback, "feedback", false)
	if err != nil {
		return nil, err
	}
	if status != nil {
		if s, ok := status.(string); !ok || !store.TaskStates[s] {
			return nil, invalid(ctx, "Unknown task status.")
		}
	}
	if before != nil {
		if _, err := store.ID(ctx, before); err != nil {
			return nil, err
		}
	}
	duplicate := ""
	if duplicateOf != nil && duplicateOf != "" {
		if duplicate, err = store.ID(ctx, duplicateOf); err != nil {
			return nil, err
		}
	}
	canceled := false
	var result jsonval.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		task, err := store.Task(ctx, data, taskID)
		if err != nil {
			return err
		}
		if err := expected(task, expectedUpdatedAt, conflict(ctx, changedElsewhere)); err != nil {
			return err
		}
		if jsonval.Equal(before, task.Value("id")) {
			before = nil
		}
		previous := task.Value("status")
		target := status
		if !jsonval.Truthy(target) {
			target = previous
		}
		if duplicate != "" {
			if target != "canceled" || previous == "canceled" {
				return invalid(ctx, "Only a task moved to Canceled is marked as a duplicate.")
			}
			if duplicate == store.Str(task, "id") {
				return invalid(ctx, "A task cannot be a duplicate of itself.")
			}
			if !store.Has(store.Index(store.List(data, "tasks")), duplicate) {
				return invalid(ctx, "The task it duplicates does not exist: {id}.", i18n.P{"id": duplicate})
			}
		}
		if !jsonval.Equal(target, previous) {
			switch {
			case previous == "review":
				if target != "done" && target != "in_progress" {
					return conflict(ctx, "A result waits for review: accept it or ask for changes.")
				}
				decision := "request_changes"
				if target == "done" {
					decision = "accept"
				}
				if err := review(ctx, tx, data, task, actor, decision, text); err != nil {
					return err
				}
			case target == "review":
				return conflict(ctx, "Only the assignee submits a result for review.")
			case target == "done":
				return conflict(ctx, "A person closes a task by accepting its result in To review, or with a result of their own in the task window.")
			case target == "canceled":
				if previous == "done" {
					return conflict(ctx, "A task that is done cannot be canceled. Reopen it first.")
				}
				now := store.Now()
				task.Set("status", target)
				task.Set("canceled_by", actor)
				task.Set("canceled_at", now)
				task.Set("updated_at", now)
				fields := []any{"task_id", task.Value("id"), "label", task.Value("label"), "before", previous}
				if duplicate != "" {
					task.Set("duplicate_of", duplicate)
					fields = append(fields, "duplicate_of", duplicate)
				}
				if reason := jsonval.Strip(text); reason != "" {
					fields = append(fields, "reason", reason)
				}
				store.History(data, "task_canceled", actor, fields...)
				canceled = true
			default:
				if target == "in_progress" {
					if !jsonval.Truthy(task.Value("owner")) {
						return conflict(ctx, "Assign the task to someone before it moves to In progress.")
					}
					if err := store.Prerequisites(ctx, data, task); err != nil {
						return err
					}
				}
				event := "task_updated"
				if store.TaskClosed(previous) {
					event = "task_reopened"
					for _, field := range []string{"accepted_by", "accepted_at", "closed_by_owner", "canceled_by", "canceled_at", "duplicate_of"} {
						task.Delete(field)
					}
				}
				task.Set("status", target)
				task.Set("updated_at", store.Now())
				store.History(data, event, actor, "task_id", task.Value("id"), "label", task.Value("label"),
					"before", previous, "after", target)
			}
		}
		if err := place(ctx, data, task, before); err != nil {
			return err
		}
		result = task
		return store.Save(tx, data)
	})
	if err == nil && canceled {
		// a canceled task takes its plan back: what it planned will not be built (TEN-72)
		takeBackPlan(ctx, projectID, result.Value("id"), false)
	}
	return result, err
}

// takeBackPlan takes back the approved plans of a canceled or deleted task (store.RevertTaskPlans) and says on the
// task what happened, also a failure: as a comment on a canceled task, as an event of the history of a deleted one,
// which the trash keeps and a restored task shows (TEN-72).
func takeBackPlan(ctx context.Context, projectID string, taskID any, deleted bool) {
	done, kept, rerr := store.RevertTaskPlans(ctx, projectID, taskID, "Tenetmap")
	short := func(ids []string) string {
		out := make([]string, len(ids))
		for i, id := range ids {
			out[i] = id
			if len(id) > 8 {
				out[i] = id[:8]
			}
		}
		return strings.Join(out, ", ")
	}
	var notes []string
	if len(done) > 0 {
		notes = append(notes, t(ctx, "The plan of the task was taken back from the System: {drafts}.", i18n.P{"drafts": short(done)}))
	}
	if len(kept) > 0 {
		notes = append(notes, t(ctx, "Not taken back, as everything it changed was changed again since: {drafts}.", i18n.P{"drafts": short(kept)}))
	}
	if rerr != nil {
		fmt.Fprintf(os.Stderr, "taking back the plan of task %v: %v\n", taskID, rerr)
		notes = append(notes, t(ctx, "Taking back the plan of the task failed: {error}. Check the System and undo it by hand.", i18n.P{"error": rerr.Error()}))
	}
	if len(notes) == 0 {
		return
	}
	text := strings.Join(notes, " ")
	var err error
	if deleted {
		err = write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
			store.History(data, "task_comment", "Tenetmap", "task_id", taskID, "comment", text, "kind", "decision",
				"comment_id", "c-"+store.UUIDHex()[:12])
			return store.Save(tx, data)
		})
	} else {
		_, err = store.CommentTask(ctx, projectID, taskID, "Tenetmap", text, store.Comment{Kind: "decision"})
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "noting the plan of task %v: %v\n", taskID, err)
	}
}

// CloseTask is the owner closing an open task in any state with a result of their own: work done outside MCP, or
// by an agent that no longer runs. The result is required and replaces the task's result; the task_accepted event
// carries it with closed_by_owner, the status before and who closed it. Only a person's request from the app reaches
// it: the server refuses an agent's key before this (Server.task), and MCP has no tool for it.
func CloseTask(ctx context.Context, projectID string, taskID, actor, result, expectedUpdatedAt any) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	if !jsonval.Truthy(result) {
		result = ""
	}
	text, err := store.Text(ctx, result, "result", false)
	if err != nil {
		return nil, err
	}
	text = jsonval.Strip(text)
	if text == "" {
		return nil, invalid(ctx, "Write the result the task closes with.")
	}
	var out jsonval.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		task, err := store.Task(ctx, data, taskID)
		if err != nil {
			return err
		}
		if err := expected(task, expectedUpdatedAt, conflict(ctx, changedElsewhere)); err != nil {
			return err
		}
		previous := task.Value("status")
		if store.TaskClosed(previous) {
			return conflict(ctx, "This task is already closed.")
		}
		if err := noWaitingDrafts(ctx, tx, data, task); err != nil {
			return err
		}
		now := store.Now()
		task.Set("status", "done")
		task.Set("result", text)
		task.Set("accepted_by", actor)
		task.Set("accepted_at", now)
		task.Set("closed_by_owner", true)
		task.Set("updated_at", now)
		task.Delete("review_feedback")
		store.History(data, "task_accepted", actor, "task_id", task.Value("id"), "label", task.Value("label"),
			"before", previous, "after", "done", "result", text, "closed_by_owner", true)
		out = task
		return store.Save(tx, data)
	})
	return out, err
}

// DeleteTask removes a task the owner no longer wants. Tasks that require it must drop it first.
func DeleteTask(ctx context.Context, projectID string, taskID, actor, expectedUpdatedAt any) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	var result jsonval.Dict
	err := write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		task, err := store.Task(ctx, data, taskID)
		if err != nil {
			return err
		}
		if err := expected(task, expectedUpdatedAt, conflict(ctx, changedElsewhere)); err != nil {
			return err
		}
		id := store.Str(task, "id")
		var dependents []string
		var subtasks []string
		kept := []any{}
		for _, item := range store.Dicts(store.List(data, "tasks")) {
			if containsString(store.StrList(item.Value("depends")), id) {
				dependents = append(dependents, store.Str(item, "id"))
			}
			if store.Str(item, "parent") == id {
				subtasks = append(subtasks, store.Str(item, "id"))
			}
			if item != task {
				kept = append(kept, item)
			}
		}
		if len(dependents) > 0 {
			return conflict(ctx, "These tasks require this one: {tasks}. Remove it from their prerequisites first.",
				i18n.P{"tasks": strings.Join(dependents, ", ")})
		}
		if len(subtasks) > 0 {
			return conflict(ctx, "These tasks are its subtasks: {tasks}. Delete them first.",
				i18n.P{"tasks": strings.Join(subtasks, ", ")})
		}
		data.Set("tasks", kept)
		// No other task keeps pointing at it as related or as the task it duplicates.
		for _, item := range store.Dicts(kept) {
			keepRelated(item, func(other string) bool { return other != id })
			if store.Str(item, "duplicate_of") == id {
				item.Delete("duplicate_of")
			}
		}
		// The trash keeps a deleted task for TrashDays days, so the owner can restore it.
		now := store.Now()
		cutoff := time.Now().UTC().Add(-TrashDays*24*time.Hour).Format("2006-01-02T15:04:05.000") + "+00:00"
		trash := []any{}
		for _, item := range store.Dicts(store.List(data, "trash")) {
			if jsonval.Str(getOr(item, "deleted_at", "")) >= cutoff {
				trash = append(trash, item)
			}
		}
		deleted := store.CopyDict(task)
		deleted.Set("deleted_at", now)
		deleted.Set("deleted_by", actor)
		data.Set("trash", append(trash, deleted))
		// The event keeps what the report of an iteration replays once the trash lets the task go (cycleDays in
		// src/projects/projects.mjs): its status, iteration and estimate, the last two only when the task has them.
		fields := []any{"task_id", id, "label", task.Value("label"), "status", task.Value("status")}
		for _, field := range []string{"cycle", "estimate"} {
			if value := task.Value(field); value != nil && value != "" {
				fields = append(fields, field, value)
			}
		}
		store.History(data, "task_deleted", actor, fields...)
		result = jsonval.NewDict("deleted", id)
		return store.Save(tx, data)
	})
	if err == nil {
		// a deleted task takes its plan back like a canceled one (the owner's decision, TEN-72)
		takeBackPlan(ctx, projectID, taskID, true)
	}
	return result, err
}

// keepRelated keeps the related tasks of a task for which keep is true, and leaves the field out when none is left.
func keepRelated(task jsonval.Dict, keep func(id string) bool) {
	if !store.Has(task, "related") {
		return
	}
	related := []any{}
	for _, id := range store.StrList(task.Value("related")) {
		if keep(id) {
			related = append(related, id)
		}
	}
	if len(related) > 0 {
		task.Set("related", related)
	} else {
		task.Delete("related")
	}
}

func getOr(d jsonval.Dict, key string, def any) any {
	if v, ok := d.Get(key); ok {
		return v
	}
	return def
}

// RestoreTask brings a deleted task back from the trash. Map elements, prerequisites, related tasks, its cycle and its
// milestone that are gone meanwhile are left out, and so is its iteration when that was completed meanwhile and the
// task is not finished (with a task_edited event of the cycle after the task_restored one); a task with no element
// left on the map cannot come back, unless the project allows free tasks.
func RestoreTask(ctx context.Context, projectID string, taskID, actor any) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	var result jsonval.Dict
	err := write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		trash := store.Dicts(anyList(getOr(data, "trash", []any{})))
		var found jsonval.Dict
		for _, item := range trash {
			if jsonval.Equal(item.Value("id"), taskID) {
				found = item
			}
		}
		if found == nil {
			return notFound(ctx, "Task {id} is not in the trash.", i18n.P{"id": taskID})
		}
		task := store.CopyDict(found)
		for _, field := range []string{"tasks", "nodes", "edges"} {
			for _, item := range store.Dicts(store.List(data, field)) {
				if jsonval.Equal(item.Value("id"), taskID) {
					return conflict(ctx, "Another task or System element has this ID now.")
				}
			}
		}
		elements := elementsOf(data)
		tasks := store.Index(store.List(data, "tasks"))
		anchors := []any{}
		for _, k := range store.StrList(getOr(task, "anchors", []any{})) {
			if store.AnchorExists(elements, k) {
				anchors = append(anchors, k)
			}
		}
		task.Set("anchors", anchors)
		if len(anchors) == 0 && !store.FreeTasks(data) {
			return conflict(ctx, "The System elements of this task are gone, so it cannot come back.")
		}
		depends := []any{}
		for _, k := range store.StrList(getOr(task, "depends", []any{})) {
			if store.Has(tasks, k) {
				depends = append(depends, k)
			}
		}
		task.Set("depends", depends)
		keepRelated(task, func(id string) bool { return store.Has(tasks, id) })
		if duplicate := store.Str(task, "duplicate_of"); duplicate != "" && !store.Has(tasks, duplicate) {
			task.Delete("duplicate_of")
		}
		if parent := store.Str(task, "parent"); parent != "" && !store.Has(tasks, parent) {
			task.Delete("parent") // the parent is gone meanwhile, so the task stands on its own again
		}
		// A cycle or milestone deleted while the task was in the trash is not brought back with it.
		for field, list := range map[string]string{"cycle": "cycles", "milestone": "milestones"} {
			if id := store.Str(task, field); id != "" && indexOf(store.Dicts(store.List(data, list)), id) < 0 {
				task.Delete(field)
			}
		}
		// Nor is an iteration completed meanwhile, for a task that is not finished: the close moved the iteration's
		// unfinished work on, and a completed iteration takes no more tasks (checkPlan). Unlike a deleted one, the
		// completed iteration keeps a report, which replays the history: an edit after the restore tells it the
		// task was in the iteration until then.
		left := ""
		if id := store.Str(task, "cycle"); id != "" && !store.TaskClosed(task.Value("status")) {
			cycles := store.Dicts(store.List(data, "cycles"))
			if at := indexOf(cycles, id); at >= 0 && store.CycleClosed(cycles[at]) {
				task.Delete("cycle")
				left = id
			}
		}
		for _, field := range []string{"deleted_at", "deleted_by", "rank"} {
			task.Delete(field)
		}
		task.Set("updated_at", store.Now())
		rest := []any{}
		for _, item := range trash {
			if !jsonval.Equal(item.Value("id"), taskID) {
				rest = append(rest, item)
			}
		}
		data.Set("trash", rest)
		data.Set("tasks", append(store.List(data, "tasks"), task))
		if err := place(ctx, data, task, nil); err != nil {
			return err
		}
		store.History(data, "task_restored", actor, "task_id", task.Value("id"), "label", task.Value("label"),
			"status", task.Value("status"))
		if left != "" {
			store.History(data, "task_edited", actor, "task_id", task.Value("id"), "label", task.Value("label"),
				"fields", []any{"cycle"}, "before_after", jsonval.NewDict("cycle", []any{left, nil}))
		}
		result = task
		return store.Save(tx, data)
	})
	return result, err
}

func anyList(v any) []any {
	l, _ := v.([]any)
	return l
}

// Comments: replies, @mentions of members, and the author's own corrections.

// AddComment adds a comment to a task's log, as a reply to another comment when replyTo names it. @Name mentions
// members.
func AddComment(ctx context.Context, projectID string, taskID, actor, comment, kind, minutes, replyTo any) (jsonval.Dict, error) {
	text, err := store.Text(ctx, comment, "comment", true)
	if err != nil {
		return nil, err
	}
	mentions, err := MentionsIn(ctx, text)
	if err != nil {
		return nil, err
	}
	return store.CommentTask(ctx, projectID, taskID, actor, comment, store.Comment{Kind: kind, Minutes: minutes,
		ReplyTo: replyTo, Mentions: mentions})
}

func ownComment(ctx context.Context, data jsonval.Dict, taskID, commentID, actor any) (jsonval.Dict, error) {
	task, err := store.Task(ctx, data, taskID)
	if err != nil {
		return nil, err
	}
	event, err := store.TaskComment(ctx, data, store.Str(task, "id"), commentID)
	if err != nil {
		return nil, err
	}
	if !jsonval.Equal(event.Value("actor"), actor) {
		return nil, forbidden(ctx, "Only the author of a comment can change it.")
	}
	if jsonval.Truthy(event.Value("deleted_at")) {
		return nil, conflict(ctx, "This comment was deleted.")
	}
	return event, nil
}

// EditComment lets the author correct a comment.
func EditComment(ctx context.Context, projectID string, taskID, commentID, actor, comment any) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	text, err := store.Text(ctx, comment, "comment", true)
	if err != nil {
		return nil, err
	}
	mentions, err := MentionsIn(ctx, text)
	if err != nil {
		return nil, err
	}
	var result jsonval.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		event, err := ownComment(ctx, data, taskID, commentID, actor)
		if err != nil {
			return err
		}
		event.Set("comment", jsonval.Strip(text))
		event.Set("edited_at", store.Now())
		if len(mentions) > 0 {
			event.Set("mentions", jsonval.Strings(mentions))
		} else {
			event.Delete("mentions")
		}
		result = event
		return store.Save(tx, data)
	})
	return result, err
}

// DeleteComment removes the text of a comment; the entry stays as “deleted”, so replies keep their place.
func DeleteComment(ctx context.Context, projectID string, taskID, commentID, actor any) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	var result jsonval.Dict
	err := write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		event, err := ownComment(ctx, data, taskID, commentID, actor)
		if err != nil {
			return err
		}
		event.Set("comment", "")
		event.Set("deleted_at", store.Now())
		event.Delete("mentions")
		result = event
		return store.Save(tx, data)
	})
	return result, err
}

// MentionStates are what a mentioned member marks a mention as. A mention is open, seen (they read it), answered
// (they replied in its thread) or done (they closed it without a reply). Agents check their mentions with
// list_mentions and mark them with ack_mention.
var MentionStates = []string{"seen", "done"}

// MentionState is where the mention of a member in history[index] stands.
func MentionState(history []jsonval.Dict, index int, memberName string) string {
	event := history[index]
	root := event.Value("reply_to")
	if !jsonval.Truthy(root) {
		root = event.Value("comment_id")
	}
	for _, later := range history[index+1:] {
		if later.Value("event") == "task_comment" && later.Value("actor") == memberName && !jsonval.Truthy(later.Value("deleted_at")) &&
			jsonval.Equal(later.Value("task_id"), event.Value("task_id")) && jsonval.Truthy(root) && jsonval.Equal(later.Value("reply_to"), root) {
			return "answered"
		}
	}
	states, _ := event.Value("mention_states").(jsonval.Dict)
	entry, _ := store.Get(states, memberName).(jsonval.Dict)
	if s, ok := store.Get(entry, "state").(string); ok && s != "" {
		return s
	}
	return "open"
}

func mentions(data jsonval.Dict, names map[string]bool, openOnly bool) []any {
	tasks := store.Index(store.List(data, "tasks"))
	history := store.Dicts(store.List(data, "history"))
	out := []any{}
	for index, event := range history {
		if event.Value("event") != "task_comment" || jsonval.Truthy(event.Value("deleted_at")) {
			continue
		}
		for _, n := range store.StrList(getOr(event, "mentions", []any{})) {
			if !names[n] {
				continue
			}
			state := MentionState(history, index, n)
			if openOnly && state != "open" && state != "seen" {
				continue
			}
			task := store.Item(tasks, jsonval.Str(event.Value("task_id")))
			var label, owner any
			status := any("deleted")
			if task != nil {
				label, status, owner = task.Value("label"), task.Value("status"), task.Value("owner")
			}
			out = append(out, jsonval.NewDict("project_id", data.Value("id"), "task_id", event.Value("task_id"),
				"task_label", label, "task_status", status, "task_owner", owner, "comment_id", event.Value("comment_id"),
				"reply_to", event.Value("reply_to"), "actor", event.Value("actor"), "time", event.Value("time"),
				"comment", event.Value("comment"), "member", n, "state", state, "answered", state == "answered"))
		}
	}
	return out
}

// newestFirst sorts entries of the history, given oldest first, newest first. Entries of the same time keep the
// history's order turned round, the later one first (TEN-150).
func newestFirst(items []any) {
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
		items[i], items[j] = items[j], items[i]
	}
	sort.SliceStable(items, func(i, j int) bool {
		return jsonval.Str(items[i].(jsonval.Dict).Value("time")) > jsonval.Str(items[j].(jsonval.Dict).Value("time"))
	})
}

// ListMentions lists the comments that mention a member, newest first, in one project or (projectID "") in every
// project the connection may read (scope "": all). openOnly keeps those still open or only seen: not answered in
// their thread, not done.
func ListMentions(ctx context.Context, projectID, memberName string, openOnly bool, scope string) ([]any, error) {
	ids := []string{projectID}
	if projectID == "" {
		ids = nil
		projects, err := store.Projects(ctx)
		if err != nil {
			return nil, err
		}
		for _, p := range projects {
			if scope == "" || p.Value("id") == scope {
				ids = append(ids, store.Str(p, "id"))
			}
		}
	}
	result := []any{}
	for _, id := range ids {
		data, err := store.MapData(ctx, id)
		if err != nil {
			return nil, err
		}
		result = append(result, mentions(data, map[string]bool{memberName: true}, openOnly)...)
	}
	newestFirst(result)
	return result, nil
}

// OpenAgentMentions are the open mentions of agent connections in a project, newest first, for the session hooks.
func OpenAgentMentions(ctx context.Context, projectID string) ([]any, error) {
	agents := map[string]bool{}
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		rows, err := store.Rows(tx, "SELECT name FROM members WHERE revoked IS NULL AND internal=0 AND kind='agent'")
		for _, r := range rows {
			agents[store.Str(r, "name")] = true
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	data, err := store.MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	found := mentions(data, agents, true)
	newestFirst(found)
	return found, nil
}

// AckMention lets the mentioned member mark a mention as seen (they are on it) or done (handled without a reply).
func AckMention(ctx context.Context, projectID string, taskID, commentID, actor, state any) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	if s, ok := state.(string); !ok || !containsString(MentionStates, s) {
		return nil, invalid(ctx, "A mention is marked as seen or done.")
	}
	var result jsonval.Dict
	err := write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		if _, err := store.Task(ctx, data, taskID); err != nil {
			return err
		}
		event, err := store.TaskComment(ctx, data, jsonval.Str(taskID), commentID)
		if err != nil {
			return err
		}
		mentioned := false
		for _, m := range anyList(getOr(event, "mentions", []any{})) {
			if jsonval.Equal(m, actor) {
				mentioned = true
			}
		}
		if !mentioned {
			return forbidden(ctx, "This comment does not mention you.")
		}
		states, ok := event.Value("mention_states").(jsonval.Dict)
		if !store.Has(event, "mention_states") {
			states, ok = ojson.NewObject(), true
			event.Set("mention_states", states)
		}
		if ok {
			states.Set(jsonval.Str(actor), jsonval.NewDict("state", state, "time", store.Now()))
		}
		result = jsonval.NewDict("comment_id", commentID, "member", actor, "state", state)
		return store.Save(tx, data)
	})
	return result, err
}

// AddChecklistItems appends items to a task's checklist: the owner in the app, or the task's assignee while the
// work goes on (an agent breaking the work into steps it can tick with check_item).
func AddChecklistItems(ctx context.Context, projectID string, taskID, actor, items any, owner bool) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	var list []any
	switch v := items.(type) {
	case string:
		list = []any{v}
	case []any:
		list = v
	default:
		return nil, invalid(ctx, "Give the texts of the checklist items to add.")
	}
	if len(list) == 0 {
		return nil, invalid(ctx, "Give the texts of the checklist items to add.")
	}
	var result jsonval.Dict
	err := write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		var task jsonval.Dict
		var err error
		if owner {
			task, err = store.Task(ctx, data, taskID)
		} else {
			task, err = store.OwnedTask(ctx, data, taskID, actor)
		}
		if err != nil {
			return err
		}
		if task.Value("status") == "done" && !owner {
			return conflict(ctx, "A person has already accepted the result of this task.")
		}
		merged := append(append([]any{}, anyList(getOr(task, "checklist", []any{}))...), list...)
		checklist, err := store.TaskChecklist(ctx, merged)
		if err != nil {
			return err
		}
		task.Set("checklist", checklist)
		task.Set("updated_at", store.Now())
		store.History(data, "task_checklist_added", actor, "task_id", task.Value("id"), "label", task.Value("label"),
			"items", list, "count", int64(len(list)))
		result = task
		return store.Save(tx, data)
	})
	return result, err
}

// CheckItem ticks or unticks one item of a task's checklist: the owner (owner true), or the task's assignee.
func CheckItem(ctx context.Context, projectID string, taskID, actor, itemID, done any, owner bool) (jsonval.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	flag, ok := done.(bool)
	if !ok {
		return nil, invalid(ctx, "done is true or false.")
	}
	var result jsonval.Dict
	err := write(ctx, projectID, func(tx *store.Tx, data jsonval.Dict) error {
		task, err := store.Task(ctx, data, taskID)
		if err != nil {
			return err
		}
		if !owner && !jsonval.Equal(task.Value("owner"), actor) {
			return forbidden(ctx, "Only the assignee can update this task.")
		}
		if task.Value("status") == "done" && !owner {
			return conflict(ctx, "A person has already accepted the result of this task.")
		}
		var item jsonval.Dict
		for _, x := range store.Dicts(anyList(getOr(task, "checklist", []any{}))) {
			if jsonval.Equal(x.Value("id"), itemID) {
				item = x
				break
			}
		}
		if item == nil {
			return notFound(ctx, "Checklist item {id} not found.", i18n.P{"id": itemID})
		}
		result = task
		if jsonval.Equal(item.Value("done"), flag) {
			return nil
		}
		item.Set("done", flag)
		task.Set("updated_at", store.Now())
		store.History(data, "task_checked", actor, "task_id", task.Value("id"), "item_id", itemID, "text", item.Value("text"),
			"done", flag)
		return store.Save(tx, data)
	})
	return result, err
}

// taskBrief names another task: its ID, label (the ID when it has none) and status.
func taskBrief(task jsonval.Dict) jsonval.Dict {
	label := task.Value("label")
	if !jsonval.Truthy(label) {
		label = task.Value("id")
	}
	return jsonval.NewDict("id", task.Value("id"), "label", label, "status", task.Value("status"))
}

// taskRelations are the tasks linked to a task: blocks (the tasks that depend on it), related (the tasks it names
// and the tasks that name it, each once) and duplicated_by (tasks canceled as its duplicates), each only when it is
// not empty.
func taskRelations(data, task jsonval.Dict) jsonval.Dict {
	id := store.Str(task, "id")
	index := store.Index(store.List(data, "tasks"))
	var blocks, related, duplicatedBy []any
	seen := map[string]bool{id: true}
	relate := func(other jsonval.Dict) {
		if other != nil && !seen[store.Str(other, "id")] {
			seen[store.Str(other, "id")] = true
			related = append(related, taskBrief(other))
		}
	}
	for _, other := range store.StrList(task.Value("related")) {
		relate(store.Item(index, other))
	}
	for _, other := range store.Dicts(store.List(data, "tasks")) {
		if containsString(store.StrList(other.Value("depends")), id) {
			blocks = append(blocks, taskBrief(other))
		}
		if containsString(store.StrList(other.Value("related")), id) {
			relate(other)
		}
		if store.Str(other, "duplicate_of") == id {
			duplicatedBy = append(duplicatedBy, taskBrief(other))
		}
	}
	relations := ojson.NewObject()
	for _, r := range []struct {
		name  string
		items []any
	}{{"blocks", blocks}, {"related", related}, {"duplicated_by", duplicatedBy}} {
		if len(r.items) > 0 {
			relations.Set(r.name, r.items)
		}
	}
	return relations
}

// GetTask is one task with the map elements it is pinned to, its history and any rules changed under it.
func GetTask(ctx context.Context, projectID string, taskID any) (jsonval.Dict, error) {
	data, err := store.MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	task, err := store.Task(ctx, data, taskID)
	if err != nil {
		return nil, err
	}
	elements := elementsOf(data)
	anchors := []any{}
	for _, k := range store.StrList(getOr(task, "anchors", []any{})) {
		key := store.AnchorElement(elements, k) // an element of the System also by its anchor unit:<address>
		entry := jsonval.NewDict("id", k, "label", k)
		if element := store.Item(elements, key); key != "" && element != nil {
			if label := element.Value("label"); jsonval.Truthy(label) {
				entry.Set("label", label)
			}
		} else if !store.IsUnitAnchor(k) {
			continue
		}
		if store.IsUnitAnchor(k) {
			entry.Set("kind", "unit")
		}
		anchors = append(anchors, entry)
	}
	history := []any{}
	for _, event := range store.Dicts(store.List(data, "history")) {
		if jsonval.Equal(event.Value("task_id"), task.Value("id")) {
			history = append(history, event)
		}
	}
	result := jsonval.NewDict("project_id", projectID, "revision", data.Value("revision"), "task", task, "anchors", anchors,
		"history", history)
	tasks := store.Index(store.List(data, "tasks"))
	if parent := store.Item(tasks, store.Str(task, "parent")); parent != nil {
		result.Set("parent_task", taskBrief(parent))
	}
	subtasks := []any{}
	for _, t := range store.Dicts(store.List(data, "tasks")) {
		if store.Str(t, "parent") != store.Str(task, "id") {
			continue
		}
		label := t.Value("label")
		if !jsonval.Truthy(label) {
			label = t.Value("id")
		}
		subtasks = append(subtasks, jsonval.NewDict("id", t.Value("id"), "label", label, "status", t.Value("status"),
			"owner", t.Value("owner")))
	}
	if len(subtasks) > 0 {
		result.Set("subtasks", subtasks)
	}
	if relations := taskRelations(data, task); relations.Len() > 0 {
		result.Set("relations", relations)
	}
	drift, err := store.TaskDrift(ctx, data, task)
	if err != nil {
		return nil, err
	}
	if len(drift) > 0 {
		result.Set("rules_drift", drift)
	}
	return result, nil
}

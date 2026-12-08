package team

import (
	"context"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// Tasks: the owner's side. Agents create, claim and submit tasks over MCP (store); the owner decides.

func review(ctx context.Context, data, task py.Dict, actor any, decision string, feedback string) error {
	feedback = py.Strip(feedback)
	if decision != "accept" && decision != "request_changes" {
		return invalid(ctx, "Unknown decision on a result.")
	}
	if decision == "request_changes" && feedback == "" {
		return invalid(ctx, "Write what needs to change.")
	}
	if task.Value("status") != "review" {
		return conflict(ctx, "This task does not wait for review. Refresh the view.")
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

func expected(task py.Dict, expectedUpdatedAt any, err error) error {
	if expectedUpdatedAt != nil && !py.Equal(task.Value("updated_at"), expectedUpdatedAt) {
		return err
	}
	return nil
}

// write runs fn on a project document in a write transaction; fn saves the document when it changed it.
func write(ctx context.Context, projectID string, fn func(tx *store.Tx, data py.Dict) error) error {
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
func ReviewTask(ctx context.Context, projectID string, taskID, actor, decision, feedback, expectedUpdatedAt any) (py.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	text, err := store.Text(ctx, feedback, "feedback", false)
	if err != nil {
		return nil, err
	}
	var result py.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data py.Dict) error {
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
		if err := review(ctx, data, task, actor, d, text); err != nil {
			return err
		}
		result = task
		return store.Save(tx, data)
	})
	return result, err
}

// The owner's board: tasks added, edited, moved between columns and reordered by a person in the app. A person
// still closes a task only by accepting its result, and only an assignee submits a result.

// TaskEditFields are the fields the owner edits on the board.
var TaskEditFields = []string{"label", "description", "criteria", "owner", "reviewer", "anchors", "depends", "priority",
	"labels", "checklist", "start", "due", "pulls"}

// shortFields keep their old and new values in a task_edited event (in before_after: "changes" is the diff of a
// map proposal, which the board does not get). Long texts and lists of steps only name the field.
var shortFields = map[string]bool{"label": true, "owner": true, "reviewer": true, "priority": true, "labels": true,
	"start": true, "due": true, "anchors": true, "depends": true, "pulls": true}

// TrashDays is how long the trash keeps a deleted task.
const TrashDays = 30

const changedElsewhere = "Someone changed this task in the meantime. Look at it again and repeat the change."

func person(ctx context.Context, value any, kind string) (any, error) {
	if value == nil || value == "" {
		return nil, nil
	}
	return MemberName(ctx, value, kind)
}

func checkDepends(ctx context.Context, data py.Dict, taskID string, depends []string) error {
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

func elementsOf(data py.Dict) *ojson.Object {
	return store.Index(append(append([]any{}, store.List(data, "nodes")...), store.List(data, "edges")...))
}

func checkAnchors(ctx context.Context, data py.Dict, anchors []string) error {
	if len(anchors) == 0 {
		return invalid(ctx, "Pin the task to at least one element of the map.")
	}
	elements := elementsOf(data)
	var unknown []string
	for _, a := range anchors {
		if !store.AnchorExists(elements, a) {
			unknown = append(unknown, a)
		}
	}
	if len(unknown) > 0 {
		return invalid(ctx, "These elements are not on the map: {ids}.", i18n.P{"ids": strings.Join(unknown, ", ")})
	}
	return nil
}

func orEmptyList(v any) any {
	if !py.Truthy(v) {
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
func taskValues(ctx context.Context, values any) (py.Dict, error) {
	d, ok := values.(py.Dict)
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
			out = py.Strip(s)
		case "description", "criteria":
			if !py.Truthy(value) {
				value = ""
			}
			var s string
			s, err = store.Text(ctx, value, field, false)
			if s = py.Strip(s); s != "" {
				out = s
			}
		case "owner":
			out, err = person(ctx, value, "")
		case "reviewer":
			out, err = person(ctx, value, "human")
		case "anchors", "depends":
			var ids []string
			ids, err = store.IDs(ctx, orEmptyList(value))
			out = py.Strings(ids)
		case "priority":
			if py.Truthy(value) {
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
		case "start", "due":
			if py.Truthy(value) {
				out, err = store.TaskDate(ctx, value, field)
			}
		case "pulls":
			var l []any
			l, err = store.TaskPulls(ctx, orEmptyList(value))
			out = nilIfEmpty(l)
		}
		if err != nil {
			return nil, err
		}
		result.Set(field, out)
	}
	return result, nil
}

var taskNumber = regexp.MustCompile(`^T-(\d+)$`)

// newTaskID is the next free T-<n>. IDs of deleted tasks stay taken: the history still names them, and a new task
// must not inherit their events.
func newTaskID(data py.Dict) string {
	taken := map[string]bool{}
	for _, field := range []string{"tasks", "nodes", "edges"} {
		for _, item := range store.Dicts(store.List(data, field)) {
			taken[store.Str(item, "id")] = true
		}
	}
	for _, event := range store.Dicts(store.List(data, "history")) {
		if s, ok := event.Value("task_id").(string); ok {
			taken[s] = true
		}
	}
	number := int64(0)
	for k := range taken {
		if m := taskNumber.FindStringSubmatch(k); m != nil {
			if n, err := strconv.ParseInt(m[1], 10, 64); err == nil && n > number {
				number = n
			}
		}
	}
	number++
	for taken["T-"+strconv.FormatInt(number, 10)] {
		number++
	}
	return "T-" + strconv.FormatInt(number, 10)
}

// place puts a task right before another one in the board's order, or at the end of its column.
func place(ctx context.Context, data, task py.Dict, before any) error {
	var order []py.Dict
	for _, item := range store.Dicts(store.TaskQueue(store.List(data, "tasks"))) {
		if item != task {
			order = append(order, item)
		}
	}
	index := -1
	if before != nil {
		for i, item := range order {
			if py.Equal(item.Value("id"), before) {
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
			if py.Equal(item.Value("status"), task.Value("status")) {
				last = i
			}
		}
		if last >= 0 {
			index = last + 1
		} else {
			index = len(order)
		}
	}
	order = append(order[:index], append([]py.Dict{task}, order[index:]...)...)
	for rank, item := range order {
		item.Set("rank", int64(rank+1))
	}
	return nil
}

// SetBoard stores the owner's work-in-progress limits. wip maps a column to its limit, which the board shows;
// wipPerOwner caps the tasks one assignee has in progress, and claim_task refuses one more.
func SetBoard(ctx context.Context, projectID string, actor, wip, wipPerOwner any) (py.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	if !py.Truthy(wip) {
		wip = ojson.NewObject()
	}
	limits, ok := wip.(py.Dict)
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
		if n, ok := py.Int(value); !ok || n < 1 || n > 99 {
			return nil, invalid(ctx, "A limit is a whole number from 1 to 99.")
		}
	}
	var result py.Dict
	err := write(ctx, projectID, func(tx *store.Tx, data py.Dict) error {
		kept := ojson.NewObject()
		for _, k := range limits.Keys() {
			if py.Truthy(limits.Value(k)) {
				kept.Set(k, limits.Value(k))
			}
		}
		data.Set("board", py.NewDict("wip", kept, "wip_per_owner", wipPerOwner))
		result = store.BoardSettings(data)
		return store.Save(tx, data)
	})
	return result, err
}

// AddTask adds a task the owner made on the board. It gets the next free ID T-<n> and joins the end of To do, or
// the place before another task. values holds the other fields of TaskEditFields, in the order given.
func AddTask(ctx context.Context, projectID string, actor, label, anchors, before any, values py.Dict) (py.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	all := py.NewDict("label", label, "anchors", anchors)
	if values != nil {
		for _, k := range values.Keys() {
			all.Set(k, values.Value(k))
		}
	}
	checked, err := taskValues(ctx, all)
	if err != nil {
		return nil, err
	}
	var result py.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data py.Dict) error {
		anchorIDs := store.StrList(checked.Value("anchors"))
		if err := checkAnchors(ctx, data, anchorIDs); err != nil {
			return err
		}
		taskID := newTaskID(data)
		depends := orEmptyList(checked.Value("depends"))
		if err := checkDepends(ctx, data, taskID, store.StrList(depends)); err != nil {
			return err
		}
		task := py.NewDict("id", taskID, "label", checked.Value("label"), "status", "todo", "owner", checked.Value("owner"),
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
func applyEdit(ctx context.Context, data, task py.Dict, actor any, values py.Dict, extra ...any) ([]string, error) {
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
	status := task.Value("status")
	if store.Has(values, "owner") && !py.Truthy(values.Value("owner")) && (status == "in_progress" || status == "review") {
		return nil, conflict(ctx, "A task in progress needs an assignee. Move it back to To do first.")
	}
	start, due := task.Value("start"), task.Value("due")
	if v, ok := values.Get("start"); ok {
		start = v
	}
	if v, ok := values.Get("due"); ok {
		due = v
	}
	if py.Truthy(start) && py.Truthy(due) && py.Str(start) > py.Str(due) {
		return nil, invalid(ctx, "The start cannot come after the due date.")
	}
	var changed []string
	for _, field := range TaskEditFields {
		if v, ok := values.Get(field); ok && !py.Equal(v, task.Value(field)) {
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
	fields := append([]any{"task_id", task.Value("id"), "label", task.Value("label"), "fields", py.Strings(changed),
		"before_after", beforeAfter}, extra...)
	store.History(data, "task_edited", actor, fields...)
	return changed, nil
}

// EditTask lets the owner change what a task says, who does and accepts it, where it sits on the map and what it
// waits for.
func EditTask(ctx context.Context, projectID string, taskID, actor, values, expectedUpdatedAt any) (py.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	checked, err := taskValues(ctx, values)
	if err != nil {
		return nil, err
	}
	var result py.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data py.Dict) error {
		task, err := store.Task(ctx, data, taskID)
		if err != nil {
			return err
		}
		if err := expected(task, expectedUpdatedAt, conflict(ctx, changedElsewhere)); err != nil {
			return err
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
	"due", "pulls"}

// MaxPendingProposals is the number of proposals a task keeps waiting for the owner.
const MaxPendingProposals = 20

// LinkPull lets the assignee pin a pull request to their task, so its state shows there while the work goes on. The
// task history keeps it as an edit of the field pulls.
func LinkPull(ctx context.Context, projectID string, taskID, actor, pullRequest any) (py.Dict, error) {
	if _, _, ok := store.PullRefOf(pullRequest); !ok {
		return nil, invalid(ctx, "“{value}” is not a pull request. Give its address on GitHub or owner/name#number.",
			i18n.P{"value": py.Slice(py.Str(pullRequest), 0, 120)})
	}
	var result py.Dict
	err := write(ctx, projectID, func(tx *store.Tx, data py.Dict) error {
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
		changed, err := applyEdit(ctx, data, task, actor, py.NewDict("pulls", pulls))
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

func taskProposal(ctx context.Context, task py.Dict, proposalID any) (py.Dict, error) {
	for _, item := range store.Dicts(store.List(task, "proposals")) {
		if py.Equal(item.Value("id"), proposalID) {
			return item, nil
		}
	}
	return nil, notFound(ctx, "Proposal {id} not found.", i18n.P{"id": proposalID})
}

func limitedText(ctx context.Context, value any, label string, limit int) (string, error) {
	if !py.Truthy(value) {
		value = ""
	}
	s, err := store.Text(ctx, value, label, false)
	if err != nil {
		return "", err
	}
	return py.Slice(py.Strip(s), 0, limit), nil
}

// ProposeTaskChange lets a member, usually an agent, propose new values of a task's fields. Nothing changes until
// the owner accepts; the proposal keeps the values it replaces, so a field changed in the meantime makes it outdated.
func ProposeTaskChange(ctx context.Context, projectID string, taskID, actor, values, reason any) (py.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	why, err := limitedText(ctx, reason, "reason", 2000)
	if err != nil {
		return nil, err
	}
	d, ok := values.(py.Dict)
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
	var result py.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data py.Dict) error {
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
		changes := ojson.NewObject()
		for _, field := range checked.Keys() {
			if v := checked.Value(field); !py.Equal(v, task.Value(field)) {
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
		proposal := py.NewDict("id", "tp-"+store.UUIDHex()[:10], "author", actor, "time", store.Now(), "changes", changes,
			"state", "pending")
		if why != "" {
			proposal.Set("reason", why)
		}
		if !store.Has(task, "proposals") {
			task.Set("proposals", []any{})
		}
		task.Set("proposals", append(store.List(task, "proposals"), proposal))
		fields := []any{"task_id", task.Value("id"), "label", task.Value("label"), "proposal_id", proposal.Value("id"),
			"fields", py.Strings(changes.Keys())}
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
func DecideTaskChange(ctx context.Context, projectID string, taskID, proposalID, actor any, accept bool, note any) (py.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	text, err := limitedText(ctx, note, "note", 2000)
	if err != nil {
		return nil, err
	}
	var result py.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data py.Dict) error {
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
		changes, _ := proposal.Value("changes").(py.Dict)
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
				if !py.Equal(task.Value(field), before) {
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
// Only an assignee submits a result, so no card moves into To review, and a person closes a task only by accepting
// its result. Done reopens into To do, In progress or Blocked.
func MoveTask(ctx context.Context, projectID string, taskID, actor, status, before, feedback, expectedUpdatedAt any) (py.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	if !py.Truthy(feedback) {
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
	var result py.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data py.Dict) error {
		task, err := store.Task(ctx, data, taskID)
		if err != nil {
			return err
		}
		if err := expected(task, expectedUpdatedAt, conflict(ctx, changedElsewhere)); err != nil {
			return err
		}
		if py.Equal(before, task.Value("id")) {
			before = nil
		}
		previous := task.Value("status")
		target := status
		if !py.Truthy(target) {
			target = previous
		}
		if !py.Equal(target, previous) {
			switch {
			case previous == "review":
				if target != "done" && target != "in_progress" {
					return conflict(ctx, "A result waits for review: accept it or ask for changes.")
				}
				decision := "request_changes"
				if target == "done" {
					decision = "accept"
				}
				if err := review(ctx, data, task, actor, decision, text); err != nil {
					return err
				}
			case target == "review":
				return conflict(ctx, "Only the assignee submits a result for review.")
			case target == "done":
				return conflict(ctx, "A person closes a task by accepting its result in To review.")
			default:
				if target == "in_progress" {
					if !py.Truthy(task.Value("owner")) {
						return conflict(ctx, "Assign the task to someone before it moves to In progress.")
					}
					if err := store.Prerequisites(ctx, data, task); err != nil {
						return err
					}
				}
				event := "task_updated"
				if previous == "done" {
					event = "task_reopened"
					task.Delete("accepted_by")
					task.Delete("accepted_at")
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
	return result, err
}

// DeleteTask removes a task the owner no longer wants. Tasks that require it must drop it first.
func DeleteTask(ctx context.Context, projectID string, taskID, actor, expectedUpdatedAt any) (py.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	var result py.Dict
	err := write(ctx, projectID, func(tx *store.Tx, data py.Dict) error {
		task, err := store.Task(ctx, data, taskID)
		if err != nil {
			return err
		}
		if err := expected(task, expectedUpdatedAt, conflict(ctx, changedElsewhere)); err != nil {
			return err
		}
		id := store.Str(task, "id")
		var dependents []string
		kept := []any{}
		for _, item := range store.Dicts(store.List(data, "tasks")) {
			if containsString(store.StrList(item.Value("depends")), id) {
				dependents = append(dependents, store.Str(item, "id"))
			}
			if item != task {
				kept = append(kept, item)
			}
		}
		if len(dependents) > 0 {
			return conflict(ctx, "These tasks require this one: {tasks}. Remove it from their prerequisites first.",
				i18n.P{"tasks": strings.Join(dependents, ", ")})
		}
		data.Set("tasks", kept)
		// The trash keeps a deleted task for TrashDays days, so the owner can restore it.
		now := store.Now()
		cutoff := time.Now().UTC().Add(-TrashDays*24*time.Hour).Format("2006-01-02T15:04:05.000") + "+00:00"
		trash := []any{}
		for _, item := range store.Dicts(store.List(data, "trash")) {
			if py.Str(getOr(item, "deleted_at", "")) >= cutoff {
				trash = append(trash, item)
			}
		}
		deleted := store.CopyDict(task)
		deleted.Set("deleted_at", now)
		deleted.Set("deleted_by", actor)
		data.Set("trash", append(trash, deleted))
		store.History(data, "task_deleted", actor, "task_id", id, "label", task.Value("label"), "status", task.Value("status"))
		result = py.NewDict("deleted", id)
		return store.Save(tx, data)
	})
	return result, err
}

func getOr(d py.Dict, key string, def any) any {
	if v, ok := d.Get(key); ok {
		return v
	}
	return def
}

// RestoreTask brings a deleted task back from the trash. Map elements and prerequisites that are gone meanwhile are
// left out; a task with no element left on the map cannot come back.
func RestoreTask(ctx context.Context, projectID string, taskID, actor any) (py.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	var result py.Dict
	err := write(ctx, projectID, func(tx *store.Tx, data py.Dict) error {
		trash := store.Dicts(anyList(getOr(data, "trash", []any{})))
		var found py.Dict
		for _, item := range trash {
			if py.Equal(item.Value("id"), taskID) {
				found = item
			}
		}
		if found == nil {
			return notFound(ctx, "Task {id} is not in the trash.", i18n.P{"id": taskID})
		}
		task := store.CopyDict(found)
		for _, field := range []string{"tasks", "nodes", "edges"} {
			for _, item := range store.Dicts(store.List(data, field)) {
				if py.Equal(item.Value("id"), taskID) {
					return conflict(ctx, "Another task or map element has this ID now.")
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
		if len(anchors) == 0 {
			return conflict(ctx, "The map elements of this task are gone, so it cannot come back.")
		}
		depends := []any{}
		for _, k := range store.StrList(getOr(task, "depends", []any{})) {
			if store.Has(tasks, k) {
				depends = append(depends, k)
			}
		}
		task.Set("depends", depends)
		for _, field := range []string{"deleted_at", "deleted_by", "rank"} {
			task.Delete(field)
		}
		task.Set("updated_at", store.Now())
		rest := []any{}
		for _, item := range trash {
			if !py.Equal(item.Value("id"), taskID) {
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
func AddComment(ctx context.Context, projectID string, taskID, actor, comment, kind, minutes, replyTo any) (py.Dict, error) {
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

func ownComment(ctx context.Context, data py.Dict, taskID, commentID, actor any) (py.Dict, error) {
	task, err := store.Task(ctx, data, taskID)
	if err != nil {
		return nil, err
	}
	event, err := store.TaskComment(ctx, data, store.Str(task, "id"), commentID)
	if err != nil {
		return nil, err
	}
	if !py.Equal(event.Value("actor"), actor) {
		return nil, forbidden(ctx, "Only the author of a comment can change it.")
	}
	if py.Truthy(event.Value("deleted_at")) {
		return nil, conflict(ctx, "This comment was deleted.")
	}
	return event, nil
}

// EditComment lets the author correct a comment.
func EditComment(ctx context.Context, projectID string, taskID, commentID, actor, comment any) (py.Dict, error) {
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
	var result py.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data py.Dict) error {
		event, err := ownComment(ctx, data, taskID, commentID, actor)
		if err != nil {
			return err
		}
		event.Set("comment", py.Strip(text))
		event.Set("edited_at", store.Now())
		if len(mentions) > 0 {
			event.Set("mentions", py.Strings(mentions))
		} else {
			event.Delete("mentions")
		}
		result = event
		return store.Save(tx, data)
	})
	return result, err
}

// DeleteComment removes the text of a comment; the entry stays as “deleted”, so replies keep their place.
func DeleteComment(ctx context.Context, projectID string, taskID, commentID, actor any) (py.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	var result py.Dict
	err := write(ctx, projectID, func(tx *store.Tx, data py.Dict) error {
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
func MentionState(history []py.Dict, index int, memberName string) string {
	event := history[index]
	root := event.Value("reply_to")
	if !py.Truthy(root) {
		root = event.Value("comment_id")
	}
	for _, later := range history[index+1:] {
		if later.Value("event") == "task_comment" && later.Value("actor") == memberName && !py.Truthy(later.Value("deleted_at")) &&
			py.Equal(later.Value("task_id"), event.Value("task_id")) && py.Truthy(root) && py.Equal(later.Value("reply_to"), root) {
			return "answered"
		}
	}
	states, _ := event.Value("mention_states").(py.Dict)
	entry, _ := store.Get(states, memberName).(py.Dict)
	if s, ok := store.Get(entry, "state").(string); ok && s != "" {
		return s
	}
	return "open"
}

func mentions(data py.Dict, names map[string]bool, openOnly bool) []any {
	tasks := store.Index(store.List(data, "tasks"))
	history := store.Dicts(store.List(data, "history"))
	out := []any{}
	for index, event := range history {
		if event.Value("event") != "task_comment" || py.Truthy(event.Value("deleted_at")) {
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
			task := store.Item(tasks, py.Str(event.Value("task_id")))
			var label, owner any
			status := any("deleted")
			if task != nil {
				label, status, owner = task.Value("label"), task.Value("status"), task.Value("owner")
			}
			out = append(out, py.NewDict("project_id", data.Value("id"), "task_id", event.Value("task_id"),
				"task_label", label, "task_status", status, "task_owner", owner, "comment_id", event.Value("comment_id"),
				"reply_to", event.Value("reply_to"), "actor", event.Value("actor"), "time", event.Value("time"),
				"comment", event.Value("comment"), "member", n, "state", state, "answered", state == "answered"))
		}
	}
	return out
}

func newestFirst(items []any) {
	sort.SliceStable(items, func(i, j int) bool {
		return py.Str(items[i].(py.Dict).Value("time")) > py.Str(items[j].(py.Dict).Value("time"))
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
func AckMention(ctx context.Context, projectID string, taskID, commentID, actor, state any) (py.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	if s, ok := state.(string); !ok || !containsString(MentionStates, s) {
		return nil, invalid(ctx, "A mention is marked as seen or done.")
	}
	var result py.Dict
	err := write(ctx, projectID, func(tx *store.Tx, data py.Dict) error {
		if _, err := store.Task(ctx, data, taskID); err != nil {
			return err
		}
		event, err := store.TaskComment(ctx, data, py.Str(taskID), commentID)
		if err != nil {
			return err
		}
		mentioned := false
		for _, m := range anyList(getOr(event, "mentions", []any{})) {
			if py.Equal(m, actor) {
				mentioned = true
			}
		}
		if !mentioned {
			return forbidden(ctx, "This comment does not mention you.")
		}
		states, ok := event.Value("mention_states").(py.Dict)
		if !store.Has(event, "mention_states") {
			states, ok = ojson.NewObject(), true
			event.Set("mention_states", states)
		}
		if ok {
			states.Set(py.Str(actor), py.NewDict("state", state, "time", store.Now()))
		}
		result = py.NewDict("comment_id", commentID, "member", actor, "state", state)
		return store.Save(tx, data)
	})
	return result, err
}

// CheckItem ticks or unticks one item of a task's checklist: the owner (owner true), or the task's assignee.
func CheckItem(ctx context.Context, projectID string, taskID, actor, itemID, done any, owner bool) (py.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	flag, ok := done.(bool)
	if !ok {
		return nil, invalid(ctx, "done is true or false.")
	}
	var result py.Dict
	err := write(ctx, projectID, func(tx *store.Tx, data py.Dict) error {
		task, err := store.Task(ctx, data, taskID)
		if err != nil {
			return err
		}
		if !owner && !py.Equal(task.Value("owner"), actor) {
			return forbidden(ctx, "Only the assignee can update this task.")
		}
		if task.Value("status") == "done" && !owner {
			return conflict(ctx, "A person has already accepted the result of this task.")
		}
		var item py.Dict
		for _, x := range store.Dicts(anyList(getOr(task, "checklist", []any{}))) {
			if py.Equal(x.Value("id"), itemID) {
				item = x
				break
			}
		}
		if item == nil {
			return notFound(ctx, "Checklist item {id} not found.", i18n.P{"id": itemID})
		}
		result = task
		if py.Equal(item.Value("done"), flag) {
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

// HistoryMin is what the work log of a task gets in an answer even beside a very long task.
const HistoryMin = 3500

// What the lists beside a task may take in the answer that reads it: the elements it is pinned to, the assumptions
// that changed under it, its pull requests and the drafts sent for it. Beside a long task they get less: what the
// task and HistoryMin for the work log leave, each list in its turn.
const TaskAnchorsBudget, TaskDriftBudget, TaskPullsBudget, TaskDraftsBudget = 2000, 3000, 3000, 2500

// What stands around the entries of the work log in an answer (its keys), and around the rows of the lists beside the
// task (their keys, their totals and the note that names the lists that were cut).
const historyAround, besideAround = 100, 600

// TaskParts are the lists beside a task that GetTask gives whole, in pages of their own.
var TaskParts = []string{"anchors", "rules_drift", "pull_requests", "drafts"}

// TaskList is a list an answer holds beside a task: all its rows, and the characters they may take there.
type TaskList struct {
	Key    string // one of TaskParts
	Items  []any
	Budget int
}

// TaskRead says what GetTask gives. Nil fields are not given.
type TaskRead struct {
	Earlier any // the earlier_cursor of the answer before: only the entries of the work log before those
	Part    any // one of TaskParts: only that list, in pages (Page)
	store.Page
	// Beside reads the lists the caller keeps for the task, such as its pull requests; nil when it has none.
	Beside func(task py.Dict) ([]TaskList, error)
	// Reserve is the number of characters the caller puts into the answer afterwards, such as the instructions of a
	// review: the work log leaves room for them.
	Reserve int
}

// GetTask is one task within the budget of an answer: the task, the lists beside it (the elements it is pinned to,
// the assumptions changed under it and those of the caller) and its work log. Each list holds the rows that fit its
// own budget, with <list>_total when some were left out; note then names those lists, and Part gives one of them
// whole, in pages. The log gets the room all that leaves: its last entries, with history_total and, when earlier
// entries were left out, earlier_cursor. With Earlier, the earlier_cursor of the answer before, the answer is only
// the entries before those, again the last that fit.
//
// The task and the last entry of its log always come whole, so the answer passes the budget only when these two
// alone, with what the caller reserves, take about as much as it or more: the lists and the rest of the log give
// way to them.
func GetTask(ctx context.Context, projectID string, taskID any, q TaskRead) (py.Dict, error) {
	part, err := store.Choice(ctx, q.Part, "part", TaskParts)
	if err != nil {
		return nil, err
	}
	onlyLog := q.Earlier != nil && q.Earlier != "" // only the work log, which then has the whole page
	if part != "" && onlyLog {
		return nil, invalid(ctx, "Give earlier_cursor for the work log or part for one of the lists, not both.")
	}
	if part == "" && (q.Limit != nil || (q.Cursor != nil && q.Cursor != "")) {
		return nil, invalid(ctx, "limit and cursor read one of the lists, named by part; the work log reads with earlier_cursor.")
	}
	data, err := store.MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	task, err := store.Task(ctx, data, taskID)
	if err != nil {
		return nil, err
	}
	history := []any{}
	for _, event := range store.Dicts(store.List(data, "history")) {
		if py.Equal(event.Value("task_id"), task.Value("id")) {
			history = append(history, event)
		}
	}
	only := func() py.Dict { // the head of an answer that is one part of the task
		return py.NewDict("project_id", projectID, "revision", data.Value("revision"), "task_id", task.Value("id"))
	}
	withHistory := func(result py.Dict, budget int) (py.Dict, error) {
		page, earlier, err := store.Latest(ctx, history, q.Earlier, budget)
		if err != nil {
			return nil, err
		}
		result.Set("history", page)
		result.Set("history_total", int64(len(history)))
		if earlier != "" {
			result.Set("earlier_cursor", earlier)
		}
		return result, nil
	}
	if onlyLog {
		return withHistory(only(), store.PageBudget)
	}
	elements := elementsOf(data)
	anchors := []any{}
	for _, k := range store.StrList(getOr(task, "anchors", []any{})) {
		key := store.AnchorElement(elements, k) // an element of the System also by its anchor unit:<address>
		entry := py.NewDict("id", k, "label", k)
		if element := store.Item(elements, key); key != "" && element != nil {
			if label := element.Value("label"); py.Truthy(label) {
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
	drift, err := store.TaskDrift(ctx, data, task)
	if err != nil {
		return nil, err
	}
	lists := []TaskList{{"anchors", anchors, TaskAnchorsBudget}, {"rules_drift", drift, TaskDriftBudget}}
	if q.Beside != nil {
		more, err := q.Beside(task)
		if err != nil {
			return nil, err
		}
		lists = append(lists, more...)
	}
	if part != "" {
		var items []any
		for _, list := range lists {
			if list.Key == part {
				items = list.Items
			}
		}
		out := only()
		out.Set("part", part)
		return q.Page.Paged(ctx, out, part, items, store.PageBudget)
	}
	// The task comes whole, and the work log is promised HistoryMin and its last entry whole. The lists beside the
	// task share what that leaves, each within its own budget and in its turn, so beside a long task or a long last
	// entry they are shorter, down to no rows at all. A list that is empty is left out, but for the anchors, which
	// every answer has.
	whole := store.WholeTask(task)
	result := py.NewDict("project_id", projectID, "revision", data.Value("revision"), "task", whole)
	fixed := store.Size(result) + q.Reserve + historyAround
	least := HistoryMin
	if n := len(history); n > 0 {
		least = max(least, store.Size(history[n-1])+2)
	}
	beside := py.NewDict()
	var cut []string
	for _, list := range lists {
		if len(list.Items) == 0 && list.Key != "anchors" {
			continue
		}
		spare := store.ReadBudget - fixed - least - besideAround - store.Size(beside)
		if len(list.Items) > 0 && store.Size(list.Items[0])+2 > spare { // not even its first row fits
			beside.Set(list.Key, []any{})
			beside.Set(list.Key+"_total", int64(len(list.Items)))
		} else {
			store.Shorten(beside, list.Key, list.Items, min(list.Budget, spare)) // one row also when it passes the list's budget
		}
		if store.Has(beside, list.Key+"_total") {
			cut = append(cut, t(ctx, "{list} ({count} of {total})", i18n.P{"list": list.Key,
				"count": len(store.List(beside, list.Key)), "total": len(list.Items)}))
		}
	}
	if len(cut) > 0 {
		beside.Set("note", t(ctx, "Lists cut to fit the answer: {lists}. get_task with part, the name of a list, gives that list whole, in pages.",
			i18n.P{"lists": strings.Join(cut, ", ")}))
	}
	// A long task leaves less room for its log, a short one more, and so do the lists beside it and what the caller
	// adds; some of the log always comes.
	room := store.ReadBudget - fixed - store.Size(beside)
	result.Set("anchors", beside.Value("anchors"))
	if _, err := withHistory(result, max(min(store.PageBudget-store.Size(whole), room), HistoryMin)); err != nil {
		return nil, err
	}
	for _, key := range beside.Keys() {
		if key != "anchors" {
			result.Set(key, beside.Value(key))
		}
	}
	return result, nil
}

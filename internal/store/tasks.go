package store

import (
	"context"
	"sort"
	"strconv"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// Submap is one level of the accepted flow, with project IDs and local coordinates.
func Submap(ctx context.Context, projectID string, parentID any) (py.Dict, error) {
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	all := Index(List(data, "nodes"))
	if parentID != nil {
		key, err := ID(ctx, parentID)
		if err != nil {
			return nil, err
		}
		if !Has(all, key) {
			return nil, notFound(ctx, "Parent node {id} not found.", i18n.P{"id": parentID})
		}
	}
	nodes := []any{}
	childCounts := ojson.NewObject()
	for _, k := range all.Keys() {
		node := Item(all, k)
		if py.Equal(node.Value("parent"), parentID) {
			nodes = append(nodes, node)
			childCounts.Set(k, int64(0))
		}
	}
	for _, k := range all.Keys() {
		if parent, ok := Item(all, k).Value("parent").(string); ok && Has(childCounts, parent) {
			childCounts.Set(parent, childCounts.Value(parent).(int64)+1)
		}
	}
	edges, boundary := []any{}, []any{}
	for _, edge := range Dicts(List(data, "edges")) {
		hasSource, hasTarget := Has(childCounts, Str(edge, "source")), Has(childCounts, Str(edge, "target"))
		if hasSource && hasTarget {
			edges = append(edges, edge)
		} else if hasSource || hasTarget {
			boundary = append(boundary, edge)
		}
	}
	breadcrumbs := []any{}
	key := parentID
	for key != nil {
		node := Item(all, py.Str(key))
		breadcrumbs = append(breadcrumbs, py.NewDict("id", key, "label", node.Value("label")))
		key = node.Value("parent")
	}
	for i, j := 0, len(breadcrumbs)-1; i < j; i, j = i+1, j-1 {
		breadcrumbs[i], breadcrumbs[j] = breadcrumbs[j], breadcrumbs[i]
	}
	return py.NewDict("project_id", projectID, "revision", data.Value("revision"), "parent_id", parentID,
		"breadcrumbs", breadcrumbs, "nodes", nodes, "edges", edges, "boundary_edges", boundary,
		"child_counts", childCounts, "project_assumptions", data.Value("project_assumptions")), nil
}

func rankOf(task py.Dict, index int) float64 {
	if v, ok := task.Get("rank"); ok {
		if f, ok := py.Number(v); ok {
			return f
		}
	}
	return float64(index)
}

// TaskQueue is the tasks in the order the owner set on the board: by rank, and a task without one by its place in
// the list. In To do it is the queue agents take work from, first task first.
func TaskQueue(tasks []any) []any {
	type entry struct {
		rank  float64
		index int
		task  any
	}
	entries := make([]entry, 0, len(tasks))
	for i, x := range tasks {
		d, _ := x.(py.Dict)
		entries = append(entries, entry{rankOf(d, i), i, x})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].rank != entries[j].rank {
			return entries[i].rank < entries[j].rank
		}
		return entries[i].index < entries[j].index
	})
	out := make([]any, len(entries))
	for i, e := range entries {
		out[i] = e.task
	}
	return out
}

// NextRank is the rank after every task: the end of the queue.
func NextRank(tasks []any) any {
	var best any = int64(0)
	bestF := 0.0
	for i, task := range Dicts(tasks) {
		var r any = int64(i)
		if v, ok := task.Get("rank"); ok {
			r = v
		}
		f, _ := py.Number(r)
		if i == 0 || f > bestF {
			best, bestF = r, f
		}
	}
	switch v := best.(type) {
	case float64:
		return v + 1
	default:
		return py.IntOr(v, 0) + 1
	}
}

// TaskPriority checks a priority.
func TaskPriority(ctx context.Context, value any) (string, error) {
	s, ok := value.(string)
	if !ok || !contains(TaskPriorities, s) {
		return "", invalid(ctx, "The priority of a task is one of: {values}.", i18n.P{"values": strings.Join(TaskPriorities, ", ")})
	}
	return s, nil
}

// TaskDate checks a day of a task (start, due) as YYYY-MM-DD.
func TaskDate(ctx context.Context, value any, field string) (string, error) {
	if isoDate(value) {
		return value.(string), nil
	}
	return "", invalid(ctx, "The date “{field}” has the format YYYY-MM-DD.", i18n.P{"field": field})
}

// BoardSettings are the work-in-progress limits the owner set: per column, and per assignee for tasks in progress.
func BoardSettings(data py.Dict) py.Dict {
	board, _ := data.Value("board").(py.Dict)
	wip := ojson.NewObject()
	if w, ok := Get(board, "wip").(py.Dict); ok {
		wip = CopyDict(w)
	}
	return py.NewDict("wip", wip, "wip_per_owner", Get(board, "wip_per_owner"))
}

// TaskLabels checks the labels of a task: short names, repeated ones (in any letter case) given once.
func TaskLabels(ctx context.Context, values any) ([]any, error) {
	list, ok := values.([]any)
	if !ok || len(list) > MaxTaskLabels {
		return nil, invalid(ctx, "A task has at most {count} labels.", i18n.P{"count": MaxTaskLabels})
	}
	result := []any{}
	seen := map[string]bool{}
	for _, value := range list {
		s, ok := value.(string)
		if !ok || py.Strip(s) == "" || py.Len(py.Strip(s)) > MaxTaskLabel {
			return nil, invalid(ctx, "A label has 1 to {count} characters.", i18n.P{"count": MaxTaskLabel})
		}
		name := strings.Join(py.Split(s), " ")
		if !seen[py.Casefold(name)] {
			seen[py.Casefold(name)] = true
			result = append(result, name)
		}
	}
	return result, nil
}

// PullRefOf is the repository and number of a pull request given by its address on GitHub or as
// owner/name#number.
func PullRefOf(value any) (string, int64, bool) {
	s, ok := value.(string)
	if !ok {
		return "", 0, false
	}
	s = py.Strip(s)
	m := PullURL.FindStringSubmatch(s)
	if m == nil {
		m = PullRef.FindStringSubmatch(s)
	}
	if m == nil {
		return "", 0, false
	}
	n, _ := strconv.ParseInt(m[2], 10, 64)
	return m[1], n, true
}

// TaskPulls checks the pull requests pinned to a task by hand, each kept as owner/name#number; a repeated one is
// given once.
func TaskPulls(ctx context.Context, values any) ([]any, error) {
	list, ok := values.([]any)
	if !ok || len(list) > MaxTaskPulls {
		return nil, invalid(ctx, "A task has at most {count} pull requests.", i18n.P{"count": MaxTaskPulls})
	}
	result := []any{}
	seen := map[string]bool{}
	for _, value := range list {
		repo, number, ok := PullRefOf(value)
		if !ok {
			return nil, invalid(ctx, "“{value}” is not a pull request. Give its address on GitHub or owner/name#number.",
				i18n.P{"value": py.Slice(py.Str(value), 0, 120)})
		}
		name := repo + "#" + strconv.FormatInt(number, 10)
		if !seen[py.Casefold(name)] {
			seen[py.Casefold(name)] = true
			result = append(result, name)
		}
	}
	return result, nil
}

// WorkQuery narrows ListWork. Nil fields are not given.
type WorkQuery struct {
	Status any // one state of a task
	Owner  any // the assignee (nil: anyone)
	Label  any // a label the owner gave
	Anchor any // an element of the map, or of the System as unit:<address>: the tasks pinned to it or below it
	Query  any // words to find in the id, the title, the description, the criteria and the labels of a task
	Full   bool
	Page
}

// TaskColumns are the states of a task in the order of the columns of the board.
var TaskColumns = []string{"todo", "in_progress", "blocked", "review", "done"}

// taskHidden are the fields of a task the server keeps for itself: what the assumptions around the task said when
// it was claimed, which the lock on a result compares with (rules_drift tells an agent what changed).
var taskHidden = []string{"claimed_assumptions"}

// TaskRow is a task as a list shows it: what tells tasks apart and what it takes to choose one. The description,
// the criteria, the result and the work log come with get_task.
func TaskRow(task py.Dict) py.Dict {
	row := py.NewDict("id", task.Value("id"), "label", task.Value("label"), "status", task.Value("status"),
		"owner", task.Value("owner"))
	for _, field := range []string{"priority", "labels", "anchors", "depends", "reviewer", "start", "due"} {
		if v := task.Value(field); py.Truthy(v) {
			row.Set(field, v)
		}
	}
	if note, ok := task.Value("note").(string); ok && note != "" {
		row.Set("note", brief(note, 200))
	}
	if py.Truthy(task.Value("review_feedback")) {
		row.Set("changes_requested", true)
	}
	if at := task.Value("updated_at"); py.Truthy(at) {
		row.Set("updated_at", at)
	}
	return row
}

// WholeTask is a task as an agent reads it whole: every field but those the server keeps for itself.
func WholeTask(task py.Dict) py.Dict {
	out := ojson.NewObject()
	for _, key := range task.Keys() {
		if !contains(taskHidden, key) {
			out.Set(key, task.Value(key))
		}
	}
	return out
}

// ListWork lists the tasks of a project as the board shows them: column by column (TaskColumns), each column in the
// order the owner set, so the queue of To do comes first. The answer is a page of rows (TaskRow), or of whole tasks
// with Full, with total, the number of tasks in each state as by_status (of the tasks that pass every filter but
// Status) and next_cursor when more follow.
func ListWork(ctx context.Context, projectID string, q WorkQuery) (py.Dict, error) {
	if q.Status != nil {
		if s, ok := q.Status.(string); !ok || !TaskStates[s] {
			return nil, invalid(ctx, "Unknown task status.")
		}
	}
	label := ""
	if q.Label != nil {
		text, err := Text(ctx, q.Label, "label", true)
		if err != nil {
			return nil, err
		}
		label = py.Casefold(py.Strip(text))
	}
	var words []string
	if q.Query != nil {
		text, err := Text(ctx, q.Query, "query", false)
		if err != nil {
			return nil, err
		}
		words = strings.Fields(py.Casefold(text))
	}
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	nodes := Index(List(data, "nodes"))
	find := inTables(nodes, Index(List(data, "edges")))
	element := ""
	if q.Anchor != nil {
		given, ok := q.Anchor.(string)
		if !ok || given == "" || !anchorExists(find, given) {
			return nil, notFound(ctx, "Element {id} not found.", i18n.P{"id": q.Anchor})
		}
		element = anchorTarget(find, given)
	}
	pinned := func(task py.Dict) bool {
		for _, anchor := range StrList(getOr(task, "anchors", []any{})) {
			if q.Anchor == anchor {
				return true
			}
			target := anchorTarget(find, anchor)
			if element != "" && target != "" && (target == element || contains(ancestors(nodes, target), element)) {
				return true
			}
		}
		return false
	}
	matches := func(task py.Dict) bool {
		if q.Owner != nil && !py.Equal(task.Value("owner"), q.Owner) {
			return false
		}
		if label != "" {
			found := false
			for _, l := range StrList(getOr(task, "labels", []any{})) {
				found = found || py.Casefold(l) == label
			}
			if !found {
				return false
			}
		}
		if q.Anchor != nil && !pinned(task) {
			return false
		}
		if len(words) > 0 {
			parts := []string{Str(task, "id"), Str(task, "label"), py.Str(getOr(task, "description", "")),
				py.Str(getOr(task, "criteria", ""))}
			parts = append(parts, StrList(getOr(task, "labels", []any{}))...)
			text := py.Casefold(strings.Join(parts, "\n"))
			for _, w := range words {
				if !strings.Contains(text, w) {
					return false
				}
			}
		}
		return true
	}
	column := map[string]int{}
	for i, state := range TaskColumns {
		column[state] = i
	}
	byStatus := ojson.NewObject()
	for _, state := range TaskColumns {
		byStatus.Set(state, int64(0))
	}
	found := []py.Dict{}
	for _, task := range Dicts(TaskQueue(List(data, "tasks"))) {
		if !matches(task) {
			continue
		}
		if state := Str(task, "status"); Has(byStatus, state) {
			byStatus.Set(state, byStatus.Value(state).(int64)+1)
		}
		if q.Status == nil || task.Value("status") == q.Status {
			found = append(found, task)
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		return column[Str(found[i], "status")] < column[Str(found[j], "status")]
	})
	items := make([]any, len(found))
	for i, task := range found {
		if q.Full {
			items[i] = WholeTask(task)
		} else {
			items[i] = TaskRow(task)
		}
	}
	out := py.NewDict("project_id", projectID, "revision", data.Value("revision"), "by_status", byStatus)
	return q.Page.paged(ctx, out, "tasks", items, PageBudget)
}

// Task finds a task of a project document.
func Task(ctx context.Context, data py.Dict, taskID any) (py.Dict, error) {
	key, err := ID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	task := Item(Index(List(data, "tasks")), key)
	if task == nil {
		return nil, notFound(ctx, "Task {id} not found.", i18n.P{"id": key})
	}
	return task, nil
}

// NewTask holds the optional fields of CreateTask; nil fields are not given.
type NewTask struct {
	Depends, Anchors, Description, Criteria, Owner, Reviewer, Priority, Labels, Checklist, Start, Due any
}

// CreateTask creates a task over MCP. Anchors pin it to at least one map element (node or edge), so every task
// belongs to a visible part of the project. Owner assigns it to a member, who claims it to start; Criteria tell the
// reviewer when to accept the result. Repeating the same call returns the same task.
func CreateTask(ctx context.Context, projectID string, taskID, label, author any, f NewTask) (py.Dict, error) {
	key, err := ID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	anchorsV := f.Anchors
	if anchorsV == nil {
		anchorsV = []any{}
	}
	anchors, err := IDs(ctx, anchorsV)
	if err != nil {
		return nil, err
	}
	if _, err := Text(ctx, label, "label", true); err != nil {
		return nil, err
	}
	if _, err := Text(ctx, author, "author", true); err != nil {
		return nil, err
	}
	dependsV := f.Depends
	if dependsV == nil {
		dependsV = []any{}
	}
	depends, err := IDs(ctx, dependsV)
	if err != nil {
		return nil, err
	}
	details := ojson.NewObject()
	for _, p := range []struct {
		field string
		value any
	}{{"description", f.Description}, {"criteria", f.Criteria}} {
		if p.value != nil {
			s, err := Text(ctx, p.value, p.field, false)
			if err != nil {
				return nil, err
			}
			if py.Strip(s) != "" {
				details.Set(p.field, py.Strip(s))
			}
		}
	}
	for _, p := range []struct {
		field string
		value any
	}{{"owner", f.Owner}, {"reviewer", f.Reviewer}} {
		if p.value != nil {
			s, err := Text(ctx, p.value, p.field, true)
			if err != nil {
				return nil, err
			}
			details.Set(p.field, py.Strip(s))
		}
	}
	if f.Priority != nil {
		p, err := TaskPriority(ctx, f.Priority)
		if err != nil {
			return nil, err
		}
		details.Set("priority", p)
	}
	if py.Truthy(f.Labels) {
		labels, err := TaskLabels(ctx, f.Labels)
		if err != nil {
			return nil, err
		}
		details.Set("labels", labels)
	}
	if py.Truthy(f.Checklist) {
		items, err := TaskChecklist(ctx, f.Checklist)
		if err != nil {
			return nil, err
		}
		details.Set("checklist", items)
	}
	for _, p := range []struct {
		field string
		value any
	}{{"start", f.Start}, {"due", f.Due}} {
		if py.Truthy(p.value) {
			d, err := TaskDate(ctx, p.value, p.field)
			if err != nil {
				return nil, err
			}
			details.Set(p.field, d)
		}
	}
	var result py.Dict
	err = Transaction(ctx, true, func(tx *Tx) error {
		data, err := Project(tx, projectID)
		if err != nil {
			return err
		}
		tasks := Index(List(data, "tasks"))
		if existing := Item(tasks, key); py.Truthy(existing) {
			if py.Equal(existing.Value("created_by"), author) && py.Equal(existing.Value("label"), label) &&
				py.Equal(existing.Value("depends"), py.Strings(depends)) {
				result = existing
				return nil
			}
			return conflict(ctx, "Another task has this ID.")
		}
		if Has(Index(List(data, "nodes")), key) || Has(Index(List(data, "edges")), key) {
			return conflict(ctx, "This ID belongs to an element of the map.")
		}
		if contains(depends, key) {
			return invalid(ctx, "A task cannot depend on itself.")
		}
		var missing []string
		for _, d := range depends {
			if !Has(tasks, d) {
				missing = append(missing, d)
			}
		}
		if len(missing) > 0 {
			return invalid(ctx, "These required tasks do not exist: {tasks}. A task can depend only on existing tasks, "+
				"so dependencies never make a cycle.", i18n.P{"tasks": strings.Join(missing, ", ")})
		}
		if len(anchors) == 0 {
			return invalid(ctx, "Pin the task to at least one element of the map (anchors: the ID of a node or an "+
				"arrow). A task without a place on the map cannot be created.")
		}
		elements := Index(append(append([]any{}, List(data, "nodes")...), List(data, "edges")...))
		var unknown []string
		for _, a := range anchors {
			if !AnchorExists(elements, a) {
				unknown = append(unknown, a)
			}
		}
		if len(unknown) > 0 {
			return invalid(ctx, "These elements are not on the map: {ids}. Read the map with get_project_map and give "+
				"existing IDs.", i18n.P{"ids": strings.Join(unknown, ", ")})
		}
		task := py.NewDict("id", key, "label", label, "status", "todo", "owner", nil, "depends", py.Strings(depends),
			"anchors", py.Strings(anchors), "created_by", author, "updated_at", Now(), "rank", NextRank(List(data, "tasks")))
		merge(task, details)
		data.Set("tasks", append(List(data, "tasks"), task))
		History(data, "task_created", author, "task_id", key, "label", label)
		if err := Save(tx, data); err != nil {
			return err
		}
		result = task
		return nil
	})
	return result, err
}

// Prerequisites refuses work on a task whose required tasks are not done.
func Prerequisites(ctx context.Context, data, task py.Dict) error {
	tasks := Index(List(data, "tasks"))
	var unfinished []string
	for _, key := range StrList(task.Value("depends")) {
		if Get(Item(tasks, key), "status") != "done" {
			unfinished = append(unfinished, key)
		}
	}
	if len(unfinished) > 0 {
		return conflict(ctx, "Finish these tasks first: {tasks}.", i18n.P{"tasks": strings.Join(unfinished, ", ")})
	}
	return nil
}

// ClaimTask makes the actor the assignee of a task to do and starts it.
func ClaimTask(ctx context.Context, projectID string, taskID, actor any) (py.Dict, error) {
	if _, err := Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	var result py.Dict
	err := Transaction(ctx, true, func(tx *Tx) error {
		data, err := Project(tx, projectID)
		if err != nil {
			return err
		}
		task, err := Task(ctx, data, taskID)
		if err != nil {
			return err
		}
		owner := task.Value("owner")
		if py.Equal(owner, actor) && task.Value("status") == "in_progress" {
			result = task
			return nil
		}
		if owner != nil && owner != "" && !py.Equal(owner, actor) {
			return conflict(ctx, "The task already has an assignee: {name}.", i18n.P{"name": owner})
		}
		if task.Value("status") != "todo" {
			return conflict(ctx, "The task is not available to claim.")
		}
		if err := Prerequisites(ctx, data, task); err != nil {
			return err
		}
		if limit := BoardSettings(data).Value("wip_per_owner"); py.Truthy(limit) {
			var busy []string
			for _, item := range Dicts(List(data, "tasks")) {
				if py.Equal(item.Value("owner"), actor) && item.Value("status") == "in_progress" {
					busy = append(busy, Str(item, "id"))
				}
			}
			if l, ok := py.Number(limit); ok && float64(len(busy)) >= l {
				return conflict(ctx, "The owner set a limit of tasks in progress per assignee: {limit}. Yours: {tasks}. "+
					"Finish or hand back one of them first.", i18n.P{"limit": limit, "tasks": strings.Join(busy, ", ")})
			}
		}
		// The assumptions the assignee starts from: those of every element the task is pinned to, in either form of
		// its anchor, and for an element of the System those above and below it (boundElements), by element id.
		elements := Index(append(append([]any{}, List(data, "nodes")...), List(data, "edges")...))
		nodes := Index(List(data, "nodes"))
		rules := ojson.NewObject()
		for _, anchor := range StrList(task.Value("anchors")) {
			target := AnchorElement(elements, anchor)
			for _, element := range boundElements(data, elements, nodes, anchor) {
				key := Str(element, "id")
				if key != target && len(anyList(getOr(element, "assumptions", []any{}))) == 0 {
					continue
				}
				if !Has(rules, key) {
					rules.Set(key, elementAssumptions(data, key, element))
				}
			}
		}
		task.Set("owner", actor)
		task.Set("status", "in_progress")
		task.Set("updated_at", Now())
		task.Set("claimed_revision", data.Value("revision"))
		task.Set("claimed_assumptions", rules)
		History(data, "task_claimed", actor, "task_id", taskID)
		if err := Save(tx, data); err != nil {
			return err
		}
		result = task
		return nil
	})
	return result, err
}

// OwnedTask is a task the actor is assigned to.
func OwnedTask(ctx context.Context, data py.Dict, taskID, actor any) (py.Dict, error) {
	if _, err := Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	task, err := Task(ctx, data, taskID)
	if err != nil {
		return nil, err
	}
	if !py.Equal(task.Value("owner"), actor) {
		return nil, forbidden(ctx, "Only the assignee can update this task.")
	}
	return task, nil
}

// UpdateTask changes the status or the note of the actor's task.
func UpdateTask(ctx context.Context, projectID string, taskID, actor, status, note any) (py.Dict, error) {
	if status == nil && note == nil {
		return nil, invalid(ctx, "Give a status or the text of the update.")
	}
	if status != nil {
		if s, ok := status.(string); !ok || !TaskStates[s] {
			return nil, invalid(ctx, "Unknown task status.")
		}
	}
	if status == "review" {
		return nil, invalid(ctx, "record_result submits a result for review: it saves the result and checks for changed "+
			"assumptions.")
	}
	if status == "done" {
		return nil, forbidden(ctx, "A person finishes a task by accepting its result. Submit the result with "+
			"record_result.")
	}
	if note != nil {
		if _, err := Text(ctx, note, "note", false); err != nil {
			return nil, err
		}
	}
	var result py.Dict
	err := Transaction(ctx, true, func(tx *Tx) error {
		data, err := Project(tx, projectID)
		if err != nil {
			return err
		}
		task, err := OwnedTask(ctx, data, taskID, actor)
		if err != nil {
			return err
		}
		if task.Value("status") == "done" {
			return conflict(ctx, "A person has already accepted the result of this task.")
		}
		newStatus := status
		if !py.Truthy(newStatus) {
			newStatus = task.Value("status")
		}
		if newStatus == "in_progress" || newStatus == "review" || newStatus == "done" {
			if err := Prerequisites(ctx, data, task); err != nil {
				return err
			}
		}
		if py.Equal(newStatus, task.Value("status")) && (note == nil || py.Equal(note, getOr(task, "note", ""))) {
			result = task
			return nil
		}
		previous := task.Value("status")
		task.Set("status", newStatus)
		task.Set("updated_at", Now())
		if newStatus == "todo" {
			task.Set("owner", nil)
		}
		if note != nil {
			task.Set("note", note)
		}
		History(data, "task_updated", actor, "task_id", taskID, "before", previous, "after", newStatus, "note", note)
		if err := Save(tx, data); err != nil {
			return err
		}
		result = task
		return nil
	})
	return result, err
}

// Comment holds the optional fields of CommentTask.
type Comment struct {
	Kind     any // "progress" when nil
	Minutes  any
	ReplyTo  any
	Mentions []string
}

// CommentTask adds an entry to a task's work log: what the agent did, found or decided while working. Minutes is
// the time spent on the step being described. Any project member, the owner too, may comment; the log stays in the
// task history next to status changes.
func CommentTask(ctx context.Context, projectID string, taskID, actor, comment any, c Comment) (py.Dict, error) {
	if _, err := Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	text, err := Text(ctx, comment, "comment", true)
	if err != nil {
		return nil, err
	}
	kind := c.Kind
	if kind == nil {
		kind = "progress"
	}
	if k, ok := kind.(string); !ok || !TaskCommentKinds[k] {
		return nil, invalid(ctx, "The kind of a comment is one of: {kinds}.", i18n.P{"kinds": strings.Join(sortedKeys(TaskCommentKinds), ", ")})
	}
	if c.Minutes != nil {
		if m, ok := py.Int(c.Minutes); !ok || m <= 0 || m > 24*60 {
			return nil, invalid(ctx, "Give the time of work in minutes, from 1 to 1440.")
		}
	}
	extra := ojson.NewObject()
	if py.Truthy(c.Minutes) {
		extra.Set("minutes", c.Minutes)
	}
	if len(c.Mentions) > 0 {
		extra.Set("mentions", py.Strings(c.Mentions))
	}
	var result py.Dict
	err = Transaction(ctx, true, func(tx *Tx) error {
		data, err := Project(tx, projectID)
		if err != nil {
			return err
		}
		task, err := Task(ctx, data, taskID)
		if err != nil {
			return err
		}
		if c.ReplyTo != nil {
			// A reply answers a comment of the same task; a reply to a reply joins the same thread.
			parent, err := TaskComment(ctx, data, Str(task, "id"), c.ReplyTo)
			if err != nil {
				return err
			}
			thread := parent.Value("reply_to")
			if !py.Truthy(thread) {
				thread = parent.Value("comment_id")
			}
			extra.Set("reply_to", thread)
		}
		task.Set("updated_at", Now())
		fields := []any{"task_id", task.Value("id"), "comment", py.Strip(text), "kind", kind, "status", task.Value("status"),
			"comment_id", "c-" + UUIDHex()[:12]}
		for _, k := range extra.Keys() {
			fields = append(fields, k, extra.Value(k))
		}
		History(data, "task_comment", actor, fields...)
		if err := Save(tx, data); err != nil {
			return err
		}
		result = task
		return nil
	})
	return result, err
}

// TaskComment is a comment of a task by its ID. Comments written before comments had IDs cannot be addressed.
func TaskComment(ctx context.Context, data py.Dict, taskID string, commentID any) (py.Dict, error) {
	key, err := ID(ctx, commentID)
	if err != nil {
		return nil, err
	}
	for _, event := range Dicts(List(data, "history")) {
		if event.Value("event") == "task_comment" && event.Value("task_id") == taskID && event.Value("comment_id") == key {
			return event, nil
		}
	}
	return nil, notFound(ctx, "Comment {id} not found.", i18n.P{"id": key})
}

// TaskChecklist checks the items of a task's checklist: {id, text, done}. A new item without an ID gets one.
func TaskChecklist(ctx context.Context, items any) ([]any, error) {
	list, ok := items.([]any)
	if !ok || len(list) > MaxChecklist {
		return nil, invalid(ctx, "A checklist has at most {count} items.", i18n.P{"count": MaxChecklist})
	}
	result := []any{}
	seen := map[string]bool{}
	for _, raw := range list {
		if s, ok := raw.(string); ok {
			raw = py.NewDict("text", s)
		}
		item, ok := raw.(py.Dict)
		if ok {
			for _, k := range item.Keys() {
				if k != "id" && k != "text" && k != "done" {
					ok = false
				}
			}
		}
		if !ok {
			return nil, invalid(ctx, "A checklist item is a text, or an object with id, text and done.")
		}
		text, ok := item.Value("text").(string)
		if !ok || py.Strip(text) == "" || py.Len(py.Strip(text)) > MaxChecklistText {
			return nil, invalid(ctx, "A checklist item has 1 to {count} characters.", i18n.P{"count": MaxChecklistText})
		}
		var key string
		if py.Truthy(item.Value("id")) {
			id, err := ID(ctx, item.Value("id"))
			if err != nil {
				return nil, err
			}
			key = id
		} else {
			key = "i-" + UUIDHex()[:10]
		}
		if seen[key] {
			return nil, invalid(ctx, "Repeated IDs.")
		}
		seen[key] = true
		result = append(result, py.NewDict("id", key, "text", strings.Join(py.Split(text), " "), "done", item.Value("done") == true))
	}
	return result, nil
}

// Code checks what changed in the code for a result: commits, a pull request and a summary of the diff.
func Code(ctx context.Context, value any) (py.Dict, error) {
	if value == nil {
		return nil, nil
	}
	d, ok := value.(py.Dict)
	if ok {
		for _, k := range d.Keys() {
			if k != "commits" && k != "pull_request" && k != "summary" {
				ok = false
			}
		}
	}
	if !ok {
		return nil, invalid(ctx, "code takes commits, pull_request and summary.")
	}
	commitsV := d.Value("commits")
	if !py.Truthy(commitsV) {
		commitsV = []any{}
	}
	commits, ok := commitsV.([]any)
	if ok && len(commits) <= 50 {
		for _, c := range commits {
			s, isString := c.(string)
			if !isString || py.Strip(s) == "" || py.Len(s) > 300 {
				ok = false
			}
		}
	}
	if !ok || len(commits) > 50 {
		return nil, invalid(ctx, "commits is a list of up to 50 lines such as “abc1234 Fix the retry limit”.")
	}
	pull := d.Value("pull_request")
	if pull != nil {
		s, isString := pull.(string)
		if !isString || py.Len(s) > 500 || !(strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://")) {
			return nil, invalid(ctx, "pull_request is the address of the pull request.")
		}
	}
	summaryV := d.Value("summary")
	if !py.Truthy(summaryV) {
		summaryV = ""
	}
	summary, err := Text(ctx, summaryV, "summary", false)
	if err != nil {
		return nil, err
	}
	summary = py.Slice(py.Strip(summary), 0, 8000)
	code := ojson.NewObject()
	stripped := make([]any, len(commits))
	for i, c := range commits {
		stripped[i] = py.Strip(c.(string))
	}
	if len(stripped) > 0 {
		code.Set("commits", stripped)
	}
	if py.Truthy(pull) {
		code.Set("pull_request", pull)
	}
	if summary != "" {
		code.Set("summary", summary)
	}
	if code.Len() == 0 {
		return nil, nil
	}
	return code, nil
}

// RecordResult submits a claimed task for review.
//
// Binding assumptions may change while an agent works. When rules that may apply changed after the revision the
// agent last read (claim time, or rulesRevision), the result is refused until the agent re-reads them, checks its
// work and resubmits with rulesRevision set to the current revision.
func RecordResult(ctx context.Context, projectID string, taskID, actor, result, requestID, rulesRevision, code any) (py.Dict, error) {
	request, err := ID(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if _, err := Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	if _, err := Text(ctx, result, "result", true); err != nil {
		return nil, err
	}
	codeValue, err := Code(ctx, code)
	if err != nil {
		return nil, err
	}
	var requested int64
	if rulesRevision != nil {
		if requested, err = Revision(ctx, rulesRevision); err != nil {
			return nil, err
		}
	}
	var out py.Dict
	err = Transaction(ctx, true, func(tx *Tx) error {
		data, err := Project(tx, projectID)
		if err != nil {
			return err
		}
		existing, err := Row(tx, "SELECT task_id,result FROM results WHERE project_id=? AND actor=? AND request_id=?",
			projectID, actor, request)
		if err != nil {
			return err
		}
		if existing != nil {
			if !py.Equal(existing.Value("task_id"), taskID) || !py.Equal(existing.Value("result"), result) {
				return conflict(ctx, "This request ID was used for another result.")
			}
			out, err = Task(ctx, data, taskID)
			return err
		}
		task, err := OwnedTask(ctx, data, taskID, actor)
		if err != nil {
			return err
		}
		if s := task.Value("status"); s != "in_progress" && s != "review" {
			return conflict(ctx, "Claim the task before you submit a result.")
		}
		if err := Prerequisites(ctx, data, task); err != nil {
			return err
		}
		revision := py.IntOr(data.Value("revision"), 0)
		if rulesRevision != nil && requested > revision {
			return invalid(ctx, "The map is at revision {revision}, not {requested}.",
				i18n.P{"revision": data.Value("revision"), "requested": rulesRevision})
		}
		claimed := revision
		if v, ok := task.Get("claimed_revision"); ok {
			claimed = py.IntOr(v, 0)
		}
		baseline := max(claimed, py.IntOr(task.Value("rules_revision"), 0), requested)
		drift, err := ruleDrift(ctx, data, task, baseline)
		if err != nil {
			return err
		}
		if len(drift) > 0 {
			var parts []string
			for i, d := range Dicts(drift) {
				if i == 10 {
					break
				}
				part := py.Str(d.Value("label")) + " (" + py.Str(d.Value("id")) + ", r" + py.Str(d.Value("changed_revision")) + ")"
				if d.Value("removed") == true {
					part = t(ctx, "{label} ({id}, removed in r{revision})", i18n.P{"label": d.Value("label"),
						"id": d.Value("id"), "revision": d.Value("changed_revision")})
				}
				parts = append(parts, part)
			}
			listed := strings.Join(parts, "; ")
			if len(drift) > 10 {
				listed = i18n.Nf(ctx, "{rules} and {count} other", "{rules} and {count} others", int64(len(drift)-10),
					i18n.P{"rules": listed})
			}
			return conflict(ctx, "Assumptions changed after revision {baseline}: {rules}. Read them with get_rules and ids, check the "+
				"result against them and submit it again with rules_revision={revision}.",
				i18n.P{"baseline": baseline, "rules": listed, "revision": data.Value("revision")})
		}
		if _, err := tx.Exec("INSERT INTO results VALUES(?,?,?,?,?)", projectID, actor, request, taskID, result); err != nil {
			return err
		}
		task.Set("result", result)
		task.Set("status", "review")
		task.Set("updated_at", Now())
		task.Set("rules_revision", baseline)
		task.Set("result_request_id", request)
		if codeValue != nil {
			task.Set("code", codeValue)
		} else {
			task.Delete("code")
		}
		fields := []any{"task_id", taskID, "result", result, "request_id", request}
		if codeValue != nil {
			fields = append(fields, "code", codeValue)
		}
		History(data, "task_result", actor, fields...)
		if err := Save(tx, data); err != nil {
			return err
		}
		out = task
		return nil
	})
	return out, err
}

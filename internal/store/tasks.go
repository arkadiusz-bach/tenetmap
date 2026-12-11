package store

import (
	"context"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// Submap is one level of the accepted flow, with project IDs and local coordinates.
func Submap(ctx context.Context, projectID string, parentID any) (jsonval.Dict, error) {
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
		if jsonval.Equal(node.Value("parent"), parentID) {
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
		node := Item(all, jsonval.Str(key))
		breadcrumbs = append(breadcrumbs, jsonval.NewDict("id", key, "label", node.Value("label")))
		key = node.Value("parent")
	}
	for i, j := 0, len(breadcrumbs)-1; i < j; i, j = i+1, j-1 {
		breadcrumbs[i], breadcrumbs[j] = breadcrumbs[j], breadcrumbs[i]
	}
	return jsonval.NewDict("project_id", projectID, "revision", data.Value("revision"), "parent_id", parentID,
		"breadcrumbs", breadcrumbs, "nodes", nodes, "edges", edges, "boundary_edges", boundary,
		"child_counts", childCounts, "project_assumptions", data.Value("project_assumptions")), nil
}

func rankOf(task jsonval.Dict, index int) float64 {
	if v, ok := task.Get("rank"); ok {
		if f, ok := jsonval.Number(v); ok {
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
		d, _ := x.(jsonval.Dict)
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
		f, _ := jsonval.Number(r)
		if i == 0 || f > bestF {
			best, bestF = r, f
		}
	}
	switch v := best.(type) {
	case float64:
		return v + 1
	default:
		return jsonval.IntOr(v, 0) + 1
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

// ProjectOptions are the owner's settings of a project kept in body.board next to the work-in-progress limits, each
// only while it is set: key (the prefix of the IDs the app gives new tasks), free_tasks (a task needs no place on
// the map), triage (a task an agent creates waits for the owner's decision), keep_iterations_open (the server
// does not complete an ended iteration by itself) and stale_hours (how many hours a task in progress may go without
// an entry in its history before the board marks it as without movement; DefaultStaleHours while it is not set).
var ProjectOptions = []string{"key", "free_tasks", "triage", "keep_iterations_open", "stale_hours"}

// DefaultStaleHours is the threshold of a task in progress without movement when the project has no stale_hours, and
// MaxStaleHours the largest one an owner may set (a year). The app reads the same numbers (src/taskBoard.mjs).
const (
	DefaultStaleHours = 24
	MaxStaleHours     = 8760
)

// ValidStaleHours tells whether v is a threshold the option stale_hours may hold: a whole number of hours from 1 to
// MaxStaleHours.
func ValidStaleHours(v any) bool {
	n, whole := jsonval.Int(v)
	return whole && n >= 1 && n <= MaxStaleHours
}

// ProjectKey is the form of a project key, such as ORD.
var ProjectKey = regexp.MustCompile(`^[A-Z][A-Z0-9]{0,6}$`)

// BoardSettings are the work-in-progress limits the owner set (per column, and per assignee for tasks in progress)
// and the project options that are set.
func BoardSettings(data jsonval.Dict) jsonval.Dict {
	board, _ := data.Value("board").(jsonval.Dict)
	wip := ojson.NewObject()
	if w, ok := Get(board, "wip").(jsonval.Dict); ok {
		wip = CopyDict(w)
	}
	settings := jsonval.NewDict("wip", wip, "wip_per_owner", Get(board, "wip_per_owner"))
	for _, option := range ProjectOptions {
		if v := Get(board, option); jsonval.Truthy(v) {
			settings.Set(option, v)
		}
	}
	return settings
}

func boardOption(data jsonval.Dict, option string) bool {
	board, _ := data.Value("board").(jsonval.Dict)
	return Get(board, option) == true
}

// FreeTasks tells whether the project lets a task go without a place on the map.
func FreeTasks(data jsonval.Dict) bool { return boardOption(data, "free_tasks") }

// KeepIterationsOpen tells whether the project keeps its ended iterations open until the owner completes them.
func KeepIterationsOpen(data jsonval.Dict) bool { return boardOption(data, "keep_iterations_open") }

// CycleClosed tells whether an iteration (an item of body.cycles) is completed: it has the record of its close.
func CycleClosed(cycle jsonval.Dict) bool { return jsonval.Truthy(Get(cycle, "closed")) }

// TaskKey is the prefix of the IDs the app gives new tasks: the project's key, or the first three letters and
// digits of the project ID in upper case (orders: ORD), or T when those are none or start with a digit.
func TaskKey(data jsonval.Dict) string {
	board, _ := data.Value("board").(jsonval.Dict)
	if key, ok := Get(board, "key").(string); ok && ProjectKey.MatchString(key) {
		return key
	}
	var key []byte
	for _, c := range []byte(Str(data, "id")) {
		if len(key) == 3 {
			break
		}
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			key = append(key, c)
		}
	}
	if len(key) == 0 || key[0] <= '9' {
		return "T"
	}
	return string(key)
}

// oldBoardID is an ID the board gave before projects had keys.
var oldBoardID = regexp.MustCompile(`^T-(\d+)$`)

// NumberTask gives a new task the next ID <key>-<n> and keeps n in the project's counter, board.last_number, which
// only grows: changing the key goes on counting, and a deleted task's number never comes back. A document without
// the counter starts it from the highest T-<n>, the IDs the board gave before projects had keys, in the tasks, the
// trash or the history. An ID an agent chooses never sets the count, whatever it looks like (gh-4521 would push the
// numbers into the thousands for good); an ID that is taken (a task's, present, deleted or named by the history,
// or a map element's) is only skipped.
func NumberTask(data jsonval.Dict) string {
	taken := map[string]bool{}
	for _, field := range []string{"tasks", "trash", "nodes", "edges"} {
		for _, item := range Dicts(List(data, field)) {
			taken[Str(item, "id")] = true
		}
	}
	for _, event := range Dicts(List(data, "history")) {
		if s, ok := event.Value("task_id").(string); ok {
			taken[s] = true
		}
	}
	number, counted := Counter(data, "last_number")
	if !counted {
		number = 0
		for _, field := range []string{"tasks", "trash"} {
			for _, item := range Dicts(List(data, field)) {
				number = max(number, oldBoardNumber(Str(item, "id")))
			}
		}
		for _, event := range Dicts(List(data, "history")) {
			number = max(number, oldBoardNumber(Str(event, "task_id")))
		}
	}
	key := TaskKey(data)
	for {
		number++
		if id := key + "-" + strconv.FormatInt(number, 10); !taken[id] {
			SetCounter(data, "last_number", number)
			return id
		}
	}
}

func oldBoardNumber(id string) int64 {
	if m := oldBoardID.FindStringSubmatch(id); m != nil {
		if n, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			return n
		}
	}
	return 0
}

// BoardCounters are the counters in body.board that only grow: the number of the last task the app numbered and of
// the last cycle. The board settings leave them out, and every change of the board keeps them.
var BoardCounters = []string{"last_number", "last_cycle"}

func boardOf(data jsonval.Dict) jsonval.Dict {
	board, _ := data.Value("board").(jsonval.Dict)
	return board
}

// Counter is one of BoardCounters, and whether the document has it.
func Counter(data jsonval.Dict, counter string) (int64, bool) {
	return jsonval.Int(Get(boardOf(data), counter))
}

// SetCounter stores one of BoardCounters, adding the board when the document has none.
func SetCounter(data jsonval.Dict, counter string, value int64) {
	board := boardOf(data)
	if board == nil {
		board = ojson.NewObject()
		data.Set("board", board)
	}
	board.Set(counter, value)
}

// NewTaskStatus checks the status a new task starts in; nil is todo.
func NewTaskStatus(ctx context.Context, value any) (string, error) {
	if value == nil {
		return "todo", nil
	}
	if s, ok := value.(string); ok && contains(NewTaskStatuses, s) {
		return s, nil
	}
	return "", invalid(ctx, "A new task starts in triage, backlog or todo.")
}

// TaskEstimate checks the estimate of a task: a whole number of points.
func TaskEstimate(ctx context.Context, value any) (int64, error) {
	n, ok := jsonval.Int(value)
	if !ok || n < 0 || n > MaxEstimate {
		return 0, invalid(ctx, "The estimate is a whole number from 0 to {max}.", i18n.P{"max": MaxEstimate})
	}
	return n, nil
}

// TaskRelated checks the list of tasks a task relates to: distinct IDs, at most MaxTaskRelated of them.
func TaskRelated(ctx context.Context, value any) ([]any, error) {
	list, ok := value.([]any)
	if !ok || len(list) > MaxTaskRelated {
		return nil, invalid(ctx, "A task relates to at most {count} other tasks.", i18n.P{"count": MaxTaskRelated})
	}
	ids, err := IDs(ctx, list)
	if err != nil {
		return nil, err
	}
	return jsonval.Strings(ids), nil
}

// CheckRelated refuses related tasks the project does not have, and the task itself.
func CheckRelated(ctx context.Context, data jsonval.Dict, taskID string, related []string) error {
	tasks := Index(List(data, "tasks"))
	var missing []string
	for _, id := range related {
		if id == taskID {
			return invalid(ctx, "A task cannot be related to itself.")
		}
		if !Has(tasks, id) {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		return invalid(ctx, "These related tasks do not exist: {tasks}.", i18n.P{"tasks": strings.Join(missing, ", ")})
	}
	return nil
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
		if !ok || jsonval.Strip(s) == "" || jsonval.Len(jsonval.Strip(s)) > MaxTaskLabel {
			return nil, invalid(ctx, "A label has 1 to {count} characters.", i18n.P{"count": MaxTaskLabel})
		}
		name := strings.Join(jsonval.Split(s), " ")
		if !seen[jsonval.Casefold(name)] {
			seen[jsonval.Casefold(name)] = true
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
	s = jsonval.Strip(s)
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
				i18n.P{"value": jsonval.Slice(jsonval.Str(value), 0, 120)})
		}
		name := repo + "#" + strconv.FormatInt(number, 10)
		if !seen[jsonval.Casefold(name)] {
			seen[jsonval.Casefold(name)] = true
			result = append(result, name)
		}
	}
	return result, nil
}

// ListWork lists tasks in queue order, optionally of one status or assignee (owner nil: anyone). Canceled tasks are
// listed only when asked for by their status.
func ListWork(ctx context.Context, projectID string, status, owner any) ([]any, error) {
	return FilterWork(ctx, projectID, WorkFilter{Status: status, Owner: owner})
}

// WorkFilter narrows ListWork; nil fields do not filter. Cycle is a cycle's ID, or "current" for the cycle that
// contains today and is not completed; Milestone is a milestone's ID.
type WorkFilter struct {
	Status, Owner, Cycle, Milestone any
}

// FilterWork is ListWork with the filters of list_work.
func FilterWork(ctx context.Context, projectID string, f WorkFilter) ([]any, error) {
	if f.Status != nil {
		if s, ok := f.Status.(string); !ok || !TaskStates[s] {
			return nil, invalid(ctx, "Unknown task status.")
		}
	}
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	cycle, err := planned(ctx, data, f.Cycle, "cycles", i18n.N_("Iteration {id} not found."))
	if err != nil {
		return nil, err
	}
	milestone, err := planned(ctx, data, f.Milestone, "milestones", i18n.N_("Milestone {id} not found."))
	if err != nil {
		return nil, err
	}
	out := []any{}
	if f.Cycle != nil && cycle == "" {
		return out, nil // no cycle contains today
	}
	for _, task := range Dicts(TaskQueue(List(data, "tasks"))) {
		listed := task.Value("status") == f.Status || !jsonval.Truthy(f.Status) && task.Value("status") != "canceled"
		if listed && (f.Owner == nil || jsonval.Equal(task.Value("owner"), f.Owner)) &&
			(cycle == "" || Str(task, "cycle") == cycle) && (milestone == "" || Str(task, "milestone") == milestone) {
			out = append(out, task)
		}
	}
	return out, nil
}

// planned is the ID of the cycle or milestone a filter names ("" for none). "current" names the cycle that contains
// today's date on this machine and is not completed, and is "" too when no cycle does.
func planned(ctx context.Context, data jsonval.Dict, value any, list, missing string) (string, error) {
	if value == nil {
		return "", nil
	}
	items := Dicts(List(data, list))
	if value == "current" && list == "cycles" {
		today := time.Now().Format("2006-01-02")
		for _, item := range items {
			if Str(item, "start") <= today && today <= Str(item, "end") && !CycleClosed(item) {
				return Str(item, "id"), nil
			}
		}
		return "", nil
	}
	key, err := ID(ctx, value)
	if err != nil {
		return "", err
	}
	if !Has(Index(List(data, list)), key) {
		return "", invalid(ctx, missing, i18n.P{"id": key})
	}
	return key, nil
}

// Task finds a task of a project document.
func Task(ctx context.Context, data jsonval.Dict, taskID any) (jsonval.Dict, error) {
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

// NewTask holds the optional fields of CreateTask; nil fields are not given. RequestID makes a call without a task
// ID safe to repeat. Internal says the author is one of the app's own agents (the panel's planner), whose tasks
// skip triage.
type NewTask struct {
	Depends, Anchors, Description, Criteria, Owner, Reviewer, Priority, Labels, Checklist, Start, Due, Parent any

	RequestID, Status, Estimate, Related any

	// Code is the repository and branch of a task that changes code, or no_code (coderef.go).
	Code CodeGiven

	Internal bool
}

// CreateTask creates a task over MCP. Anchors pin it to at least one map element (node or edge), so every task
// belongs to a visible part of the project, unless the project allows free tasks. Owner assigns it to a member, who
// claims it to start; Criteria tell the reviewer when to accept the result. Repeating the same call returns the same
// task. Without a taskID the app numbers the task (NumberTask), and the same RequestID of the same author finds it
// again. With the project option triage on, a task starts in triage whatever status was asked for, unless the author
// is Internal or it is a subtask of the author's own open work (ownOpenWork).
func CreateTask(ctx context.Context, projectID string, taskID, label, author any, f NewTask) (jsonval.Dict, error) {
	var key, request string
	var err error
	switch {
	case taskID != nil:
		key, err = ID(ctx, taskID)
	case f.RequestID != nil:
		request, err = ID(ctx, f.RequestID)
	default:
		err = invalid(ctx, "Give task_id, or request_id to let the app number the task.")
	}
	if err != nil {
		return nil, err
	}
	status, err := NewTaskStatus(ctx, f.Status)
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
			if jsonval.Strip(s) != "" {
				details.Set(p.field, jsonval.Strip(s))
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
			details.Set(p.field, jsonval.Strip(s))
		}
	}
	if f.Priority != nil {
		p, err := TaskPriority(ctx, f.Priority)
		if err != nil {
			return nil, err
		}
		details.Set("priority", p)
	}
	if jsonval.Truthy(f.Labels) {
		labels, err := TaskLabels(ctx, f.Labels)
		if err != nil {
			return nil, err
		}
		details.Set("labels", labels)
	}
	if jsonval.Truthy(f.Checklist) {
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
		if jsonval.Truthy(p.value) {
			d, err := TaskDate(ctx, p.value, p.field)
			if err != nil {
				return nil, err
			}
			details.Set(p.field, d)
		}
	}
	if f.Estimate != nil {
		estimate, err := TaskEstimate(ctx, f.Estimate)
		if err != nil {
			return nil, err
		}
		details.Set("estimate", estimate)
	}
	var related []any
	if f.Related != nil {
		if related, err = TaskRelated(ctx, f.Related); err != nil {
			return nil, err
		}
		if len(related) > 0 {
			details.Set("related", related)
		}
	}
	var result jsonval.Dict
	err = Transaction(ctx, true, func(tx *Tx) error {
		data, err := Project(tx, projectID)
		if err != nil {
			return err
		}
		tasks := Index(List(data, "tasks"))
		parentKey := ""
		if f.Parent != nil && jsonval.Str(f.Parent) != "" {
			p, err := ID(ctx, f.Parent)
			if err != nil {
				return err
			}
			parentKey = p
		}
		same := func(existing jsonval.Dict) bool {
			return jsonval.Equal(existing.Value("created_by"), author) && jsonval.Equal(existing.Value("label"), label) &&
				jsonval.Equal(existing.Value("depends"), jsonval.Strings(depends)) && Str(existing, "parent") == parentKey
		}
		if request != "" {
			for _, existing := range Dicts(List(data, "tasks")) {
				if Str(existing, "created_request_id") == request && jsonval.Equal(existing.Value("created_by"), author) {
					if !same(existing) {
						return conflict(ctx, "This request ID was used for another task.")
					}
					result = existing
					return nil
				}
			}
			key = NumberTask(data)
		}
		if existing := Item(tasks, key); jsonval.Truthy(existing) {
			if same(existing) {
				result = existing
				return nil
			}
			return conflict(ctx, "Another task has this ID.")
		}
		if Has(Index(List(data, "nodes")), key) || Has(Index(List(data, "edges")), key) {
			return conflict(ctx, "This ID belongs to a System element.")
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
		// A subtask points at an existing task, and the chain of parents never loops back to this one.
		if parentKey == key {
			return invalid(ctx, "A task cannot be its own parent.")
		}
		if parentKey != "" {
			parent := Item(tasks, parentKey)
			if parent == nil {
				return invalid(ctx, "The parent task does not exist. A subtask needs an existing parent task.")
			}
			seen := map[string]bool{}
			for a := parent; a != nil && !seen[Str(a, "id")]; {
				id := Str(a, "id")
				if id == key {
					return invalid(ctx, "These tasks would make a cycle: the subtask would sit under itself.")
				}
				seen[id] = true
				a = Item(tasks, Str(a, "parent"))
			}
		}
		if err := CheckRelated(ctx, data, key, StrList(related)); err != nil {
			return err
		}
		if len(anchors) == 0 && parentKey != "" {
			// A subtask without its own anchors takes the parent's place on the map.
			anchors = StrList(Item(tasks, parentKey).Value("anchors"))
		}
		if len(anchors) == 0 && !FreeTasks(data) {
			return invalid(ctx, "Pin the task to at least one System element (anchors: the ID of a node or an "+
				"arrow). A task without a System element cannot be created.")
		}
		elements := Index(append(append([]any{}, List(data, "nodes")...), List(data, "edges")...))
		var unknown []string
		for _, a := range anchors {
			if !AnchorExists(elements, a) {
				unknown = append(unknown, a)
			}
		}
		if len(unknown) > 0 {
			return invalid(ctx, "These elements are not in the project: {ids}. Read the project with get_project and give "+
				"existing IDs.", i18n.P{"ids": strings.Join(unknown, ", ")})
		}
		if boardOption(data, "triage") && !f.Internal && !ownOpenWork(Item(tasks, parentKey), author) {
			status = "triage" // the owner decides first whether the work is wanted
		}
		task := jsonval.NewDict("id", key, "label", label, "status", status, "owner", nil, "depends", jsonval.Strings(depends),
			"anchors", jsonval.Strings(anchors), "created_by", author, "updated_at", Now(), "rank", NextRank(List(data, "tasks")))
		merge(task, details)
		if err := applyCode(ctx, tx, projectID, task, f.Code); err != nil {
			return err
		}
		if parentKey != "" {
			task.Set("parent", parentKey)
		}
		if request != "" {
			task.Set("created_request_id", request)
		}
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

// ownOpenWork tells whether a parent task is work the owner let through and the author is doing: open past triage
// and backlog, and assigned to the author. Only a subtask of such a task skips triage; any other parent (one in
// triage or backlog, a closed one, or one assigned to someone else or to nobody) would let an agent file new work
// under an unrelated task and walk around the owner's triage.
func ownOpenWork(parent jsonval.Dict, author any) bool {
	if parent == nil {
		return false
	}
	switch parent.Value("status") {
	case "todo", "in_progress", "blocked", "review":
		return jsonval.Truthy(parent.Value("owner")) && jsonval.Equal(parent.Value("owner"), author)
	}
	return false
}

// Prerequisites refuses work on a task whose required tasks are not finished: done, or canceled, since work that
// will not be done holds nothing up.
// @logic fn Prerequisites
func Prerequisites(ctx context.Context, data, task jsonval.Dict) error {
	tasks := Index(List(data, "tasks"))
	var unfinished []string
	// @logic act "Zależności, które nie są zamknięte"
	for _, key := range StrList(task.Value("depends")) {
		if !TaskClosed(Get(Item(tasks, key), "status")) { // @logic ignore: collects them
			unfinished = append(unfinished, key)
		}
	}
	// @logic if "są niezamknięte zależności?" v="Niedokończone zależności"
	if len(unfinished) > 0 {
		// @logic end err "conflict: Finish these tasks first" s=19,20
		return conflict(ctx, "Finish these tasks first: {tasks}.", i18n.P{"tasks": strings.Join(unfinished, ", ")})
	}
	return nil
}

// ClaimTask makes the actor the assignee of a task to do and starts it. code may give the branch of the task's
// change (or no_code); in a project with repositories a task is started only with a branch or no_code (needsBranch).
// @logic fn ClaimTask partial
func ClaimTask(ctx context.Context, projectID string, taskID, actor any, code ...CodeGiven) (jsonval.Dict, error) {
	if _, err := Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	var result jsonval.Dict
	// @logic tx "transakcja zapisu (BEGIN IMMEDIATE): z dwóch agentów wygrywa jeden"
	err := Transaction(ctx, true, func(tx *Tx) error {
		// @logic act "Wczytaj projekt" s=8
		data, err := Project(tx, projectID)
		if err != nil {
			return err
		}
		// @logic act "Znajdź zadanie"
		task, err := Task(ctx, data, taskID)
		if err != nil {
			return err
		}
		owner := task.Value("owner")
		// @logic if "już moje i w toku?"
		if jsonval.Equal(owner, actor) && task.Value("status") == "in_progress" {
			// @logic end ok "zadanie bez zmian"
			result = task
			return nil
		}
		// @logic if "ma innego wykonawcę?" v="Zajęte"
		if owner != nil && owner != "" && !jsonval.Equal(owner, actor) {
			// @logic end err "conflict: The task already has an assignee" s=17,18
			return conflict(ctx, "The task already has an assignee: {name}.", i18n.P{"name": owner})
		}
		// @logic if "status = todo?" then=nie else=tak
		if task.Value("status") != "todo" {
			// @logic end err "conflict: not available to claim"
			return conflict(ctx, "The task is not available to claim.")
		}
		// @logic call "Zależności zamknięte?" -> Prerequisites s=9
		if err := Prerequisites(ctx, data, task); err != nil {
			return err
		}
		// @logic act "Gałąź zadania albo no_code"
		if err := applyCode(ctx, tx, projectID, task, first(code)); err != nil {
			return err
		}
		if err := needsBranch(ctx, tx, projectID, task); err != nil {
			return err
		}
		// @logic if "właściciel ustawił limit WIP?" then=tak else=nie
		if limit := BoardSettings(data).Value("wip_per_owner"); jsonval.Truthy(limit) {
			var busy []string
			// @logic act "Policz zadania w toku"
			for _, item := range Dicts(List(data, "tasks")) {
				if jsonval.Equal(item.Value("owner"), actor) && item.Value("status") == "in_progress" {
					busy = append(busy, Str(item, "id"))
				}
			}
			// @logic if "limit osiągnięty?"
			if l, ok := jsonval.Number(limit); ok && float64(len(busy)) >= l {
				// @logic end err "conflict: limit zadań w toku"
				return conflict(ctx, "The owner set a limit of tasks in progress per assignee: {limit}. Yours: {tasks}. "+
					"Finish or hand back one of them first.", i18n.P{"limit": limit, "tasks": strings.Join(busy, ", ")})
			}
		}
		// The assumptions the assignee starts from: those of every element the task is pinned to, in either form of
		// its anchor, and for an element of the System those above and below it (boundElements), by element id.
		elements := Index(append(append([]any{}, List(data, "nodes")...), List(data, "edges")...))
		nodes := Index(List(data, "nodes"))
		rules := ojson.NewObject()
		// @logic loop "dla każdej kotwicy zadania"
		for _, anchor := range StrList(task.Value("anchors")) {
			target := AnchorElement(elements, anchor)
			for _, element := range boundElements(List(data, "nodes"), elements, nodes, anchor) {
				key := Str(element, "id")
				if key != target && len(anyList(getOr(element, "assumptions", []any{}))) == 0 {
					continue
				}
				if !Has(rules, key) {
					// @logic act "Założenia elementu i otoczenia" s=10
					rules.Set(key, elementAssumptions(data, key, element))
				}
			}
		}
		// @logic act "owner = agent, status in_progress"
		task.Set("owner", actor)
		task.Set("status", "in_progress")
		task.Set("updated_at", Now())
		// @logic act "claimed_revision i claimed_assumptions" s=10
		task.Set("claimed_revision", data.Value("revision"))
		task.Set("claimed_assumptions", rules)
		// @logic act "Historia: task_claimed"
		History(data, "task_claimed", actor, "task_id", taskID)
		// @logic act "Zapisz dokument projektu" s=11
		if err := Save(tx, data); err != nil {
			return err
		}
		result = task
		return nil
	})
	return result, err
}

// OwnedTask is a task the actor is assigned to.
func OwnedTask(ctx context.Context, data jsonval.Dict, taskID, actor any) (jsonval.Dict, error) {
	if _, err := Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	task, err := Task(ctx, data, taskID)
	if err != nil {
		return nil, err
	}
	if !jsonval.Equal(task.Value("owner"), actor) {
		return nil, forbidden(ctx, "Only the assignee can update this task.")
	}
	return task, nil
}

// ownerStatuses are the statuses only the owner moves a task into and out of: triage and backlog wait for the
// owner's plan, canceled closes work that will not be done.
var ownerStatuses = set("triage", "backlog", "canceled")

// outOfAgentsHands refuses work on a task whose status a person set and only a person changes: accepted, canceled,
// or moved back to triage or backlog. The refusal says why, so the agent is not sent to claim the task again.
func outOfAgentsHands(ctx context.Context, task jsonval.Dict) error {
	switch task.Value("status") {
	case "done":
		return conflict(ctx, "A person has already accepted the result of this task.")
	case "canceled":
		return conflict(ctx, "The task was canceled.")
	case "triage", "backlog":
		return conflict(ctx, "The owner has not planned this task for work yet.")
	}
	return nil
}

// UpdateTask changes the status or the note of the actor's task, and with code the branch of the task's change
// (or no_code).
func UpdateTask(ctx context.Context, projectID string, taskID, actor, status, note any, codes ...CodeGiven) (jsonval.Dict, error) {
	code := first(codes)
	if status == nil && note == nil && !code.given() {
		return nil, invalid(ctx, "Give a status or the text of the update.")
	}
	if status != nil {
		if s, ok := status.(string); !ok || !TaskStates[s] {
			return nil, invalid(ctx, "Unknown task status.")
		}
		if ownerStatuses[status.(string)] {
			return nil, forbidden(ctx, "Only the owner moves a task to triage, backlog or canceled.")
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
	var result jsonval.Dict
	err := Transaction(ctx, true, func(tx *Tx) error {
		data, err := Project(tx, projectID)
		if err != nil {
			return err
		}
		task, err := OwnedTask(ctx, data, taskID, actor)
		if err != nil {
			return err
		}
		if err := outOfAgentsHands(ctx, task); err != nil {
			return err
		}
		codeBefore := Copy(task.Value("code_ref"))
		noCodeBefore := task.Value("no_code")
		if err := applyCode(ctx, tx, projectID, task, code); err != nil {
			return err
		}
		codeChanged := !jsonval.Equal(codeBefore, task.Value("code_ref")) || !jsonval.Equal(noCodeBefore, task.Value("no_code"))
		if codeChanged {
			History(data, "task_code", actor, "task_id", taskID, "code_ref", task.Value("code_ref"),
				"no_code", task.Value("no_code"))
		}
		newStatus := status
		if !jsonval.Truthy(newStatus) {
			newStatus = task.Value("status")
		}
		if newStatus == "in_progress" || newStatus == "review" || newStatus == "done" {
			if err := Prerequisites(ctx, data, task); err != nil {
				return err
			}
		}
		if jsonval.Equal(newStatus, task.Value("status")) && (note == nil || jsonval.Equal(note, getOr(task, "note", ""))) {
			result = task
			if codeChanged {
				task.Set("updated_at", Now())
				return Save(tx, data)
			}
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
	Local    *Local // a comment the server writes: its English text again, for the interface to show in its language
}

// Local is a text the server writes on its own (no person's request gives it a language), kept as its English
// template and parameters with the event, so the interface shows it in the reader's language (TEN-103). The text of
// the event itself stays English, as agents read it.
type Local struct {
	Text   string
	Params i18n.P
}

// Dict is the record of a local text in an event.
func (l *Local) Dict() jsonval.Dict {
	params := ojson.NewObject()
	for k, v := range l.Params {
		params.Set(k, v)
	}
	return jsonval.NewDict("text", l.Text, "params", params)
}

// CommentTask adds an entry to a task's work log: what the agent did, found or decided while working. Minutes is
// the time spent on the step being described. Any project member, the owner too, may comment; the log stays in the
// task history next to status changes.
func CommentTask(ctx context.Context, projectID string, taskID, actor, comment any, c Comment) (jsonval.Dict, error) {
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
		if m, ok := jsonval.Int(c.Minutes); !ok || m <= 0 || m > 24*60 {
			return nil, invalid(ctx, "Give the time of work in minutes, from 1 to 1440.")
		}
	}
	extra := ojson.NewObject()
	if jsonval.Truthy(c.Minutes) {
		extra.Set("minutes", c.Minutes)
	}
	if len(c.Mentions) > 0 {
		extra.Set("mentions", jsonval.Strings(c.Mentions))
	}
	if c.Local != nil {
		extra.Set("i18n", c.Local.Dict())
	}
	var result jsonval.Dict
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
			if !jsonval.Truthy(thread) {
				thread = parent.Value("comment_id")
			}
			extra.Set("reply_to", thread)
		}
		task.Set("updated_at", Now())
		fields := []any{"task_id", task.Value("id"), "comment", jsonval.Strip(text), "kind", kind, "status", task.Value("status"),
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
func TaskComment(ctx context.Context, data jsonval.Dict, taskID string, commentID any) (jsonval.Dict, error) {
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
			raw = jsonval.NewDict("text", s)
		}
		item, ok := raw.(jsonval.Dict)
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
		if !ok || jsonval.Strip(text) == "" || jsonval.Len(jsonval.Strip(text)) > MaxChecklistText {
			return nil, invalid(ctx, "A checklist item has 1 to {count} characters.", i18n.P{"count": MaxChecklistText})
		}
		var key string
		if jsonval.Truthy(item.Value("id")) {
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
		result = append(result, jsonval.NewDict("id", key, "text", strings.Join(jsonval.Split(text), " "), "done", item.Value("done") == true))
	}
	return result, nil
}

// Code checks what changed in the code for a result: commits, a pull request and a summary of the diff.
func Code(ctx context.Context, value any) (jsonval.Dict, error) {
	if value == nil {
		return nil, nil
	}
	d, ok := value.(jsonval.Dict)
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
	if !jsonval.Truthy(commitsV) {
		commitsV = []any{}
	}
	commits, ok := commitsV.([]any)
	if ok && len(commits) <= 50 {
		for _, c := range commits {
			s, isString := c.(string)
			if !isString || jsonval.Strip(s) == "" || jsonval.Len(s) > 300 {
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
		if !isString || jsonval.Len(s) > 500 || !(strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://")) {
			return nil, invalid(ctx, "pull_request is the address of the pull request.")
		}
	}
	summaryV := d.Value("summary")
	if !jsonval.Truthy(summaryV) {
		summaryV = ""
	}
	summary, err := Text(ctx, summaryV, "summary", false)
	if err != nil {
		return nil, err
	}
	summary = jsonval.Slice(jsonval.Strip(summary), 0, 8000)
	code := ojson.NewObject()
	stripped := make([]any, len(commits))
	for i, c := range commits {
		stripped[i] = jsonval.Strip(c.(string))
	}
	if len(stripped) > 0 {
		code.Set("commits", stripped)
	}
	if jsonval.Truthy(pull) {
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
func RecordResult(ctx context.Context, projectID string, taskID, actor, result, requestID, rulesRevision, code any) (jsonval.Dict, error) {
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
	var out jsonval.Dict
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
			if !jsonval.Equal(existing.Value("task_id"), taskID) || !jsonval.Equal(existing.Value("result"), result) {
				return conflict(ctx, "This request ID was used for another result.")
			}
			out, err = Task(ctx, data, taskID)
			return err
		}
		task, err := OwnedTask(ctx, data, taskID, actor)
		if err != nil {
			return err
		}
		if err := outOfAgentsHands(ctx, task); err != nil {
			return err
		}
		if s := task.Value("status"); s != "in_progress" && s != "review" {
			return conflict(ctx, "Claim the task before you submit a result.")
		}
		if err := Prerequisites(ctx, data, task); err != nil {
			return err
		}
		revision := jsonval.IntOr(data.Value("revision"), 0)
		if rulesRevision != nil && requested > revision {
			return invalid(ctx, "The project is at revision {revision}, not {requested}.",
				i18n.P{"revision": data.Value("revision"), "requested": rulesRevision})
		}
		claimed := revision
		if v, ok := task.Get("claimed_revision"); ok {
			claimed = jsonval.IntOr(v, 0)
		}
		baseline := max(claimed, jsonval.IntOr(task.Value("rules_revision"), 0), requested)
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
				part := jsonval.Str(d.Value("label")) + " (" + jsonval.Str(d.Value("id")) + ", r" + jsonval.Str(d.Value("changed_revision")) + ")"
				named := i18n.P{"label": d.Value("label"), "id": d.Value("id"), "revision": d.Value("changed_revision")}
				switch {
				case d.Value("removed") == true:
					part = t(ctx, "{label} ({id}, removed in r{revision})", named)
				case d.Value("binds") == false:
					part = t(ctx, "{label} ({id}, no longer binds the task since r{revision})", named)
				case d.Value("binds") == true:
					part = t(ctx, "{label} ({id}, binds the task since r{revision})", named)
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
		if codeValue != nil {
			if err := commitsToCodeRef(ctx, tx, projectID, task, anyList(codeValue.Value("commits"))); err != nil {
				return err
			}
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

// StartPushedTask moves a task in To do to In progress after the first push to its branch (TEN-103), with the
// reason in its history. A task elsewhere, or one whose prerequisites are not done, stays as it is; it says whether
// the task moved.
func StartPushedTask(ctx context.Context, projectID string, taskID any, actor string, note *Local) (bool, error) {
	moved := false
	err := Transaction(ctx, true, func(tx *Tx) error {
		data, err := Project(tx, projectID)
		if err != nil {
			return err
		}
		task, err := Task(ctx, data, taskID)
		if err != nil {
			return err
		}
		if task.Value("status") != "todo" || jsonval.Truthy(task.Value("deleted_at")) || Prerequisites(ctx, data, task) != nil {
			return nil
		}
		task.Set("status", "in_progress")
		task.Set("updated_at", Now())
		History(data, "task_updated", actor, "task_id", task.Value("id"), "before", "todo", "after", "in_progress",
			"note", i18n.T(i18n.With(ctx, "en"), note.Text, note.Params), "i18n", note.Dict())
		moved = true
		return Save(tx, data)
	})
	return moved, err
}

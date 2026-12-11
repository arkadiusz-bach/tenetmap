package store

import (
	"context"
	"math"
	"regexp"
	"sort"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// Kinds of map elements and the project fields that hold them, in order.
var Kinds = []struct{ Kind, Field string }{{"node", "nodes"}, {"edge", "edges"}, {"task", "tasks"}}

func fieldOf(kind string) string {
	for _, k := range Kinds {
		if k.Kind == kind {
			return k.Field
		}
	}
	return ""
}

var (
	NodeTypes = set("action", "start", "end", "blocked_end", "decision", "group", "note", "assumption", "diagram",
		"service", "process", "thread", "function")
	DiagramKinds     = set("flow", "assumptions", "sequence")
	TaskStates       = set(TaskStatusOrder...)
	TaskCommentKinds = set("comment", "progress", "summary", "finding", "decision")
	FinalStates      = set("approved", "rejected")
	NodeFields       = set("label", "type", "x", "y", "description", "assumptions", "parent", "owner", "sequence",
		"diagram_kind", "tags", "actors", "status", "superseded_by", "rationale", "decided", "unit")
	EdgeFields = set("label", "source", "target", "condition", "description", "assumptions", "relation", "unit")
)

// TaskStatusOrder is every status of a task in the order of the board. triage holds new tasks that wait for the
// owner's decision and backlog accepted tasks that are not planned yet; todo is ready to be picked up, and agents
// claim only from there. canceled closes work that will not be done, as done closes work accepted by a person.
var TaskStatusOrder = []string{"triage", "backlog", "todo", "in_progress", "blocked", "review", "done", "canceled"}

// NewTaskStatuses are the statuses a new task may start in; todo is the default.
var NewTaskStatuses = []string{"triage", "backlog", "todo"}

// TaskClosed tells whether a task is closed: done, or canceled.
func TaskClosed(status any) bool { return status == "done" || status == "canceled" }

// TaskPriorities, most pressing first. A task without one has none.
var TaskPriorities = []string{"urgent", "high", "medium", "low"}

var (
	// AboutStatuses are the stages of a project as its about card gives them.
	AboutStatuses = []string{"backlog", "planned", "started", "paused", "completed", "canceled"}
	// UpdateHealth is how a status update rates the project.
	UpdateHealth = []string{"on_track", "at_risk", "off_track"}
	// ViewLayouts are the ways a saved view lays out the tasks.
	ViewLayouts = []string{"board", "list"}
)

// RuleStatuses: an assumption binds agents while accepted (no status). proposed is a visible candidate,
// superseded is history.
var RuleStatuses = []string{"accepted", "proposed", "superseded"}

// DecisionFields of an assumption.
var DecisionFields = []string{"status", "superseded_by", "rationale", "decided"}

const (
	MaxTaskLabels, MaxTaskLabel    = 12, 40
	MaxChecklist, MaxChecklistText = 50, 300
	MaxTaskPulls                   = 20
	MaxTaskRelated                 = 20
	MaxEstimate                    = 100
	MinParticipants                = 2
	MaxParticipants                = 8
	MaxMessages                    = 40
	MaxParticipantName             = 60
	MaxMessageLabel                = 160
	MaxNodeNames, MaxNodeNameLen   = 32, 48
	// LocalReviewer records browser actions until the owner gives their name (team.SetOwner).
	LocalReviewer = "Local reviewer"
	// FormerLocalReviewer is the same name before the interface spoke English.
	FormerLocalReviewer = "Recenzent lokalny"
	OwnerID             = "owner"
)

const githubRepo = `[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}`

var (
	// PullURL is a pull request's address on GitHub.
	PullURL = regexp.MustCompile(`^https?://(?:www\.)?github\.com/(` + githubRepo + `)/pull/([1-9]\d{0,8})(?:[/?#]\S*)?$`)
	// PullRef is owner/name#number.
	PullRef = regexp.MustCompile(`^(` + githubRepo + `)#([1-9]\d{0,8})$`)
	idRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,119}$`)
)

func set(values ...string) map[string]bool {
	m := map[string]bool{}
	for _, v := range values {
		m[v] = true
	}
	return m
}

func t(ctx context.Context, text string, params ...i18n.P) string {
	return i18n.T(ctx, text, params...)
}

func invalid(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.Invalidf(t(ctx, text, params...))
}

func conflict(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.Conflictf(t(ctx, text, params...))
}

func notFound(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.NotFoundf(t(ctx, text, params...))
}

func forbidden(ctx context.Context, text string, params ...i18n.P) error {
	return apperr.Forbiddenf(t(ctx, text, params...))
}

// Text checks a text field: a string of up to 16000 characters, not blank when required.
func Text(ctx context.Context, value any, label string, required bool) (string, error) {
	s, ok := value.(string)
	if !ok || jsonval.Len(s) > 16000 || (required && jsonval.Strip(s) == "") {
		return "", invalid(ctx, "Invalid field “{field}”.", i18n.P{"field": label})
	}
	return s, nil
}

// ID checks an ID: 1–120 ASCII letters, digits or . _ : -, starting with a letter or digit.
func ID(ctx context.Context, value any) (string, error) {
	s, ok := value.(string)
	if !ok || !idRe.MatchString(s) {
		return "", invalid(ctx, "An ID needs 1–120 ASCII letters, digits or the characters . _ : -.")
	}
	return s, nil
}

func number(ctx context.Context, value any, label string) error {
	f, ok := jsonval.Number(value)
	if !ok || math.Abs(f) > 10000000 || math.IsInf(f, 0) || math.IsNaN(f) {
		return invalid(ctx, "Invalid coordinate {name}.", i18n.P{"name": label})
	}
	return nil
}

// Revision checks a revision or version number: a whole number of at least 0.
func Revision(ctx context.Context, value any) (int64, error) {
	i, ok := jsonval.Int(value)
	if !ok || i < 0 {
		return 0, invalid(ctx, "A revision or version number must be a whole number of at least 0.")
	}
	return i, nil
}

// IDs checks a list of distinct IDs.
func IDs(ctx context.Context, value any) ([]string, error) {
	list, ok := value.([]any)
	if !ok {
		if s, ok := value.([]string); ok {
			list = jsonval.Strings(s)
		} else {
			return nil, invalid(ctx, "Expected a list of IDs.")
		}
	}
	seen := map[string]bool{}
	result := make([]string, 0, len(list))
	for _, v := range list {
		id, err := ID(ctx, v)
		if err != nil {
			return nil, err
		}
		result = append(result, id)
		seen[id] = true
	}
	if len(seen) != len(result) {
		return nil, invalid(ctx, "Repeated IDs.")
	}
	return result, nil
}

func blank(key, name string) jsonval.Dict {
	return jsonval.NewDict("id", key, "name", name, "revision", int64(0), "nodes", []any{}, "edges", []any{},
		"tasks", []any{}, "history", []any{})
}

// Index maps the "id" of each item to the item, in the order of the list.
func Index(items []any) *ojson.Object {
	index := ojson.NewObject()
	for _, item := range items {
		if d, ok := item.(jsonval.Dict); ok {
			index.Set(jsonval.Str(d.Value("id")), d)
		}
	}
	return index
}

// Item is index[key] as a dict, or nil.
func Item(index *ojson.Object, key string) jsonval.Dict {
	d, _ := index.Value(key).(jsonval.Dict)
	return d
}

// Values is the dicts of an index, in order.
func Values(index *ojson.Object) []any {
	out := make([]any, 0, index.Len())
	for _, k := range index.Keys() {
		out = append(out, index.Value(k))
	}
	return out
}

// List is data[field] as a list.
func List(d jsonval.Dict, field string) []any {
	if d == nil {
		return nil
	}
	l, _ := d.Value(field).([]any)
	return l
}

// Dicts is the dicts of a list.
func Dicts(items []any) []jsonval.Dict {
	out := make([]jsonval.Dict, 0, len(items))
	for _, x := range items {
		if d, ok := x.(jsonval.Dict); ok {
			out = append(out, d)
		}
	}
	return out
}

// Str is d[key] as a string, or "".
func Str(d jsonval.Dict, key string) string {
	if d == nil {
		return ""
	}
	s, _ := d.Value(key).(string)
	return s
}

// Get is d.get(key) for a dict that may be nil.
func Get(d jsonval.Dict, key string) any {
	if d == nil {
		return nil
	}
	return d.Value(key)
}

// Has is key in d.
func Has(d jsonval.Dict, key string) bool {
	if d == nil {
		return false
	}
	_, ok := d.Get(key)
	return ok
}

// StrList is a list of strings from a JSON list (other items skipped).
func StrList(v any) []string {
	var out []string
	for _, x := range anyList(v) {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func anyList(v any) []any {
	switch t := v.(type) {
	case []any:
		return t
	case []string:
		return jsonval.Strings(t)
	}
	return nil
}

// Copy is a deep copy of a value.
func Copy(v any) any { return ojson.Clone(v) }

// CopyDict is a deep copy of a dict.
func CopyDict(d jsonval.Dict) jsonval.Dict {
	if d == nil {
		return nil
	}
	return ojson.Clone(d).(jsonval.Dict)
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func contains(values []string, v string) bool {
	for _, x := range values {
		if x == v {
			return true
		}
	}
	return false
}

// unique keeps the first of each value, like list(dict.fromkeys(values)).
func unique(values []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range values {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

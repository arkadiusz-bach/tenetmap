package team

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// Questions. A question is pinned to a map element or a task. The owner answers it in the app, or closes it without
// an answer. An answer guides the agent but binds only once the owner approves it on the map as an assumption,
// which DraftRule prepares as an ordinary draft for review.

// QuestionStates are the states of a question.
var QuestionStates = []string{"open", "answered", "dismissed"}

const MaxQuestion, MaxAnswer, MaxOption, MaxOptions = 2000, 4000, 200, 6

// limited checks a text of up to limit characters; an optional one may be nil, and a blank one is nil.
func limited(ctx context.Context, value any, label string, limit int, required bool) (any, error) {
	if value == nil && !required {
		return nil, nil
	}
	s, ok := value.(string)
	if !ok || py.Len(s) > limit || (required && py.Strip(s) == "") {
		return nil, invalid(ctx, "The field “{field}” takes text of up to {limit} characters.",
			i18n.P{"field": label, "limit": limit})
	}
	if s = py.Strip(s); s == "" {
		return nil, nil
	}
	return s, nil
}

func excerpt(text string, limit int) string {
	text = strings.Join(py.Split(text), " ")
	if py.Len(text) <= limit {
		return text
	}
	return strings.TrimRightFunc(py.Slice(text, 0, limit-1), py.IsSpace) + "…"
}

func questions(data py.Dict) []py.Dict {
	if !store.Has(data, "questions") {
		data.Set("questions", []any{})
	}
	return store.Dicts(store.List(data, "questions"))
}

func question(ctx context.Context, data py.Dict, questionID any) (py.Dict, error) {
	if _, err := store.ID(ctx, questionID); err != nil {
		return nil, err
	}
	for _, item := range questions(data) {
		if py.Equal(item.Value("id"), questionID) {
			return item, nil
		}
	}
	return nil, notFound(ctx, "Question {id} not found.", i18n.P{"id": questionID})
}

// taskRef are the history fields that list a question's events in the history of its task.
func taskRef(item py.Dict) []any {
	if py.Truthy(item.Value("task_id")) {
		return []any{"task_id", item.Value("task_id")}
	}
	return nil
}

func options(ctx context.Context, value any) ([]any, error) {
	if value == nil {
		return []any{}, nil
	}
	list, ok := value.([]any)
	if !ok || len(list) > MaxOptions {
		return nil, invalid(ctx, "Give at most {limit} suggested answers.", i18n.P{"limit": MaxOptions})
	}
	result := []any{}
	seen := map[string]bool{}
	for _, option := range list {
		v, err := limited(ctx, option, "options", MaxOption, true)
		if err != nil {
			return nil, err
		}
		result = append(result, v)
		seen[py.Casefold(v.(string))] = true
	}
	if len(seen) != len(result) {
		return nil, invalid(ctx, "The suggested answers must differ.")
	}
	return result, nil
}

func tokenHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// Question holds the optional fields of AskOwner; nil fields are not given.
type Question struct {
	ElementID, TaskID, Options, Context any
}

// AskOwner stores an agent's question to the owner. Repeating a requestID returns the stored question.
func AskOwner(ctx context.Context, projectID string, actor, text, requestID any, q Question) (py.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	if _, err := store.ID(ctx, requestID); err != nil {
		return nil, err
	}
	asked, err := limited(ctx, text, "question", MaxQuestion, true)
	if err != nil {
		return nil, err
	}
	note, err := limited(ctx, q.Context, "context", MaxAnswer, false)
	if err != nil {
		return nil, err
	}
	opts, err := options(ctx, q.Options)
	if err != nil {
		return nil, err
	}
	if q.ElementID == nil && q.TaskID == nil {
		return nil, invalid(ctx, "Pin the question to a map element (element_id) or a task (task_id).")
	}
	var result py.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data py.Dict) error {
		existing := questions(data)
		for _, item := range existing {
			if py.Equal(item.Value("asked_by"), actor) && py.Equal(item.Value("request_id"), requestID) {
				if !py.Equal(item.Value("question"), asked) || !py.Equal(item.Value("element_id"), q.ElementID) ||
					!py.Equal(item.Value("task_id"), q.TaskID) {
					return conflict(ctx, "This request_id already has another question. "+
						"Send a new question with a new request_id.")
				}
				result = item
				return nil
			}
		}
		if q.ElementID != nil {
			id, err := store.ID(ctx, q.ElementID)
			if err != nil {
				return err
			}
			if !store.Has(elementsOf(data), id) {
				return notFound(ctx, "Element {id} not found.", i18n.P{"id": q.ElementID})
			}
		}
		if q.TaskID != nil {
			if _, err := store.Task(ctx, data, q.TaskID); err != nil {
				return err
			}
		}
		taken := map[string]bool{}
		for _, item := range existing {
			taken[store.Str(item, "id")] = true
		}
		k := "q-" + tokenHex(4)
		for taken[k] {
			k = "q-" + tokenHex(4)
		}
		item := py.NewDict("id", k, "status", "open", "question", asked, "asked_by", actor, "asked_at", store.Now(),
			"revision", data.Value("revision"), "request_id", requestID)
		for _, f := range []struct {
			field string
			value any
		}{{"element_id", q.ElementID}, {"task_id", q.TaskID}, {"context", note}} {
			if f.value != nil {
				item.Set(f.field, f.value)
			}
		}
		if len(opts) > 0 {
			item.Set("options", opts)
		}
		data.Set("questions", append(store.List(data, "questions"), item))
		store.History(data, "question_asked", actor, append([]any{"question_id", k, "label", excerpt(asked.(string), 120)},
			taskRef(item)...)...)
		result = item
		return store.Save(tx, data)
	})
	return result, err
}

// ListQuestions lists the questions of a project, oldest first, optionally narrowed by status, author, element or
// task (nil: any).
func ListQuestions(ctx context.Context, projectID string, status, askedBy, elementID, taskID any) ([]any, error) {
	if status != nil {
		if s, ok := status.(string); !ok || !containsString(QuestionStates, s) {
			return nil, invalid(ctx, "Unknown question status.")
		}
	}
	var data py.Dict
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		var err error
		data, err = store.Project(tx, projectID)
		return err
	})
	if err != nil {
		return nil, err
	}
	match := func(want, have any) bool { return want == nil || py.Equal(want, have) }
	out := []any{}
	for _, item := range store.Dicts(anyList(getOr(data, "questions", []any{}))) {
		if match(status, item.Value("status")) && match(askedBy, item.Value("asked_by")) &&
			match(elementID, item.Value("element_id")) && match(taskID, item.Value("task_id")) {
			out = append(out, item)
		}
	}
	return out, nil
}

// GetQuestion is one question with the map element and task it is pinned to.
func GetQuestion(ctx context.Context, projectID string, questionID any) (py.Dict, error) {
	var data py.Dict
	err := store.Transaction(ctx, false, func(tx *store.Tx) error {
		var err error
		data, err = store.Project(tx, projectID)
		return err
	})
	if err != nil {
		return nil, err
	}
	item, err := question(ctx, data, questionID)
	if err != nil {
		return nil, err
	}
	result := py.NewDict("project_id", projectID, "revision", data.Value("revision"), "question", item)
	if element := store.Item(elementsOf(data), py.Str(item.Value("element_id"))); py.Truthy(element) && store.Has(item, "element_id") {
		label := element.Value("label")
		if !py.Truthy(label) {
			label = element.Value("id")
		}
		result.Set("element", py.NewDict("id", element.Value("id"), "label", label))
	}
	if task := store.Item(store.Index(store.List(data, "tasks")), py.Str(item.Value("task_id"))); py.Truthy(task) && store.Has(item, "task_id") {
		result.Set("task", py.NewDict("id", task.Value("id"), "label", task.Value("label"), "status", task.Value("status")))
	}
	return result, nil
}

// AnswerQuestion records the owner's answer to an open question, or its closing without an answer (dismiss) with an
// optional note.
func AnswerQuestion(ctx context.Context, projectID string, questionID, actor, decision, text any) (py.Dict, error) {
	if _, err := store.Text(ctx, actor, "actor", true); err != nil {
		return nil, err
	}
	if decision != "answer" && decision != "dismiss" {
		return nil, invalid(ctx, "Unknown decision on a question.")
	}
	if !py.Truthy(text) {
		text = ""
	}
	answer, err := limited(ctx, text, "answer", MaxAnswer, decision == "answer")
	if err != nil {
		return nil, err
	}
	var result py.Dict
	err = write(ctx, projectID, func(tx *store.Tx, data py.Dict) error {
		item, err := question(ctx, data, questionID)
		if err != nil {
			return err
		}
		if item.Value("status") != "open" {
			return conflict(ctx, "This question is already closed. Refresh the view.")
		}
		status, event := "dismissed", "question_dismissed"
		if decision == "answer" {
			status, event = "answered", "question_answered"
		}
		item.Set("status", status)
		item.Set("answered_by", actor)
		item.Set("answered_at", store.Now())
		if answer != nil {
			item.Set("answer", answer)
		}
		store.History(data, event, actor, append([]any{"question_id", item.Value("id"),
			"label", excerpt(py.Str(item.Value("question")), 120)}, taskRef(item)...)...)
		result = item
		return store.Save(tx, data)
	})
	return result, err
}

// DraftRule makes a map draft that adds the answer to the assumptions of the question's element.
//
// It goes through review like any draft from the map editor, so the answer binds agents only once the owner approves
// it. The question keeps the draft's id so the app can link to it.
func DraftRule(ctx context.Context, projectID string, questionID, actor, text any) (py.Dict, error) {
	rule, err := limited(ctx, text, "assumption", MaxAnswer, true)
	if err != nil {
		return nil, err
	}
	data, err := store.MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	item, err := question(ctx, data, questionID)
	if err != nil {
		return nil, err
	}
	if item.Value("status") != "answered" {
		return nil, conflict(ctx, "An assumption comes from an answer. Answer the question first.")
	}
	nodes, edges := store.Index(store.List(data, "nodes")), store.Index(store.List(data, "edges"))
	k, isString := item.Value("element_id").(string)
	kind := ""
	switch {
	case isString && store.Has(nodes, k):
		kind = "node"
	case isString && store.Has(edges, k):
		kind = "edge"
	default:
		return nil, invalid(ctx, "The question is not pinned to an element that is on the map.")
	}
	element := store.Item(nodes, k)
	if kind == "edge" {
		element = store.Item(edges, k)
	}
	assumptions := append(append([]any{}, anyList(getOr(element, "assumptions", []any{}))...), rule)
	operation := py.NewDict("op", "update", "kind", kind, "id", k, "values", py.NewDict("assumptions", assumptions))
	proposal, err := store.Propose(ctx, projectID, data.Value("revision"), []any{operation}, actor,
		t(ctx, "Assumption from the answer to a question: {question}",
			i18n.P{"question": excerpt(py.Str(item.Value("question")), 120)}), store.ProposeArgs{UI: true})
	if err != nil {
		return nil, err
	}
	err = write(ctx, projectID, func(tx *store.Tx, current py.Dict) error {
		q, err := question(ctx, current, questionID)
		if err != nil {
			return err
		}
		q.Set("draft_id", proposal.Value("id"))
		return store.Save(tx, current)
	})
	return proposal, err
}

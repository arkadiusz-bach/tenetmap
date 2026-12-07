package store

// Drafts as an agent reads them. A draft holds what its author sent (operations), every element before and after
// (changes) and what it does to the assumptions (rule_changes); one draft can take hundreds of thousands of
// characters. A list gives rows, and one draft comes with its head, a row for each change and its long lists in
// pages.

import (
	"context"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// DraftStates are the states of a draft, as a list narrows by them.
var DraftStates = []string{"pending", "changes_requested", "approved", "rejected"}

// DraftParts are the long lists of a draft: what its author sent as operations of the map, the operations on
// elements of the System a draft of propose_unit_change keeps, and each changed element before and after.
var DraftParts = []string{"operations", "unit_operations", "changes"}

// ChangedBudget is what the rows of the changes of a draft may take in the answer that reads it.
const ChangedBudget = 8000

// DraftQuery narrows ListDrafts. Nil fields are not given.
type DraftQuery struct {
	Status any // one of DraftStates
	Author any
	Page
}

// DraftRow is a draft as a list shows it: its head and the numbers of what it holds, without the lists.
func DraftRow(p py.Dict) py.Dict {
	row := py.NewDict("id", p.Value("id"), "project_id", p.Value("project_id"))
	if name := p.Value("project_name"); py.Truthy(name) {
		row.Set("project_name", name)
	}
	row.Set("status", p.Value("status"))
	row.Set("version", p.Value("version"))
	row.Set("author", p.Value("author"))
	row.Set("reason", brief(py.Str(getOr(p, "reason", "")), 240))
	row.Set("base_revision", p.Value("base_revision"))
	if task := p.Value("task_id"); task != nil {
		row.Set("task_id", task)
	}
	row.Set("operations", int64(len(List(p, "operations"))))
	row.Set("changes", int64(len(List(p, "changes"))))
	row.Set("rule_changes", int64(len(List(p, "rule_changes"))))
	if review, ok := p.Value("review").(py.Dict); ok && review != nil {
		short := ojson.NewObject()
		for _, key := range review.Keys() {
			short.Set(key, review.Value(key))
		}
		if text, isText := review.Value("feedback").(string); isText {
			short.Set("feedback", brief(text, 300))
		}
		row.Set("review", short)
	}
	row.Set("created_at", p.Value("created_at"))
	row.Set("updated_at", p.Value("updated_at"))
	return row
}

// ListDrafts lists drafts as rows (DraftRow), newest first, in pages; projectID nil lists those of every project.
func ListDrafts(ctx context.Context, projectID any, q DraftQuery) (py.Dict, error) {
	status, err := choice(ctx, q.Status, "status", DraftStates)
	if err != nil {
		return nil, err
	}
	all, err := Proposals(ctx, projectID)
	if err != nil {
		return nil, err
	}
	rows := []any{}
	for _, p := range Dicts(all) {
		if (status == "" || p.Value("status") == status) && (q.Author == nil || py.Equal(p.Value("author"), q.Author)) {
			rows = append(rows, DraftRow(p))
		}
	}
	return q.Page.Paged(ctx, py.NewDict(), "proposals", rows, PageBudget)
}

// changeRow is one change of a draft without its texts: what changed, how, and in which fields.
func changeRow(change py.Dict) py.Dict {
	before, _ := change.Value("before").(py.Dict)
	after, _ := change.Value("after").(py.Dict)
	row := py.NewDict("kind", change.Value("kind"), "id", change.Value("id"))
	source := after
	switch {
	case before == nil:
		row.Set("action", "added")
	case after == nil:
		row.Set("action", "removed")
		source = before
	default:
		row.Set("action", "updated")
	}
	if label := Get(source, "label"); py.Truthy(label) {
		row.Set("label", brief(py.Str(label), 120))
	}
	if before != nil && after != nil {
		row.Set("fields", changedFields(before, after))
	}
	return row
}

// changeDetail is one change of a draft as its reader needs it: an element the draft adds or removes whole, and of
// an element it updates only the fields that change, before and after. An update of one field of a large element is
// then as short as the change itself.
func changeDetail(change py.Dict) py.Dict {
	row := changeRow(change)
	before, _ := change.Value("before").(py.Dict)
	after, _ := change.Value("after").(py.Dict)
	switch {
	case before == nil:
		row.Set("after", change.Value("after"))
	case after == nil:
		row.Set("before", before)
	default:
		fields := List(row, "fields")
		row.Set("before", pick(before, fields))
		row.Set("after", pick(after, fields))
	}
	return row
}

// pick are the named fields of an element; a field kept in its unit object is named unit.<key>.
func pick(item py.Dict, fields []any) py.Dict {
	out := ojson.NewObject()
	for _, field := range fields {
		name, _ := field.(string)
		key, inUnit := strings.CutPrefix(name, "unit.")
		if !inUnit {
			if value, has := item.Get(name); has {
				out.Set(name, value)
			}
			continue
		}
		unit, _ := item.Value("unit").(py.Dict)
		if value, has := Get(unit, key), Has(unit, key); has {
			part, _ := out.Value("unit").(py.Dict)
			if part == nil {
				part = ojson.NewObject()
				out.Set("unit", part)
			}
			part.Set(key, value)
		}
	}
	return out
}

// DraftRead says which part of a draft ReadDraft gives. Nil fields are not given.
type DraftRead struct {
	Part any  // one of DraftParts; nil: the operations of its author
	Full bool // the whole draft in one answer, for a program
	Page
}

// ReadDraft is a draft within the budget of an answer: its head (reason, state, review), what it does to the
// assumptions (rule_changes), a row for each change (changed, with changed_total when cut) and a page of one of its
// long lists, named by part: the operations its author sent, to send a new version from, or with Part "changes"
// what each change does (changeDetail). With a cursor the answer is only the next page of that list. Full gives the
// whole draft as it is stored, every changed element whole before and after.
func ReadDraft(ctx context.Context, id any, q DraftRead) (py.Dict, error) {
	part, err := choice(ctx, q.Part, "part", DraftParts)
	if err != nil {
		return nil, err
	}
	item, err := Proposal(ctx, id, nil, false)
	if err != nil || q.Full {
		return item, err
	}
	if part == "" {
		part = "operations"
		if len(List(item, "unit_operations")) > 0 {
			part = "unit_operations"
		}
	}
	lists := map[string]bool{"operations": true, "unit_operations": true, "changes": true, "rule_changes": true}
	out := ojson.NewObject()
	later := q.Cursor != nil && q.Cursor != ""
	if later {
		for _, key := range []string{"id", "project_id", "version", "status"} {
			out.Set(key, item.Value(key))
		}
	} else {
		for _, key := range item.Keys() {
			if !lists[key] {
				out.Set(key, item.Value(key))
			}
		}
		out.Set("rule_changes", List(item, "rule_changes"))
		rows := []any{}
		for _, change := range Dicts(List(item, "changes")) {
			rows = append(rows, changeRow(change))
		}
		Shorten(out, "changed", rows, ChangedBudget)
	}
	out.Set("part", part)
	items := List(item, part)
	if part == "changes" {
		items = make([]any, 0, len(items))
		for _, change := range Dicts(List(item, part)) {
			items = append(items, changeDetail(change))
		}
	}
	budget := max(PageBudget-Size(out), PageBudget/6)
	return q.Page.Paged(ctx, out, part, items, budget)
}

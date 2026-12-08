package store

// Drafts as an agent reads them. A draft holds what its author sent (operations), every element before and after
// (changes) and what it does to the assumptions (rule_changes); one draft can take hundreds of thousands of
// characters. A list gives rows, and one draft comes with its head, a row for each change and its long lists in
// pages.

import (
	"context"
	"slices"
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// DraftStates are the states of a draft, as a list narrows by them.
var DraftStates = []string{"pending", "changes_requested", "approved", "rejected"}

// DraftParts are the long lists of a draft: what its author sent as operations of the map, the operations on
// elements of the System a draft of propose_unit_change keeps, each changed element before and after, and what the
// draft does to the assumptions.
var DraftParts = []string{"operations", "unit_operations", "changes", "rule_changes"}

// ChangedBudget is what the rows of the changes of a draft may take in the answer that reads it, and
// RuleChangesBudget the rows of what it does to the assumptions.
const ChangedBudget, RuleChangesBudget = 8000, 6000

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
	status, err := Choice(ctx, q.Status, "status", DraftStates)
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
// an element it updates only the fields that change, before and after. Of a field that is a list of items with ids
// (the states of the assumptions of a service) or an object, before and after hold only the items that differ:
// differences names such fields, and reordered those whose items also changed their order. A change of one
// assumption of a large service is then as short as the change itself, not the service twice.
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
		was, is := ojson.NewObject(), ojson.NewObject()
		differences, reordered := []any{}, []any{}
		for _, name := range StrList(List(row, "fields")) {
			old, had := field(before, name)
			now, has := field(after, name)
			if x, y, moved, narrowed := differing(old, now); narrowed {
				old, now = x, y
				differences = append(differences, name)
				if moved {
					reordered = append(reordered, name)
				}
			}
			if had {
				setField(was, name, old)
			}
			if has {
				setField(is, name, now)
			}
		}
		row.Set("before", was)
		row.Set("after", is)
		if len(differences) > 0 {
			row.Set("differences", differences)
		}
		if len(reordered) > 0 {
			row.Set("reordered", reordered)
		}
	}
	return row
}

// field is the named field of an element; a field kept in its unit object is named unit.<key>.
func field(item py.Dict, name string) (any, bool) {
	if key, inUnit := strings.CutPrefix(name, "unit."); inUnit {
		unit, _ := item.Value("unit").(py.Dict)
		return Get(unit, key), Has(unit, key)
	}
	return item.Get(name)
}

// setField writes a field into out under the name field reads it by.
func setField(out py.Dict, name string, value any) {
	key, inUnit := strings.CutPrefix(name, "unit.")
	if !inUnit {
		out.Set(name, value)
		return
	}
	unit, _ := out.Value("unit").(py.Dict)
	if unit == nil {
		unit = ojson.NewObject()
		out.Set("unit", unit)
	}
	unit.Set(key, value)
}

// differing are, of two versions of a field, only the parts that differ: of two lists of items with ids the items
// that changed, came or went, each in the order of its list, and of two objects their keys. moved says that the
// items both lists hold changed their order. narrowed is false for any other pair of values: a text, a number or a
// list of texts changes whole.
func differing(before, after any) (was, is any, moved, narrowed bool) {
	if a, isObject := before.(py.Dict); isObject && a != nil {
		b, isObject := after.(py.Dict)
		if !isObject || b == nil {
			return nil, nil, false, false
		}
		x, y := ojson.NewObject(), ojson.NewObject()
		for _, key := range unionKeys(a, b) {
			old, had := a.Get(key)
			now, has := b.Get(key)
			if had && has && py.Equal(old, now) {
				continue
			}
			if had {
				x.Set(key, old)
			}
			if has {
				y.Set(key, now)
			}
		}
		return x, y, false, true
	}
	a, isList := before.([]any)
	b, isAlso := after.([]any)
	old, hadIDs := itemsByID(a)
	now, hasIDs := itemsByID(b)
	if !isList || !isAlso || !hadIDs || !hasIDs {
		return nil, nil, false, false
	}
	// other are the items of one list that differ from the other list, and kept the ids both hold, in its order.
	other := func(items []any, there map[string]any) (differ []any, kept []string) {
		differ = []any{}
		for _, item := range items {
			id := Str(item.(py.Dict), "id")
			same, held := there[id]
			if held {
				kept = append(kept, id)
			}
			if !held || !py.Equal(item, same) {
				differ = append(differ, item)
			}
		}
		return differ, kept
	}
	x, order := other(a, now)
	y, orderNow := other(b, old)
	return x, y, !slices.Equal(order, orderNow), true
}

// itemsByID are the items of a list by their ids, when every item is an object with an id of its own.
func itemsByID(items []any) (map[string]any, bool) {
	out := map[string]any{}
	for _, item := range items {
		object, isObject := item.(py.Dict)
		id, isText := Get(object, "id").(string)
		if _, twice := out[id]; !isObject || object == nil || !isText || id == "" || twice {
			return nil, false
		}
		out[id] = item
	}
	return out, true
}

// DraftRead says which part of a draft ReadDraft gives. Nil fields are not given.
type DraftRead struct {
	Part any  // one of DraftParts; nil: the operations of its author
	Full bool // the whole draft in one answer, for a program
	Page
}

// ReadDraft is a draft within the budget of an answer: its head (reason, state, review), a row for each assumption
// it touches (rule_changes, with rule_changes_total when cut), a row for each change (changed, with changed_total
// when cut) and a page of one of its long lists, named by part: the operations its author sent, to send a new
// version from, with Part "changes" what each change does (changeDetail), or with Part "rule_changes" all the rows
// of the assumptions. With a cursor the answer is only the next page of that list. Full gives the whole draft as it
// is stored, every changed element whole before and after.
//
// A new version replaces the whole list of operations, so the operations come all at once when they fit the answer
// (Page.Fitting), and a page that leaves some for the next one says so in note: a version written from one page
// would drop the rest (leftOut refuses it).
func ReadDraft(ctx context.Context, id any, q DraftRead) (py.Dict, error) {
	part, err := Choice(ctx, q.Part, "part", DraftParts)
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
		if part != "rule_changes" { // the page below gives them
			Shorten(out, "rule_changes", List(item, "rule_changes"), RuleChangesBudget)
		}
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
	if part != "operations" && part != "unit_operations" {
		return q.Page.Paged(ctx, out, part, items, budget)
	}
	if _, err := q.Page.Fitting(ctx, out, part, items, budget); err != nil {
		return nil, err
	}
	if Has(out, "next_cursor") {
		out.Set("note", t(ctx, "This page holds {count} of the {total} operations of the draft. A new version replaces "+
			"the whole list: read every page with cursor before you send one.",
			i18n.P{"count": out.Value("count"), "total": out.Value("total")}))
	}
	return out, nil
}

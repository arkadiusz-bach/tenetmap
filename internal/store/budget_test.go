package store

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// manyTasks adds count tasks with long texts to a project with the System: every third pinned to a step of the
// start of the server, the others to the function that claims a task; labels alternate.
func manyTasks(t *testing.T, ctx context.Context, id string, count int) {
	t.Helper()
	long := strings.Repeat("Długi opis zadania, którego lista nie powtarza. ", 60) // about 2900 characters
	for i := 0; i < count; i++ {
		anchor, label := "unit:f-srv-http-claim", "etap-1"
		if i%3 == 0 {
			anchor = "unit:k-srv-main-start-1"
		}
		if i%2 == 0 {
			label = "błąd"
		}
		if _, err := CreateTask(ctx, id, fmt.Sprintf("t-%03d", i), fmt.Sprintf("Zadanie %03d", i), "agent-a",
			NewTask{Anchors: []any{anchor}, Description: long, Criteria: long, Labels: []any{label}}); err != nil {
			t.Fatal(err)
		}
	}
}

func taskIDs(rows []any) []string {
	ids := []string{}
	for _, row := range Dicts(rows) {
		ids = append(ids, Str(row, "id"))
	}
	return ids
}

func TestTheListOfTasksComesAsRowsInPages(t *testing.T) {
	ctx, id := systemProject(t)
	before, err := ListWork(ctx, id, WorkQuery{})
	if err != nil {
		t.Fatal(err)
	}
	had := int(py.IntOr(before.Value("total"), 0))
	manyTasks(t, ctx, id, 120)
	if _, err := ClaimTask(ctx, id, "t-007", "agent-a"); err != nil {
		t.Fatal(err)
	}

	// The default answer: a page of rows without the long texts, within the budget, with what the board holds.
	first, err := ListWork(ctx, id, WorkQuery{})
	if err != nil {
		t.Fatal(err)
	}
	rows := Dicts(List(first, "tasks"))
	if len(rows) != PageLimit || py.IntOr(first.Value("total"), 0) != int64(had+120) || first.Value("next_cursor") != "50" ||
		py.IntOr(first.Value("count"), 0) != PageLimit {
		t.Fatalf("the first page: %d rows of %v, next %v", len(rows), first.Value("total"), first.Value("next_cursor"))
	}
	if size := Size(first); size > ReadBudget {
		t.Fatalf("the default list takes %d characters, over the budget of %d", size, ReadBudget)
	}
	for _, row := range rows {
		for _, field := range []string{"description", "criteria", "result", "claimed_assumptions", "rank"} {
			if Has(row, field) {
				t.Fatalf("the row of %v carries %s", row.Value("id"), field)
			}
		}
		if row.Value("id") == nil || row.Value("label") == nil || row.Value("status") == nil || len(List(row, "anchors")) == 0 {
			t.Fatalf("a row without what tells tasks apart: %v", JSON(row))
		}
	}
	states := first.Value("by_status").(py.Dict)
	if py.IntOr(states.Value("in_progress"), 0) < 1 || py.IntOr(states.Value("todo"), 0) < 119 {
		t.Fatalf("the numbers by state: %v", JSON(states))
	}

	// Every task comes once over the pages, column by column: the claimed task after all of To do.
	seen := map[string]int{}
	order := []string{}
	cursor := any(nil)
	for pages := 0; ; pages++ {
		page, err := ListWork(ctx, id, WorkQuery{Page: Page{Cursor: cursor}})
		if err != nil || pages > 10 {
			t.Fatalf("page %d: %v", pages, err)
		}
		for _, row := range Dicts(List(page, "tasks")) {
			seen[Str(row, "id")]++
			order = append(order, Str(row, "status"))
		}
		next, more := page.Get("next_cursor")
		if !more {
			break
		}
		cursor = next
	}
	if len(seen) != had+120 {
		t.Fatalf("the pages hold %d tasks of %d", len(seen), had+120)
	}
	for task, times := range seen {
		if times != 1 {
			t.Fatalf("task %s comes %d times", task, times)
		}
	}
	column := map[string]int{}
	for i, state := range TaskColumns {
		column[state] = i
	}
	for i := 1; i < len(order); i++ {
		if column[order[i]] < column[order[i-1]] {
			t.Fatalf("the list leaves the order of the columns at row %d: %s after %s", i, order[i], order[i-1])
		}
	}

	// Whole tasks come a few on a page, still within the budget, and without what the server keeps for itself.
	full, err := ListWork(ctx, id, WorkQuery{Status: "in_progress", Full: true})
	if err != nil {
		t.Fatal(err)
	}
	whole := byID(List(full, "tasks"), "t-007")
	if whole == nil || !Has(whole, "description") || Has(whole, "claimed_assumptions") || !Has(whole, "claimed_revision") {
		t.Fatalf("the whole task: %v", JSON(whole))
	}
	if stored := readTask(t, ctx, id, "t-007"); !Has(stored, "claimed_assumptions") {
		t.Fatal("the task no longer keeps the assumptions it was claimed under")
	}
	every, err := ListWork(ctx, id, WorkQuery{Full: true, Page: Page{Limit: int64(PageMax)}})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(List(every, "tasks")); n < 2 || n > 10 || Size(every) > ReadBudget || !Has(every, "next_cursor") {
		t.Fatalf("a page of whole tasks: %d tasks, %d characters", n, Size(every))
	}

	// The filters: a label, an element with what is below it, words, a state.
	count := func(q WorkQuery) int64 {
		t.Helper()
		got, err := ListWork(ctx, id, q)
		if err != nil {
			t.Fatal(err)
		}
		return py.IntOr(got.Value("total"), 0)
	}
	if n := count(WorkQuery{Label: "BŁĄD"}); n != 60 {
		t.Fatalf("the label: %d tasks", n)
	}
	if n := count(WorkQuery{Anchor: "unit:k-srv-main-start-1"}); n != 40 {
		t.Fatalf("pinned to the step: %d tasks", n)
	}
	if at, plain := count(WorkQuery{Anchor: "unit:f-srv-main-start"}), count(WorkQuery{Anchor: "f-srv-main-start"}); at != 40 || plain != 40 {
		t.Fatalf("pinned below the function: %d and %d tasks", at, plain)
	}
	if n := count(WorkQuery{Anchor: "unit:u-srv"}); n != 120 {
		t.Fatalf("pinned below the service: %d tasks", n)
	}
	// Every word has to be there, anywhere in the texts: 010 to 019, 001 and 101.
	if n := count(WorkQuery{Query: "ZADANIE 01"}); n != 12 {
		t.Fatalf("the words: %d tasks", n)
	}
	if n := count(WorkQuery{Query: "zadanie nie-ma-takiego"}); n != 0 {
		t.Fatalf("a word that is nowhere: %d tasks", n)
	}
	if n := count(WorkQuery{Query: "t-042"}); n != 1 {
		t.Fatalf("the id as a word: %d tasks", n)
	}
	one, err := ListWork(ctx, id, WorkQuery{Status: "in_progress", Label: "etap-1"})
	if err != nil {
		t.Fatal(err)
	}
	if ids := taskIDs(List(one, "tasks")); len(ids) != 1 || ids[0] != "t-007" ||
		py.IntOr(one.Value("by_status").(py.Dict).Value("todo"), 0) != 59 {
		t.Fatalf("a state with a label: %v, by state %v", ids, JSON(one.Value("by_status")))
	}

	// What is not a page or not an element is refused.
	for _, bad := range []WorkQuery{{Page: Page{Limit: int64(0)}}, {Page: Page{Limit: int64(PageMax + 1)}},
		{Page: Page{Cursor: "x"}}, {Anchor: "unit:f-no-such"}, {Anchor: "no-such"}, {Status: "later"}} {
		if _, err := ListWork(ctx, id, bad); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	// A cursor past the end gives an empty page, not an error.
	past, err := ListWork(ctx, id, WorkQuery{Page: Page{Cursor: "100000"}})
	if err != nil || len(List(past, "tasks")) != 0 || Has(past, "next_cursor") {
		t.Fatalf("past the end: %v %v", err, JSON(past))
	}
}

func TestAPageHoldsWhatFitsTheBudgetAndAlwaysOneItem(t *testing.T) {
	ctx := context.Background()
	items := []any{}
	for i := 0; i < 10; i++ {
		items = append(items, py.NewDict("id", int64(i), "text", strings.Repeat("ż", 96)))
	}
	one := Size(items[0]) + 2
	page, next, err := Page{}.Cut(ctx, items, 3*one)
	if err != nil || len(page) != 3 || next != "3" {
		t.Fatalf("three items fit: %d, next %q, %v", len(page), next, err)
	}
	// Characters count, not bytes: ż takes two bytes.
	if Size(items[0]) > 130 {
		t.Fatalf("the size counts bytes: %d", Size(items[0]))
	}
	page, next, _ = Page{Cursor: "3"}.Cut(ctx, items, 1)
	if len(page) != 1 || next != "4" {
		t.Fatalf("an item larger than the budget comes alone: %d, next %q", len(page), next)
	}
	page, next, _ = Page{Cursor: "8", Limit: int64(5)}.Cut(ctx, items, PageBudget)
	if len(page) != 2 || next != "" {
		t.Fatalf("the last page: %d, next %q", len(page), next)
	}
}

func TestDraftsListAsRowsAndOneDraftReadsInPages(t *testing.T) {
	ctx, id := systemProject(t)
	data, err := MapData(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	revision := data.Value("revision")
	// A large draft of the map: 90 new nodes with long descriptions.
	long := strings.Repeat("Opis elementu, który zajmuje dużo miejsca. ", 40) // about 1700 characters
	ops := []any{}
	for i := 0; i < 90; i++ {
		ops = append(ops, py.NewDict("op", "add", "kind", "node", "id", fmt.Sprintf("n-%03d", i),
			"values", py.NewDict("label", fmt.Sprintf("Element %03d", i), "type", "action", "x", int64(i*10), "y", int64(0),
				"description", long)))
	}
	big, err := Propose(ctx, id, revision, ops, "agent-a", "A large change of the map", ProposeArgs{})
	if err != nil {
		t.Fatal(err)
	}
	small := mustChange(t, ctx, id, "agent-b", revision, op("update", "k-srv-http-claim-1", "values", values("note", "A note.")))
	smallID := small.Value("proposal").(py.Dict).Value("id")
	if _, err := Decide(ctx, smallID, int64(1), "request_changes", "Ola", strings.Repeat("Popraw to. ", 60), true); err != nil {
		t.Fatal(err)
	}

	// The list: rows with the numbers of what a draft holds, never its lists. The third draft is the approved model.
	list, err := ListDrafts(ctx, id, DraftQuery{})
	if err != nil {
		t.Fatal(err)
	}
	rows := Dicts(List(list, "proposals"))
	if len(rows) != 3 || py.IntOr(list.Value("total"), 0) != 3 || Size(list) > 3000 {
		t.Fatalf("the list: %d rows, %d characters", len(rows), Size(list))
	}
	for _, row := range rows {
		for _, field := range DraftParts {
			if _, isList := row.Value(field).([]any); isList {
				t.Fatalf("the row of %v carries its %s", row.Value("id"), field)
			}
		}
	}
	row := byID(List(list, "proposals"), py.Str(big.Value("id")))
	if row == nil || py.IntOr(row.Value("operations"), 0) != 90 || py.IntOr(row.Value("changes"), 0) != 90 || row.Value("status") != "pending" {
		t.Fatalf("the row of the large draft: %v", JSON(row))
	}
	asked := byID(List(list, "proposals"), py.Str(smallID))
	if review, _ := asked.Value("review").(py.Dict); asked.Value("status") != "changes_requested" || review == nil ||
		py.Len(py.Str(review.Value("feedback"))) > 300 || !strings.HasSuffix(py.Str(review.Value("feedback")), "…") {
		t.Fatalf("the row of the draft sent back: %v", JSON(asked))
	}
	for _, q := range []struct {
		query DraftQuery
		want  int64
	}{{DraftQuery{Status: "pending"}, 1}, {DraftQuery{Status: "approved"}, 1}, {DraftQuery{Status: "rejected"}, 0},
		{DraftQuery{Author: "agent-b"}, 1}, {DraftQuery{Page: Page{Limit: int64(1)}}, 3}} {
		got, err := ListDrafts(ctx, id, q.query)
		if err != nil || py.IntOr(got.Value("total"), 0) != q.want {
			t.Fatalf("%+v: %v of %d, %v", q.query, got.Value("total"), q.want, err)
		}
	}
	if _, err := ListDrafts(ctx, id, DraftQuery{Status: "later"}); err == nil {
		t.Fatal("an unknown state was accepted")
	}

	// One draft: the head, a row for each change and the first page of its operations, within the budget.
	read, err := ReadDraft(ctx, big.Value("id"), DraftRead{})
	if err != nil {
		t.Fatal(err)
	}
	if size := Size(read); size > ReadBudget {
		t.Fatalf("the draft takes %d characters, over the budget of %d", size, ReadBudget)
	}
	changed := Dicts(List(read, "changed"))
	if read.Value("reason") != "A large change of the map" || read.Value("part") != "operations" || len(changed) == 0 ||
		changed[0].Value("action") != "added" || changed[0].Value("label") != "Element 000" || Has(changed[0], "after") ||
		py.IntOr(read.Value("total"), 0) != 90 || Has(read, "changes") || !Has(read, "next_cursor") {
		t.Fatalf("the first answer: part %v, total %v, %d rows, the first %v", read.Value("part"), read.Value("total"),
			len(changed), JSON(changed[0]))
	}
	if total := py.IntOr(read.Value("changed_total"), int64(len(changed))); total != 90 {
		t.Fatalf("the rows of the changes name %d of 90", total)
	}
	// Each part comes whole over its pages, in order, and every page fits.
	for _, part := range []string{"operations", "changes"} {
		got := []any{}
		cursor := any(nil)
		for pages := 0; ; pages++ {
			page, err := ReadDraft(ctx, big.Value("id"), DraftRead{Part: part, Page: Page{Cursor: cursor}})
			if err != nil || pages > 90 || Size(page) > ReadBudget {
				t.Fatalf("%s, page %d: %v, %d characters", part, pages, err, Size(page))
			}
			if cursor != nil && (Has(page, "reason") || Has(page, "changed")) {
				t.Fatalf("a later page of %s repeats the head", part)
			}
			got = append(got, List(page, part)...)
			next, more := page.Get("next_cursor")
			if !more {
				break
			}
			cursor = next
		}
		whole, err := ReadDraft(ctx, big.Value("id"), DraftRead{Full: true})
		stored := List(whole, part)
		if err != nil || len(got) != len(stored) {
			t.Fatalf("the pages of %s hold %d items, the draft %d: %v", part, len(got), len(stored), err)
		}
		for i, item := range Dicts(got) {
			was := stored[i].(py.Dict)
			if part == "operations" && !py.Equal(item, was) {
				t.Fatalf("operation %d differs from the one sent: %v", i, JSON(item))
			}
			// An added element comes whole, with what the row of the change says of it.
			if part == "changes" && (item.Value("action") != "added" || Has(item, "before") || !py.Equal(item.Value("after"), was.Value("after")) ||
				item.Value("id") != was.Value("id")) {
				t.Fatalf("change %d: %v", i, JSON(item))
			}
		}
	}
	// A draft of elements of the System gives the operations on elements first, with what the reviewer wrote whole.
	unit, err := ReadDraft(ctx, smallID, DraftRead{})
	if err != nil {
		t.Fatal(err)
	}
	if unit.Value("part") != "unit_operations" || len(List(unit, "unit_operations")) != 1 || unit.Value("status") != "changes_requested" ||
		py.Len(py.Str(unit.Value("feedback"))) < 600 {
		t.Fatalf("the draft of an element: part %v, %v", unit.Value("part"), JSON(unit.Value("unit_operations")))
	}
	if fields := changedRow(unit, "k-srv-http-claim-1"); fields == nil || len(List(fields, "fields")) == 0 {
		t.Fatalf("the row of the changed step: %v", JSON(unit.Value("changed")))
	}
	// Of an element a draft updates, the changes hold only the fields that change, before and after: the change of
	// one field of a large element is as short as the change.
	detail, err := ReadDraft(ctx, smallID, DraftRead{Part: "changes"})
	if err != nil {
		t.Fatal(err)
	}
	var step py.Dict
	for _, change := range Dicts(List(detail, "changes")) {
		if change.Value("id") == "k-srv-http-claim-1" {
			step = change
		}
	}
	stored, _ := ReadDraft(ctx, smallID, DraftRead{Full: true})
	var whole py.Dict
	for _, change := range Dicts(List(stored, "changes")) {
		if change.Value("id") == "k-srv-http-claim-1" {
			whole = change
		}
	}
	before, _ := step.Value("before").(py.Dict)
	after, _ := step.Value("after").(py.Dict)
	if step == nil || step.Value("action") != "updated" || before == nil || after == nil ||
		!py.Equal(py.Strings(after.Keys()), []any{"unit"}) || Get(after.Value("unit").(py.Dict), "note") != "A note." ||
		Has(after, "label") || Size(step) >= Size(whole) {
		t.Fatalf("the change of the step: %v (stored: %d characters)", JSON(step), Size(whole))
	}
	if _, err := ReadDraft(ctx, smallID, DraftRead{Part: "everything"}); err == nil {
		t.Fatal("an unknown part was accepted")
	}
}

func changedRow(draft py.Dict, id string) py.Dict {
	for _, row := range Dicts(List(draft, "changed")) {
		if Str(row, "id") == id {
			return row
		}
	}
	return nil
}

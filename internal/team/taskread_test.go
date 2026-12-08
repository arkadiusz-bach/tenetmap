package team

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

// besideTask is a project with one claimed task that has much beside it: forty elements it is pinned to, sixty
// assumptions of the project that came after its claim, a work log of long entries, and twenty pull requests (more
// than a page of them) and thirty drafts that the caller keeps for it.
type besideTask struct {
	t             *testing.T
	ctx           context.Context
	project       string
	task          any
	pulls, drafts []any
}

const (
	besideAnchors, besideRules, besidePulls, besideDrafts = 40, 60, 20, 30
	besideEntries                                         = 40   // the entries of a log that is longer than a page
	besideEntry                                           = 1900 // about the characters of one of them
)

// newBesideTask makes the project; own is the number of characters the texts of the task itself take, in its
// description and, past the most one field holds, in its acceptance criterion, and entries the number of long
// entries of its work log.
func newBesideTask(t *testing.T, own, entries int) *besideTask {
	t.Helper()
	store.Close()
	t.Setenv("MAP_DB", filepath.Join(t.TempDir(), "map.sqlite3"))
	t.Cleanup(store.Close)
	ctx := context.Background()
	projects, err := store.Projects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	p := &besideTask{t: t, ctx: ctx, project: py.Str(projects[0].Value("id"))}
	var nodes, anchors []any
	for i := 0; i < besideAnchors; i++ {
		id := fmt.Sprintf("n-%02d", i)
		nodes = append(nodes, py.NewDict("op", "add", "kind", "node", "id", id, "values", py.NewDict(
			"label", fmt.Sprintf("Element %02d, do którego zadanie jest przypięte", i), "type", "action", "x", int64(i*10), "y", int64(0))))
		anchors = append(anchors, id)
	}
	p.approve(nodes, "Elements")
	const field = 16000 // the most characters a text of a task holds (store.Text)
	text := strings.Repeat("Długi opis zadania. ", own/20)
	values := py.NewDict("description", py.Slice(text, 0, min(own, field)))
	if own > field {
		values.Set("criteria", py.Slice(text, field, own))
	}
	task, err := AddTask(ctx, p.project, "Ola", "A task with much beside it", anchors, nil, values)
	if err != nil {
		t.Fatal(err)
	}
	p.task = task.Value("id")
	if _, err := store.ClaimTask(ctx, p.project, p.task, "Claude"); err != nil {
		t.Fatal(err)
	}
	var rules []any
	for i := 0; i < besideRules; i++ {
		rules = append(rules, py.NewDict("op", "add", "kind", "node", "id", fmt.Sprintf("z-%02d", i), "values", py.NewDict(
			"label", fmt.Sprintf("Założenie %02d o tym, jak agent czyta mapę projektu", i), "type", "assumption",
			"x", int64(i*10), "y", int64(900), "description", "Treść założenia.")))
	}
	p.approve(rules, "Assumptions")
	for i := 0; i < entries; i++ {
		text := fmt.Sprintf("Wpis %02d. ", i) + strings.Repeat("Co zrobiłem i co dalej. ", 78)
		if _, err := AddComment(ctx, p.project, p.task, "Claude", text, "progress", nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < besidePulls; i++ {
		p.pulls = append(p.pulls, py.NewDict("repo", "owner/name", "number", int64(i+1),
			"url", fmt.Sprintf("https://github.com/owner/name/pull/%d", i+1), "state", "open",
			"title", strings.Repeat(fmt.Sprintf("Zmiana %02d. ", i), 96), // a row of about 1,300 characters
			"checks", py.NewDict("state", "failure", "items", []any{py.NewDict("name", "test", "state", "failure")}),
			"review", "review_requested"))
	}
	for i := 0; i < besideDrafts; i++ {
		p.drafts = append(p.drafts, py.NewDict("id", fmt.Sprintf("p-%02d", i), "version", int64(1), "status", "pending",
			"author", "Claude", "reason", strings.Repeat(fmt.Sprintf("Powód szkicu %02d. ", i), 8), "updated_at", store.Now()))
	}
	return p
}

func (p *besideTask) approve(ops []any, reason string) {
	p.t.Helper()
	data, err := store.MapData(p.ctx, p.project)
	if err != nil {
		p.t.Fatal(err)
	}
	draft, err := store.Propose(p.ctx, p.project, data.Value("revision"), ops, "Ola", reason, store.ProposeArgs{UI: true})
	if err != nil {
		p.t.Fatal(err)
	}
	if _, err := store.Decide(p.ctx, draft.Value("id"), draft.Value("version"), "approve", "Ola", "", true); err != nil {
		p.t.Fatal(err)
	}
}

// beside is what a caller of GetTask keeps for the task, as the server of MCP does.
func (p *besideTask) beside(py.Dict) ([]TaskList, error) {
	return []TaskList{{"pull_requests", p.pulls, TaskPullsBudget}, {"drafts", p.drafts, TaskDraftsBudget}}, nil
}

func (p *besideTask) read(q TaskRead) py.Dict {
	p.t.Helper()
	if q.Beside == nil {
		q.Beside = p.beside
	}
	answer, err := GetTask(p.ctx, p.project, p.task, q)
	if err != nil {
		p.t.Fatal(err)
	}
	return answer
}

// whole reads one list beside the task through all its pages, limit rows to a page (nil: as many as the server
// gives), and holds every page against the budget and against what it says of itself.
func (p *besideTask) whole(part string, limit any) []any {
	p.t.Helper()
	var rows []any
	cursor := any(nil)
	for pages := 0; ; pages++ {
		page := p.read(TaskRead{Part: part, Page: store.Page{Limit: limit, Cursor: cursor}})
		given := store.List(page, part)
		rows = append(rows, given...)
		if pages > 100 || store.Size(given) > store.PageBudget || page.Value("part") != part || page.Value("task_id") != p.task ||
			store.Has(page, "task") || store.Has(page, "history") || store.Has(page, "note") ||
			py.IntOr(page.Value("count"), -1) != int64(len(given)) || len(given) == 0 {
			p.t.Fatalf("a page of %s: %d rows, %d characters, %s", part, len(given), store.Size(given), strings.Join(page.Keys(), " "))
		}
		if n, ok := py.Int(limit); ok && int64(len(given)) > n {
			p.t.Fatalf("a page of %s holds %d rows, the limit was %d", part, len(given), n)
		}
		next, more := page.Get("next_cursor")
		if !more {
			if total := py.IntOr(page.Value("total"), -1); total != int64(len(rows)) {
				p.t.Fatalf("the pages of %s hold %d rows, total says %d", part, len(rows), total)
			}
			return rows
		}
		cursor = next
	}
}

// history is the work log of the task as the project keeps it, oldest entry first.
func (p *besideTask) history() []any {
	p.t.Helper()
	data, err := store.MapData(p.ctx, p.project)
	if err != nil {
		p.t.Fatal(err)
	}
	var log []any
	for _, event := range store.Dicts(store.List(data, "history")) {
		if py.Equal(event.Value("task_id"), p.task) {
			log = append(log, event)
		}
	}
	return log
}

// cutTo holds a list of an answer against all its rows: it has the first of them, as many as fit budget characters
// and not one fewer, and says how many there are in all.
func (p *besideTask) cutTo(answer py.Dict, key string, all []any, budget int) int {
	p.t.Helper()
	given := store.List(answer, key)
	if len(given) >= len(all) || py.IntOr(answer.Value(key+"_total"), -1) != int64(len(all)) {
		p.t.Fatalf("%s: %d rows of %d, %s_total %v", key, len(given), len(all), key, answer.Value(key+"_total"))
	}
	size := 0
	for i, row := range given {
		if !py.Equal(row, all[i]) {
			p.t.Fatalf("%s: row %d is %s, the list has %s there", key, i, store.JSON(row), store.JSON(all[i]))
		}
		size += store.Size(row) + 2
	}
	if next := store.Size(all[len(given)]) + 2; (len(given) > 1 && size > budget) || size+next <= budget {
		p.t.Fatalf("%s: %d rows take %d characters and the next one %d, the budget is %d", key, len(given), size, next, budget)
	}
	if want := fmt.Sprintf("%s (%d of %d)", key, len(given), len(all)); !strings.Contains(py.Str(answer.Value("note")), want) {
		p.t.Fatalf("the note does not say %q: %v", want, answer.Value("note"))
	}
	return len(given)
}

// A task with a long work log, sixty assumptions changed under it, forty anchors, twenty pull requests and thirty
// drafts reads within the budget of an answer: the task whole, each list cut to its budget with the number of all
// its rows and a note that names it, and the end of the work log in the room that is left. Each list comes whole
// through its pages, and the log through its earlier parts.
func TestATaskWithLongListsBesideItReadsWithinTheBudget(t *testing.T) {
	p := newBesideTask(t, 20, besideEntries)
	anchors, drift := p.whole("anchors", nil), p.whole("rules_drift", nil)
	if len(anchors) != besideAnchors || len(drift) != besideRules {
		t.Fatalf("the task has %d anchors and %d assumptions changed under it", len(anchors), len(drift))
	}
	for i, row := range store.Dicts(drift) {
		if want := fmt.Sprintf("z-%02d", i); row.Value("id") != want || row.Value("scope") != "project" {
			t.Fatalf("entry %d of rules_drift: %s", i, store.JSON(row))
		}
	}
	for i, row := range store.Dicts(anchors) {
		if want := fmt.Sprintf("n-%02d", i); row.Value("id") != want || !strings.HasPrefix(py.Str(row.Value("label")), "Element") {
			t.Fatalf("anchor %d: %s", i, store.JSON(row))
		}
	}

	answer := p.read(TaskRead{})
	if size := store.Size(answer); size > store.ReadBudget {
		t.Fatalf("the task takes %d characters, over the budget of %d", size, store.ReadBudget)
	}
	data, err := store.MapData(p.ctx, p.project)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := store.Task(p.ctx, data, p.task)
	if err != nil {
		t.Fatal(err)
	}
	if !py.Equal(answer.Value("task"), store.WholeTask(stored)) {
		t.Fatalf("the task does not come whole: %s", store.JSON(answer.Value("task")))
	}
	p.cutTo(answer, "anchors", anchors, TaskAnchorsBudget)
	p.cutTo(answer, "rules_drift", drift, TaskDriftBudget)
	p.cutTo(answer, "pull_requests", p.pulls, TaskPullsBudget)
	p.cutTo(answer, "drafts", p.drafts, TaskDraftsBudget)
	if !strings.Contains(py.Str(answer.Value("note")), "part") {
		t.Fatalf("the note does not say how to read a whole list: %v", answer.Value("note"))
	}
	// The work log takes the room that is left: not one more of its entries would fit.
	log := store.Dicts(store.List(answer, "history"))
	total := int(py.IntOr(answer.Value("history_total"), 0))
	if total != besideEntries+2 || len(log) < 3 || len(log) >= total || !store.Has(answer, "earlier_cursor") ||
		!strings.HasPrefix(py.Str(log[len(log)-1].Value("comment")), fmt.Sprintf("Wpis %02d.", besideEntries-1)) {
		t.Fatalf("the work log: %d entries of %d, cursor %v", len(log), total, answer.Value("earlier_cursor"))
	}
	if size := store.Size(answer); size+besideEntry+200 <= store.ReadBudget {
		t.Fatalf("the answer takes %d characters: one more entry of the log would fit the budget of %d", size, store.ReadBudget)
	}

	// A caller that adds something of its own, as the brief of a review does, says how much: the log leaves the
	// room, the lists stay as they are.
	const reserve = 2 * besideEntry
	brief := p.read(TaskRead{Reserve: reserve})
	if size := store.Size(brief) + reserve; size > store.ReadBudget {
		t.Fatalf("with what the caller adds the answer takes %d characters, over the budget of %d", size, store.ReadBudget)
	}
	if shorter := len(store.List(brief, "history")); shorter != len(log)-2 {
		t.Fatalf("the log of the brief has %d entries, the log of the task %d: the reserve is two entries", shorter, len(log))
	}
	for _, key := range TaskParts {
		if !py.Equal(brief.Value(key), answer.Value(key)) || !py.Equal(brief.Value(key+"_total"), answer.Value(key+"_total")) {
			t.Fatalf("%s of the brief is not that of the task", key)
		}
	}

	// Whatever the caller adds, the answer with it fits, and at some size of it by less than a line: the room of the
	// log is counted to the character, with the keys that stand around its entries.
	closest := store.ReadBudget
	for reserve := 0; reserve <= besideEntry+300; reserve += 20 {
		size := store.Size(p.read(TaskRead{Reserve: reserve})) + reserve
		if size > store.ReadBudget {
			t.Fatalf("with %d characters of the caller the answer takes %d, over the budget of %d", reserve, size, store.ReadBudget)
		}
		closest = min(closest, store.ReadBudget-size)
	}
	t.Logf("the answer comes as close to the budget as %d characters", closest)
	if closest > 80 {
		t.Fatalf("the answer never comes closer to the budget than %d characters: the log does not take the room it has", closest)
	}

	// Every list whole through its pages, as many rows to a page as fit or as the caller asks for.
	for part, all := range map[string][]any{"anchors": anchors, "rules_drift": drift, "pull_requests": p.pulls, "drafts": p.drafts} {
		if rows := p.whole(part, nil); !py.Equal(rows, all) {
			t.Fatalf("the pages of %s hold %d rows of %d", part, len(rows), len(all))
		}
		if rows := p.whole(part, int64(7)); !py.Equal(rows, all) {
			t.Fatalf("the pages of %s, seven rows each, hold %d rows of %d", part, len(rows), len(all))
		}
	}
	// The pull requests pass a page: the first one holds the rows that fit it, and not one fewer.
	first := p.read(TaskRead{Part: "pull_requests"})
	if rows := store.List(first, "pull_requests"); len(rows) >= besidePulls || first.Value("next_cursor") != fmt.Sprint(len(rows)) ||
		store.Size(rows) > store.PageBudget || store.Size(rows)+store.Size(p.pulls[len(rows)])+2 <= store.PageBudget {
		t.Fatalf("the first page of pull requests: %d rows, %d characters, next %v", len(rows), store.Size(rows), first.Value("next_cursor"))
	}

	// The whole log through its earlier parts, in its order.
	all := append([]py.Dict{}, log...)
	cursor := answer.Value("earlier_cursor")
	for steps := 0; cursor != nil; steps++ {
		part := p.read(TaskRead{Earlier: cursor})
		if steps > total || store.Has(part, "task") || store.Has(part, "anchors") || store.Size(part) > store.ReadBudget {
			t.Fatalf("an earlier part of the log: %d characters, %s", store.Size(part), strings.Join(part.Keys(), " "))
		}
		all = append(store.Dicts(store.List(part, "history")), all...)
		cursor = part.Value("earlier_cursor")
		// A part with entries before it holds a page of them: not one more would fit.
		if size := store.Size(store.List(part, "history")); cursor != nil && size+besideEntry+200 <= store.PageBudget {
			t.Fatalf("an earlier part of the log holds %d entries, %d characters: less than a page", len(store.List(part, "history")), size)
		}
	}
	if len(all) != total || all[0].Value("event") != "task_created" {
		t.Fatalf("the parts hold %d entries of %d, the first is %v", len(all), total, all[0].Value("event"))
	}
	for i := 0; i < besideEntries; i++ {
		if entry := all[len(all)-besideEntries+i]; !strings.HasPrefix(py.Str(entry.Value("comment")), fmt.Sprintf("Wpis %02d.", i)) {
			t.Fatalf("entry %d of the log is %q", i, py.Slice(py.Str(entry.Value("comment")), 0, 12))
		}
	}

	// An empty cursor is no cursor: the answer is the task, as without it.
	if blank := p.read(TaskRead{Earlier: "", Part: "", Page: store.Page{Cursor: ""}}); !py.Equal(blank, answer) {
		t.Fatalf("with empty cursors the answer is: %s", strings.Join(blank.Keys(), " "))
	}

	// What does not go together is refused, and so is a part the task does not have.
	for name, q := range map[string]TaskRead{
		"a part that is no list of the task":  {Part: "history"},
		"a part that is no text":              {Part: int64(1)},
		"a part with a cursor of the log":     {Part: "drafts", Earlier: answer.Value("earlier_cursor")},
		"a limit without a part":              {Page: store.Page{Limit: int64(5)}},
		"a cursor without a part":             {Page: store.Page{Cursor: "7"}},
		"a cursor that is no number":          {Part: "drafts", Page: store.Page{Cursor: "x"}},
		"a limit over the most a page takes":  {Part: "drafts", Page: store.Page{Limit: int64(store.PageMax + 1)}},
		"a cursor of the log that is no text": {Earlier: int64(3)},
	} {
		q.Beside = p.beside
		if got, err := GetTask(p.ctx, p.project, p.task, q); err == nil {
			t.Errorf("%s was accepted: %s", name, strings.Join(got.Keys(), " "))
		}
	}
}

// A task with little beside it reads as it always did: its anchors, no list it does not have, nothing cut and no
// note. A caller that keeps nothing for the task gets no list of its own, and an empty page when it asks for one.
func TestATaskWithLittleBesideItHasNoNote(t *testing.T) {
	p := newBesideTask(t, 20, 1)
	data, err := store.MapData(p.ctx, p.project)
	if err != nil {
		t.Fatal(err)
	}
	small, err := AddTask(p.ctx, p.project, "Ola", "A small task", []any{"n-00", "n-01"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := GetTask(p.ctx, p.project, small.Value("id"), TaskRead{})
	if err != nil {
		t.Fatal(err)
	}
	if keys := strings.Join(answer.Keys(), " "); keys != "project_id revision task anchors history history_total" {
		t.Fatalf("a small task answers with: %s", keys)
	}
	if len(store.List(answer, "anchors")) != 2 || !py.Equal(answer.Value("revision"), data.Value("revision")) {
		t.Fatalf("a small task: %s", store.JSON(answer))
	}
	// The lists of the caller come when they have rows, in the order the caller gave them, after the log.
	p.pulls, p.drafts = p.pulls[:1], nil
	answer, err = GetTask(p.ctx, p.project, small.Value("id"), TaskRead{Beside: p.beside})
	if err != nil {
		t.Fatal(err)
	}
	if keys := strings.Join(answer.Keys(), " "); keys != "project_id revision task anchors history history_total pull_requests" {
		t.Fatalf("a small task with a pull request answers with: %s", keys)
	}
	for _, part := range TaskParts {
		page, err := GetTask(p.ctx, p.project, small.Value("id"), TaskRead{Part: part})
		want := map[string]int64{"anchors": 2}[part]
		if err != nil || py.IntOr(page.Value("total"), -1) != want || int64(len(store.List(page, part))) != want || store.Has(page, "next_cursor") {
			t.Fatalf("part %s of a small task: %v %s", part, err, store.JSON(page))
		}
	}

	// A task that is done stays when its element leaves the map. It then reads with a list of anchors that is empty:
	// every answer has that list.
	p.approve([]any{py.NewDict("op", "add", "kind", "node", "id", "n-gone", "values", py.NewDict(
		"label", "Element, który zniknie", "type", "action", "x", int64(0), "y", int64(300)))}, "An element")
	done, err := AddTask(p.ctx, p.project, "Ola", "A task that is done", []any{"n-gone"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ClaimTask(p.ctx, p.project, done.Value("id"), "Claude"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RecordResult(p.ctx, p.project, done.Value("id"), "Claude", "Zrobione.", "r-1", nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := ReviewTask(p.ctx, p.project, done.Value("id"), "Ola", "accept", "", nil); err != nil {
		t.Fatal(err)
	}
	p.approve([]any{py.NewDict("op", "remove", "kind", "node", "id", "n-gone")}, "The element leaves the map")
	answer, err = GetTask(p.ctx, p.project, done.Value("id"), TaskRead{Beside: p.beside})
	if err != nil {
		t.Fatal(err)
	}
	if list, is := answer.Value("anchors").([]any); !is || len(list) != 0 || store.Has(answer, "anchors_total") || store.Has(answer, "note") {
		t.Fatalf("a task whose element left the map: anchors %s, %s", store.JSON(answer.Value("anchors")), strings.Join(answer.Keys(), " "))
	}
	if page, err := GetTask(p.ctx, p.project, done.Value("id"), TaskRead{Part: "anchors"}); err != nil ||
		py.IntOr(page.Value("total"), -1) != 0 || page.Value("anchors") == nil {
		t.Fatalf("the anchors of a task whose element left the map, as a part: %v %s", err, store.JSON(page))
	}
}

// Beside a task whose own texts take most of the answer the lists give way: each gets what the task and the least of
// the work log leave, down to no rows at all, and the answer still fits. The log keeps its least, HistoryMin: the
// last entries that fit it, several when they are short. So the lists give way beside a long last entry of the log,
// which comes whole as the task does. Only a task that is, with that entry, itself larger than the budget passes it:
// it comes whole, with the least of the log and no rows beside it. The lists come whole by part in every case.
func TestTheListsBesideALongTaskGiveWayToIt(t *testing.T) {
	const field = 16000 // the most characters a text of a task or an entry of its log holds (store.Text)
	for _, c := range []struct {
		name    string
		own     int // characters of the texts of the task itself
		last    int // characters of one more entry of the log, written last; 0: none
		reserve int
		rows    bool // some rows of the lists beside the task come
		fits    bool
	}{
		{"a long task", 20000, 0, 0, true, true},
		{"a long task with what a brief adds", 20000, 0, 1700, true, true},
		{"a task that leaves room for the least of the log only", 25700, 0, 0, false, true},
		{"a long last entry of the log", 8000, field, 0, true, true},
		{"a long last entry of the log with what a brief adds", 8000, field, 1700, true, true},
		{"a task and a last entry that leave no room", 12600, field, 0, false, true},
		{"a task larger than the budget", 31000, 0, 0, false, false},
		{"a task and a last entry larger than the budget", 20000, field, 0, false, false},
	} {
		p := newBesideTask(t, c.own, 2)
		for i := 0; i < 12; i++ { // short entries at the end of the log: several of them fit its least
			text := fmt.Sprintf("Krótki wpis %02d. ", i) + strings.Repeat("Zrobione. ", 30)
			if _, err := AddComment(p.ctx, p.project, p.task, "Claude", text, "progress", nil, nil); err != nil {
				t.Fatal(err)
			}
		}
		if c.last > 0 {
			text := py.Slice(strings.Repeat("Długi ostatni wpis. ", c.last/20+1), 0, c.last-1) + "."
			if _, err := AddComment(p.ctx, p.project, p.task, "Claude", text, "summary", nil, nil); err != nil {
				t.Fatal(err)
			}
		}
		least, _, err := store.Latest(p.ctx, p.history(), nil, HistoryMin)
		if err != nil {
			t.Fatal(err)
		}
		answer := p.read(TaskRead{Reserve: c.reserve})
		size := store.Size(answer) + c.reserve
		if c.fits && size > store.ReadBudget {
			t.Fatalf("%s: the answer takes %d characters, over the budget of %d", c.name, size, store.ReadBudget)
		}
		// The task is whole: its texts as they were written, but for the blanks at their ends.
		task := answer.Value("task").(py.Dict)
		if got := py.Len(py.Str(task.Value("description"))) + py.Len(py.Str(store.Get(task, "criteria"))); got < c.own-4 {
			t.Fatalf("%s: the texts of the task have %d characters of %d", c.name, got, c.own)
		}
		// The least of the log always comes, and beside a long task no more than that: the last entries that fit
		// HistoryMin, or the last one whole when it is longer.
		log := store.Dicts(store.List(answer, "history"))
		if len(log) != len(least) || !py.Equal(store.List(answer, "history"), least) || !store.Has(answer, "earlier_cursor") {
			t.Fatalf("%s: the work log has %d entries, its least is %d", c.name, len(log), len(least))
		}
		if written := py.Len(py.Str(log[len(log)-1].Value("comment"))); c.last > 0 && (written != c.last || len(log) != 1) {
			t.Fatalf("%s: the last entry has %d characters of %d, and the log %d entries", c.name, written, c.last, len(log))
		}
		if c.last == 0 && len(log) < 5 {
			t.Fatalf("%s: the work log has %d entries, %d characters: short entries, and its least holds several", c.name, len(log), store.Size(least))
		}
		rows := 0
		for key, all := range map[string]int{"anchors": besideAnchors, "rules_drift": besideRules, "pull_requests": besidePulls, "drafts": besideDrafts} {
			given := len(store.List(answer, key))
			rows += given
			want := fmt.Sprintf("%s (%d of %d)", key, given, all)
			if _, has := answer.Get(key); !has || given >= all || py.IntOr(answer.Value(key+"_total"), -1) != int64(all) ||
				!strings.Contains(py.Str(answer.Value("note")), want) {
				t.Fatalf("%s: %s has %d rows of %d, total %v, note %v", c.name, key, given, all, answer.Value(key+"_total"), answer.Value("note"))
			}
			if whole := p.whole(key, nil); len(whole) != all {
				t.Fatalf("%s: the pages of %s hold %d rows of %d", c.name, key, len(whole), all)
			}
		}
		t.Logf("%s: %d characters, %d rows beside the task, %d entries of the log", c.name, size, rows, len(log))
		if c.rows != (rows > 0) || (c.rows && len(store.List(answer, "anchors")) == 0) {
			t.Fatalf("%s: %d rows beside the task, %d of them anchors", c.name, rows, len(store.List(answer, "anchors")))
		}
		// An answer over the budget holds nothing but what always comes whole: the task and the end of its log.
		if own := store.Size(task) + max(store.Size(log[len(log)-1]), HistoryMin); !c.fits && (size <= store.ReadBudget || size > own+1000) {
			t.Fatalf("%s: the answer takes %d characters, the task and the end of its log %d", c.name, size, own)
		}
	}
}

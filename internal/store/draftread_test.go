package store

import (
	"fmt"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// ids are the ids of the items of a list, in its order.
func ids(items any) string {
	var out []string
	for _, item := range Dicts(anyList(items)) {
		out = append(out, Str(item, "id"))
	}
	return strings.Join(out, " ")
}

// A service keeps the states of its assumptions in one list (unit.as_meta), which takes most of the element. A draft
// that changes the state of one assumption used to show that list whole before and after: 29 thousand characters for
// the service of the server of Tenetmap. The change now holds the items that differ.
func TestAChangeOfAListShowsOnlyTheItemsThatDiffer(t *testing.T) {
	note := strings.Repeat("Gdzie w kodzie to widać i co jeszcze zostało. ", 5)
	state := func(i int, life string) py.Dict {
		return py.NewDict("id", fmt.Sprintf("U-srv-%d", i), "life", life, "ref", "internal/server/server.go:Serve", "note", note)
	}
	var before, after []any
	for i := 1; i <= 60; i++ {
		before = append(before, state(i, "plan"))
		switch i {
		case 3: // goes
		case 7:
			after = append(after, state(i, "code"))
		default:
			after = append(after, state(i, "plan"))
		}
	}
	after = append(after, state(61, "plan"))
	element := func(label string, states []any, people py.Dict, links []any) py.Dict {
		return py.NewDict("id", "u-srv", "label", label, "type", "action", "description", strings.Repeat("Opis usługi. ", 200),
			"unit", py.NewDict("kind", "service", "as_meta", states, "participants", people, "system", links, "i", int64(4)))
	}
	change := py.NewDict("kind", "node", "id", "u-srv",
		"before", element("Serwer", before, py.NewDict("a", "Agent", "b", "Przeglądarka"), []any{"z-token", "z-mcp"}),
		"after", element("Serwer Tenetmap", after, py.NewDict("a", "Agent", "b", "Panel", "c", "CLI"), []any{"z-mcp"}))
	detail := changeDetail(change)
	was, is := detail.Value("before").(py.Dict), detail.Value("after").(py.Dict)
	wasUnit, isUnit := was.Value("unit").(py.Dict), is.Value("unit").(py.Dict)
	if got := JSON(detail.Value("fields")); got != `["label","unit.as_meta","unit.participants","unit.system"]` {
		t.Fatalf("the changed fields: %s", got)
	}
	if got := JSON(detail.Value("differences")); got != `["unit.as_meta","unit.participants"]` || Has(detail, "reordered") {
		t.Fatalf("the fields narrowed to what differs: %s, reordered %v", got, detail.Value("reordered"))
	}
	// The assumption that goes and the one that changes before; the one that changes and the new one after.
	if ids(wasUnit.Value("as_meta")) != "U-srv-3 U-srv-7" || ids(isUnit.Value("as_meta")) != "U-srv-7 U-srv-61" ||
		Str(Dicts(anyList(isUnit.Value("as_meta")))[0], "life") != "code" || Str(Dicts(anyList(wasUnit.Value("as_meta")))[1], "note") != note {
		t.Fatalf("the states that differ: before %s, after %s", ids(wasUnit.Value("as_meta")), ids(isUnit.Value("as_meta")))
	}
	// Of an object the keys that differ; a text and a list of texts whole; a field that stays is not there.
	if JSON(wasUnit.Value("participants")) != `{"b":"Przeglądarka"}` || JSON(isUnit.Value("participants")) != `{"b":"Panel","c":"CLI"}` ||
		JSON(wasUnit.Value("system")) != `["z-token","z-mcp"]` || JSON(isUnit.Value("system")) != `["z-mcp"]` ||
		was.Value("label") != "Serwer" || is.Value("label") != "Serwer Tenetmap" || Has(is, "description") || Has(isUnit, "kind") {
		t.Fatalf("the other fields: before %s, after %s", JSON(was), JSON(is))
	}
	if Size(detail)*8 > Size(change) {
		t.Fatalf("the change takes %d characters of the %d the two versions of the element take", Size(detail), Size(change))
	}

	// Items that only changed their order: nothing differs, and reordered names the list.
	moved := append([]any{before[1], before[0]}, before[2:]...)
	swapped := changeDetail(py.NewDict("kind", "node", "id", "u-srv",
		"before", element("Serwer", before, py.NewDict(), []any{}), "after", element("Serwer", moved, py.NewDict(), []any{})))
	unit := swapped.Value("after").(py.Dict).Value("unit").(py.Dict)
	if JSON(swapped.Value("fields")) != `["unit.as_meta"]` || JSON(swapped.Value("reordered")) != `["unit.as_meta"]` ||
		JSON(unit.Value("as_meta")) != `[]` || Size(swapped) > 400 {
		t.Fatalf("a change of the order: %s", JSON(swapped))
	}

	// A list whose items have no ids of their own, or share one, changes whole, and so does a list that was not there.
	for name, lists := range map[string][2]any{
		"without ids": {[]any{py.NewDict("name", "a")}, []any{py.NewDict("name", "b")}},
		"an id twice": {[]any{state(1, "plan"), state(1, "code")}, []any{state(1, "code")}},
		"a new list":  {nil, []any{state(1, "plan"), state(2, "plan")}},
	} {
		whole := changeDetail(py.NewDict("kind", "node", "id", "u-srv",
			"before", py.NewDict("id", "u-srv", "label", "Serwer", "unit", py.NewDict("as_meta", lists[0])),
			"after", py.NewDict("id", "u-srv", "label", "Serwer", "unit", py.NewDict("as_meta", lists[1]))))
		given := whole.Value("after").(py.Dict).Value("unit").(py.Dict).Value("as_meta")
		if Has(whole, "differences") || !py.Equal(given, lists[1]) {
			t.Fatalf("%s: %s", name, JSON(whole))
		}
	}
}

// What a draft does to the assumptions is a row for each (rule_changes). A draft that brings a hundred assumptions
// names the first of them in its head, with their number, and all of them in pages of their own.
func TestADraftOfManyAssumptionsNamesThemInPages(t *testing.T) {
	ctx, id := systemProject(t)
	data := mustData(t, ctx, id)
	ops := []any{}
	for i := 0; i < 120; i++ {
		ops = append(ops, py.NewDict("op", "add", "kind", "node", "id", fmt.Sprintf("z-%03d", i),
			"values", py.NewDict("label", fmt.Sprintf("Założenie %03d o tym, jak agent czyta mapę projektu", i), "type", "assumption",
				"x", int64(i*10), "y", int64(900), "description", "Treść założenia.")))
	}
	draft, err := Propose(ctx, id, data.Value("revision"), ops, "agent-a", "Many assumptions", ProposeArgs{})
	if err != nil {
		t.Fatal(err)
	}
	head, err := ReadDraft(ctx, draft.Value("id"), DraftRead{})
	if err != nil {
		t.Fatal(err)
	}
	first := List(head, "rule_changes")
	if len(first) == 0 || len(first) >= 120 || py.IntOr(head.Value("rule_changes_total"), 0) != 120 ||
		Size(first) > RuleChangesBudget+200 || Size(head) > ReadBudget || head.Value("part") != "operations" {
		t.Fatalf("the head: %d rows of the assumptions, total %v, %d characters", len(first), head.Value("rule_changes_total"), Size(head))
	}
	var rows []any
	cursor := any(nil)
	for pages := 0; ; pages++ {
		page, err := ReadDraft(ctx, draft.Value("id"), DraftRead{Part: "rule_changes", Page: Page{Cursor: cursor}})
		if err != nil || pages > 20 || Size(page) > ReadBudget || Has(page, "rule_changes_total") ||
			py.IntOr(page.Value("total"), 0) != 120 {
			t.Fatalf("page %d of the assumptions: %v, %d characters, total %v", pages, err, Size(page), page.Value("total"))
		}
		rows = append(rows, List(page, "rule_changes")...)
		next, more := page.Get("next_cursor")
		if !more {
			break
		}
		cursor = next
	}
	if len(rows) != 120 || ids(rows[:2]) != "z-000 z-001" || Str(rows[119].(py.Dict), "action") != "added" {
		t.Fatalf("the pages name %d assumptions, the first %s", len(rows), ids(rows[:2]))
	}
}

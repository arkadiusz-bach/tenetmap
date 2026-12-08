package store

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// newNodes are operations that add count nodes, <prefix>-000 and on, each with a description, so that a few hundred
// of them do not fit one answer.
func newNodes(prefix string, count int) []any {
	ops := []any{}
	for i := 0; i < count; i++ {
		ops = append(ops, py.NewDict("op", "add", "kind", "node", "id", fmt.Sprintf("%s-%03d", prefix, i),
			"values", py.NewDict("label", fmt.Sprintf("Nowy krok %03d", i), "type", "action", "x", int64(i*10), "y", int64(0),
				"description", strings.Repeat(fmt.Sprintf("Opis nowego kroku %03d. ", i), 8))))
	}
	return ops
}

// storedDraft is the version of a draft as it is kept, with the number of its operations and of its operations on
// elements of the System.
func storedDraft(t *testing.T, ctx context.Context, draft any) (version int64, operations, unitOperations int) {
	t.Helper()
	item, err := Proposal(ctx, draft, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	return py.IntOr(item.Value("version"), 0), len(List(item, "operations")), len(List(item, "unit_operations"))
}

// leftOutError tells whether err is the refusal of a version that leaves out count elements of the version before,
// and names the given ones in this order.
func leftOutError(err error, version, count int, ids string) bool {
	return apperr.Is(err, apperr.Invalid) &&
		strings.Contains(err.Error(), fmt.Sprintf("leaves out %d of the elements that version %d of the draft changes: %s.", count, version, ids)) &&
		strings.Contains(err.Error(), "confirm_dropped: true")
}

// A new version of a draft replaces the whole list of operations, and an agent reads a long list in pages. A version
// written from the first page used to be taken as it came: a draft of 300 operations became one of 77 without a
// word. Now a page that is not the whole list says so, and a version that no longer names elements the version
// before it changes is refused, unless its author says that they are left out on purpose.
func TestANewVersionWrittenFromOnePageOfADraftIsRefused(t *testing.T) {
	ctx, id := systemProject(t)
	revision := mustData(t, ctx, id).Value("revision")
	all := newNodes("nowy", 300)
	draft, err := Propose(ctx, id, revision, all, "agent-a", "Three hundred steps", ProposeArgs{})
	if err != nil {
		t.Fatal(err)
	}
	revise := func(operations []any, args ProposeArgs) (py.Dict, error) {
		args.ProposalID = draft.Value("id")
		args.ExpectedVersion, _, _ = storedDraft(t, ctx, draft.Value("id"))
		return Propose(ctx, id, revision, operations, "agent-a", "A better text", args)
	}

	// What the default read gives: a part of the operations, the number of all of them, the cursor and the note.
	head, err := ReadDraft(ctx, draft.Value("id"), DraftRead{})
	if err != nil {
		t.Fatal(err)
	}
	first := List(head, "operations")
	count := len(first)
	if count == 0 || count >= 300 || py.IntOr(head.Value("total"), 0) != 300 || py.IntOr(head.Value("count"), 0) != int64(count) ||
		head.Value("next_cursor") != fmt.Sprint(count) || Size(head) > ReadBudget {
		t.Fatalf("the first page: %d operations of %v, cursor %v, %d characters", count, head.Value("total"), head.Value("next_cursor"), Size(head))
	}
	if note := py.Str(head.Value("note")); !strings.Contains(note, fmt.Sprintf("holds %d of the 300 operations", count)) ||
		!strings.Contains(note, "read every page") {
		t.Fatalf("the note of a page that is not the whole list: %q", note)
	}

	// The first page sent back as the new version is refused, and the draft stays as it was.
	_, err = revise(first, ProposeArgs{})
	if !leftOutError(err, 1, 300-count, fmt.Sprintf("nowy-%03d, nowy-%03d, nowy-%03d, nowy-%03d, nowy-%03d, …", count, count+1, count+2, count+3, count+4)) {
		t.Fatalf("a version written from the first page: %v", err)
	}
	if version, operations, _ := storedDraft(t, ctx, draft.Value("id")); version != 1 || operations != 300 {
		t.Fatalf("after the refusal the draft is at version %d with %d operations", version, operations)
	}
	// The number of operations does not tell: the first page with new operations up to the old number is refused too.
	padded := append(append([]any{}, first...), newNodes("inny", 300-count)...)
	if _, err = revise(padded, ProposeArgs{}); !leftOutError(err, 1, 300-count, fmt.Sprintf("nowy-%03d, nowy-%03d, nowy-%03d, nowy-%03d, nowy-%03d, …", count, count+1, count+2, count+3, count+4)) {
		t.Fatalf("the first page with as many new operations as it lacks: %v", err)
	}
	// What is wrong with the operations themselves comes first.
	if _, err = revise([]any{py.NewDict("op", "add", "kind", "node", "id", "nowy-000", "values", py.NewDict("unknown", int64(1)))},
		ProposeArgs{}); !apperr.Is(err, apperr.Invalid) || strings.Contains(err.Error(), "leaves out") {
		t.Fatalf("a version with an operation that is not valid: %v", err)
	}

	// Every page read with the cursor gives the list as it was sent: only the last page has no note. With one
	// operation changed it is the new version, and nothing has to be confirmed.
	var read []any
	cursor := any(nil)
	for pages := 0; ; pages++ {
		page, err := ReadDraft(ctx, draft.Value("id"), DraftRead{Page: Page{Cursor: cursor}})
		if err != nil || pages > 20 || Size(page) > ReadBudget {
			t.Fatalf("page %d of the operations: %v, %d characters", pages, err, Size(page))
		}
		read = append(read, List(page, "operations")...)
		next, more := page.Get("next_cursor")
		if more != Has(page, "note") {
			t.Fatalf("page %d: more follow %v, the note %v", pages, more, page.Value("note"))
		}
		if !more {
			break
		}
		cursor = next
	}
	if JSON(read) != JSON(all) {
		t.Fatalf("the pages give %d operations, not the 300 as they were sent", len(read))
	}
	read[120].(py.Dict).Value("values").(py.Dict).Set("description", "Lepszy opis.")
	second, err := revise(read, ProposeArgs{})
	if err != nil || py.IntOr(second.Value("version"), 0) != 2 || len(List(second, "operations")) != 300 {
		t.Fatalf("the whole list with one operation changed: %v, version %v", err, Get(second, "version"))
	}
	// The same elements in another order, one of them named twice, are the same elements.
	turned := append([]any{read[299], read[298]}, read[:298]...)
	turned = append(turned, py.NewDict("op", "update", "kind", "node", "id", "nowy-250", "values", py.NewDict("label", "Krok dwieście pięćdziesiąty")))
	if third, err := revise(turned, ProposeArgs{}); err != nil || py.IntOr(third.Value("version"), 0) != 3 {
		t.Fatalf("the same elements in another order: %v", err)
	}

	// A version that leaves elements out on purpose says so. The refusal names them in the order of the version
	// before, which begins with the last two, and counts an element once, though that version names one of them in
	// two operations.
	if _, err = revise(read[:200], ProposeArgs{}); !leftOutError(err, 3, 100, "nowy-299, nowy-298, nowy-200, nowy-201, nowy-202, …") {
		t.Fatalf("a shorter version without the confirmation: %v", err)
	}
	fourth, err := revise(read[:200], ProposeArgs{Dropped: true})
	if err != nil || py.IntOr(fourth.Value("version"), 0) != 4 || len(List(fourth, "operations")) != 200 {
		t.Fatalf("a shorter version with the confirmation: %v", err)
	}
	// One element left out is named alone, without the mark of a longer list.
	if _, err = revise(read[:199], ProposeArgs{}); !leftOutError(err, 4, 1, "nowy-199") {
		t.Fatalf("a version without one element: %v", err)
	}
	// What a version adds over the one before it needs no confirmation.
	if fifth, err := revise(read[:250], ProposeArgs{}); err != nil || py.IntOr(fifth.Value("version"), 0) != 5 {
		t.Fatalf("a longer version: %v", err)
	}
}

// An element the new version removes is not left out: the version says what becomes of it, also when it goes with
// the element above it. The owner's browser is not asked at all: there a person sends what they see.
func TestAVersionThatRemovesAnElementDoesNotLeaveItOut(t *testing.T) {
	ctx, id := systemProject(t)
	node := func(id, label string, more ...any) py.Dict {
		values := py.NewDict("label", label, "type", "action", "x", int64(0), "y", int64(0))
		for i := 0; i+1 < len(more); i += 2 {
			values.Set(more[i].(string), more[i+1])
		}
		return py.NewDict("op", "add", "kind", "node", "id", id, "values", values)
	}
	update := func(id, label string) py.Dict {
		return py.NewDict("op", "update", "kind", "node", "id", id, "values", py.NewDict("label", label))
	}
	family, err := Propose(ctx, id, mustData(t, ctx, id).Value("revision"),
		[]any{node("rodzic", "Rodzic"), node("dziecko", "Dziecko", "parent", "rodzic"), node("sasiad", "Sąsiad")}, "Ola", "A family", ProposeArgs{UI: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decide(ctx, family.Value("id"), family.Value("version"), "approve", "Ola", "", true); err != nil {
		t.Fatal(err)
	}
	revision := mustData(t, ctx, id).Value("revision")
	draft, err := Propose(ctx, id, revision, []any{update("dziecko", "Dziecko po zmianie"), update("rodzic", "Rodzic po zmianie"),
		update("sasiad", "Sąsiad po zmianie")}, "agent-a", "New names", ProposeArgs{})
	if err != nil {
		t.Fatal(err)
	}
	revise := func(args ProposeArgs, operations ...any) (py.Dict, error) {
		args.ProposalID = draft.Value("id")
		args.ExpectedVersion, _, _ = storedDraft(t, ctx, draft.Value("id"))
		return Propose(ctx, id, revision, operations, "agent-a", "Again", args)
	}
	// The parent goes and takes the child with it: both are named by the changes of the version, none is left out.
	// The neighbour, which the version says nothing of, is.
	remove := py.NewDict("op", "remove", "kind", "node", "id", "rodzic")
	if _, err = revise(ProposeArgs{}, remove); !leftOutError(err, 1, 1, "sasiad") {
		t.Fatalf("a version that removes the parent and forgets the neighbour: %v", err)
	}
	second, err := revise(ProposeArgs{}, remove, update("sasiad", "Sąsiad po zmianie"))
	if err != nil || py.IntOr(second.Value("version"), 0) != 2 {
		t.Fatalf("a version that removes the parent with the child: %v", err)
	}
	// The removal is an operation on the parent like any other: a version without it leaves the parent out.
	if _, err = revise(ProposeArgs{}, update("sasiad", "Sąsiad jeszcze inaczej")); !leftOutError(err, 2, 1, "rodzic") {
		t.Fatalf("a version without the removal: %v", err)
	}

	// An arrow and a node of the same id are two elements: a version with the node in place of the arrow leaves
	// the arrow out.
	arrow := py.NewDict("op", "add", "kind", "edge", "id", "lacznik", "values", py.NewDict("source", "rodzic", "target", "sasiad", "label", "Dalej"))
	linked, err := Propose(ctx, id, revision, []any{arrow}, "agent-b", "An arrow", ProposeArgs{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Propose(ctx, id, revision, []any{node("lacznik", "Łącznik")}, "agent-b", "A node of the same id",
		ProposeArgs{ProposalID: linked.Value("id"), ExpectedVersion: linked.Value("version")}); !leftOutError(err, 1, 1, "lacznik") {
		t.Fatalf("a version with a node in place of the arrow of the same id: %v", err)
	}

	// The owner's browser sends a shorter version without a confirmation.
	own, err := Propose(ctx, id, revision, newNodes("moj", 3), "Ola", "Mine", ProposeArgs{UI: true})
	if err != nil {
		t.Fatal(err)
	}
	shorter, err := Propose(ctx, id, revision, newNodes("moj", 1), "Ola", "Mine, shorter",
		ProposeArgs{UI: true, ProposalID: own.Value("id"), ExpectedVersion: own.Value("version")})
	if err != nil || py.IntOr(shorter.Value("version"), 0) != 2 || len(List(shorter, "operations")) != 1 {
		t.Fatalf("a shorter version from the owner's browser: %v", err)
	}
}

// The same for a change of elements of the System (propose_unit_change). Sixty small operations fit one answer, so
// they come at once: the default page of fifty rows used to cut them. A version without ten of them names the ten
// by their addresses.
func TestANewVersionOfAChangeOfElementsNamesWhatItLeavesOut(t *testing.T) {
	ctx, id := systemProject(t)
	model, revision := currentModel(t, ctx, id)
	var ops []any
	var addresses []string
	for _, fn := range Dicts(List(model, "functions")) {
		for _, step := range Dicts(List(fn, "steps")) {
			if len(ops) < 60 {
				addresses = append(addresses, Str(step, "id"))
				ops = append(ops, op("update", Str(step, "id"), "values", values("d", fmt.Sprintf("Krótki opis %d.", len(ops)))))
			}
		}
	}
	if len(ops) != 60 {
		t.Fatalf("the model has %d steps, the test needs 60", len(ops))
	}
	first, err := ProposeUnitChange(ctx, id, "agent-a", UnitChange{Operations: ops, Reason: "Sixty short texts", Expected: revision})
	if err != nil {
		t.Fatal(err)
	}
	draft := first.Value("proposal").(py.Dict).Value("id")
	revise := func(operations []any, dropped bool) (py.Dict, error) {
		version, _, _ := storedDraft(t, ctx, draft)
		return ProposeUnitChange(ctx, id, "agent-a", UnitChange{Operations: operations, Reason: "Again", Expected: revision,
			ProposalID: draft, ExpectedVersion: version, Dropped: dropped})
	}

	// All sixty in one answer, with no cursor and no note.
	head, err := ReadDraft(ctx, draft, DraftRead{})
	if err != nil {
		t.Fatal(err)
	}
	whole := List(head, "unit_operations")
	if head.Value("part") != "unit_operations" || len(whole) != 60 || py.IntOr(head.Value("total"), 0) != 60 ||
		Has(head, "next_cursor") || Has(head, "note") || Size(head) > ReadBudget {
		t.Fatalf("the default read: part %v, %d operations of %v, cursor %v, note %v, %d characters", head.Value("part"), len(whole),
			head.Value("total"), head.Value("next_cursor"), head.Value("note"), Size(head))
	}
	// A caller that asks for fifty gets fifty, the cursor and the note.
	page, err := ReadDraft(ctx, draft, DraftRead{Page: Page{Limit: int64(50)}})
	if err != nil {
		t.Fatal(err)
	}
	fifty := List(page, "unit_operations")
	if len(fifty) != 50 || page.Value("next_cursor") != "50" || !strings.Contains(py.Str(page.Value("note")), "holds 50 of the 60 operations") {
		t.Fatalf("a page of fifty: %d operations, cursor %v, note %v", len(fifty), page.Value("next_cursor"), page.Value("note"))
	}
	// The other lists of a draft keep the default page: they are read, not sent back.
	changes, err := ReadDraft(ctx, draft, DraftRead{Part: "changes"})
	if err != nil || len(List(changes, "changes")) > PageLimit || Has(changes, "note") {
		t.Fatalf("the changes of the draft: %v, %d rows, note %v", err, len(List(changes, "changes")), Get(changes, "note"))
	}

	// The fifty sent back as the new version: refused, with the addresses of the ten, and the draft stays.
	_, err = revise(fifty, false)
	if !leftOutError(err, 1, 10, strings.Join(addresses[50:55], ", ")+", …") {
		t.Fatalf("a version written from a page of fifty: %v", err)
	}
	if version, _, unitOperations := storedDraft(t, ctx, draft); version != 1 || unitOperations != 60 {
		t.Fatalf("after the refusal the draft is at version %d with %d operations on elements", version, unitOperations)
	}
	// The whole list with one operation changed is the new version; an address may come with its prefix.
	whole[59].(py.Dict).Value("values").(py.Dict).Set("d", "Inny opis.")
	whole[0].(py.Dict).Set("address", UnitAnchorPrefix+addresses[0])
	if second, err := revise(whole, false); err != nil || py.IntOr(second.Value("proposal").(py.Dict).Value("version"), 0) != 2 {
		t.Fatalf("the whole list with one operation changed: %v", err)
	}
	// Left out on purpose.
	third, err := revise(fifty, true)
	if err != nil || py.IntOr(third.Value("proposal").(py.Dict).Value("version"), 0) != 3 {
		t.Fatalf("a shorter version with the confirmation: %v", err)
	}
	if version, _, unitOperations := storedDraft(t, ctx, draft); version != 3 || unitOperations != 50 {
		t.Fatalf("the shorter version: version %d with %d operations on elements", version, unitOperations)
	}

	// The draft sent again as operations of the map (propose_map_change) is compared by the elements of the map:
	// the same ones pass, one fewer is refused.
	item, err := Proposal(ctx, draft, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	onMap := List(item, "operations")
	base := mustData(t, ctx, id).Value("revision")
	if _, err = Propose(ctx, id, base, onMap[:len(onMap)-1], "agent-a", "As operations of the map", ProposeArgs{ProposalID: draft,
		ExpectedVersion: item.Value("version")}); !leftOutError(err, 3, 1, Str(onMap[len(onMap)-1].(py.Dict), "id")) {
		t.Fatalf("operations of the map without one element: %v", err)
	}
	fourth, err := Propose(ctx, id, base, onMap, "agent-a", "As operations of the map", ProposeArgs{ProposalID: draft,
		ExpectedVersion: item.Value("version")})
	if err != nil || py.IntOr(fourth.Value("version"), 0) != 4 || Has(fourth, "unit_operations") {
		t.Fatalf("the same elements as operations of the map: %v", err)
	}
	// And back as operations on elements of the System: the version before has none, so the map tells again.
	if _, err = revise(fifty[:49], false); !leftOutError(err, 4, 1, addresses[49]) {
		t.Fatalf("operations on elements after operations of the map, without one: %v", err)
	}
	if fifth, err := revise(fifty, false); err != nil || py.IntOr(fifth.Value("proposal").(py.Dict).Value("version"), 0) != 5 {
		t.Fatalf("operations on elements after operations of the map: %v", err)
	}
}

// Operations on elements of the System are compared by their addresses, not by the elements of the map they turn
// into. A new step at the head of a function gives every step after it another place on the map, and the same step
// at the end moves none: the second version names the same element, so it leaves nothing out, though it changes
// fewer elements of the map.
func TestAVersionThatPlacesANewStepElsewhereLeavesNothingOut(t *testing.T) {
	ctx, id := systemProject(t)
	_, revision := currentModel(t, ctx, id)
	step := func(address string, more ...any) py.Dict {
		return op("add", address, append([]any{"parent", "f-srv-http-wiki", "values", values("n", "Nowy krok", "lane", "agent")}, more...)...)
	}
	first := mustChange(t, ctx, id, "agent-a", revision, step("", "position", int64(1)))
	draft := first.Value("proposal").(py.Dict)
	assigned := Dicts(List(first, "assigned"))
	_, atHead, _ := storedDraft(t, ctx, draft.Value("id"))
	if len(assigned) != 1 || atHead < 2 {
		t.Fatalf("a step at the head of the function: addresses %v, %d operations of the map", JSON(first.Value("assigned")), atHead)
	}
	second, err := ProposeUnitChange(ctx, id, "agent-a", UnitChange{Reason: "At the end", Expected: revision,
		ProposalID: draft.Value("id"), ExpectedVersion: draft.Value("version"), Operations: []any{step(Str(assigned[0], "address"))}})
	if err != nil || py.IntOr(second.Value("proposal").(py.Dict).Value("version"), 0) != 2 {
		t.Fatalf("the same step at the end of the function: %v", err)
	}
	if _, atEnd, _ := storedDraft(t, ctx, draft.Value("id")); atEnd >= atHead {
		t.Fatalf("the step at the end changes %d elements of the map, at the head %d: the test needs fewer", atEnd, atHead)
	}

	// The other way round: a version changes the text of a step and puts the new step before it. The next version
	// keeps only the new step. The map still shows the old step among its changes, because it stands at another
	// place now, but its text is gone from the draft: the step is left out.
	revise := func(operations ...any) (py.Dict, error) {
		version, _, _ := storedDraft(t, ctx, draft.Value("id"))
		return ProposeUnitChange(ctx, id, "agent-a", UnitChange{Reason: "Again", Expected: revision, ProposalID: draft.Value("id"),
			ExpectedVersion: version, Operations: operations})
	}
	head := step(Str(assigned[0], "address"), "position", int64(1))
	if _, err := revise(op("update", "k-srv-http-wiki-2", "values", values("d", "Nowy opis kroku.")), head); err != nil {
		t.Fatal(err)
	}
	_, err = revise(head)
	if !leftOutError(err, 3, 1, "k-srv-http-wiki-2") {
		t.Fatalf("a version that keeps the new step and drops the text of the step after it: %v", err)
	}
	item, err := Proposal(ctx, draft.Value("id"), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	moved := false
	for _, change := range Dicts(List(item, "changes")) {
		moved = moved || Str(change, "id") == "k-srv-http-wiki-2"
	}
	if !moved {
		t.Fatal("the step after the new one is not among the changes of the map: the test needs it there")
	}
}

// An assumption of a service lives on its service: a version that removes the service does not leave the
// assumption out, and one that keeps the service and says nothing of the assumption does.
func TestAVersionThatRemovesAServiceDoesNotLeaveItsAssumptionOut(t *testing.T) {
	ctx, id := systemProject(t)
	_, revision := currentModel(t, ctx, id)
	mustApprove(t, ctx, mustChange(t, ctx, id, "Ola", revision,
		op("add", "u-mail", "values", values("n", "Mail", "k", "usluga", "life", "planned")),
		op("add", "u-mail/U-mail-1", "values", values("t", "Mail leaves through one queue.", "v", "plan"))))
	_, revision = currentModel(t, ctx, id)
	first := mustChange(t, ctx, id, "agent-a", revision,
		op("update", "u-mail/U-mail-1", "values", values("t", "Mail leaves through two queues.")))
	draft := first.Value("proposal").(py.Dict)
	revise := func(operations ...any) (py.Dict, error) {
		version, _, _ := storedDraft(t, ctx, draft.Value("id"))
		return ProposeUnitChange(ctx, id, "agent-a", UnitChange{Reason: "Again", Expected: revision, ProposalID: draft.Value("id"),
			ExpectedVersion: version, Operations: operations})
	}
	if _, err := revise(op("update", "u-mail", "values", values("n", "Poczta"))); !leftOutError(err, 1, 1, "u-mail/U-mail-1") {
		t.Fatalf("a version that renames the service and says nothing of its assumption: %v", err)
	}
	second, err := revise(op("remove", "u-mail"))
	if err != nil || py.IntOr(second.Value("proposal").(py.Dict).Value("version"), 0) != 2 {
		t.Fatalf("a version that removes the service with its assumption: %v", err)
	}
}

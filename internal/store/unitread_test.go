package store

import (
	"strconv"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/apperr"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

func addresses(rows []any) string {
	var out []string
	for _, row := range Dicts(rows) {
		out = append(out, Str(row, "address"))
	}
	return strings.Join(out, ",")
}

func TestOneElementReadsWithWhatIsAroundIt(t *testing.T) {
	ctx, id := systemProject(t)
	if _, err := CreateTask(ctx, id, "t-step2", "Pinned to step 2", "agent-a",
		NewTask{Anchors: []any{"unit:k-srv-http-claim-2"}, Description: "Goal.", Criteria: "A test."}); err != nil {
		t.Fatal(err)
	}
	_, revision := currentModel(t, ctx, id)
	read, err := GetUnit(ctx, id, "unit:f-srv-http-claim", nil)
	if err != nil {
		t.Fatal(err)
	}
	unit := read.Value("unit").(jsonval.Dict)
	fields := unit.Value("fields").(jsonval.Dict)
	if !jsonval.Equal(read.Value("revision"), revision) || read.Value("source") != "map" || unit.Value("kind") != UnitFunction ||
		unit.Value("parent") != "t-srv-http" || fields.Value("n") != "Podjęcie zadania" || Has(fields, "steps") ||
		Has(fields, "id") || Has(fields, "svc") {
		t.Fatalf("the function: %v", JSON(read))
	}
	if unit.Value("life") != "live" || unit.Value("verification") != "confirmed" {
		t.Fatalf("the states of a function confirmed in the code: %v %v", unit.Value("life"), unit.Value("verification"))
	}
	// The steps come whole one level down, the elements above by name, the assumptions of the service by title.
	steps := Dicts(List(unit, "children"))
	if len(steps) != 4 || Str(steps[1], "address") != "k-srv-http-claim-2" ||
		!strings.Contains(jsonval.Str(steps[1].Value("fields").(jsonval.Dict).Value("d")), "UPDATE") {
		t.Fatalf("the steps of the function: %v", JSON(unit.Value("children")))
	}
	if got := addresses(List(read, "path")); got != "u-srv,p-srv-serve,t-srv-http" {
		t.Fatalf("the path: %v", got)
	}
	around := read.Value("assumptions").(jsonval.Dict)
	if len(List(around, "service")) != 5 || jsonval.IntOr(around.Value("steps"), 0) < 2 {
		t.Fatalf("the assumptions around the function: %v", JSON(around))
	}
	if tasks := Dicts(List(read, "tasks")); len(tasks) != 1 || Str(tasks[0], "id") != "t-step2" {
		t.Fatalf("the tasks at and below the function: %v", JSON(read.Value("tasks")))
	}

	// Without depth the elements below come by address only; a step alone is small.
	flat, err := GetUnit(ctx, id, "t-srv-http", int64(0))
	if err != nil {
		t.Fatal(err)
	}
	thread := flat.Value("unit").(jsonval.Dict)
	if Has(thread, "children") || len(StrList(thread.Value("child_addresses"))) != 6 {
		t.Fatalf("a thread without depth: %v", JSON(thread))
	}
	step, err := GetUnit(ctx, id, "k-srv-http-claim-2", nil)
	if err != nil || len(JSON(step)) > 6000 {
		t.Fatalf("one step: %v, %d characters", err, len(JSON(step)))
	}
	// A service shows its own assumptions with their addresses; an assumption reads by that address.
	service, err := GetUnit(ctx, id, "u-srv", int64(0))
	if err != nil {
		t.Fatal(err)
	}
	if got := addresses(List(service.Value("unit").(jsonval.Dict), "assumptions")); !strings.HasPrefix(got, "u-srv/U-srv-1,u-srv/U-srv-2") {
		t.Fatalf("the assumptions of a service: %v", got)
	}
	assumption, err := GetUnit(ctx, id, "u-srv/U-srv-1", nil)
	if err != nil || assumption.Value("unit").(jsonval.Dict).Value("kind") != UnitAssumption {
		t.Fatalf("an assumption of a service: %v %v", err, JSON(assumption))
	}

	// An assumption lives on its service: the tasks at it are those pinned to the service itself, not the ones
	// pinned somewhere below the service.
	if _, err := CreateTask(ctx, id, "t-service", "Pinned to the service", "agent-a",
		NewTask{Anchors: []any{"unit:u-srv"}, Description: "Goal.", Criteria: "A test."}); err != nil {
		t.Fatal(err)
	}
	if assumption, err = GetUnit(ctx, id, "u-srv/U-srv-1", nil); err != nil {
		t.Fatal(err)
	}
	if tasks := Dicts(List(assumption, "tasks")); len(tasks) != 1 || Str(tasks[0], "id") != "t-service" {
		t.Fatalf("the tasks at an assumption of a service: %v", JSON(assumption.Value("tasks")))
	}
	if service, err = GetUnit(ctx, id, "u-srv", int64(0)); err != nil {
		t.Fatal(err)
	}
	if tasks := Dicts(List(service, "tasks")); len(tasks) != 2 || Str(tasks[0], "id") != "t-service" || Has(service, "tasks_total") {
		t.Fatalf("the tasks at and below a service, its own first: %v", JSON(service.Value("tasks")))
	}

	if _, err := GetUnit(ctx, id, "f-no-such", nil); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("an unknown address: %v", err)
	}
	if _, err := GetUnit(ctx, id, "f-srv-http-claim", int64(3)); !apperr.Is(err, apperr.Invalid) {
		t.Fatalf("a depth beyond the limit: %v", err)
	}
}

// The answer about one element does not grow with the work of the project: it lists up to UnitWorkMax drafts and
// tasks, those at the element itself first, and says how many there are.
func TestTheWorkAtAnElementIsBounded(t *testing.T) {
	ctx, id := systemProject(t)
	_, revision := currentModel(t, ctx, id)
	steps := []string{"k-srv-http-claim-1", "k-srv-http-claim-2", "k-srv-http-claim-3", "k-srv-http-claim-4"}
	var own jsonval.Dict
	for i := 0; i < UnitWorkMax+3; i++ {
		step := steps[i%len(steps)]
		if _, err := CreateTask(ctx, id, "t-below-"+strconv.Itoa(i), "Below the function", "agent-a",
			NewTask{Anchors: []any{"unit:" + step}, Description: "Goal.", Criteria: "A test."}); err != nil {
			t.Fatal(err)
		}
		mustChange(t, ctx, id, "agent-a", revision, op("update", step, "values", values("note", "Draft "+strconv.Itoa(i))))
		if i != 5 {
			continue
		}
		// The task and the draft of the function itself are neither the oldest nor the newest.
		if _, err := CreateTask(ctx, id, "t-at", "At the function", "agent-a",
			NewTask{Anchors: []any{"unit:f-srv-http-claim"}, Description: "Goal.", Criteria: "A test."}); err != nil {
			t.Fatal(err)
		}
		own = mustChange(t, ctx, id, "agent-b", revision, op("update", "f-srv-http-claim", "values", values("goal", "One agent takes the task.")))
	}
	read, err := GetUnit(ctx, id, "f-srv-http-claim", int64(0))
	if err != nil {
		t.Fatal(err)
	}
	tasks, drafts := Dicts(List(read, "tasks")), Dicts(List(read, "drafts"))
	if len(tasks) != UnitWorkMax || Str(tasks[0], "id") != "t-at" || jsonval.IntOr(read.Value("tasks_total"), 0) != UnitWorkMax+4 {
		t.Fatalf("the tasks: %d of %v, the first %v", len(tasks), read.Value("tasks_total"), tasks[0].Value("id"))
	}
	if len(drafts) != UnitWorkMax || !jsonval.Equal(drafts[0].Value("id"), own.Value("proposal").(jsonval.Dict).Value("id")) ||
		jsonval.IntOr(read.Value("drafts_total"), 0) != UnitWorkMax+4 {
		t.Fatalf("the drafts: %d of %v, the first %v", len(drafts), read.Value("drafts_total"), JSON(drafts[0]))
	}
	// One step has its own few, whole.
	step, err := GetUnit(ctx, id, steps[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(List(step, "tasks")); n != 6 || Has(step, "tasks_total") || len(List(step, "drafts")) != 6 || Has(step, "drafts_total") {
		t.Fatalf("the work at one step: %d tasks, %d drafts", n, len(List(step, "drafts")))
	}
	// A draft of a step is no draft of the assumptions of the service; one that changes them is.
	if assumption, err := GetUnit(ctx, id, "u-srv/U-srv-1", nil); err != nil || len(List(assumption, "drafts")) != 0 {
		t.Fatalf("the drafts at an assumption while only steps change: %v %v", err, JSON(assumption.Value("drafts")))
	}
	other := mustChange(t, ctx, id, "agent-b", revision, op("update", "u-srv/U-srv-2", "values", values("t", "MCP over Streamable HTTP.")))
	mustChange(t, ctx, id, "agent-b", revision, op("update", "u-srv", "values", values("tech", "Go")))
	assumption, err := GetUnit(ctx, id, "u-srv/U-srv-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if rows := Dicts(List(assumption, "drafts")); len(rows) != 1 || !jsonval.Equal(rows[0].Value("id"), other.Value("proposal").(jsonval.Dict).Value("id")) {
		t.Fatalf("the drafts of the assumptions of the service: %v", JSON(assumption.Value("drafts")))
	}
}

func TestAListOfElementsFiltersAndPages(t *testing.T) {
	ctx, id := systemProject(t)
	list := func(q UnitQuery) jsonval.Dict {
		t.Helper()
		out, err := ListUnits(ctx, id, q)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := list(UnitQuery{Kind: "function"}); jsonval.IntOr(out.Value("total"), 0) != 21 || len(List(out, "units")) != 21 {
		t.Fatalf("the functions: %v", out.Value("total"))
	}
	steps := list(UnitQuery{Kind: "step", Under: "u-web"})
	if jsonval.IntOr(steps.Value("total"), 0) != 16 || !strings.HasPrefix(addresses(List(steps, "units")), "k-web-open-1,k-web-open-2") {
		t.Fatalf("the steps of a service: %v %v", steps.Value("total"), addresses(List(steps, "units")))
	}
	if out := list(UnitQuery{Kind: "assumption"}); jsonval.IntOr(out.Value("total"), 0) != 13 {
		t.Fatalf("the assumptions of the services: %v", out.Value("total"))
	}
	if out := list(UnitQuery{Kind: "assumption", Under: "u-web"}); addresses(List(out, "units")) != "u-web/U-web-1,u-web/U-web-2,u-web/U-web-3" {
		t.Fatalf("the assumptions of one service: %v", addresses(List(out, "units")))
	}
	// Words are looked for in the address, the name and the texts; all of them have to be there.
	if out := list(UnitQuery{Query: "claim_task narzędzie"}); addresses(List(out, "units")) != "f-srv-http-claim" {
		t.Fatalf("a search: %v", addresses(List(out, "units")))
	}
	// A page holds the limit and says where the next one starts.
	first := list(UnitQuery{Kind: "step", Limit: int64(5)})
	if len(List(first, "units")) != 5 || first.Value("next_cursor") != "5" {
		t.Fatalf("the first page: %v %v", len(List(first, "units")), first.Value("next_cursor"))
	}
	second := list(UnitQuery{Kind: "step", Limit: int64(5), Cursor: "5"})
	if a, b := addresses(List(first, "units")), addresses(List(second, "units")); a == b || len(List(second, "units")) != 5 {
		t.Fatalf("the second page repeats the first: %v", b)
	}
	// The states: what the model says by hand until the scan of the code exists.
	// A planned element is one that is not in the code (v: brak) or stands under one, and has nothing to check.
	planned := list(UnitQuery{Life: "planned"})
	own := 0
	for _, row := range Dicts(List(planned, "units")) {
		if row.Value("verification") != nil {
			t.Fatalf("a planned element: %v", JSON(row))
		}
		if row.Value("v") == "brak" {
			own++
		}
	}
	if total := jsonval.IntOr(planned.Value("total"), 0); own != 3 || total != 10 {
		t.Fatalf("%d planned elements, %d of them not in the code by their own state", total, own)
	}
	confirmed := list(UnitQuery{Verification: "confirmed", Kind: "function"})
	for _, row := range Dicts(List(confirmed, "units")) {
		if row.Value("v") != "kod" || jsonval.Str(row.Value("ref")) == "" {
			t.Fatalf("a confirmed function: %v", JSON(row))
		}
	}
	if jsonval.IntOr(confirmed.Value("total"), 0) == 0 {
		t.Fatal("no function is confirmed")
	}
	for _, q := range []UnitQuery{{Kind: "node"}, {Life: "gone"}, {Verification: "ok"}, {Limit: int64(0)}, {Cursor: "x"}} {
		if _, err := ListUnits(ctx, id, q); !apperr.Is(err, apperr.Invalid) {
			t.Fatalf("a wrong filter %v: %v", q, err)
		}
	}
	if _, err := ListUnits(ctx, id, UnitQuery{Under: "f-no-such"}); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("under an unknown address: %v", err)
	}
}

func TestTheOutlineIsSmallAndIsNotTheModel(t *testing.T) {
	ctx, id := systemProject(t)
	whole, err := Units(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	out, err := UnitsOutline(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	// Nobody sends an outline back as the model: it comes under its own key.
	if Has(out, "units") || !Has(out, "outline") || len(JSON(out)) > 50_000 || len(JSON(out))*3 > len(JSON(whole)) {
		t.Fatalf("the outline: %d characters, the model %d", len(JSON(out)), len(JSON(whole)))
	}
	outline := out.Value("outline").(jsonval.Dict)
	counts := outline.Value("counts").(jsonval.Dict)
	if jsonval.IntOr(counts.Value("service"), 0) != 12 || jsonval.IntOr(counts.Value("function"), 0) != 21 ||
		jsonval.IntOr(counts.Value("assumption"), 0) != 13 || jsonval.IntOr(counts.Value("scenario"), 0) != 5 {
		t.Fatalf("the counts: %v", JSON(counts))
	}
	service := byAddress(List(outline, "services"), "u-srv")
	thread := byAddress(List(service, "threads"), "t-srv-http")
	function := byAddress(List(thread, "functions"), "f-srv-http-claim")
	if function == nil || jsonval.IntOr(function.Value("steps"), 0) != 4 || function.Value("life") != "live" {
		t.Fatalf("a function in the outline: %v", JSON(thread))
	}
}

func byAddress(items []any, address string) jsonval.Dict {
	for _, item := range Dicts(items) {
		if Str(item, "address") == address {
			return item
		}
	}
	return nil
}

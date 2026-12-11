package inbox

// The workspace list: every project in the order of the project list, with its tasks by status, its plan and what
// waits for the owner in it.

import (
	"testing"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

func TestProjectsListsEveryProjectWithWhatWaitsInIt(t *testing.T) {
	ctx := openDemo(t)
	day := func(offset int) string { return time.Now().AddDate(0, 0, offset).Format("2006-01-02") }
	// A project saved after the demo comes after it, as in the project list.
	err := store.Transaction(ctx, true, func(tx *store.Tx) error {
		return store.Save(tx, jsonval.NewDict("id", "shop", "name", "Shop", "revision", int64(2), "nodes", []any{},
			"edges", []any{}, "history", []any{}, "tasks", []any{
				jsonval.NewDict("id", "SHP-1", "label", "Check the basket", "status", "review", "owner", "Codex",
					"created_by", "Anna"),
			},
			"cycles", []any{jsonval.NewDict("id", "cy-1", "number", int64(1), "start", day(-3), "end", day(3))},
			"milestones", []any{jsonval.NewDict("id", "ms-1", "name", "Launch", "target", day(10))}))
	})
	if err != nil {
		t.Fatal(err)
	}
	must(team.SetProjectOptions(ctx, "orders", owner, jsonval.NewDict("triage", true)))(t)
	triageTask(t, ctx, "Mirror the issue", "r-1")

	waiting := must(Waiting(ctx, owner))(t)
	items := store.Dicts(store.List(must(Projects(ctx))(t), "items"))
	if len(items) != 2 || items[0].Value("id") != "orders" || items[1].Value("id") != "shop" {
		t.Fatalf("projects: %d items", len(items))
	}
	orders := items[0]
	if got := orders.Keys(); ojson.DumpsCompact(jsonval.Strings(got)) != `["id","name","key","revision","counts","open","waiting"]` {
		t.Fatalf("a project with nothing planned: %s", ojson.DumpsCompact(orders))
	}
	if orders.Value("waiting") != count(waiting, "orders") || orders.Value("waiting") != int64(2) {
		t.Fatalf("the demo waits with a result and a task in triage: %s", ojson.DumpsCompact(orders))
	}
	if got := ojson.DumpsCompact(orders.Value("counts")); got != `{"triage":1,"todo":1,"in_progress":1,"blocked":1,"review":1,"done":1}` {
		t.Fatalf("counts of the demo: %s", got)
	}
	want := `{"id":"shop","name":"Shop","key":"SHO","revision":2,"counts":{"review":1},"open":1,"waiting":1,` +
		`"next_milestone":{"id":"ms-1","name":"Launch","target":"` + day(10) + `"},` +
		`"current_cycle":{"id":"cy-1","number":1,"start":"` + day(-3) + `","end":"` + day(3) + `"}}`
	if got := ojson.DumpsCompact(items[1]); got != want {
		t.Fatalf("the second project:\n%s\nwant\n%s", got, want)
	}
}

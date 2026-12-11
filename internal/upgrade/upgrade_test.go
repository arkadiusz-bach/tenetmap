// Package upgrade checks that databases written by earlier versions open with the current code and keep their data.
//
// Each testdata/schema-N.sql is a dump of a database that the code of schema N created and used. Before adding
// migration N + 1, dump schema N with the current code: UPGRADE_FIXTURE=testdata go test ./internal/upgrade -run Fixture
// (the folder is relative to the package, where the test runs).
package upgrade

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/arkadiusz-bach/tenetmap/internal/hooks"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/pulls"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

// tables hold what people and agents wrote. A migration may add tables and columns, never change these rows.
var tables = []string{"projects", "proposals", "versions", "decisions", "results", "members", "hook_sessions",
	"github_access", "project_units"}

// mirrorTables are what the mirror of tasks as GitHub issues kept, up to schema 3.
var mirrorTables = []string{"github_config", "github_issues", "github_labels", "github_comments", "github_writes",
	"github_worker"}

var dumpName = regexp.MustCompile(`^schema-(\d+)\.sql$`)

func dumps(t *testing.T) map[int]string {
	entries, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	out := map[int]string{}
	for _, e := range entries {
		if m := dumpName.FindStringSubmatch(e.Name()); m != nil {
			var n int
			fmt.Sscan(m[1], &n)
			out[n] = filepath.Join("testdata", e.Name())
		}
	}
	return out
}

func numbers(t *testing.T) []int {
	var out []int
	for n := range dumps(t) {
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}

func connect(t *testing.T, path string) *sql.DB {
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

// database is a copy of the dump of schema number, which the store uses until the test ends.
func database(t *testing.T, number int) string {
	t.Helper()
	store.Close()
	path := filepath.Join(t.TempDir(), "map.sqlite3")
	script, err := os.ReadFile(dumps(t)[number])
	if err != nil {
		t.Fatal(err)
	}
	db := connect(t, path)
	if _, err := db.Exec(string(script)); err != nil {
		t.Fatal(err)
	}
	db.Close()
	t.Setenv("MAP_DB", path)
	t.Cleanup(store.Close)
	return path
}

func tableNames(t *testing.T, db *sql.DB) map[string]bool {
	rows, err := db.Query("SELECT name FROM sqlite_master WHERE type='table'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var name string
		rows.Scan(&name)
		out[name] = true
	}
	return out
}

// snapshot is the schema number and every row of the tables in tables that exist, each row as text.
func snapshot(t *testing.T, path string) (int, map[string][]string) {
	t.Helper()
	db := connect(t, path)
	defer db.Close()
	existing := tableNames(t, db)
	out := map[string][]string{}
	for _, name := range tables {
		if !existing[name] {
			continue
		}
		rows, err := db.Query("SELECT * FROM " + name)
		if err != nil {
			t.Fatal(err)
		}
		columns, _ := rows.Columns()
		list := []string{}
		for rows.Next() {
			values := make([]any, len(columns))
			pointers := make([]any, len(columns))
			for i := range values {
				pointers[i] = &values[i]
			}
			rows.Scan(pointers...)
			list = append(list, fmt.Sprintf("%#v", values))
		}
		rows.Close()
		sort.Strings(list)
		out[name] = list
	}
	var version int
	db.QueryRow("PRAGMA user_version").Scan(&version)
	return version, out
}

// must(f(...))(t) is the value of f, or the end of the test with its error.
func must[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func find(list []any, key string, value any) jsonval.Dict {
	for _, item := range list {
		if d, ok := item.(jsonval.Dict); ok && jsonval.Equal(d.Value(key), value) {
			return d
		}
	}
	return nil
}

func TestEverySchemaHasADump(t *testing.T) {
	var want []int
	for n := 1; n <= store.SchemaVersion; n++ {
		want = append(want, n)
	}
	if got := numbers(t); !slices.Equal(got, want) {
		t.Fatalf("dumps of schemas %v, want %v (adding a migration? dump the current schema first)", got, want)
	}
}

func TestUpgradeKeepsEveryRow(t *testing.T) {
	ctx := context.Background()
	for _, number := range numbers(t) {
		t.Run(fmt.Sprint(number), func(t *testing.T) {
			path := database(t, number)
			version, before := snapshot(t, path)
			if version != number {
				t.Fatalf("the dump says schema %d", version)
			}
			must(store.Projects(ctx))(t) // the first connection runs the migrations
			store.Close()
			version, after := snapshot(t, path)
			if version != store.SchemaVersion {
				t.Fatalf("schema %d after the upgrade", version)
			}
			if len(after) != len(tables) {
				t.Fatalf("tables after the upgrade: %v", after)
			}
			for table, rows := range before {
				if !reflect.DeepEqual(after[table], rows) {
					t.Errorf("%s changed:\n%v\n%v", table, rows, after[table])
				}
			}
		})
	}
}

func TestUpgradeDropsTheGitHubMirrorAndItsToken(t *testing.T) {
	// Up to schema 3 a project could be mirrored on GitHub as issues. The mirror made its tables when it first ran,
	// so no dump holds them; this is the connection of a project as it stored it.
	ctx := context.Background()
	path := database(t, 3)
	token := "fixture-github-token-0123456789"
	db := connect(t, path)
	_, err := db.Exec(`
		CREATE TABLE github_config(project_id TEXT PRIMARY KEY, repo TEXT NOT NULL,
			token TEXT NOT NULL DEFAULT '', enabled INTEGER NOT NULL DEFAULT 0, api_url TEXT NOT NULL,
			settings TEXT NOT NULL DEFAULT '{}', state TEXT NOT NULL DEFAULT '{}');
		INSERT INTO github_config VALUES('orders','acme/orders','` + token + `',1,'https://api.github.com','{}','{}');
		CREATE TABLE github_issues(project_id TEXT NOT NULL, repo TEXT NOT NULL, task_id TEXT NOT NULL,
			number INTEGER, issue_id INTEGER, url TEXT, pushed TEXT NOT NULL DEFAULT '{}',
			events INTEGER NOT NULL DEFAULT 0, pending TEXT, PRIMARY KEY(project_id, repo, task_id));
		INSERT INTO github_issues(project_id,repo,task_id,number) VALUES('orders','acme/orders','t-retry',7);
		CREATE TABLE github_writes(at REAL NOT NULL);`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), token) {
		t.Fatal("the token is not in the database before the upgrade")
	}
	_, before := snapshot(t, path)
	must(store.Projects(ctx))(t)
	store.Close()
	version, after := snapshot(t, path)
	if version != store.SchemaVersion {
		t.Fatalf("schema %d", version)
	}
	// Schema 5 reads pull requests with a token of its own: the token of the mirror is not carried over.
	before["github_access"] = []string{}
	before["project_units"] = []string{} // schema 6 adds the empty table of models by services
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("rows changed:\n%v\n%v", before, after)
	}
	db = connect(t, path)
	existing := tableNames(t, db)
	db.Close()
	for _, name := range mirrorTables {
		if existing[name] {
			t.Errorf("the table %s of the mirror is still there", name)
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	for _, e := range entries { // the database and what SQLite keeps next to it
		if data, _ := os.ReadFile(filepath.Join(filepath.Dir(path), e.Name())); strings.Contains(string(data), token) {
			t.Errorf("the token is still in %s", e.Name())
		}
	}
}

func TestCurrentCodeReadsAndContinuesOldWork(t *testing.T) {
	ctx := context.Background()
	for _, number := range numbers(t) {
		t.Run(fmt.Sprint(number), func(t *testing.T) {
			database(t, number)
			projects := must(store.Projects(ctx))(t)
			var ids []string
			for _, p := range projects {
				ids = append(ids, jsonval.Str(p.Value("id")))
			}
			if !slices.Equal(ids, []string{"orders", "notes"}) {
				t.Fatalf("projects %v", ids)
			}
			for _, id := range ids {
				must(store.UISnapshot(ctx, id, "", false))(t)
				must(store.ProjectRules(ctx, id, store.RulesQuery{}))(t)
				for _, item := range must(store.Proposals(ctx, id))(t) {
					d := item.(jsonval.Dict)
					last, _ := jsonval.Int(d.Value("version"))
					for v := int64(1); v <= last; v++ {
						must(store.Proposal(ctx, d.Value("id"), v, false))(t)
					}
				}
			}
			drafts := must(store.Proposals(ctx, "orders"))(t)
			if s := find(drafts, "reason", "A discount in the cart").Value("status"); s != "approved" {
				t.Errorf("the discount is %v", s)
			}
			courier := find(drafts, "reason", "Courier only")
			if courier.Value("status") != "rejected" {
				t.Errorf("courier only is %v", courier.Value("status"))
			}
			if f := must(store.Proposal(ctx, courier.Value("id"), nil, false))(t).Value("feedback"); f != "We keep the parcel lockers." {
				t.Errorf("feedback %v", f)
			}
			waiting := find(drafts, "reason", "A refund after a refusal, with a description")
			if waiting.Value("status") != "pending" || !jsonval.Equal(waiting.Value("version"), 2) {
				t.Errorf("the waiting draft is %v v%v", waiting.Value("status"), waiting.Value("version"))
			}
			first := must(store.Proposal(ctx, waiting.Value("id"), int64(1), false))(t)
			if a := first.Value("review").(jsonval.Dict).Value("action"); a != "request_changes" {
				t.Errorf("review of version 1: %v", a)
			}

			data := must(store.MapData(ctx, "orders"))(t)
			if !jsonval.Equal(data.Value("revision"), 2) {
				t.Errorf("revision %v", data.Value("revision"))
			}
			approved := 0
			for _, e := range data.List("history") {
				if e.(jsonval.Dict).Value("event") == "approved" {
					approved++
				}
			}
			if approved != 1 {
				t.Errorf("%d approvals in the history", approved)
			}
			cart := find(data.List("nodes"), "id", "cart")
			if a := ojson.DumpsCompact(cart.Value("assumptions")); a != `["The discount applies before tax."]` {
				t.Errorf("assumptions of the cart %s", a)
			}
			retry := find(data.List("tasks"), "id", "t-retry")
			if retry.Value("owner") != "Codex MCP" || retry.Value("result") != "The payment retry works." {
				t.Errorf("t-retry %v %v", retry.Value("owner"), retry.Value("result"))
			}
			if n := must(store.MapData(ctx, "notes"))(t).Value("name"); n != "Notes" {
				t.Errorf("notes are named %v", n)
			}

			// The owner approves the draft that waited during the upgrade.
			decided := must(store.Decide(ctx, waiting.Value("id"), int64(2), "approve", "Ola", "", false))(t)
			if decided.Value("status") != "approved" {
				t.Errorf("approving gave %v", decided.Value("status"))
			}
			after := must(store.MapData(ctx, "orders"))(t)
			if !jsonval.Equal(after.Value("revision"), 3) || find(after.List("nodes"), "id", "refund") == nil {
				t.Errorf("after the approval: revision %v", after.Value("revision"))
			}
		})
	}
}

func TestPeopleConnectionsAndSessionsSurvive(t *testing.T) {
	ctx := context.Background()
	for _, number := range numbers(t) {
		t.Run(fmt.Sprint(number), func(t *testing.T) {
			database(t, number)
			members := must(team.Members(ctx))(t)
			if number == 1 {
				if len(members) != 0 { // schema 2 introduced members
					t.Fatalf("members %v", members)
				}
				return
			}
			if owner := must(team.OwnerName(ctx))(t); owner != "Ola" {
				t.Errorf("owner %q", owner)
			}
			if p := find(members, "name", "Claude · shop").Value("project_id"); p != "orders" {
				t.Errorf("Claude · shop is in %v", p)
			}
			if find(members, "name", "Old script").Value("revoked") == nil {
				t.Error("Old script is not revoked")
			}
			if m := must(team.Authenticate(ctx, "fixture-agent-token"))(t); m == nil || m.Value("name") != "Codex MCP" {
				t.Errorf("the agent token belongs to %v", m)
			}
			if m := must(team.Authenticate(ctx, "fixture-unknown-token"))(t); m != nil {
				t.Errorf("an unknown token belongs to %v", m)
			}
			questions := must(store.MapData(ctx, "orders"))(t).List("questions")
			question := questions[0].(jsonval.Dict)
			if question.Value("answer") != "At most three times." {
				t.Errorf("answer %v", question.Value("answer"))
			}
			if s := must(store.Proposal(ctx, question.Value("draft_id"), nil, false))(t).Value("status"); s != "pending" {
				t.Errorf("the draft of the answer is %v", s)
			}
			if number >= 3 {
				sessions := must(hooks.Sessions(ctx, "orders", 20))(t)
				var ids []string
				for _, s := range sessions {
					ids = append(ids, jsonval.Str(s.(jsonval.Dict).Value("session_id")))
				}
				if !slices.Equal(ids, []string{"fixture-session"}) {
					t.Errorf("sessions %v", ids)
				}
			}
		})
	}
}

func TestGitHubConnectionAndItsCopySurvive(t *testing.T) {
	ctx := context.Background()
	t.Setenv("TENETMAP_GITHUB", "off")
	for _, number := range numbers(t) {
		if number < 5 { // schema 5 introduced pull requests at tasks
			continue
		}
		t.Run(fmt.Sprint(number), func(t *testing.T) {
			database(t, number)
			view := must(pulls.View(ctx, "orders"))(t)
			if view.Value("connected") != true || view.Value("login") != "ola" {
				t.Errorf("connected %v as %v", view.Value("connected"), view.Value("login"))
			}
			var repos []string
			for _, r := range view.List("repos") {
				repos = append(repos, fmt.Sprintf("%v %v", r.(jsonval.Dict).Value("repo"), r.(jsonval.Dict).Value("pulls")))
			}
			if !slices.Equal(repos, []string{"acme/orders 1"}) {
				t.Errorf("repos %v", repos)
			}
			if strings.Contains(ojson.DumpsCompact(view), "fixture_github_token") {
				t.Error("the view shows the token")
			}
			tasks := must(store.MapData(ctx, "orders"))(t).List("tasks")
			summary := must(pulls.Summary(ctx, "orders", tasks))(t)
			list := summary.Value("tasks").(jsonval.Dict).List("t-retry")
			var got []string
			for _, p := range list {
				d := p.(jsonval.Dict)
				got = append(got, fmt.Sprintf("%v %v %v %v %v", d.Value("number"), d.Value("state"), d.Value("link"),
					d.Value("checks").(jsonval.Dict).Value("state"), d.Value("review").(jsonval.Dict).Value("state")))
			}
			if !slices.Equal(got, []string{"7 open title success changes_requested"}) {
				t.Errorf("pull requests of t-retry %v", got)
			}
		})
	}
}

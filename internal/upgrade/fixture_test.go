package upgrade

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/hooks"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/settings"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
	"github.com/arkadiusz-bach/tenetmap/internal/team"
)

const owner = "Ola"

// TestWriteFixture writes testdata/schema-N.sql for the current schema N: a database that holds a bit of everything
// (drafts in every state, a second project, task work, members, a question, a hook session and a GitHub connection),
// written by the current code. Run it before adding migration N + 1:
//
//	UPGRADE_FIXTURE=testdata go test ./internal/upgrade -run Fixture
//
// The names, tokens and texts in the dump are made up.
func TestWriteFixture(t *testing.T) {
	dir := os.Getenv("UPGRADE_FIXTURE")
	if dir == "" {
		t.Skip("UPGRADE_FIXTURE names the folder for schema-N.sql")
	}
	store.Close()
	path := filepath.Join(t.TempDir(), "map.sqlite3")
	t.Setenv("MAP_DB", path)
	t.Setenv("TENETMAP_GITHUB", "off")
	activity(t, context.Background())
	store.Close()
	version, text := dump(t, path)
	out := filepath.Join(dir, fmt.Sprintf("schema-%d.sql", version))
	if err := os.WriteFile(out, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("%s: schema %d, %d B", out, version, len(text))
}

func ops(items ...jsonval.Dict) []any {
	out := []any{}
	for _, item := range items {
		out = append(out, item)
	}
	return out
}

func activity(t *testing.T, ctx context.Context) {
	must(store.Projects(ctx))(t) // creates the database with the demo map "orders" at revision 1
	must(team.SetOwner(ctx, owner))(t)
	for _, b := range [][2]string{{"agent", "Codex MCP"}, {"agent-b", "Claude MCP"}} {
		if err := team.RegisterBuiltin(ctx, b[0], b[1], "fixture-"+b[0]+"-token", false); err != nil {
			t.Fatal(err)
		}
	}
	addMember := func(kind, name, guardian, environment, project any) jsonval.Dict {
		member, _, err := team.AddMember(ctx, kind, name, guardian, environment, project)
		if err != nil {
			t.Fatal(err)
		}
		return member
	}
	addMember("human", "Bartek", nil, nil, nil)
	addMember("agent", "Claude · shop", owner, "terminal", "orders")
	old := addMember("agent", "Old script", owner, nil, nil)
	must(team.RevokeMember(ctx, old.Value("id")))(t)

	// A model by services with two versions (schema 6).
	units := jsonval.NewDict("services", []any{jsonval.NewDict("id", "srv", "n", "Shop server", "v", "kod", "ref", "main.go:12")})
	must(store.PutUnits(ctx, "orders", units, owner, int64(0)))(t)
	units.Value("services").([]any)[0].(jsonval.Dict).Set("n", "Shop server (Go)")
	must(store.PutUnits(ctx, "orders", units, "Claude · shop", int64(1)))(t)

	// An approved draft that changes a binding assumption: revision 2.
	approved := must(store.Propose(ctx, "orders", int64(1), ops(jsonval.NewDict("kind", "node", "op", "update", "id", "cart",
		"values", jsonval.NewDict("label", "Cart with a discount", "assumptions", []any{"The discount applies before tax."}))),
		"Codex MCP", "A discount in the cart", store.ProposeArgs{}))(t)
	must(store.Decide(ctx, approved.Value("id"), int64(1), "approve", owner, "", true))(t)

	// Changes requested, then a second version that waits for review.
	refund := jsonval.NewDict("label", "Refund", "type", "action", "x", int64(900), "y", int64(300))
	operations := ops(jsonval.NewDict("kind", "node", "op", "add", "id", "refund", "values", refund),
		jsonval.NewDict("kind", "edge", "op", "add", "id", "e-refund",
			"values", jsonval.NewDict("label", "refund", "source", "declined", "target", "refund")))
	draft := must(store.Propose(ctx, "orders", int64(2), operations, "Claude MCP", "A refund after a refusal",
		store.ProposeArgs{}))(t)
	must(store.Decide(ctx, draft.Value("id"), int64(1), "request_changes", owner, "Add a description of the step.", false))(t)
	refund.Set("description", "Return the money after a declined payment.")
	must(store.Propose(ctx, "orders", int64(2), operations, "Claude MCP", "A refund after a refusal, with a description",
		store.ProposeArgs{ProposalID: draft.Value("id"), ExpectedVersion: int64(1)}))(t)

	rejected := must(store.Propose(ctx, "orders", int64(2), ops(jsonval.NewDict("kind", "node", "op", "update", "id", "fulfill",
		"values", jsonval.NewDict("description", "Shipping only by courier."))), "Codex MCP", "Courier only", store.ProposeArgs{}))(t)
	must(store.Decide(ctx, rejected.Value("id"), int64(1), "reject", owner, "We keep the parcel lockers.", false))(t)

	notes := must(store.Propose(ctx, "notes", int64(0), ops(jsonval.NewDict("kind", "node", "op", "add", "id", "idea",
		"values", jsonval.NewDict("label", "Idea", "type", "start", "x", int64(0), "y", int64(0)))), owner, "A new map",
		store.ProposeArgs{ProjectName: "Notes"}))(t)
	must(store.Decide(ctx, notes.Value("id"), int64(1), "approve", owner, "", false))(t)

	must(store.ClaimTask(ctx, "orders", "t-retry", "Codex MCP"))(t)
	must(store.RecordResult(ctx, "orders", "t-retry", "Codex MCP", "The payment retry works.", "fixture-result-1", nil, nil))(t)
	must(team.ReviewTask(ctx, "orders", "t-retry", owner, "request_changes", "Add a limit of attempts.", nil))(t)
	question := must(team.AskOwner(ctx, "orders", "Codex MCP", "How many times should a payment be retried?",
		"fixture-question-1", team.Question{ElementID: "payment"}))(t)
	must(team.AnswerQuestion(ctx, "orders", question.Value("id"), owner, "answer", "At most three times."))(t)
	must(team.DraftRule(ctx, "orders", question.Value("id"), owner, "At most three payment attempts."))(t)
	must(hooks.SessionStart(ctx, "orders", jsonval.NewDict("session_id", "fixture-session"), "claude",
		"http://127.0.0.1:8765", nil))(t)
	github(t, ctx)
}

// github is a repository of the project, the owner's read-only token for it and what the worker last read there.
// Nothing is asked of GitHub: the rows are written as the worker would leave them.
func github(t *testing.T, ctx context.Context) {
	must(settings.Save(ctx, "orders", jsonval.NewDict("repos", []any{jsonval.NewDict("repo", "acme/orders",
		"purpose", "The shop", "branch", "main")})))(t)
	head, seen := strings.Repeat("1f", 20), "2026-01-05T09:00:00Z"
	pull := jsonval.NewDict("number", int64(7), "title", "t-retry: limit the payment attempts",
		"url", "https://github.com/acme/orders/pull/7", "state", "open", "author", "bartek", "bot", false,
		"association", "MEMBER", "branch", "retry-limit", "head", head, "base", "main",
		"created_at", "2026-01-04T08:00:00Z", "updated_at", seen, "merged_at", nil, "closed_at", nil, "marks", "",
		"requested", []any{}, "teams", []any{}, "details", jsonval.NewDict(
			"reviews", []any{jsonval.NewDict("reviewer", "ola", "bot", false, "state", "changes_requested",
				"at", "2026-01-05T08:30:00Z", "commit", head,
				"url", "https://github.com/acme/orders/pull/7#pullrequestreview-1", "association", "OWNER")},
			"reviews_for", seen, "reviews_etag", nil,
			"commits", []any{jsonval.NewDict("sha", head, "subject", "Retry a declined payment", "author", "bartek",
				"at", "2026-01-04T07:50:00Z")},
			"commit_count", int64(1), "commits_for", head,
			"checks", jsonval.NewDict("for", head, "since", int64(0), "at", int64(0), "closed", false, "runs_etag", nil,
				"statuses", []any{}, "status_etag", nil, "runs", []any{jsonval.NewDict("name", "tests", "state", "success",
					"url", "https://github.com/acme/orders/actions/runs/1")})))
	state := jsonval.NewDict("private", true, "watermark", seen, "etag", `"fixture"`, "synced_at", "2026-01-05T10:00:00Z",
		"next_at", int64(0), "failures", int64(0), "error", nil)
	store.Close()
	db := connect(t, store.Path())
	defer db.Close()
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO github_access(project_id,token,login,scopes,saved_at) VALUES(?,?,?,?,?)",
			[]any{"orders", "fixture_github_token_0123456789", "ola", nil, "2026-01-05T10:00:00Z"}},
		{"INSERT INTO github_repos(project_id,repo,state) VALUES(?,?,?)",
			[]any{"orders", "acme/orders", ojson.DumpsCompact(state)}},
		{"INSERT INTO github_pulls(project_id,repo,number,data) VALUES(?,?,?,?)",
			[]any{"orders", "acme/orders", 7, ojson.DumpsCompact(pull)}},
	} {
		if _, err := db.Exec(statement.sql, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
}

func quote(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		if math.IsInf(x, 0) || math.IsNaN(x) {
			return "NULL"
		}
		return ojson.PyFloat(x)
	case []byte:
		return fmt.Sprintf("X'%X'", x)
	case string:
		return "'" + strings.ReplaceAll(x, "'", "''") + "'"
	}
	return fmt.Sprintf("'%v'", v)
}

// dump is the database as SQL, like Python's sqlite3 iterdump, ending with its schema number (the dump leaves
// user_version out).
func dump(t *testing.T, path string) (int, string) {
	db := connect(t, path)
	defer db.Close()
	var version int
	db.QueryRow("PRAGMA user_version").Scan(&version)
	lines := []string{"BEGIN TRANSACTION;"}
	type object struct{ name, sql string }
	query := func(q string) []object {
		rows, err := db.Query(q)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []object
		for rows.Next() {
			var o object
			rows.Scan(&o.name, &o.sql)
			out = append(out, o)
		}
		return out
	}
	for _, table := range query(`SELECT name, sql FROM sqlite_master WHERE sql NOT NULL AND type == 'table' ORDER BY name`) {
		switch {
		case table.name == "sqlite_sequence":
			lines = append(lines, `DELETE FROM "sqlite_sequence";`)
		case strings.HasPrefix(table.name, "sqlite_"):
			continue
		default:
			lines = append(lines, table.sql+";")
		}
		lines = append(lines, inserts(t, db, table.name)...)
	}
	for _, other := range query(`SELECT name, sql FROM sqlite_master WHERE sql NOT NULL AND type IN ('index', 'trigger', 'view')`) {
		lines = append(lines, other.sql+";")
	}
	lines = append(lines, "COMMIT;", fmt.Sprintf("PRAGMA user_version=%d;", version))
	return version, strings.Join(lines, "\n") + "\n"
}

func inserts(t *testing.T, db *sql.DB, table string) []string {
	rows, err := db.Query(`SELECT * FROM "` + table + `"`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, _ := rows.Columns()
	var out []string
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		rows.Scan(pointers...)
		quoted := make([]string, len(values))
		for i, v := range values {
			quoted[i] = quote(v)
		}
		out = append(out, fmt.Sprintf(`INSERT INTO "%s" VALUES(%s);`, table, strings.Join(quoted, ",")))
	}
	return out
}

// Package store is the transactional storage shared by the human reviewer and the MCP server: projects
// (the map with its tasks and history, one JSON document each), drafts and their versions, decisions and
// results. It is the Go version of store.py and works on the same SQLite file and schema.
package store

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"

	_ "modernc.org/sqlite"
)

//go:embed demo.json
var demoProject []byte

// Root is the directory the default database lives under (<Root>/.local/map.sqlite3) when MAP_DB is not set.
var Root = "."

// Migrations[n] upgrades a database from schema n - 1 to n, inside the initialization transaction.
var Migrations = map[int]func(*sql.Tx) error{2: membersTable, 3: hookSessionsTable, 4: dropGitHubMirror, 5: githubPullsTables,
	6: projectUnitsTable, 7: attachmentsTable}

// SchemaVersion is the newest schema.
const SchemaVersion = 7

func exec(tx *sql.Tx, statements ...string) error {
	for _, s := range statements {
		if _, err := tx.Exec(s); err != nil {
			return err
		}
	}
	return nil
}

// membersTable is schema 2: people and agent connections, see team. Tokens are stored as SHA-256 digests.
func membersTable(tx *sql.Tx) error {
	return exec(tx, `CREATE TABLE IF NOT EXISTS members(
               id TEXT PRIMARY KEY,name TEXT NOT NULL,kind TEXT NOT NULL,guardian TEXT,environment TEXT,
               project_id TEXT,token_hash TEXT UNIQUE,builtin INTEGER NOT NULL DEFAULT 0,
               internal INTEGER NOT NULL DEFAULT 0,created TEXT NOT NULL,revoked TEXT,last_seen TEXT)`)
}

// hookSessionsTable is schema 3: the map revision each agent session last saw, for the session hooks.
func hookSessionsTable(tx *sql.Tx) error {
	return exec(tx, `CREATE TABLE IF NOT EXISTS hook_sessions(
               project_id TEXT NOT NULL,session_id TEXT NOT NULL,client TEXT NOT NULL,revision INTEGER NOT NULL,
               started_at TEXT NOT NULL,seen_at TEXT NOT NULL,PRIMARY KEY(project_id,session_id))`)
}

// dropGitHubMirror is schema 4: tasks are no longer mirrored as GitHub issues. The tables of the mirror go, and
// so does the access token each connection stored: the freed pages are overwritten.
func dropGitHubMirror(tx *sql.Tx) error {
	if err := exec(tx, "PRAGMA secure_delete=ON"); err != nil {
		return err
	}
	for _, table := range []string{"github_config", "github_issues", "github_labels", "github_comments", "github_writes",
		"github_worker"} {
		if err := exec(tx, "DROP TABLE IF EXISTS "+table); err != nil {
			return err
		}
	}
	return nil
}

// githubPullsTables is schema 5: pull requests at tasks. github_access keeps the read-only token of a project.
func githubPullsTables(tx *sql.Tx) error {
	return exec(tx,
		`CREATE TABLE IF NOT EXISTS github_access(
               project_id TEXT PRIMARY KEY,token TEXT NOT NULL,login TEXT NOT NULL DEFAULT '',
               scopes TEXT,saved_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS github_repos(
               project_id TEXT NOT NULL,repo TEXT NOT NULL,state TEXT NOT NULL DEFAULT '{}',
               PRIMARY KEY(project_id,repo))`,
		`CREATE TABLE IF NOT EXISTS github_pulls(
               project_id TEXT NOT NULL,repo TEXT NOT NULL,number INTEGER NOT NULL,data TEXT NOT NULL,
               PRIMARY KEY(project_id,repo,number))`)
}

// projectUnitsTable is schema 6: the model by services of each project (see units.go).
func projectUnitsTable(tx *sql.Tx) error {
	return exec(tx, `CREATE TABLE IF NOT EXISTS project_units(
               project_id TEXT PRIMARY KEY,revision INTEGER NOT NULL,updated_by TEXT,updated_at TEXT,
               body TEXT NOT NULL)`)
}

// attachmentsTable is schema 7: the files attached to tasks (internal/attachments). The bytes are in the attachments
// folder under the id; the row keeps the name, which is only a label, and the rest.
func attachmentsTable(tx *sql.Tx) error {
	return exec(tx, `CREATE TABLE IF NOT EXISTS attachments(
               id TEXT PRIMARY KEY,project_id TEXT NOT NULL,task_id TEXT NOT NULL,name TEXT NOT NULL,
               mime TEXT NOT NULL,size INTEGER NOT NULL,sha256 TEXT NOT NULL,author TEXT NOT NULL,
               created TEXT NOT NULL)`,
		"CREATE INDEX IF NOT EXISTS attachments_task ON attachments(project_id,task_id)")
}

type handles struct {
	read, write *sql.DB
}

var (
	mu          sync.Mutex
	opened      = map[string]*handles{}
	initialized = map[string]bool{}
)

// Path is the database file: $MAP_DB, or .local/map.sqlite3 under Root.
func Path() string {
	path := os.Getenv("MAP_DB")
	if path == "" {
		path = filepath.Join(Root, ".local", "map.sqlite3")
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return path
}

func open(path string) (*handles, error) {
	mu.Lock()
	defer mu.Unlock()
	if h, ok := opened[path]; ok {
		return h, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		return nil, err
	}
	dsn := "file:" + path + "?_pragma=busy_timeout(15000)"
	read, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	write, err := sql.Open("sqlite", dsn+"&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	h := &handles{read, write}
	if err := initialize(context.Background(), write, path); err != nil {
		read.Close()
		write.Close()
		return nil, err
	}
	opened[path] = h
	return h, nil
}

// Close closes the databases this process opened; tests call it before removing a database file.
func Close() {
	mu.Lock()
	defer mu.Unlock()
	for path, h := range opened {
		h.read.Close()
		h.write.Close()
		delete(opened, path)
		delete(initialized, path)
	}
}

func userVersion(q interface {
	QueryRow(string, ...any) *sql.Row
}) (int, error) {
	var v int
	err := q.QueryRow("PRAGMA user_version").Scan(&v)
	return v, err
}

func initialize(ctx context.Context, db *sql.DB, path string) error {
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		return err
	}
	tx, err := db.Begin() // immediate: the handle opens write transactions
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := exec(tx,
		"CREATE TABLE IF NOT EXISTS generation (id INTEGER PRIMARY KEY, value INTEGER NOT NULL)",
		"INSERT OR IGNORE INTO generation VALUES (1, 0)",
		"CREATE TABLE IF NOT EXISTS projects(id TEXT PRIMARY KEY,name TEXT,revision INTEGER,body TEXT NOT NULL)",
		`CREATE TABLE IF NOT EXISTS proposals(
                   id TEXT PRIMARY KEY,project_id TEXT NOT NULL,version INTEGER NOT NULL,
                   status TEXT NOT NULL,feedback TEXT NOT NULL,updated TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS versions(
                   proposal_id TEXT NOT NULL,number INTEGER NOT NULL,body TEXT NOT NULL,
                   PRIMARY KEY(proposal_id,number))`,
		`CREATE TABLE IF NOT EXISTS decisions(
                   proposal_id TEXT NOT NULL,number INTEGER NOT NULL,action TEXT NOT NULL,
                   reviewer TEXT NOT NULL,feedback TEXT NOT NULL,at TEXT NOT NULL,revision INTEGER)`,
		`CREATE TABLE IF NOT EXISTS results(
                   project_id TEXT,actor TEXT,request_id TEXT,task_id TEXT,result TEXT,
                   PRIMARY KEY(project_id,actor,request_id))`,
	); err != nil {
		return err
	}
	version, err := userVersion(tx)
	if err != nil {
		return err
	}
	if version == 0 {
		v, err := ojson.LoadsPy(demoProject)
		if err != nil {
			return err
		}
		data := v.(jsonval.Dict)
		if _, ok := data.Get("history"); !ok {
			data.Set("history", []any{})
		}
		if _, ok := data.Get("revision"); !ok {
			data.Set("revision", int64(1))
		}
		if err := saveTx(tx, data); err != nil {
			return err
		}
		if err := exec(tx, "PRAGMA user_version=1"); err != nil {
			return err
		}
		version = 1
	}
	if version > SchemaVersion {
		return fmt.Errorf("%s", i18n.T(ctx, "The database has schema {version}, and this version of Tenetmap supports schema {supported}.",
			i18n.P{"version": version, "supported": SchemaVersion}))
	}
	for number := version + 1; number <= SchemaVersion; number++ {
		if err := Migrations[number](tx); err != nil {
			return err
		}
		if err := exec(tx, fmt.Sprintf("PRAGMA user_version=%d", number)); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	initialized[path] = true
	return nil
}

// Tx is one transaction. Exec counts the rows it changes, so a write transaction that changed something moves
// the generation the browser views wait on.
type Tx struct {
	*sql.Tx
	Ctx     context.Context
	changes int64
}

func (t *Tx) Exec(query string, args ...any) (sql.Result, error) {
	res, err := t.Tx.Exec(query, args...)
	// Only data statements change rows. SQLite reports the count of the last data statement after a CREATE
	// TABLE too, and that must not move the generation (Python counts total_changes, which DDL leaves alone).
	if err == nil && changesRows(query) {
		if n, e := res.RowsAffected(); e == nil {
			t.changes += n
		}
	}
	return res, err
}

// Transaction runs fn in a transaction: a write one takes the write lock at once (BEGIN IMMEDIATE). The
// transaction commits when fn returns nil and rolls back otherwise.
func Transaction(ctx context.Context, write bool, fn func(*Tx) error) error {
	return transaction(ctx, write, true, fn)
}

// Quiet is a transaction that leaves the generation alone whatever it changes: bookkeeping that people do not see,
// such as the copy of GitHub, must not make every open browser reload.
func Quiet(ctx context.Context, write bool, fn func(*Tx) error) error {
	return transaction(ctx, write, false, fn)
}

// Notify moves the generation, so the open views reload.
func Notify(ctx context.Context) error {
	return Quiet(ctx, true, func(tx *Tx) error {
		_, err := tx.Exec("UPDATE generation SET value=value+1 WHERE id=1")
		return err
	})
}

// Checkpoint cuts the write-ahead log, where removed data could stay for a while. SQLite does it by itself once
// nobody reads the database; a failure leaves it to the next checkpoint.
func Checkpoint() {
	h, err := open(Path())
	if err != nil {
		return
	}
	rows, err := h.write.Query("PRAGMA wal_checkpoint(TRUNCATE)")
	if err == nil {
		for rows.Next() {
		}
		rows.Close()
	}
}

func transaction(ctx context.Context, write, bump bool, fn func(*Tx) error) error {
	h, err := open(Path())
	if err != nil {
		return err
	}
	db := h.read
	if write {
		db = h.write
	}
	var sqlTx *sql.Tx
	for attempt := 0; ; attempt++ {
		sqlTx, err = db.BeginTx(ctx, nil)
		if err == nil || attempt > 150 || !busy(err) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		return err
	}
	tx := &Tx{Tx: sqlTx, Ctx: ctx}
	defer sqlTx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	if write && bump && tx.changes > 0 {
		if _, err := sqlTx.Exec("UPDATE generation SET value=value+1 WHERE id=1"); err != nil {
			return err
		}
	}
	return sqlTx.Commit()
}

func changesRows(query string) bool {
	word := strings.ToUpper(strings.TrimSpace(query))
	for _, prefix := range []string{"INSERT", "UPDATE", "DELETE", "REPLACE"} {
		if strings.HasPrefix(word, prefix) {
			return true
		}
	}
	return false
}

func busy(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "SQLITE_BUSY") || strings.Contains(err.Error(), "database is locked"))
}

var clock struct {
	sync.Mutex
	last time.Time
}

// Now is the current UTC time as ISO 8601 with milliseconds, as stored everywhere. Each call gives a later time than
// the one before (TEN-150): two writes in the same millisecond get times one millisecond apart, so a list sorted
// newest first by time keeps the order in which its entries were made, whatever the speed of the machine.
func Now() string {
	clock.Lock()
	defer clock.Unlock()
	t := time.Now().UTC().Truncate(time.Millisecond)
	if !t.After(clock.last) {
		t = clock.last.Add(time.Millisecond)
	}
	clock.last = t
	return t.Format("2006-01-02T15:04:05.000") + "+00:00"
}

// JSON is the compact form of a value stored in the database.
func JSON(v any) string { return ojson.DumpsCompact(v) }

// Load parses a stored JSON document.
func Load(text string) (any, error) { return ojson.LoadsPy([]byte(text)) }

// LoadDict parses a stored JSON object.
func LoadDict(text string) (jsonval.Dict, error) {
	v, err := Load(text)
	if err != nil {
		return nil, err
	}
	d, ok := v.(jsonval.Dict)
	if !ok {
		return nil, errors.New("not a JSON object")
	}
	return d, nil
}

func saveTx(tx interface {
	Exec(string, ...any) (sql.Result, error)
}, data jsonval.Dict) error {
	_, err := tx.Exec(`INSERT INTO projects(id,name,revision,body) VALUES(?,?,?,?)
           ON CONFLICT(id) DO UPDATE SET name=excluded.name,revision=excluded.revision,body=excluded.body`,
		data.Value("id"), data.Value("name"), data.Value("revision"), JSON(data))
	return err
}

// Save stores a project document.
func Save(tx *Tx, data jsonval.Dict) error { return saveTx(tx, data) }

// Rows reads every row of a query as dicts keyed by column name, with SQLite's types.
func Rows(tx *Tx, query string, args ...any) ([]jsonval.Dict, error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []jsonval.Dict
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, err
		}
		row := ojson.NewObject()
		for i, c := range columns {
			switch v := values[i].(type) {
			case []byte:
				row.Set(c, string(v))
			case int:
				row.Set(c, int64(v))
			default:
				row.Set(c, v)
			}
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// Row reads the first row of a query, or nil.
func Row(tx *Tx, query string, args ...any) (jsonval.Dict, error) {
	rows, err := Rows(tx, query, args...)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}
